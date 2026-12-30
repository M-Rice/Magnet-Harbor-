import { useEffect, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { Trash2, X } from "lucide-react";
import { request } from "../api/client";
import { ErrorMessage } from "./Feedback";
/** Requires a concrete choice before deleting task data. */
export function ConfirmDelete({
  id,
  name,
  close,
}: {
  id: string;
  name: string;
  close: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [deleteFiles, setDeleteFiles] = useState(false);
  const remove = useDeleteTask(id, deleteFiles, close);
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);
  return (
    <dialog
      className="confirm-dialog"
      ref={dialog}
      onCancel={(e) => {
        if (remove.isPending) e.preventDefault();
        else close();
      }}
      aria-labelledby="delete-title"
    >
      <button
        className="icon-button dialog-close"
        aria-label="关闭"
        onClick={close}
        disabled={remove.isPending}
      >
        <X size={18} />
      </button>
      <DeleteDescription name={name} />
      <DeleteOptions
        {...{ deleteFiles, setDeleteFiles, pending: remove.isPending }}
      />
      <ErrorMessage error={remove.error} />
      <DeleteActions
        pending={remove.isPending}
        close={close}
        remove={() => remove.mutate()}
      />
    </dialog>
  );
}

function DeleteActions({
  pending,
  close,
  remove,
}: {
  pending: boolean;
  close: () => void;
  remove: () => void;
}) {
  return (
    <div className="dialog-actions">
      <button
        autoFocus
        className="quiet-button"
        onClick={close}
        disabled={pending}
      >
        保留任务
      </button>
      <button className="danger-button" disabled={pending} onClick={remove}>
        {pending ? "删除中…" : "删除任务"}
      </button>
    </div>
  );
}

function DeleteOptions({
  deleteFiles,
  setDeleteFiles,
  pending,
}: {
  deleteFiles: boolean;
  setDeleteFiles: (value: boolean) => void;
  pending: boolean;
}) {
  return (
    <>
      <label className="checkbox-label">
        <input
          type="checkbox"
          checked={deleteFiles}
          onChange={(e) => setDeleteFiles(e.target.checked)}
          disabled={pending}
        />
        同时永久删除服务器上的已下载文件
      </label>
      <p className="caption">默认保留文件。勾选后，已下载内容无法恢复。</p>
    </>
  );
}

function DeleteDescription({ name }: { name: string }) {
  return (
    <>
      <div className="danger-icon">
        <Trash2 size={22} />
      </div>
      <h2 id="delete-title">删除这个任务？</h2>
      <p className="muted break-word">{name}</p>
    </>
  );
}

function useDeleteTask(id: string, deleteFiles: boolean, close: () => void) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: () =>
      request("/tasks/" + id + "?deleteFiles=" + deleteFiles, {
        method: "DELETE",
        body: "{}",
      }),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: ["task", id] });
      await qc.invalidateQueries({ queryKey: ["tasks"] });
      close();
      navigate("/");
    },
  });
}
