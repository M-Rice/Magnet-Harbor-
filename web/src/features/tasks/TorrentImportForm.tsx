import { useId } from "react";
import { FileUp, LoaderCircle } from "lucide-react";
import type { Task } from "../../api/types";
import { ErrorMessage } from "../../components/Feedback";
import { bytes } from "../../lib/format";
import { maxTorrentMiB } from "../../lib/torrent";
import { useTorrentImport } from "./useResourceImport";

/** Imports metainfo or enriches an existing task with the same hash. */
export function TorrentImportForm({ task }: { task?: Task }) {
  const id = useId();
  const { file, setFile, mutation } = useTorrentImport(task);
  return (
    <form
      className="torrent-import"
      onSubmit={(event) => {
        event.preventDefault();
        mutation.mutate();
      }}
      aria-busy={mutation.isPending}
    >
      <TorrentPicker
        id={id}
        task={task}
        file={file}
        pending={mutation.isPending}
        change={(next) => {
          setFile(next);
          mutation.reset();
        }}
      />
      <TorrentSubmit
        id={id}
        task={task}
        pending={mutation.isPending}
        ready={!!file}
      />
      <ErrorMessage error={mutation.error} />
    </form>
  );
}

function TorrentSubmit({
  id,
  task,
  pending,
  ready,
}: {
  id: string;
  task?: Task;
  pending: boolean;
  ready: boolean;
}) {
  return (
    <div className="torrent-import-footer">
      <p className="input-hint" id={id + "-hint"}>
        {task
          ? "请选择和当前磁力哈希一致的种子。"
          : "导入后，在文件旁选择播放或下载。"}
      </p>
      <button className="primary-button" disabled={!ready || pending}>
        {pending ? (
          <LoaderCircle className="spin" size={17} />
        ) : (
          <FileUp size={17} />
        )}
        {pending ? "正在导入…" : task ? "补充资源信息" : "导入种子"}
      </button>
    </div>
  );
}

function TorrentPicker({
  id,
  task,
  file,
  pending,
  change,
}: {
  id: string;
  task?: Task;
  file: File | null;
  pending: boolean;
  change: (file: File | null) => void;
}) {
  return (
    <label className="torrent-picker" htmlFor={id}>
      <FileUp size={23} aria-hidden="true" />
      <span>
        <strong>{file?.name ?? "选择 .torrent 种子文件"}</strong>
        <small>
          {file
            ? bytes(file.size) + " · 已选择，可更换文件"
            : `最多 ${maxTorrentMiB} MiB · 仅上传种子文件`}
        </small>
      </span>
      <input
        id={id}
        type="file"
        accept=".torrent,application/x-bittorrent"
        disabled={pending}
        onChange={(event) => change(event.target.files?.[0] ?? null)}
        aria-label={task ? "补充种子文件" : "种子文件"}
        aria-describedby={id + "-hint"}
      />
    </label>
  );
}

/** Offers recovery when magnet discovery has no file list yet. */
export function TorrentRecovery({ task }: { task: Task }) {
  return (
    <details className="torrent-recovery">
      <summary>
        <FileUp size={17} />
        已有种子文件？补充资源信息
      </summary>
      <p className="caption">
        如果手上有同一资源的 .torrent 文件，可跳过节点获取文件列表这一步。
      </p>
      <TorrentImportForm task={task} />
    </details>
  );
}
