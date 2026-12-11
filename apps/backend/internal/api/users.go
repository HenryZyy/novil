package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"novil/backend/internal/auth"
	"novil/backend/internal/store"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers()
	respond(w, users, err)
}

// pathUser also accepts the numeric ID, for older clients.
func (s *Server) pathUser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	ref := r.PathValue("id")
	var user store.User
	var err error
	if id, numErr := strconv.ParseInt(ref, 10, 64); numErr == nil {
		user, err = s.store.GetUser(id)
	} else {
		user, err = s.store.GetUserByUUID(ref)
	}
	if err != nil {
		respond(w, nil, err)
		return user, false
	}
	return user, true
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	if user, ok := s.pathUser(w, r); ok {
		writeJSON(w, http.StatusOK, user)
	}
}

func (s *Server) setUserLibraries(w http.ResponseWriter, r *http.Request) {
	before, ok := s.pathUser(w, r)
	if !ok {
		return
	}
	var req struct {
		All        *bool   `json:"all"`
		LibraryIDs []int64 `json:"libraryIds"`
	}
	if err := decodeJSON(w, r, &req); err != nil || req.All == nil {
		writeError(w, http.StatusBadRequest, `send {"all": true} or {"all": false, "libraryIds": [...]}`)
		return
	}
	user, err := s.store.SetLibraryAccess(before.ID, *req.All, req.LibraryIDs)
	if errors.Is(err, store.ErrUnknownLibrary) {
		writeError(w, http.StatusBadRequest, "one of the libraries doesn't exist")
		return
	}
	if err != nil {
		respond(w, nil, err)
		return
	}
	if user.AllLibraries != before.AllLibraries || !slices.Equal(user.LibraryIDs, before.LibraryIDs) {
		s.audit(r, "user_updated", actor(r), "", "@"+user.Username+" "+s.accessText(user))
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) accessText(u store.User) string {
	if u.AllLibraries {
		return "can read all libraries"
	}
	libs, _ := s.store.ListLibraries()
	var names []string
	for _, l := range libs {
		if slices.Contains(u.LibraryIDs, l.ID) {
			names = append(names, l.Name)
		}
	}
	if len(names) == 0 {
		return "can read no libraries"
	}
	return "can read " + strings.Join(names, ", ")
}

// createUser adds an account with a starting password, which the new user
// must change after their first login.
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Role == "" {
		req.Role = store.RoleUser
	}
	if req.Role != store.RoleUser && req.Role != store.RoleAdmin {
		writeError(w, http.StatusBadRequest, `role must be "user" or "admin"`)
		return
	}
	if err := auth.ValidateUsername(req.Username); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		internalError(w, err)
		return
	}
	user, err := s.store.CreateUser(req.Username, hash, req.Role, true)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, "username is already taken")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	s.audit(r, "user_created", actor(r), "", "@"+user.Username+" ("+user.Role+")")
	writeJSON(w, http.StatusCreated, user)
}

// resetPassword sets a new starting password, for users who forgot theirs.
// It logs them out and they must change it again after logging in.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	target, ok := s.pathUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		internalError(w, err)
		return
	}
	user, err := s.store.SetPassword(target.ID, hash, true)
	if err == nil {
		s.audit(r, "password_reset", actor(r), "", "@"+user.Username)
	}
	respond(w, user, err)
}

// updateUser renames a user or changes their role, e.g. {"role": "admin"}.
// Fields left out stay as they are.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	before, ok := s.pathUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Username *string `json:"username"`
		Role     *string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Username == nil && req.Role == nil {
		writeError(w, http.StatusBadRequest, "nothing to update; send username or role")
		return
	}
	if req.Username != nil {
		*req.Username = strings.TrimSpace(*req.Username)
		if err := auth.ValidateUsername(*req.Username); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.Role != nil {
		if *req.Role != store.RoleUser && *req.Role != store.RoleAdmin {
			writeError(w, http.StatusBadRequest, `role must be "user" or "admin"`)
			return
		}
		// Like deleting yourself: this keeps admins from locking themselves
		// out, and since the caller stays an admin, there's always one left.
		if before.ID == currentUser(r).ID {
			writeError(w, http.StatusBadRequest, "you can't change your own role")
			return
		}
	}
	user, err := s.store.UpdateUser(before.ID, req.Username, req.Role)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, "username is already taken")
		return
	}
	if err == nil {
		var changes []string
		if user.Username != before.Username {
			changes = append(changes, "@"+before.Username+" renamed to @"+user.Username)
		}
		if user.Role != before.Role {
			changes = append(changes, "@"+user.Username+" is now "+user.Role)
		}
		if len(changes) > 0 {
			s.audit(r, "user_updated", actor(r), "", strings.Join(changes, ", "))
		}
	}
	respond(w, user, err)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	deleted, ok := s.pathUser(w, r)
	if !ok {
		return
	}
	// This also ensures there's always an admin left: the caller is one.
	if deleted.ID == currentUser(r).ID {
		writeError(w, http.StatusBadRequest, "you can't delete your own account")
		return
	}
	if err := s.store.DeleteUser(deleted.ID); err != nil {
		respond(w, nil, err)
		return
	}
	s.audit(r, "user_deleted", actor(r), "", "@"+deleted.Username)
	w.WriteHeader(http.StatusNoContent)
}
