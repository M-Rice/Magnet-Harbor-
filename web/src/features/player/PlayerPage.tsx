import { Link, useOutletContext, useParams } from "react-router-dom";
import { ArrowLeft, FileVideo, Play } from "lucide-react";
import { useTask } from "../../hooks/useTasks";
import { Loading, ErrorMessage } from "../../components/Feedback";
import type { SystemStatus, Task, TaskFile } from "../../api/types";
import { VideoPlayer } from "./VideoPlayer";
import { bytes } from "../../lib/format";
import { canPlay, isRealMedia } from "../../lib/playback";
import { FileDownload } from "../../components/FileDownload";
import { useLibrary } from "../library/library";
/** Displays the player alongside real download and sibling-file information. */
export default function PlayerPage() {
  const { id = "", index = "0" } = useParams();
  const query = useTask(id);
  const task = query.data;
  const idx = Number(index);
  const standalone = id.startsWith("media-");
  const back = (
    <Link className="back-link" to={standalone ? "/library" : "/tasks/" + id}>
      <ArrowLeft size={16} />
      {standalone ? "返回视频库" : "返回资源详情"}
    </Link>
  );
  const file = task?.files?.find((f) => f.index === idx);
  if (query.isPending) return <Loading />;
  if (!task || !file)
    return (
      <>
        {back}
        <ErrorMessage
          error={query.error ?? new Error("文件不存在或元数据尚未就绪")}
        />
      </>
    );
  return (
    <>
      {back}
      <PlayerContent {...{ id, idx, task, file, standalone }} />
      <ErrorMessage error={query.error} />
    </>
  );
}

function PlayerContent({
  id,
  idx,
  task,
  file,
  standalone,
}: {
  id: string;
  idx: number;
  task: Task;
  file: TaskFile;
  standalone: boolean;
}) {
  const system = useOutletContext<SystemStatus | undefined>();
  const rmvbPlayback = !!system?.rmvbPlayback;
  return (
    <>
      <PlayerHeading {...{ id, idx, file }} />
      {canPlay(file, rmvbPlayback) ? (
        <VideoPlayer
          key={id + ":" + idx}
          taskId={id}
          file={file}
          transcoded={isRealMedia(file)}
          subtitles={
            task.files?.filter((f) => f.path.toLowerCase().endsWith(".vtt")) ??
            []
          }
        />
      ) : (
        <div className="info-message" role="status">
          {isRealMedia(file)
            ? "RMVB 在线播放需服务器提供 FFmpeg，可下载原文件。"
            : "此文件可下载后用本地播放器打开。"}
        </div>
      )}
      <SourceStatus task={task} file={file} standalone={standalone} />
      {!standalone && <Playlist {...{ task, id, idx, rmvbPlayback }} />}
    </>
  );
}

function SourceStatus({
  task,
  file,
  standalone,
}: {
  task: Task;
  file: TaskFile;
  standalone: boolean;
}) {
  const library = useLibrary(true);
  const sourceId = standalone
    ? task.id
    : library.data?.matches.find(
        (m) => m.taskId === task.id && m.index === file.index,
      )?.videoId;
  const source = library.data?.videos.find((v) => v.id === sourceId);
  return (
    <>
      {!source && task.status === "paused" && task.mode !== "play_only" && (
        <div className="info-message">
          任务已暂停；默认在开始播放时自动恢复，若未恢复只能读取已下载部分。
        </div>
      )}
      {!source && task.status === "queued" && (
        <div className="info-message">
          此任务正在排队。等待空闲下载槽位后再重试播放。
        </div>
      )}
      <ErrorMessage error={library.error} />
      {source ? (
        <div className="info-message">
          {source.source === "local"
            ? "本地副本 · " + bytes(source.size)
            : "HTTP 直链 · 已缓存 " +
              bytes(source.cached) +
              " / " +
              bytes(source.size)}
          {!standalone && " · 已通过种子分片校验"}
        </div>
      ) : (
        !standalone && (
          <PlaybackProgress file={file} playOnly={task.mode === "play_only"} />
        )
      )}
    </>
  );
}

function PlayerHeading({
  id,
  idx,
  file,
}: {
  id: string;
  idx: number;
  file: TaskFile;
}) {
  return (
    <div className="player-heading">
      <div>
        <span className="eyebrow">NOW PLAYING</span>
        <h1>{file.path.split("/").pop()}</h1>
      </div>
      <FileDownload
        key={id + ":" + idx}
        id={id}
        index={idx}
        size={file.size}
        label="下载文件"
      />
    </div>
  );
}

function PlaybackProgress({
  file,
  playOnly,
}: {
  file: TaskFile;
  playOnly: boolean;
}) {
  return (
    <div className="playback-progress">
      <span>
        <FileVideo size={16} />
        {playOnly ? "临时播放缓存" : "文件下载进度"}
      </span>
      <div className="progress-track">
        <span
          style={{
            width: (file.size ? (file.completed / file.size) * 100 : 100) + "%",
          }}
        />
      </div>
      <strong>
        {playOnly
          ? bytes(file.completed) + " 已缓存"
          : bytes(file.completed) + " / " + bytes(file.size)}
      </strong>
    </div>
  );
}

function Playlist({
  task,
  id,
  idx,
  rmvbPlayback,
}: {
  task: Task;
  id: string;
  idx: number;
  rmvbPlayback: boolean;
}) {
  const files = task.files?.filter(
    (f) =>
      (f.mediaType === "video" || isRealMedia(f)) && canPlay(f, rmvbPlayback),
  );
  if (!files?.length) return null;
  return (
    <section className="playlist">
      <h2>同一资源中的视频</h2>
      {files.map((f) => (
        <Link
          key={f.index}
          className={
            f.index === idx ? "playlist-item current" : "playlist-item"
          }
          to={"/play/" + id + "/" + f.index}
        >
          <Play size={15} />
          <span>{f.path.split("/").pop()}</span>
          <small>{bytes(f.size)}</small>
        </Link>
      ))}
    </section>
  );
}
