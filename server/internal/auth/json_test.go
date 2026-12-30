package auth_test

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRejectsTrailingJSONWithoutIssuingSession(t *testing.T) {
	a, _ := makeAuth(t)
	body := `{"username":"admin","password":"fixture-password-only"} null`
	r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body))
	w := httptest.NewRecorder()
	a.Login(w, r)
	if w.Code != 400 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("multiple JSON values issued a session: %d", w.Code)
	}
}
