package auth_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestUsernameRequiredAndChecked(t *testing.T) {
	a, _ := makeAuth(t)
	for _, test := range []struct {
		username string
		status   int
	}{{"", 400}, {"someone-else", 401}, {"admin", 200}} {
		t.Run(test.username, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"username": test.username, "password": "fixture-password-only"})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(body))
			w := httptest.NewRecorder()
			a.Login(w, r)
			if w.Code != test.status {
				t.Fatalf("wanted %d got %d", test.status, w.Code)
			}
		})
	}
}
