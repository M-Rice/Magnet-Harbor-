import { useState } from "react";
import { Link, useOutletContext } from "react-router-dom";
import { Download, File, FileVideo, Folder, Play } from "lucide-react";
import type { SystemStatus, Task, TaskFile } from "../../api/types";
import { bytes } from "../../lib/format";
import { canPlay, isRealMedia, playerPath } from "../../lib/playback";
import { FileTree } from "./FileTree";
import { FileDownload } from "../../components/FileDownload";

/** Lists available actions beside each file. */
export function PlaybackOptions({ task }: { task: Task }) {
  const files = task.files ?? [];
  return (
    <>
      {files.length === 1 && isVideo(files[0]) ? (
        <SingleVideo task={task} file={files[0]} />
      ) : (
        <FileCatalog task={task} files={files} />
      )}
      {task.mode === "download" && (
        <details className="download-management">
          <summary>
            <Download size={17} />
            <span>批量下载到服务器</span>
            <small>{files.length} 个文件</small>
          </summary>
          <FileTree task={task} />
        </details>
      )}
    </>
  );
}

function SingleVideo({ task, file }: { task: Task; file: TaskFile }) {
  return (
    <section className="single-video" aria-labelledby="single-video-title">
      <div className="single-video-icon">
        <FileVideo size={30} />
      </div>
      <div className="single-video-copy">
        <span className="eyebrow">单个视频</span>
        <h2 id="single-video-title">{file.path.split("/").pop()}</h2>
        <p>
          <FileDetails file={file} />
        </p>
      </div>
      <FileActions task={task} file={file} prominent />
    </section>
  );
}

function FileCatalog({ task, files }: { task: Task; files: TaskFile[] }) {
  const [showAll, setShowAll] = useState(false);
  const videos = files.filter(isVideo);
  const filter = videos.length > 0 && videos.length < files.length;
  const visible = filter && !showAll ? videos : files;
  const groups = new Map<string, TaskFile[]>();
  for (const file of visible) {
    const directory =
      file.path.slice(0, file.path.lastIndexOf("/")) || "当前目录";
    const group = groups.get(directory);
    if (group) group.push(file);
    else groups.set(directory, [file]);
  }
  return (
    <section className="video-picker" aria-labelledby="video-picker-title">
      <div className="section-heading catalog-heading">
        <h2 id="video-picker-title">
          文件目录 <span>{files.length} 个文件</span>
        </h2>
        {filter && (
          <div
            className="resource-source catalog-filter"
            role="group"
            aria-label="文件筛选"
          >
            <button
              type="button"
              aria-pressed={!showAll}
              onClick={() => setShowAll(false)}
            >
              仅视频 {videos.length}
            </button>
            <button
              type="button"
              aria-pressed={showAll}
              onClick={() => setShowAll(true)}
            >
              全部 {files.length}
            </button>
          </div>
        )}
      </div>
      {[...groups].map(([directory, children]) => (
        <details className="video-directory" open key={directory}>
          <summary>
            <Folder size={17} />
            <span>{directory}</span>
            <small>{children.length} 个文件</small>
          </summary>
          {children.map((file) => (
            <CatalogRow key={file.index} task={task} file={file} />
          ))}
        </details>
      ))}
    </section>
  );
}

function isVideo(file: TaskFile) {
  return file.mediaType === "video" || isRealMedia(file);
}

function CatalogRow({ task, file }: { task: Task; file: TaskFile }) {
  const Icon = isVideo(file) ? FileVideo : File;
  return (
    <div className="video-choice">
      <Icon size={22} aria-hidden="true" />
      <div className="catalog-file">
        <strong>{file.path.split("/").pop()}</strong>
        <small>
          <FileDetails file={file} />
        </small>
      </div>
      <FileActions task={task} file={file} />
    </div>
  );
}

function FileDetails({ file }: { file: TaskFile }) {
  const system = useOutletContext<SystemStatus | undefined>();
  const realMedia = isRealMedia(file);
  return (
    <>
      {bytes(file.size)}
      {file.playable === "maybe" && " · 播放取决于编码"}
      {realMedia &&
        (system?.rmvbPlayback ? " · 服务器转码播放" : " · 在线播放需 FFmpeg")}
      {!realMedia &&
        file.mediaType === "video" &&
        file.playable === "no" &&
        " · 需本地播放器"}
    </>
  );
}

function FileActions({
  task,
  file,
  prominent = false,
}: {
  task: Task;
  file: TaskFile;
  prominent?: boolean;
}) {
  const system = useOutletContext<SystemStatus | undefined>();
  if (task.status === "failed") return null;
  const name = file.path.split("/").pop();
  return (
    <div className="catalog-actions">
      {canPlay(file, !!system?.rmvbPlayback) && (
        <Link
          className={prominent ? "primary-button" : "quiet-button"}
          to={playerPath(task.id, file.index)}
          aria-label={"播放 " + name}
        >
          <Play size={16} aria-hidden="true" />
          播放
        </Link>
      )}
      <FileDownload
        id={task.id}
        index={file.index}
        size={file.size}
        name={name}
      />
    </div>
  );
}
