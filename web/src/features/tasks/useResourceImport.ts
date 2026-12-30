import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { request } from "../../api/client";
import type { Task } from "../../api/types";
import { encodeTorrent } from "../../lib/torrent";
import { validMagnet } from "../../lib/format";

/** Updates resource queries and opens details only after a successful submission. */
function useImportMutation(
  imported: boolean,
  mutationFn: () => Promise<{ task: Task; existed: boolean }>,
) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn,
    onSuccess: async (result) => {
      qc.setQueryData(["task", result.task.id], result.task);
      await qc.invalidateQueries({ queryKey: ["tasks"] });
      await qc.invalidateQueries({ queryKey: ["task", result.task.id] });
      navigate("/tasks/" + result.task.id, {
        state: { imported, existed: result.existed },
      });
    },
  });
}

/** Validates and submits a local torrent while preserving an existing task's mode. */
export function useTorrentImport(task?: Task) {
  const [file, setFile] = useState<File | null>(null);
  const mutation = useImportMutation(true, async () => {
    if (!file) throw new Error("请先选择 .torrent 种子文件");
    const data = await encodeTorrent(file);
    return request<{ task: Task; existed: boolean }>("/tasks/import", {
      method: "POST",
      body: JSON.stringify({
        data,
        mode: task?.mode ?? "play_only",
        taskId: task?.id ?? "",
      }),
    });
  });
  return { file, setFile, mutation };
}

/** Checks the magnet locally before creating a durable resource task. */
export function useMagnetImport() {
  const [raw, setRaw] = useState("");
  const [validation, setValidation] = useState("");
  const mutation = useImportMutation(false, () =>
    request<{ task: Task; existed: boolean }>("/tasks", {
      method: "POST",
      body: JSON.stringify({ magnet: raw.trim(), mode: "play_only" }),
    }),
  );
  function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!validMagnet(raw)) {
      setValidation("请输入含有效 btih 标识的 Magnet 链接");
      return;
    }
    setValidation("");
    mutation.mutate();
  }
  return {
    raw,
    setRaw,
    validation,
    setValidation,
    mutation,
    submit,
  };
}
