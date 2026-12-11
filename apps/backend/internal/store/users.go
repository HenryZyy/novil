package store

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

var ErrUsernameTaken = errors.New("username taken")

type User struct {
	ID                 int64     `json:"id"`
	UUID               string    `json:"uuid"`
	Username           string    `json:"username"`
	Role               string    `json:"role"`
	MustChangePassword bool      `json:"mustChangePassword"`
	CreatedAt          time.Time `json:"createdAt"`
	// HasAvatar says whether GET /api/users/{id}/avatar has a picture.
	HasAvatar bool `json:"hasAvatar"`
	// AvatarUpdatedAt is when the picture last changed, empty without one.
	// Clients add it to the picture's URL, so a new picture isn't hidden by
	// the browser's cached copy of the old one.
	AvatarUpdatedAt string `json:"avatarUpdatedAt,omitempty"`
	// Without AllLibraries, users only see LibraryIDs. Admins see everything.
	AllLibraries bool    `json:"allLibraries"`
	LibraryIDs   []int64 `json:"libraryIds"`
	PasswordHash string  `json:"-"`
	TokenVersion int     `json:"-"`
}

const userColumns = `id, uuid, username, password_hash, role, must_change_password, token_version, created_at,
	COALESCE(avatar_updated_at, ''), all_libraries,
	COALESCE((SELECT group_concat(library_id) FROM user_libraries WHERE user_id = users.id), '')`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var created, libraries string
	if err := row.Scan(&u.ID, &u.UUID, &u.Username, &u.PasswordHash, &u.Role, &u.MustChangePassword, &u.TokenVersion, &created,
		&u.AvatarUpdatedAt, &u.AllLibraries, &libraries); err != nil {
		return u, err
	}
	u.HasAvatar = u.AvatarUpdatedAt != ""
	u.LibraryIDs = []int64{}
	for _, id := range strings.Split(libraries, ",") {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			u.LibraryIDs = append(u.LibraryIDs, n)
		}
	}
	slices.Sort(u.LibraryIDs)
	var err error
	u.CreatedAt, err = time.Parse(time.RFC3339, created)
	return u, err
}

// CreateUser gives each user an ID never used before, see id_counters.
func (s *Store) CreateUser(username, passwordHash, role string, mustChangePassword bool) (User, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var id int64
	if err := tx.QueryRow(`
		INSERT INTO id_counters (name, last) VALUES ('users', 1)
		ON CONFLICT (name) DO UPDATE SET last = MAX(last, (SELECT COALESCE(MAX(id), 0) FROM users)) + 1
		RETURNING last`).Scan(&id); err != nil {
		return User{}, err
	}
	u, err := scanUser(tx.QueryRow(`
		INSERT INTO users (id, uuid, username, password_hash, role, must_change_password) VALUES (?, ?, ?, ?, ?, ?)
		RETURNING `+userColumns, id, newUUID(), username, passwordHash, role, mustChangePassword))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return User{}, ErrUsernameTaken
	}
	if err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

func (s *Store) GetUser(id int64) (User, error) {
	u, err := scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = ?`, id))
	return u, notFound(err)
}

func (s *Store) GetUserByUUID(uuid string) (User, error) {
	u, err := scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE uuid = lower(?)`, uuid))
	return u, notFound(err)
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

var ErrUnknownLibrary = errors.New("unknown library")

func (s *Store) SetLibraryAccess(userID int64, all bool, ids []int64) (User, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE users SET all_libraries = ? WHERE id = ?`, all, userID)
	if err != nil {
		return User{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return User{}, err
	} else if n == 0 {
		return User{}, ErrNotFound
	}
	if _, err := tx.Exec(`DELETE FROM user_libraries WHERE user_id = ?`, userID); err != nil {
		return User{}, err
	}
	// Kept with all set too, so turning all off again restores it.
	for _, id := range ids {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM libraries WHERE id = ?)`, id).Scan(&exists); err != nil {
			return User{}, err
		}
		if !exists {
			return User{}, ErrUnknownLibrary
		}
		if _, err := tx.Exec(`INSERT INTO user_libraries (user_id, library_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
			userID, id); err != nil {
			return User{}, err
		}
	}
	u, err := scanUser(tx.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = ?`, userID))
	if err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// GetUserByUsername ignores case, so "Anna" finds "anna".
func (s *Store) GetUserByUsername(username string) (User, error) {
	u, err := scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE username = ?`, username))
	return u, notFound(err)
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT ` + userColumns + ` FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// SetPassword stores a new password hash and raises the token version, which
// logs the user out everywhere. mustChange is true when an admin sets the
// password and false when users change their own.
func (s *Store) SetPassword(id int64, passwordHash string, mustChange bool) (User, error) {
	u, err := scanUser(s.db.QueryRow(`
		UPDATE users SET password_hash = ?, must_change_password = ?, token_version = token_version + 1
		WHERE id = ? RETURNING `+userColumns, passwordHash, mustChange, id))
	return u, notFound(err)
}

// UpdateUser renames a user or changes their role. A nil value stays as it
// is. Tokens stay valid: requests load the user fresh, so the change applies
// to the next request.
func (s *Store) UpdateUser(id int64, username, role *string) (User, error) {
	u, err := scanUser(s.db.QueryRow(`
		UPDATE users SET username = COALESCE(?, username), role = COALESCE(?, role)
		WHERE id = ? RETURNING `+userColumns, username, role, id))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return User{}, ErrUsernameTaken
	}
	return u, notFound(err)
}

// DeleteUser also deletes the user's reading progress.
func (s *Store) DeleteUser(id int64) error {
	res, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
