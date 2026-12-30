import { useState, useRef, useEffect } from "react";
import { useMutation } from "@tanstack/react-query";
import { FileUp, Globe, HardDrive } from "lucide-react";
import { request } from "../../api/client";
import { ErrorMessage } from "../../components/Feedback";
import { bytes } from "../../lib/format";
import { upload, useRefreshLibrary, type Video } from "./library";

/** Imports a private copy or probes an independent origin after an explicit submission. */
export function ImportVideo({ hosts }: { hosts: string[] }) {
  const [remote, setRemote] = useState(false);
  return (
    <section className="library-import">
      <div className="resource-source">
        <button aria-pressed={!remote} onClick={() => setRemote(false)}>
          <HardDrive size={16} />
          本地视频
        </button>
        <button aria-pressed={remote} onClick={() => setRemote(true)}>
          <Globe size={16} />
          HTTP 直链
        </button>
      </div>
      <ImportForm key={String(remote)} remote={remote} hosts={hosts} />
    </section>
  );
}

function ImportForm({ remote, hosts }: { remote: boolean; hosts: string[] }) {
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const [file, setFile] = useState<File | null>(null);
  const [progress, setProgress] = useState(0);
  const refresh = useRefreshLibrary();
  const mutation = useMutation({
    mutationFn: (values: FormData) => {
      const { signal } = (controller.current = new AbortController());
      setProgress(0);
      if (!remote && file) return upload(file, setProgress, signal);
      return request<Video>("/library/http", {
        method: "POST",
        signal,
        body: JSON.stringify({
          url: String(values.get("url")).trim(),
          name: String(values.get("name")).trim(),
        }),
      });
    },
    onSuccess: () => refresh(),
  });
  const pending = mutation.isPending;
  return (
    <form
      aria-busy={pending}
      onChange={() => mutation.reset()}
      onSubmit={(e) => {
        e.preventDefault();
        mutation.mutate(new FormData(e.currentTarget));
      }}
    >
      <fieldset disabled={pending}>
        {remote ? (
          <RemoteFields hosts={hosts} />
        ) : (
          <LocalField file={file} change={setFile} />
        )}
      </fieldset>
      <SubmitImport
        remote={remote}
        ready={remote ? !!hosts.length : !!file?.size}
        pending={pending}
        progress={progress}
        cancel={() => controller.current?.abort()}
      />
      <ErrorMessage error={mutation.error} />
      {mutation.data && (
        <p role="status" className="library-success">
          已收录 {mutation.data.name} · 相同来源会复用已有条目
        </p>
      )}
    </form>
  );
}

function SubmitImport({
  remote,
  ready,
  pending,
  progress,
  cancel,
}: {
  remote: boolean;
  ready: boolean;
  pending: boolean;
  progress: number;
  cancel: () => void;
}) {
  return (
    <div className="torrent-import-footer">
      <p className="input-hint">
        {remote
          ? "需要支持分段读取，提供强 ETag 或 Last-Modified。播放时按需缓存。"
          : "上传到本服务并保存副本，原文件不受影响。仅导入已完成且有权使用的视频。"}
      </p>
      <div className="button-group">
        {pending && (
          <button type="button" className="text-button" onClick={cancel}>
            取消
          </button>
        )}
        <button className="primary-button" disabled={pending || !ready}>
          {remote
            ? pending
              ? "检查直链中…"
              : "添加直链"
            : pending
              ? progress === 100
                ? "正在保存…"
                : "上传 " + progress + "%"
              : "导入视频"}
        </button>
      </div>
    </div>
  );
}

function RemoteFields({ hosts }: { hosts: string[] }) {
  return (
    <div className="library-url">
      <input
        name="url"
        required
        type="url"
        maxLength={4096}
        aria-label="视频直链"
        placeholder="https://…/video.mp4"
        autoComplete="off"
      />
      <input
        name="name"
        aria-label="文件名"
        placeholder="文件名（可选，含扩展名）"
        autoComplete="off"
      />
      <small>
        {hosts.length
          ? "允许的主机为 " +
            hosts.join("、") +
            "。请填写原文件地址，链接将保存在服务器。"
          : "尚未配置允许的主机，请设置 storage.http_hosts。"}
      </small>
    </div>
  );
}

function LocalField({
  file,
  change,
}: {
  file: File | null;
  change: (file: File | null) => void;
}) {
  return (
    <label className="torrent-picker">
      <FileUp size={24} />
      <span>
        <strong>{file?.name ?? "选择视频文件"}</strong>
        <small>
          {file
            ? bytes(file.size) + " · 点击重新选择"
            : "支持 MP4、WebM、MOV、MKV、RMVB 等格式"}
        </small>
      </span>
      <input
        aria-label="本地视频文件"
        type="file"
        accept=".mp4,.m4v,.mkv,.webm,.mov,.rmvb,.rm,.avi,.wmv,.flv,.ts"
        onChange={(e) => change(e.target.files?.[0] ?? null)}
      />
    </label>
  );
}
