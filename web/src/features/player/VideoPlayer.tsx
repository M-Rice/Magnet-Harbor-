import { useEffect, useState } from "react";
import { RefreshCw, Play } from "lucide-react";
import type { TaskFile } from "../../api/types";
import { checkFileAvailability } from "../../lib/fileAvailability";
import { fileActionPath } from "../../lib/playback";
import { usePlayback } from "./usePlayback";
function PlaybackFeedback({
  state,
  retry,
  error,
  checking,
  transcoded,
}: {
  state: string;
  retry: () => void;
  error: string | null;
  checking: boolean;
  transcoded: boolean;
}) {
  if (checking || (!error && ["loading", "buffering"].includes(state)))
    return (
      <div className="buffer-hint" role="status">
        <span className="small-loader" />
        {checking
          ? "正在读取视频开头…"
          : state === "loading"
            ? transcoded
              ? "正在等待视频数据并准备转码…"
              : "正在准备播放资源…"
            : "正在读取播放位置附近的数据…"}
      </div>
    );
  if (!error && state !== "error") return null;
  return (
    <div className="player-error" role="alert">
      <h2>暂时无法播放这个文件</h2>
      <p>
        {error ??
          (transcoded
            ? "请检查节点连接和转码状态，或下载原文件。"
            : "播放数据中断或浏览器无法解码。请重试，或下载原文件。")}
      </p>
      <div className="button-group">
        <button className="primary-button" onClick={retry}>
          <RefreshCw size={16} />
          重新加载
        </button>
      </div>
    </div>
  );
}
function ResumePrompt({
  seconds,
  continuePlayback,
  reset,
}: {
  seconds: number;
  continuePlayback: () => void;
  reset: () => void;
}) {
  if (seconds <= 0) return null;
  return (
    <div className="resume-hint">
      <span>
        上次看到 {Math.floor(seconds / 60)}:
        {String(Math.floor(seconds % 60)).padStart(2, "0")}
      </span>
      <button className="text-button" onClick={continuePlayback}>
        <Play size={14} />
        继续播放
      </button>
      <button className="text-button muted" onClick={reset}>
        从头开始
      </button>
    </div>
  );
}
/** Streams a selected file, with buffering, captions and playback restoration. */
export function VideoPlayer({
  taskId,
  file,
  subtitles,
  transcoded,
}: {
  taskId: string;
  file: TaskFile;
  subtitles: TaskFile[];
  transcoded: boolean;
}) {
  const { video, ...p } = usePlayback(taskId + ":" + file.index);
  const src = fileActionPath(
    taskId,
    file.index,
    transcoded ? "transcode" : "stream",
  );
  const stream = fileActionPath(taskId, file.index, "stream");
  const { ready, error, clear } = useFilePlaybackCheck(
    stream,
    p.attempt,
    file.size,
  );
  function retry() {
    clear();
    p.retry();
  }
  return (
    <>
      <div className="video-shell">
        {ready && (
          <MediaSurface {...{ video, p, src, taskId, subtitles, transcoded }} />
        )}
        <PlaybackFeedback
          state={p.state}
          retry={retry}
          checking={!ready && !error}
          {...{ error, transcoded }}
        />
      </div>
      {transcoded ? (
        <div className="info-message">转码播放可拖动到已缓冲的位置。</div>
      ) : (
        <ResumePrompt
          seconds={p.resume}
          continuePlayback={p.continuePlayback}
          reset={() => p.setResume(0)}
        />
      )}
      {!transcoded && file.playable !== "native" && (
        <div className="info-message">
          若黑屏或没有声音，可下载文件并用本地播放器打开。
        </div>
      )}
    </>
  );
}

function useFilePlaybackCheck(src: string, attempt: number, size: number) {
  const [ready, setReady] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    const check = size
      ? checkFileAvailability(src, controller.signal)
      : Promise.reject(new Error("此视频文件为空。"));
    void check.then(
      () => {
        if (!controller.signal.aborted) setReady(true);
      },
      (reason: unknown) => {
        if (!controller.signal.aborted) {
          setError(
            reason instanceof Error && !(reason instanceof TypeError)
              ? reason.message
              : "无法连接播放服务，请重试。",
          );
        }
      },
    );
    return () => controller.abort();
  }, [src, attempt, size]);
  return {
    ready,
    error,
    clear: () => {
      setReady(false);
      setError(null);
    },
  };
}

function MediaSurface({
  video,
  p,
  src,
  taskId,
  subtitles,
  transcoded,
}: {
  video: ReturnType<typeof usePlayback>["video"];
  p: Omit<ReturnType<typeof usePlayback>, "video">;
  src: string;
  taskId: string;
  subtitles: TaskFile[];
  transcoded: boolean;
}) {
  return (
    <>
      <video
        ref={video}
        key={p.attempt}
        src={src}
        controls
        autoPlay
        preload="metadata"
        playsInline
        onLoadedMetadata={p.loaded}
        onWaiting={() => p.setState("buffering")}
        onPlaying={() => p.setState("playing")}
        onPause={() => p.setState("paused")}
        onTimeUpdate={transcoded ? undefined : p.save}
        onEnded={p.ended}
        onError={() => p.setState("error")}
      >
        {subtitles.map((f) => (
          <track
            key={f.index}
            kind="subtitles"
            label={f.path.split("/").pop()}
            src={fileActionPath(taskId, f.index, "stream")}
            srcLang="und"
          />
        ))}
      </video>
      {["ready", "paused", "ended"].includes(p.state) && (
        <button className="playback-start" onClick={p.start}>
          <Play size={20} />
          {p.state === "ended" ? "重新播放" : "点击播放"}
        </button>
      )}
    </>
  );
}
