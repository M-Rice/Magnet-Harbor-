package auth_test

import (
	"bytes"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"magnet-player/server/internal/auth"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func makeAuth(t *testing.T) (*auth.Auth, *store.SQLite) {
	t.Helper()
	db, e := store.Open(filepath.Join(t.TempDir(), "sessions.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	c := config.Default().Auth
	h, _ := bcrypt.GenerateFromPassword([]byte("fixture-password-only"), bcrypt.MinCost)
	c.AdminPasswordHash = string(h)
	return auth.New(c, db), db
}
func TestLibraryUploadGuard(t *testing.T) {
	a, _ := makeAuth(t)
	handler := auth.JSONOnly(a.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })))
	cookie := login(t, a, "fixture-password-only").Result().Cookies()[0]
	for _, tc := range []struct {
		path, origin string
		auth         bool
		status       int
	}{
		{"library/upload", "http://localhost", false, 401},
		{"library/upload", "http://other", true, 403},
		{"library/http", "http://localhost", true, 415},
		{"library/upload", "http://localhost", true, 204},
	} {
		r := httptest.NewRequest("POST", "http://localhost/api/"+tc.path, nil)
		r.Header.Set("Content-Type", "application/octet-stream")
		r.Header.Set("Origin", tc.origin)
		if tc.auth {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(tc, w.Code)
		}
	}
}

func login(t *testing.T, a *auth.Auth, password string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": password})
	r := httptest.NewRequest("POST", "http://localhost/api/auth/login", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	auth.JSONOnly(http.HandlerFunc(a.Login)).ServeHTTP(w, r)
	return w
}
func TestSessionLifecycleAndProtectedMedia(t *testing.T) {
	a, _ := makeAuth(t)
	w := login(t, a, "wrong")
	if w.Code != 401 {
		t.Fatal("accepted invalid password")
	}
	w = login(t, a, "fixture-password-only")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe cookie")
	}
	protected := a.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	r := httptest.NewRequest("GET", "/api/tasks/id/files/0/stream", nil)
	w = httptest.NewRecorder()
	protected.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("media accessible without session")
	}
	r = httptest.NewRequest("GET", "/api/tasks/id/files/0/stream", nil)
	r.AddCookie(cookies[0])
	w = httptest.NewRecorder()
	protected.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatal("valid session rejected")
	}
	out := httptest.NewRequest("POST", "/api/auth/logout", nil)
	out.AddCookie(cookies[0])
	a.Logout(httptest.NewRecorder(), out)
	w = httptest.NewRecorder()
	protected.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("logout token still valid")
	}
}
func TestLoginRateAndCSRF(t *testing.T) {
	a, _ := makeAuth(t)
	for i := 0; i < 10; i++ {
		if login(t, a, "wrong").Code != 401 {
			t.Fatal("unexpected login limit")
		}
	}
	if login(t, a, "wrong").Code != 429 {
		t.Fatal("missing rate limit")
	}
	handler := auth.JSONOnly(http.HandlerFunc(a.Login))
	r := httptest.NewRequest("POST", "http://localhost/api/auth/login", bytes.NewBufferString("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://attacker.example")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross origin login accepted")
	}
}
func TestExpiredSession(t *testing.T) {
	_, db := makeAuth(t)
	if e := db.PutSession("expired", time.Now().Add(-time.Second)); e != nil {
		t.Fatal(e)
	}
	if db.SessionValid("expired") {
		t.Fatal("expired session valid")
	}
}
