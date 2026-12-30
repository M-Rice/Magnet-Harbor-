package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"magnet-player/server/internal/api"
	"magnet-player/server/internal/auth"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/testutil"
	"magnet-player/server/internal/torrentfile"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImportAPIValidationAndDedup(t *testing.T) {
	server, _, tasks := fixture(t)
	data := testutil.TorrentBytes(t, false)
	body, _ := json.Marshal(map[string]any{"data": data, "mode": "play_only"})
	for _, status := range []int{201, 200} {
		response := send(t, server, "POST", "/api/tasks/import", string(body))
		response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("import status %d", response.StatusCode)
		}
	}
	for _, invalid := range []string{`{"data":"%%%"}`, `{"data":""}`, string(body) + ` {}`, `{"data":"","unknown":true}`} {
		response := send(t, server, "POST", "/api/tasks/import", invalid)
		response.Body.Close()
		if response.StatusCode != 400 {
			t.Fatalf("invalid JSON accepted: %d", response.StatusCode)
		}
	}
	mismatch, _ := json.Marshal(map[string]any{"data": data, "taskId": strings.Repeat("a", 40)})
	response := send(t, server, "POST", "/api/tasks/import", string(mismatch))
	response.Body.Close()
	if response.StatusCode != 400 || len(tasks.List()) != 1 {
		t.Fatal("mismatch mutated task")
	}
	oversized, _ := json.Marshal(map[string]any{"data": bytes.Repeat([]byte{'x'}, torrentfile.MaxSize+1)})
	response = send(t, server, "POST", "/api/tasks/import", string(oversized))
	response.Body.Close()
	if response.StatusCode != 400 {
		t.Fatalf("file size limit: %d", response.StatusCode)
	}
}

func TestImportAPIKeepsAuthenticationAndCSRF(t *testing.T) {
	c := config.Default()
	server := httptest.NewServer((&api.Server{Auth: auth.New(c.Auth, nil)}).Router(http.NotFoundHandler()))
	defer server.Close()
	response := send(t, server, "POST", "/api/tasks/import", `{}`)
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatal("unauthenticated import allowed")
	}
	r, _ := http.NewRequest("POST", server.URL+"/api/tasks/import", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://attacker.example")
	response, err := server.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	io.Copy(io.Discard, response.Body)
	if response.StatusCode != 403 {
		t.Fatal("cross-origin import allowed")
	}
}
