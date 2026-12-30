package stream

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"magnet-player/server/internal/task"
)

// CanTranscode reports whether the server found FFmpeg in its executable path.
func (h *Handler) CanTranscode() bool { return h.ffmpeg != "" }

// ServeTranscode converts RealMedia to fragmented MP4 as verified torrent data arrives.
func (h *Handler) ServeTranscode(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil || index < 0 {
		h.Error(w, task.ErrFileNotFound)
		return
	}
	t, err := h.lookup(id)
	if err != nil {
		h.Error(w, err)
		return
	}
	if index >= len(t.Files) {
		h.Error(w, task.ErrFileNotFound)
		return
	}
	switch strings.ToLower(path.Ext(t.Files[index].Path)) {
	case ".rm", ".rmvb":
	default:
		http.Error(w, "此文件不支持 RealMedia 转码", http.StatusUnsupportedMediaType)
		return
	}
	if !h.CanTranscode() {
		http.Error(w, "服务端未安装 FFmpeg", http.StatusServiceUnavailable)
		return
	}
	select {
	case h.transcodes <- struct{}{}:
		defer func() { <-h.transcodes }()
	default:
		http.Error(w, "正在转码的任务较多，请稍后重试", http.StatusTooManyRequests)
		return
	}
	h.transcode(w, r, id, index)
}

func (h *Handler) transcode(w http.ResponseWriter, r *http.Request, id string, index int) {
	logger := slog.Default().With("task_id", id, "file_index", index, "stream_id", rand.Text())
	reader, file, independent, err := h.open(r.Context(), id, index)
	if err != nil {
		logger.Warn("transcode_open_failed", "error_kind", readErrorKind(err))
		h.Error(w, err)
		return
	}
	defer func() {
		if err := reader.Close(); err != nil {
			logger.Warn("stream_close_failed", "error_kind", readErrorKind(err))
		}
	}()
	rd := &timedReader{FileReader: reader, timeout: h.Config.ReadTimeout, logger: logger, started: time.Now()}
	if !independent {
		h.withFallback(r, rd, id, file)
	}
	defer rd.releaseBackup()
	response := &streamResponse{ResponseWriter: w}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	logger.Info("transcode_started")
	ctx, cancel := h.playContext(r.Context(), id, independent)
	defer cancel()
	err = convertRealMedia(ctx, h.ffmpeg, rd, flushingStream{response})
	logger.Info("transcode_finished", "sent_bytes", response.bytes,
		"elapsed_ms", time.Since(rd.started).Milliseconds(), "read_error_kind", rd.errorKind,
		"client_cancelled", r.Context().Err() != nil, "err", err)
	if r.Context().Err() != nil || (err == nil && rd.errorKind == "" && response.bytes > 0) {
		return
	}
	if response.status != 0 {
		panic(http.ErrAbortHandler)
	}
	w.Header().Del("Content-Type")
	if rd.errorKind == "timeout" {
		http.Error(w, "等待节点提供视频数据超时", http.StatusGatewayTimeout)
		return
	}
	http.Error(w, "视频转码失败，请重试或下载原文件", http.StatusBadGateway)
}

func convertRealMedia(ctx context.Context, ffmpeg string, input *timedReader, output io.Writer) error {
	processCtx, stopProcess := context.WithCancel(ctx)
	defer stopProcess()
	readCtx, cancelRead := context.WithCancel(ctx)
	defer cancelRead()
	input.ctx = readCtx
	cmd := exec.CommandContext(processCtx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-protocol_whitelist", "pipe", "-threads", "2", "-max_pixels", "8294400",
		"-readrate", "1.5", "-f", "rm", "-i", "pipe:0",
		"-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-threads", "2", "-force_key_frames", "expr:gte(t,n_forced*2)",
		"-c:a", "aac", "-f", "mp4", "-movflags", "+empty_moov+frag_keyframe+default_base_moof",
		"pipe:1")
	cmd.Stdin = input
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	_, copyErr := io.Copy(output, stdout)
	cancelRead()
	if copyErr != nil {
		stopProcess()
	}
	return errors.Join(copyErr, cmd.Wait())
}

type flushingStream struct{ response *streamResponse }

func (w flushingStream) Write(p []byte) (int, error) {
	n, err := w.response.Write(p)
	if err == nil {
		err = http.NewResponseController(w.response).Flush()
	}
	return n, err
}
