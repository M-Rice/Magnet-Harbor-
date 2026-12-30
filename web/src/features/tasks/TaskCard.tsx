import { Link } from "react-router-dom";
import {
  ArrowDown,
  ChevronRight,
  File,
  Pause,
  Play,
  RotateCcw,
} from "lucide-react";
import type { Task } from "../../api/types";
import { bytes, duration } from "../../lib/format";
import { StatusBadge } from "../../components/StatusBadge";
import { useTaskAction } from "../../hooks/useTasks";
import { ErrorMessage } from "../../components/Feedback";
function TaskIdentity({ task }: { task: Task }) {
  return (
    <>
      <div className="task-title-line">
        <Link to={"/tasks/" + task.id} className="task-title">
          {task.name}
        </Link>
        <StatusBadge status={task.status} mode={task.mode} />
      </div>
      <div className="task-secondary">
        <span>
          {task.status === "metadata"
            ? "正在获取文件目录"
            : task.totalSize
              ? bytes(task.completed) + " / " + bytes(task.totalSize)
              : "查看文件目录"}
        </span>
        <span className="mono">{task.id.slice(0, 8)}…</span>
      </div>
      <div
        className={"progress-track " + task.status}
        role="progressbar"
        aria-label={task.name + " 下载进度"}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.floor(task.progress * 100)}
      >
        <span style={{ width: Math.floor(task.progress * 100) + "%" }} />
      </div>
      {task.error && <p className="field-error">{task.error}</p>}
    </>
  );
}
function TransferInfo({ task }: { task: Task }) {
  return (
    <div className="transfer-info">
      <strong>
        {task.status === "streaming" ? (
          <>
            <ArrowDown size={13} />
            {bytes(task.downSpeed)}/s
          </>
        ) : task.status === "downloading" ? (
          <>
            <ArrowDown size={13} />
            {bytes(task.downSpeed)}/s
          </>
        ) : task.status === "completed" ? (
          "下载完成"
        ) : (
          Math.floor(task.progress * 100) + "%"
        )}
      </strong>
      <span>
        {task.status === "streaming"
          ? task.peers + " 个节点 · 按需读取"
          : task.status === "downloading"
            ? duration(task.eta) + " · " + task.peers + " 个节点"
            : task.status === "metadata"
              ? "资源发现中"
              : bytes(task.upSpeed) + "/s ↑"}
      </span>
    </div>
  );
}
function RowControls({
  task,
  run,
  pending,
}: {
  task: Task;
  run: (action: string) => void;
  pending: boolean;
}) {
  const pause = ["downloading", "queued", "streaming"].includes(task.status);
  const resume = task.status === "paused" && task.mode !== "play_only";
  const retry = task.status === "failed";
  return (
    <div className="row-controls">
      {(pause || resume || retry) && (
        <button
          className="icon-button"
          aria-label={(pause ? "暂停 " : retry ? "重试 " : "恢复 ") + task.name}
          disabled={pending}
          onClick={() => run(pause ? "pause" : retry ? "retry" : "resume")}
        >
          {pause ? (
            <Pause size={17} />
          ) : retry ? (
            <RotateCcw size={17} />
          ) : (
            <Play size={17} />
          )}
        </button>
      )}
      <Link
        className="icon-button"
        to={"/tasks/" + task.id}
        aria-label={"查看 " + task.name}
      >
        <ChevronRight size={19} />
      </Link>
    </div>
  );
}
/** Renders live task information with explicit transfer controls. */
export function TaskCard({ task }: { task: Task }) {
  const action = useTaskAction(task.id);
  return (
    <article className="task-row">
      <div className="task-icon">
        <File size={24} />
      </div>
      <div className="task-main">
        <TaskIdentity task={task} />
        <ErrorMessage error={action.error} />
      </div>
      <TransferInfo task={task} />
      <RowControls
        task={task}
        run={(value) => action.mutate({ action: value })}
        pending={action.isPending}
      />
    </article>
  );
}
