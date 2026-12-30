import { useState } from "react";
import { Link, useParams, useLocation } from "react-router-dom";
import { ArrowLeft } from "lucide-react";
import { useTask, useTaskAction } from "../../hooks/useTasks";
import { ErrorMessage, Loading } from "../../components/Feedback";
import { ConfirmDelete } from "../../components/ConfirmDelete";
import type { Task } from "../../api/types";
import { PlaybackOptions } from "./PlaybackOptions";
import { SourceMatcher } from "../library/SourceMatcher";
import { TorrentRecovery } from "./TorrentImportForm";
import {
  DetailHeader,
  DetailProgress,
  ResourceInformation,
  MetadataWait,
} from "./TaskDetailSections";
/** Displays metadata and file controls for one durable download task. */
export default function TaskDetailPage() {
  const { id = "" } = useParams();
  const query = useTask(id);
  const task = query.data;
  if (query.isPending) return <Loading />;
  if (!task)
    return (
      <>
        <Link className="back-link" to="/">
          <ArrowLeft size={16} />
          返回工作台
        </Link>
        <ErrorMessage error={query.error} retry={() => void query.refetch()} />
      </>
    );
  return <TaskDetails task={task} error={query.error} />;
}

function TaskDetails({ task, error }: { task: Task; error: Error | null }) {
  const action = useTaskAction(task.id);
  const [deleting, setDeleting] = useState(false);
  return (
    <>
      <Link className="back-link" to="/">
        <ArrowLeft size={16} />
        返回工作台
      </Link>
      <ImportNotice />
      <DetailHeader
        task={task}
        pending={action.isPending}
        run={(value) => action.mutate({ action: value })}
        remove={() => setDeleting(true)}
      />
      <ErrorMessage error={error} />
      <ErrorMessage error={action.error} />
      <TaskError task={task} />
      {(task.mode === "play_only" ||
        task.status === "metadata" ||
        task.totalSize > 0) && <DetailProgress task={task} />}
      <SourceMatcher task={task} />
      {task.status === "metadata" ? (
        <MetadataWait task={task} />
      ) : task.files?.length ? (
        <PlaybackOptions task={task} />
      ) : (
        <div className="info-message">
          暂未取得文件信息，请检查错误原因后重试。
        </div>
      )}
      {!task.files?.length &&
        (task.status === "metadata" || task.status === "failed") && (
          <TorrentRecovery task={task} />
        )}
      <ResourceInformation task={task} />
      {deleting && (
        <ConfirmDelete
          {...{ id: task.id, name: task.name, close: () => setDeleting(false) }}
        />
      )}
    </>
  );
}

function ImportNotice() {
  const location = useLocation();
  if (location.state?.imported)
    return (
      <div className="info-message" role="status">
        已导入种子目录。可选择文件播放、下载，或关联视频库中的副本。
      </div>
    );
  return location.state?.existed ? (
    <div className="info-message">该资源已在任务列表中，已为你定位。</div>
  ) : null;
}

function TaskError({ task }: { task: Task }) {
  const zeroNodeTimeout =
    task.status === "failed" &&
    task.peers === 0 &&
    task.seeders === 0 &&
    task.error?.includes("获取元数据超时");
  if (!task.error) return null;
  return (
    <div className="error-message" role="alert">
      {zeroNodeTimeout
        ? "获取资源信息超时，当前未连接到节点。请核对磁力链接是否完整，并检查本机网络或 DHT/Tracker 连接；也可以稍后重试，或更换有在线来源的链接。"
        : task.error}
    </div>
  );
}
