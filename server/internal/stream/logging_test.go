package stream

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamResponsePreservesRangeAndCountsBytes(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/stream", nil)
	request.Header.Set("Range", "bytes=2-5")
	recorder := httptest.NewRecorder()
	response := &streamResponse{ResponseWriter: recorder, deferHeader: true}
	http.ServeContent(response, request, "video.mp4", time.Time{}, bytes.NewReader([]byte("0123456789")))
	response.finish(request.Context(), "")
	if response.status != 206 || response.bytes != 4 || recorder.Body.String() != "2345" {
		t.Fatalf("range changed by log wrapper: status=%d bytes=%d body=%q", response.status, response.bytes, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Range") != "bytes 2-5/10" {
		t.Fatal("range header was lost")
	}
}

func TestFirstReadTimeoutReplacesUncommittedSuccess(t *testing.T) {
	for _, byteRange := range []string{"", "bytes=0-0"} {
		request := httptest.NewRequest(http.MethodGet, "/file", nil)
		request.Header.Set("Range", byteRange)
		recorder := httptest.NewRecorder()
		recorder.Header().Set("Content-Type", "video/x-matroska")
		recorder.Header().Set("Content-Disposition", "attachment")
		response := &streamResponse{ResponseWriter: recorder, deferHeader: true}
		reader := &timedReader{
			FileReader: &stalledFile{}, ctx: request.Context(), timeout: time.Millisecond,
		}
		http.ServeContent(response, request, "video.mkv", time.Time{}, reader)
		if response.finish(request.Context(), reader.errorKind) {
			t.Fatal("an uncommitted response should return an HTTP error")
		}
		result := recorder.Result()
		result.Body.Close()
		if result.StatusCode != http.StatusGatewayTimeout || result.Header.Get("Content-Range") != "" ||
			result.Header.Get("Content-Disposition") != "" || recorder.Body.Len() == 0 {
			t.Fatalf("range=%q status=%d headers=%v body=%q", byteRange, result.StatusCode, result.Header, recorder.Body.String())
		}
	}
}

type stalledFile struct{ blockedReader }

func (r *stalledFile) Seek(offset int64, whence int) (int64, error) {
	if whence == 2 {
		return 12 + offset, nil
	}
	return offset, nil
}

func TestTimeoutLogIdentifiesTaskWithoutRawError(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil)).With("task_id", "test-hash", "file_index", 3)
	reader := &timedReader{FileReader: &blockedReader{}, ctx: context.Background(),
		timeout: time.Millisecond, logger: logger, started: time.Now()}
	reader.Read(make([]byte, 4))
	if reader.errorKind != "timeout" || !strings.Contains(output.String(), `"task_id":"test-hash"`) ||
		!strings.Contains(output.String(), `"error_kind":"timeout"`) {
		t.Fatalf("unusable timeout log: %s", output.String())
	}
}
