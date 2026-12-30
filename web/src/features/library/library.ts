import { useQuery, useQueryClient } from "@tanstack/react-query";
import { request } from "../../api/client";

export interface Video {
  id: string;
  name: string;
  size: number;
  cached: number;
  source: "local" | "http";
  playable: "native" | "maybe" | "no";
}
export interface Binding {
  taskId: string;
  index: number;
  videoId: string;
  verified: number;
  boundary: number;
}
interface Listing {
  videos: Video[];
  matches: Binding[];
  hosts: string[];
  limit: number;
  used: number;
  cacheLimit: number;
}

/** Shares one snapshot across the directory, player and import page. */
export function useLibrary(poll = false) {
  return useQuery({
    queryKey: ["library"],
    queryFn: () => request<Listing>("/library"),
    refetchInterval: poll ? 5000 : false,
  });
}

/** Refreshes both the source catalog and available storage. */
export function useRefreshLibrary() {
  const client = useQueryClient();
  return () =>
    Promise.all(
      ["library", "system"].map((key) =>
        client.invalidateQueries({ queryKey: [key] }),
      ),
    );
}

/** Sends raw bytes without holding the entire video in browser memory. */
export function upload(
  file: File,
  progress: (value: number) => void,
  signal: AbortSignal,
) {
  return new Promise<Video>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/library/upload");
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.setRequestHeader("X-Video-Name", encodeURIComponent(file.name));
    xhr.responseType = "json";
    xhr.upload.onprogress = (event) =>
      progress(Math.floor((event.loaded * 100) / file.size));
    xhr.onload = () =>
      xhr.status === 201 && xhr.response?.id
        ? resolve(xhr.response)
        : reject(
            new Error(
              xhr.response?.error?.message ??
                "导入失败，请检查文件大小和服务器限制",
            ),
          );
    xhr.onabort = () => reject(new Error("已取消上传"));
    xhr.onerror = () => reject(new Error("上传中断，请检查连接"));
    signal.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(file);
  });
}
