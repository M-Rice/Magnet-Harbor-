import {
  Check,
  Clock3,
  Download,
  LoaderCircle,
  Play,
  Pause,
  TriangleAlert,
  Files,
} from "lucide-react";
import type { TaskStatus } from "../api/types";
const states = {
  metadata: { label: "获取资源信息", Icon: LoaderCircle },
  waiting: { label: "等待文件选择", Icon: Files },
  queued: { label: "排队中", Icon: Clock3 },
  downloading: { label: "下载中", Icon: Download },
  streaming: { label: "正在传输", Icon: Play },
  paused: { label: "已暂停", Icon: Pause },
  completed: { label: "已完成", Icon: Check },
  failed: { label: "下载失败", Icon: TriangleAlert },
};
/** Presents status with text and icon, independent of color. */
export function StatusBadge({
  status,
  mode,
}: {
  status: TaskStatus;
  mode?: "download" | "play_only";
}) {
  const state = states[status];
  const label =
    status === "failed" && mode === "play_only" ? "获取失败" : state.label;
  const Icon = state.Icon;
  return (
    <span className={"status " + status}>
      <Icon size={13} aria-hidden="true" />
      {label}
    </span>
  );
}
