package api

import (
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"novil/backend/internal/store"
	"novil/backend/internal/testutil"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestUserUUIDs(t *testing.T) {
	env := newTestServer(t)
	var created store.User
	env.admin.do("POST", "/api/users", `{"username":"anna","password":"starting-pw"}`, http.StatusCreated, &created)
	if !uuidPattern.MatchString(created.UUID) {
		t.Fatalf("uuid %q is not a version 4 UUID", created.UUID)
	}

	var got store.User
	env.admin.do("GET", "/api/users/"+created.UUID, "", http.StatusOK, &got)
	if got.ID != created.ID || got.Username != "anna" {
		t.Errorf("by uuid: %+v", got)
	}
	env.admin.do("GET", "/api/users/"+strconv.FormatInt(created.ID, 10), "", http.StatusOK, &got)
	if got.UUID != created.UUID {
		t.Errorf("by id: %+v", got)
	}
	env.admin.do("GET", "/api/users/00000000-0000-4000-8000-000000000000", "", http.StatusNotFound, nil)

	env.admin.do("PATCH", "/api/users/"+created.UUID, `{"username":"anna2"}`, http.StatusOK, &got)
	if got.Username != "anna2" {
		t.Errorf("rename by uuid: %+v", got)
	}
	env.admin.do("DELETE", "/api/users/"+created.UUID, "", http.StatusNoContent, nil)
	env.admin.do("GET", "/api/users/"+created.UUID, "", http.StatusNotFound, nil)

	var users []store.User
	env.admin.do("GET", "/api/users", "", http.StatusOK, &users)
	seen := map[string]bool{}
	for _, u := range users {
		if !uuidPattern.MatchString(u.UUID) || seen[u.UUID] {
			t.Errorf("uuid %q missing or repeated", u.UUID)
		}
		seen[u.UUID] = true
	}
}

func TestLibraryAccess(t *testing.T) {
	env := newTestServer(t)
	manga, novels := t.TempDir(), t.TempDir()
	testutil.WriteCBZ(t, filepath.Join(manga, "Akira", "Vol 1.cbz"), "01.jpg")
	testutil.WriteCBZ(t, filepath.Join(novels, "Dune", "Dune.cbz"), "01.jpg")
	env.admin.do("POST", "/api/libraries", libraryJSON(t, "Manga", manga), http.StatusCreated, nil)
	env.admin.do("POST", "/api/libraries", libraryJSON(t, "Novels", novels), http.StatusCreated, nil)
	env.admin.do("POST", "/api/libraries/1/scan", "", http.StatusOK, nil)
	env.admin.do("POST", "/api/libraries/2/scan", "", http.StatusOK, nil)
	reader := addReader(t, env)
	readerUser, err := env.store.GetUserByUsername("reader")
	if err != nil {
		t.Fatal(err)
	}
	access := "/api/users/" + readerUser.UUID + "/libraries"

	if !readerUser.AllLibraries {
		t.Fatal("new users should read all libraries")
	}
	var series []store.Series
	reader.do("GET", "/api/series", "", http.StatusOK, &series)
	if len(series) != 2 {
		t.Fatalf("with all libraries, reader sees %d series", len(series))
	}

	var u store.User
	env.admin.do("PUT", access, `{"all":false,"libraryIds":[1]}`, http.StatusOK, &u)
	if u.AllLibraries || len(u.LibraryIDs) != 1 || u.LibraryIDs[0] != 1 {
		t.Fatalf("access %+v", u)
	}
	reader.do("GET", "/api/series", "", http.StatusOK, &series)
	if len(series) != 1 || series[0].Name != "Akira" {
		t.Errorf("only Manga: series %+v", series)
	}
	var libs []store.Library
	reader.do("GET", "/api/libraries", "", http.StatusOK, &libs)
	if len(libs) != 1 || libs[0].Name != "Manga" {
		t.Errorf("only Manga: libraries %+v", libs)
	}
	// Dune is series 2, book 2.
	for _, path := range []string{"/api/series/2", "/api/series/2/books", "/api/books/2", "/api/books/2/file",
		"/api/books/2/cover", "/api/books/2/pages/1", "/api/books/2/progress"} {
		reader.do("GET", path, "", http.StatusNotFound, nil)
	}
	reader.do("PUT", "/api/books/2/progress", `{"page":1}`, http.StatusNotFound, nil)
	reader.do("PUT", "/api/me/reading", `{"bookId":2}`, http.StatusNotFound, nil)
	reader.do("GET", "/api/books/1", "", http.StatusOK, nil)

	env.admin.do("GET", "/api/series/2", "", http.StatusOK, nil)

	env.admin.do("PUT", access, `{"all":false,"libraryIds":[]}`, http.StatusOK, nil)
	reader.do("GET", "/api/series", "", http.StatusOK, &series)
	reader.do("GET", "/api/libraries", "", http.StatusOK, &libs)
	if len(series) != 0 || len(libs) != 0 {
		t.Errorf("no libraries: %d series, %d libraries", len(series), len(libs))
	}

	env.admin.do("PUT", access, `{"all":false,"libraryIds":[2]}`, http.StatusOK, nil)
	env.admin.do("PUT", access, `{"all":true,"libraryIds":[2]}`, http.StatusOK, &u)
	if !u.AllLibraries || len(u.LibraryIDs) != 1 || u.LibraryIDs[0] != 2 {
		t.Errorf("all with a kept list: %+v", u)
	}
	reader.do("GET", "/api/series", "", http.StatusOK, &series)
	if len(series) != 2 {
		t.Errorf("all again: %d series", len(series))
	}

	env.admin.do("PUT", access, `{"all":false,"libraryIds":[99]}`, http.StatusBadRequest, nil)
	env.admin.do("PUT", access, `{"libraryIds":[1]}`, http.StatusBadRequest, nil)
	reader.do("PUT", access, `{"all":true}`, http.StatusForbidden, nil)
}
