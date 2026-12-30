import { useEffect, useState } from "react";
import {
  Copy,
  Pause,
  Play,
  RotateCcw,
  Trash2,
  ArrowDown,
  Users,
  Check,
} from "lucide-react";
import type { Task } from "../../api/types";
import { StatusBadge } from "../../components/StatusBadge";
import { ErrorMessage } from "../../components/Feedback";
import { bytes, duration } from "../../lib/format";
/** Displays legal task controls without altering state locally. */
export function DetailHeader({
  task,
  pending,
  run,
  remove,
}: {
  task: Task;
  pending: boolean;
  run: (action: string) => void;
  remove: () => void;
}) {
  const pause = ["downloading", "queued", "streaming"].includes(task.status);
  const resume = task.status === "paused" && task.mode !== "play_only";
  return (
    <div className="detail-heading">
      <div>
        <span className="eyebrow">TRANSFER DETAILS</span>
        <h1>{task.name}</h1>
        <StatusBadge status={task.status} mode={task.mode} />
      </div>
      <div className="button-group">
        {(pause || resume || task.status === "failed") && (
          <button
            className="quiet-button"
            disabled={pending}
            onClick={() => run(pause ? "pause" : resume ? "resume" : "retry")}
          >
            {pause ? (
              <Pause size={16} />
            ) : resume ? (
              <Play size={16} />
            ) : (
              <RotateCcw size={16} />
            )}
            {pause ? "暂停任务" : resume ? "恢复下载" : "重新尝试"}
          </button>
        )}
        <button
          className="icon-button danger"
          aria-label="删除任务"
          onClick={remove}
        >
          <Trash2 size={18} />
        </button>
      </div>
    </div>
  );
}
/** Shows the selected byte totals and peer metrics. */
export function DetailProgress({ task }: { task: Task }) {
  const discovering = task.status === "metadata";
  const playOnly = task.mode === "play_only";
  return (
    <section className="detail-progress">
      <div className="progress-heading">
        <span>
          {discovering ? (
            "正在获取文件列表"
          ) : playOnly ? (
            "按需传输"
          ) : (
            <>
              {bytes(task.completed)} <em>/ {bytes(task.totalSize)}</em>
            </>
          )}
        </span>
        <strong>
          {playOnly ? (
            task.status === "streaming" ? (
              "传输中"
            ) : (
              "待机"
            )
          ) : discovering ? (
            "—"
          ) : (
            <>
              {Math.floor(task.progress * 100)}
              <em>%</em>
            </>
          )}
        </strong>
      </div>
      {!playOnly && (
        <div
          className={"progress-track " + task.status}
          role="progressbar"
          aria-label="下载进度"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={
            discovering ? undefined : Math.floor(task.progress * 100)
          }
        >
          <span style={{ width: task.progress * 100 + "%" }} />
        </div>
      )}
      <div className="detail-metrics">
        <span>
          <ArrowDown size={15} />
          {bytes(task.downSpeed)}/s
        </span>
        <span>
          <Users size={15} />
          {task.peers} 个已连接节点 · {task.seeders} 个已连接完整源
        </span>
        <span>
          {discovering
            ? "等待资源信息，暂未开始文件下载"
            : playOnly
              ? "选择播放或下载后开始传输"
              : task.status === "completed"
                ? "文件已下载完成"
                : "预计剩余 " + duration(task.eta)}
        </span>
      </div>
    </section>
  );
}
/** Offers copyable resource identifiers and precise creation time. */
export function ResourceInformation({ task }: { task: Task }) {
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  async function copy() {
    try {
      await navigator.clipboard.writeText(task.magnet);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setError(new Error("无法访问剪贴板，请从下方链接文本中复制"));
    }
  }
  return (
    <section className="resource-info">
      <div>
        <h2>资源信息</h2>
        <button className="text-button" onClick={() => void copy()}>
          {copied ? <Check size={15} /> : <Copy size={15} />}{" "}
          {copied ? "已复制" : "复制磁力链接"}
        </button>
      </div>
      <dl>
        <dt>Info hash</dt>
        <dd className="mono">{task.id}</dd>
        <dt>添加时间</dt>
        <dd>{new Date(task.createdAt).toLocaleString("zh-CN")}</dd>
        <dt>Magnet</dt>
        <dd className="mono magnet-text">{task.magnet}</dd>
      </dl>
      <ErrorMessage error={error} />
    </section>
  );
}
/** Explains metadata discovery without claiming the resource has no seeders. */
export function MetadataWait({ task }: { task: Task }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const elapsed = Math.max(
    0,
    Math.floor(
      (now - Date.parse(task.metadataStartedAt ?? task.updatedAt)) / 1000,
    ),
  );
  return (
    <div className="metadata-wait">
      <span className="radar-ring" />
      <h2>正在获取资源信息</h2>
      <p>
        服务端正在查找能提供文件目录的来源。
        <br />
        已等待 {Math.floor(elapsed / 60)} 分 {elapsed % 60} 秒，当前连接{" "}
        {task.peers} 个节点。
      </p>
      <p>
        取得文件列表后，选择浏览器兼容的视频即可边下边播，无需下载完整文件。
      </p>
      {elapsed >= 60 && task.peers === 0 && task.seeders === 0 && (
        <p>
          目前没有连接到节点或完整源。这不代表资源一定无人做种；若持续到超时，请核对磁力链接，并检查本机网络、DHT
          或 Tracker 连接，也可稍后重试或更换有在线来源的链接。
        </p>
      )}
    </div>
  );
}
