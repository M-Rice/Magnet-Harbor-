import { ArrowDown, ArrowUp, FolderDown, Search, Magnet } from "lucide-react";
import { bytes } from "../../lib/format";
import type { Task } from "../../api/types";
import { TaskCard } from "./TaskCard";
export function WorkspaceIntro() {
  return (
    <div className="page-intro">
      <div>
        <span className="eyebrow">YOUR PERSONAL TRANSFER SPACE</span>
        <h1>
          下载工作台<span className="title-period">.</span>
        </h1>
        <p>把链接变成内容。下载、管理，随时播放。</p>
      </div>
      <span className="workspace-label">
        <span />
        私有工作空间
      </span>
    </div>
  );
}
export function TransferSummary({ tasks }: { tasks: Task[] }) {
  const metrics = [
    {
      label: "总下载速度",
      value: bytes(tasks.reduce((n, t) => n + t.downSpeed, 0)),
      unit: "/s",
      Icon: ArrowDown,
    },
    {
      label: "总上传速度",
      value: bytes(tasks.reduce((n, t) => n + t.upSpeed, 0)),
      unit: "/s",
      Icon: ArrowUp,
    },
    {
      label: "正在传输",
      value: tasks.filter((t) =>
        ["downloading", "streaming"].includes(t.status),
      ).length,
      unit: "个任务",
      Icon: FolderDown,
    },
  ];
  return (
    <section className="transfer-summary" aria-label="传输概况">
      {metrics.map(({ label, value, unit, Icon }, i) => (
        <div key={label}>
          <span className={"metric-icon " + (i === 1 ? "upload" : "")}>
            <Icon size={18} />
          </span>
          <span>
            <small>{label}</small>
            <strong>
              {value}
              <em>{unit}</em>
            </strong>
          </span>
        </div>
      ))}
      <p>
        内容在服务端安全存储
        <br />
        <span>浏览器负责控制与播放</span>
      </p>
    </section>
  );
}
const filters = [
  ["all", "全部任务"],
  ["active", "进行中"],
  ["completed", "已完成"],
  ["paused", "已暂停"],
  ["failed", "失败"],
];
interface ToolbarProps {
  count: number;
  filter: string;
  search: string;
  setFilter: (v: string) => void;
  setSearch: (v: string) => void;
}
export function TaskToolbar({
  count,
  filter,
  search,
  setFilter,
  setSearch,
}: ToolbarProps) {
  return (
    <>
      <div className="section-heading">
        <h2 id="task-heading">
          我的任务 <span>{count}</span>
        </h2>
        <label className="search-field">
          <Search size={16} />
          <span className="sr-only">搜索任务</span>
          <input
            placeholder="搜索任务名称"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
      </div>
      <div className="filter-bar" role="group" aria-label="按任务状态筛选">
        {filters.map(([key, label]) => (
          <button
            key={key}
            className={filter === key ? "selected" : ""}
            aria-pressed={filter === key}
            onClick={() => setFilter(key)}
          >
            {label}
            {key === "all" && <span>{count}</span>}
          </button>
        ))}
      </div>
    </>
  );
}
export function TaskResults({
  tasks,
  total,
}: {
  tasks: Task[];
  total: number;
}) {
  if (tasks.length)
    return (
      <div className="task-list">
        {tasks.map((task) => (
          <TaskCard key={task.id} task={task} />
        ))}
      </div>
    );
  return (
    <div className="empty-state">
      <div className="empty-visual">
        <div />
        <Magnet size={40} strokeWidth={1.4} />
        <div />
      </div>
      <h3>{total ? "没有匹配的任务" : "你的下一段精彩，从这里开始"}</h3>
      <p>
        {total
          ? "试试其他名称或状态筛选。"
          : "粘贴一条磁力链接，开始你的第一个下载任务。"}
      </p>
      {!total && (
        <button
          className="text-button"
          onClick={() => document.getElementById("magnet")?.focus()}
        >
          添加第一条磁力链接 <ArrowDown size={14} />
        </button>
      )}
    </div>
  );
}
