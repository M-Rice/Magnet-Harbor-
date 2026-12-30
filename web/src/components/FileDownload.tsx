import { useEffect, useRef, useState } from "react";
import type { MouseEvent } from "react";
import { Download } from "lucide-react";
import { checkFileAvailability } from "../lib/fileAvailability";
import { fileActionPath } from "../lib/playback";

/** Checks data availability and hands a ready file to the browser's native downloader. */
export function FileDownload({
  id,
  index,
  size,
  name,
  label = "下载",
  iconOnly = false,
}: {
  id: string;
  index: number;
  size: number;
  name?: string;
  label?: string;
  iconOnly?: boolean;
}) {
  const request = useRef<AbortController | null>(null);
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState("");
  const href = fileActionPath(id, index, "download");
  useEffect(() => () => request.current?.abort(), []);

  async function download(event: MouseEvent<HTMLAnchorElement>) {
    if (size === 0) return;
    event.preventDefault();
    if (request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setMessage("");
    setPending(true);
    try {
      await checkFileAvailability(
        fileActionPath(id, index, "stream"),
        controller.signal,
      );
      if (controller.signal.aborted) return;
      const link = document.createElement("a");
      link.href = href;
      link.download = "";
      link.click();
      setMessage("已交给浏览器下载。");
    } catch (error) {
      if (!controller.signal.aborted) {
        setMessage(
          error instanceof Error && !(error instanceof TypeError)
            ? error.message
            : "无法连接下载服务，请重试。",
        );
      }
    } finally {
      request.current = null;
      if (!controller.signal.aborted) setPending(false);
    }
  }

  return (
    <div className="file-download">
      <a
        className={iconOnly ? "icon-button" : "quiet-button"}
        aria-label={name ? "下载 " + name : label}
        href={href}
        download
        aria-disabled={pending || undefined}
        onClick={(event) => void download(event)}
      >
        <Download size={16} aria-hidden="true" />
        {!iconOnly && label}
      </a>
      <span className="file-download-status" role="status">
        {pending ? "正在等待文件数据…" : message}
      </span>
    </div>
  );
}
