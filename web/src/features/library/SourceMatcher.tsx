import { useState, useRef, useEffect } from "react";
import { Link } from "react-router-dom";
import { useMutation } from "@tanstack/react-query";
import { Library, ShieldCheck } from "lucide-react";
import type { Task, TaskFile } from "../../api/types";
import { request } from "../../api/client";
import { ErrorMessage } from "../../components/Feedback";
import { bytes } from "../../lib/format";
import { playerPath } from "../../lib/playback";
import {
  useLibrary,
  useRefreshLibrary,
  type Binding,
  type Video,
} from "./library";

function useCandidates(task: Task) {
  const { data, error } = useLibrary();
  const [index, select] = useState(-1);
  const sizes = new Set(data?.videos.map((v) => v.size));
  const candidates =
    task.files?.filter((f) => f.mediaType === "video" && sizes.has(f.size)) ??
    [];
  const matches = data?.matches.filter((m) => m.taskId === task.id) ?? [];
  const bound = new Map(matches.map((m) => [m.index, m]));
  const selected =
    candidates.find((f) => f.index === index) ??
    candidates.find((f) => bound.has(f.index)) ??
    candidates[0];
  return { data, error, candidates, matches, bound, selected, select };
}

/** Filters by exact byte length first. Only full piece verification changes task playback. */
export function SourceMatcher({ task }: { task: Task }) {
  const { data, error, candidates, matches, bound, selected, select } =
    useCandidates(task);
  return (
    <section className="source-match">
      <div className="library-heading">
        <strong>
          <Library size={17} />
          视频库
          {matches.length > 0 ? " · 已关联 " + matches.length + " 个文件" : ""}
        </strong>
        <Link className="text-button" to={"/library?task=" + task.id}>
          导入或独立播放 →
        </Link>
      </div>
      <ErrorMessage error={error} />
      {data &&
        (!selected ? (
          <small>
            {task.files?.length
              ? "没有大小相同的候选视频。已有下载好的文件或直链时，可导入视频库。"
              : "暂无目录，仍可从视频库独立播放，不需要做种者。"}
          </small>
        ) : (
          <>
            <label>
              磁力文件
              <select
                value={selected.index}
                onChange={(e) => select(Number(e.target.value))}
              >
                {candidates.map((f) => (
                  <option key={f.index} value={f.index}>
                    {bound.has(f.index) ? "已关联 · " : ""}
                    {f.path}
                  </option>
                ))}
              </select>
            </label>
            <Candidate
              key={task.id + ":" + selected.index}
              task={task.id}
              file={selected}
              videos={data.videos.filter((v) => v.size === selected.size)}
              match={bound.get(selected.index)}
            />
          </>
        ))}
    </section>
  );
}
interface Choice {
  task: string;
  file: TaskFile;
  videos: Video[];
  match?: Binding;
}
function useBinding({ task, file, videos, match }: Choice) {
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const [id, select] = useState("");
  const video =
    videos.find((v) => v.id === (match?.videoId ?? id)) ?? videos[0];
  const refresh = useRefreshLibrary();
  const mutation = useMutation({
    mutationFn: () => {
      controller.current = new AbortController();
      return request<Binding | undefined>(
        "/tasks/" + task + "/files/" + file.index + "/source",
        match
          ? { method: "DELETE" }
          : {
              method: "POST",
              signal: controller.current.signal,
              body: JSON.stringify({ videoId: video.id }),
            },
      );
    },
    onSuccess: () => refresh(),
  });
  return { controller, video, mutation, select };
}
function Candidate(choice: Choice) {
  const { controller, video, mutation, select } = useBinding(choice);
  const { task, file, videos, match } = choice;
  if (match)
    return (
      <div className="button-group">
        <small className="library-success">
          <ShieldCheck size={16} />
          已全片校验 · {video.name}
        </small>
        <Link className="text-button" to={playerPath(task, file.index)}>
          播放已关联视频
        </Link>
        <button
          className="text-button"
          disabled={mutation.isPending}
          onClick={() => mutation.mutate()}
        >
          解除关联
        </button>
        <ErrorMessage error={mutation.error} />
      </div>
    );
  return (
    <CheckSource
      selection={{ controller, video, mutation, select }}
      videos={videos}
    />
  );
}
function CheckSource({
  selection,
  videos,
}: {
  selection: ReturnType<typeof useBinding>;
  videos: Video[];
}) {
  const { controller, video, mutation, select } = selection;
  return (
    <>
      <VideoSelect
        video={video}
        videos={videos}
        pending={mutation.isPending}
        select={(value) => {
          select(value);
          mutation.reset();
        }}
      />
      <div className="torrent-import-footer">
        <small>
          {bytes(video.size)} ·{" "}
          {video.source === "http"
            ? "校验会读取整个远程视频，可能消耗大量流量。"
            : "校验全部分片后，播放和下载优先使用库内副本。"}
        </small>
        {mutation.isPending ? (
          <button
            className="text-button"
            onClick={() => controller.current?.abort()}
          >
            取消校验
          </button>
        ) : (
          <button className="quiet-button" onClick={() => mutation.mutate()}>
            校验并关联
          </button>
        )}
      </div>
      <ErrorMessage error={mutation.error} />
      {mutation.data?.boundary && mutation.data.videoId === video.id ? (
        <div className="info-message" role="status">
          已验证 {bytes(mutation.data.verified)}，另有 {mutation.data.boundary}{" "}
          字节与相邻文件共用分片，尚未关联。可按原文件名导入相邻视频后重试。
          <Link className="text-button" to={playerPath(video.id, 0)}>
            独立播放此视频
          </Link>
        </div>
      ) : null}
    </>
  );
}
function VideoSelect({
  video,
  videos,
  pending,
  select,
}: {
  video: Video;
  videos: Video[];
  pending: boolean;
  select: (id: string) => void;
}) {
  return (
    <label>
      同大小视频
      <select
        value={video.id}
        disabled={pending}
        onChange={(e) => select(e.target.value)}
      >
        {videos.map((v) => (
          <option key={v.id} value={v.id}>
            {v.source === "local" ? "本地" : "HTTP"} · {v.name}
          </option>
        ))}
      </select>
    </label>
  );
}
