import { Link, useSearchParams, useOutletContext } from "react-router-dom";
import { useMutation } from "@tanstack/react-query";
import { ArrowLeft, HardDrive, Globe, Play, Trash2 } from "lucide-react";
import { ErrorMessage, Loading } from "../../components/Feedback";
import { FileDownload } from "../../components/FileDownload";
import { request } from "../../api/client";
import type { SystemStatus } from "../../api/types";
import { bytes } from "../../lib/format";
import { playerPath } from "../../lib/playback";
import { ImportVideo } from "./ImportVideo";
import { useLibrary, useRefreshLibrary, type Video } from "./library";

/** Lists independent video sources without requiring a torrent or a live peer. */
export default function LibraryPage() {
  const [params] = useSearchParams();
  const id = params.get("task") ?? "";
  const task = /^[a-f0-9]{40}$/.test(id);
  const { data, error, refetch } = useLibrary(true);
  const counts = new Map<string, number>();
  for (const m of data?.matches ?? [])
    counts.set(m.videoId, (counts.get(m.videoId) ?? 0) + 1);
  const cached =
    data?.videos.reduce(
      (n, v) => n + (v.source === "http" ? v.cached : 0),
      0,
    ) ?? 0;
  return (
    <>
      <Link className="back-link" to={task ? "/tasks/" + id : "/"}>
        <ArrowLeft size={16} />
        {task ? "返回任务匹配视频" : "返回工作台"}
      </Link>
      <h1>
        视频库<span className="title-period">.</span>
      </h1>
      <p className="library-note">
        直接播放已导入的视频，或在磁力任务中校验并关联同一文件。
      </p>
      <ErrorMessage error={error} retry={() => void refetch()} />
      {!data ? (
        !error && <Loading />
      ) : (
        <>
          <ImportVideo hosts={data.hosts} />
          <div className="library-heading">
            <h2>我的视频 · {data.videos.length}</h2>
            <small>
              本地副本 {bytes(data.used)} / {bytes(data.limit)} · HTTP 缓存{" "}
              {bytes(cached)} / {bytes(data.cacheLimit)}
            </small>
          </div>
          {!data.videos.length && (
            <p className="library-empty">
              还没有视频。选择本地文件或添加直链后，即可在这里播放。
            </p>
          )}
          {data.videos.map((v) => (
            <VideoRow key={v.id} video={v} count={counts.get(v.id) ?? 0} />
          ))}
        </>
      )}
    </>
  );
}
function VideoRow({ video: v, count }: { video: Video; count: number }) {
  const refresh = useRefreshLibrary();
  const system = useOutletContext<SystemStatus | undefined>();
  const remove = useMutation({
    mutationFn: () => request<void>("/library/" + v.id, { method: "DELETE" }),
    onSuccess: () => refresh(),
  });
  const local = v.source === "local";
  const Icon = local ? HardDrive : Globe;
  const playable =
    v.playable !== "no" || (/\.rm(vb)?$/i.test(v.name) && system?.rmvbPlayback);
  return (
    <article className="library-row">
      <Icon size={20} />
      <div>
        <h3>{v.name}</h3>
        <small>
          {local ? "本地副本" : "HTTP 直链"} · {bytes(v.size)}
          {!local &&
            " · 已缓存 " +
              bytes(v.cached) +
              (v.cached === v.size ? "（完整）" : "")}
          {!!count && " · 已关联 " + count + " 个文件"}
          {!playable && " · 需本地播放器"}
        </small>
      </div>
      <div className="button-group">
        {playable && (
          <Link to={playerPath(v.id, 0)} className="quiet-button">
            <Play size={16} />
            播放
          </Link>
        )}
        <FileDownload id={v.id} index={0} name={v.name} size={v.size} />
        <button
          className="icon-button"
          disabled={remove.isPending}
          aria-label={"移除 " + v.name}
          onClick={() => {
            if (
              window.confirm(
                "移除「" +
                  v.name +
                  "」及其库内副本、缓存和关联？原文件不会被删除。",
              )
            )
              remove.mutate();
          }}
        >
          <Trash2 size={17} />
        </button>
      </div>
      <ErrorMessage error={remove.error} />
    </article>
  );
}
