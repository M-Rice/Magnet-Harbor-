import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { File, FileVideo, Folder, Play, Check } from "lucide-react";
import type { Task, TaskFile } from "../../api/types";
import { bytes } from "../../lib/format";
import { useTaskAction } from "../../hooks/useTasks";
import { ErrorMessage } from "../../components/Feedback";
import { FileDownload } from "../../components/FileDownload";
interface Tree {
  files: TaskFile[];
  dirs: Map<string, Tree>;
}
function tree(files: TaskFile[]) {
  const root: Tree = { files: [], dirs: new Map() };
  for (const file of files) {
    const parts = file.path.split("/");
    parts.pop();
    let node = root;
    for (const part of parts) {
      if (!node.dirs.has(part))
        node.dirs.set(part, { files: [], dirs: new Map() });
      node = node.dirs.get(part)!;
    }
    node.files.push(file);
  }
  return root;
}
function descendants(node: Tree): TaskFile[] {
  return [...node.files, ...[...node.dirs.values()].flatMap(descendants)];
}
interface NodeProps {
  node: Tree;
  selected: Set<number>;
  toggle: (indexes: number[], value: boolean) => void;
  task: Task;
  disabled: boolean;
}
function Nodes({ node, selected, toggle, task, disabled }: NodeProps) {
  return (
    <>
      {[...node.dirs].map(([name, child]) => {
        const files = descendants(child);
        const all = files.every((f) => selected.has(f.index));
        return (
          <details className="file-folder" open key={name}>
            <summary>
              <input
                aria-label={"选择目录 " + name}
                type="checkbox"
                checked={all}
                disabled={disabled}
                onClick={(e) => e.stopPropagation()}
                onChange={(e) =>
                  toggle(
                    files.map((f) => f.index),
                    e.target.checked,
                  )
                }
              />
              <Folder size={17} />
              <span>{name}</span>
              <small>{files.length} 个文件</small>
            </summary>
            <div className="folder-children">
              <Nodes {...{ node: child, selected, toggle, task, disabled }} />
            </div>
          </details>
        );
      })}
      {node.files.map((file) => (
        <FileItem
          key={file.index}
          {...{ file, selected, toggle, task, disabled }}
        />
      ))}
    </>
  );
}
/** Offers directory-wide selection while preserving unsaved edits during progress events. */
export function FileTree({ task }: { task: Task }) {
  const [draft, setDraft] = useState<number[] | null>(null);
  const action = useTaskAction(task.id);
  const files = useMemo(() => task.files ?? [], [task.files]);
  const selected = new Set(
    draft ?? files.filter((f) => f.selected).map((f) => f.index),
  );
  const hierarchy = useMemo(() => tree(files), [files]);
  const disabled = task.status === "failed" || action.isPending;
  const size = files
    .filter((f) => selected.has(f.index))
    .reduce((n, f) => n + f.size, 0);
  function toggle(indexes: number[], value: boolean) {
    const next = new Set(selected);
    for (const index of indexes) {
      if (value) next.add(index);
      else next.delete(index);
    }
    setDraft([...next]);
  }
  return (
    <section className="files-panel">
      <div className="section-heading">
        <h2>
          文件内容 <span>{files.length}</span>
        </h2>
        <button
          className="text-button"
          disabled={disabled}
          onClick={() =>
            setDraft(
              selected.size === files.length ? [] : files.map((f) => f.index),
            )
          }
        >
          {selected.size === files.length ? "取消全选" : "选择全部"}
        </button>
      </div>
      <Nodes {...{ node: hierarchy, selected, toggle, task, disabled }} />
      <ErrorMessage error={action.error} />
      <SelectionFooter
        dirty={draft !== null}
        count={selected.size}
        size={size}
        pending={action.isPending}
        disabled={disabled}
        cancel={() => setDraft(null)}
        save={() =>
          action.mutate(
            { action: "files", body: { selected: [...selected] } },
            { onSuccess: () => setDraft(null) },
          )
        }
      />
    </section>
  );
}

function FileItem({
  file,
  selected,
  toggle,
  task,
  disabled,
}: Omit<NodeProps, "node"> & { file: TaskFile }) {
  return (
    <div className="file-row" key={file.index}>
      <label className="file-label">
        <input
          type="checkbox"
          checked={selected.has(file.index)}
          disabled={disabled}
          onChange={(e) => toggle([file.index], e.target.checked)}
        />
        {file.mediaType === "video" ? (
          <FileVideo size={19} />
        ) : (
          <File size={19} />
        )}
        <span>
          <strong>{file.path.split("/").pop()}</strong>
          <small>
            {bytes(file.size)}
            <span>·</span>
            {file.size ? Math.floor((file.completed / file.size) * 100) : 100}%
            {file.playable === "maybe" && " · 播放取决于编码"}
            {file.mediaType === "video" &&
              file.playable === "no" &&
              " · 需本地播放器"}
          </small>
        </span>
      </label>
      <div className="file-actions">
        {["video", "audio"].includes(file.mediaType) &&
          file.playable !== "no" && (
            <Link
              to={"/play/" + task.id + "/" + file.index}
              className="text-button"
            >
              <Play size={14} />
              播放
            </Link>
          )}
        <FileDownload
          id={task.id}
          index={file.index}
          size={file.size}
          name={file.path.split("/").pop()}
          iconOnly
        />
      </div>
    </div>
  );
}

function SelectionFooter({
  dirty,
  count,
  size,
  pending,
  disabled,
  cancel,
  save,
}: {
  dirty: boolean;
  count: number;
  size: number;
  pending: boolean;
  disabled: boolean;
  cancel: () => void;
  save: () => void;
}) {
  return (
    <div className="selection-footer">
      <span>
        已选 {count} 个文件 <strong>{bytes(size)}</strong>
      </span>
      {dirty && (
        <div className="button-group">
          <button className="quiet-button" onClick={cancel}>
            撤销
          </button>
          <button
            className="primary-button"
            disabled={pending || disabled}
            onClick={save}
          >
            <Check size={16} />
            {pending ? "提交中…" : count ? "下载所选文件" : "清空下载选择"}
          </button>
        </div>
      )}
    </div>
  );
}
