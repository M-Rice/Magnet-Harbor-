import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import type { Task } from "../api/types";
/** Maintains a single SSE subscription and reconciles after reconnect or dropped events. */
export function useTaskEvents() {
  const qc = useQueryClient();
  const [connected, setConnected] = useState(false);
  useEffect(() => {
    const source = new EventSource("/api/events", { withCredentials: true });
    const update = (event: MessageEvent) => {
      try {
        const task: Task = JSON.parse(event.data);
        qc.setQueryData<Task[]>(["tasks"], (list) =>
          list
            ? list.some((t) => t.id === task.id)
              ? list.map((t) => (t.id === task.id ? { ...t, ...task } : t))
              : [task, ...list]
            : undefined,
        );
        qc.setQueryData<Task>(["task", task.id], (old) =>
          old ? { ...old, ...task } : undefined,
        );
      } catch {
        void qc.invalidateQueries({ queryKey: ["tasks"] });
      }
    };
    for (const type of ["task.created", "task.updated", "task.progress"])
      source.addEventListener(type, update as EventListener);
    source.addEventListener("task.deleted", (event) => {
      const { id } = JSON.parse((event as MessageEvent).data);
      qc.setQueryData<Task[]>(["tasks"], (list) =>
        list?.filter((t) => t.id !== id),
      );
      void qc.invalidateQueries({ queryKey: ["task", id] });
    });
    source.onopen = () => {
      setConnected(true);
      void qc.invalidateQueries({ queryKey: ["tasks"] });
      void qc.invalidateQueries({ queryKey: ["task"] });
    };
    source.onerror = () => {
      setConnected(false);
      void qc.invalidateQueries({ queryKey: ["session"] });
    };
    return () => source.close();
  }, [qc]);
  return connected;
}
