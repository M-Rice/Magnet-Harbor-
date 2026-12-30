package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"magnet-player/server/internal/api"
	"magnet-player/server/internal/auth"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/store"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/testutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) (*httptest.Server, *testutil.Engine, *task.Service) {
	t.Helper()
	dir := t.TempDir()
	c := config.Default()
	c.Auth.Enabled = false
	c.Storage.DownloadDir = filepath.Join(dir, "downloads")
	os.MkdirAll(c.Storage.DownloadDir, 0700)
	db, e := store.Open(filepath.Join(dir, "app.db"))
	if e != nil {
		t.Fatal(e)
	}
	bt := testutil.NewEngine(true)
	bus := events.New()
	s := task.New(context.Background(), bt, db, bus, c)
	router := (&api.Server{Tasks: s, Auth: auth.New(c.Auth, db), Bus: bus, Config: c}).Router(http.NotFoundHandler())
	server := httptest.NewServer(router)
	t.Cleanup(func() { server.Close(); s.Close(); db.Close() })
	return server, bt, s
}
func send(t *testing.T, server *httptest.Server, method, path, body string) *http.Response {
	t.Helper()
	r, _ := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	response, e := server.Client().Do(r)
	if e != nil {
		t.Fatal(e)
	}
	return response
}
func TestAPICreateDedupErrorsAndStreaming(t *testing.T) {
	server, bt, tasks := fixture(t)
	magnet := "magnet:?xt=urn:btih:" + strings.Repeat("a", 40)
	body := `{"magnet":"` + magnet + `"}`
	response := send(t, server, "POST", "/api/tasks", body)
	if response.StatusCode != 201 {
		t.Fatalf("create: %d", response.StatusCode)
	}
	response.Body.Close()
	response = send(t, server, "POST", "/api/tasks", body)
	if response.StatusCode != 200 {
		t.Fatal("dedup status")
	}
	response.Body.Close()
	id := strings.Repeat("a", 40)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		item, _ := tasks.Get(id)
		if item.Status == task.Downloading {
			break
		}
		time.Sleep(time.Millisecond)
	}
	assertRanges(t, server, bt, id)
	response = send(t, server, "PUT", "/api/tasks/"+id+"/files", `{"selected":[99]}`)
	if response.StatusCode != 400 {
		t.Fatal("selection validation")
	}
	response.Body.Close()
	response = send(t, server, "POST", "/api/tasks", `{"magnet":"bad"}`)
	var message map[string]any
	json.NewDecoder(response.Body).Decode(&message)
	response.Body.Close()
	if response.StatusCode != 400 || message["error"] == nil {
		t.Fatal("error contract")
	}
	response = send(t, server, "DELETE", "/api/tasks/"+id+"?deleteFiles=false", "{}")
	if response.StatusCode != 204 {
		t.Fatal("delete")
	}
	response.Body.Close()
}

func TestCreatePlayOnlyTask(t *testing.T) {
	server, bt, tasks := fixture(t)
	magnet := "magnet:?xt=urn:btih:" + strings.Repeat("c", 40)
	body := "{\"magnet\":\"" + magnet + "\",\"mode\":\"play_only\"}"
	response := send(t, server, "POST", "/api/tasks", body)
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create play-only task: %d", response.StatusCode)
	}
	var result struct {
		Task task.Task `json:"task"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Task.Mode != task.PlayOnlyMode || !bt.IsPlayOnly(result.Task.ID) {
		t.Fatalf("play-only mode was not persisted: %#v", result.Task)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		item, err := tasks.Get(result.Task.ID)
		if err == nil && item.Status == task.Waiting {
			if item.Files[0].Selected {
				t.Fatal("play-only task selected the full video for download")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("play-only task did not reach playback-ready state")
}

func assertRanges(t *testing.T, server *httptest.Server, bt *testutil.Engine, id string) {
	t.Helper()
	for _, test := range []struct {
		rangeHeader string
		status      int
		start, end  int
	}{{"", 200, 0, len(bt.Content)}, {"bytes=13-127", 206, 13, 128}, {"bytes=-17", 206, len(bt.Content) - 17, len(bt.Content)}, {"bytes=99999999-", 416, 0, 0}} {
		req, _ := http.NewRequest("GET", server.URL+"/api/tasks/"+id+"/files/0/stream", nil)
		req.Header.Set("Range", test.rangeHeader)
		response, e := server.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		data, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != test.status {
			t.Fatalf("range %s: %d %s", test.rangeHeader, response.StatusCode, data)
		}
		if test.status != 416 && !bytes.Equal(data, bt.Content[test.start:test.end]) {
			t.Fatal("content mismatch")
		}
		if test.status == 206 && response.Header.Get("Content-Range") == "" {
			t.Fatal("missing content-range")
		}
	}
}
