package api_test

import "testing"

func TestRejectsTrailingJSONBeforeCreatingTask(t *testing.T) {
	server, _, tasks := fixture(t)
	body := `{"magnet":"magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {}`
	response := send(t, server, "POST", "/api/tasks", body)
	defer response.Body.Close()
	if response.StatusCode != 400 || len(tasks.List()) != 0 {
		t.Fatalf("multiple JSON values caused a mutation: %d", response.StatusCode)
	}
}
