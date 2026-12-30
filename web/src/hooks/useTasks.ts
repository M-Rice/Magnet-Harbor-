import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { request } from "../api/client";
import type { Task } from "../api/types";
/** Fetches a task snapshot, retaining polling as a repair path for missed SSE events. */
export function useTask(id: string) {
  return useQuery({
    queryKey: ["task", id],
    queryFn: () => request<Task>("/tasks/" + id),
    refetchInterval: 15000,
  });
}
/** Applies server-authoritative results to both detail and list caches. */
export function useTaskAction(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ action, body }: { action: string; body?: unknown }) =>
      request<Task>("/tasks/" + id + "/" + action, {
        method: action === "files" ? "PUT" : "POST",
        body: JSON.stringify(body ?? {}),
      }),
    onSuccess: (task) => {
      qc.setQueryData(["task", id], task);
      qc.setQueryData<Task[]>(["tasks"], (list) =>
        list?.map((t) => (t.id === id ? task : t)),
      );
      void qc.invalidateQueries({ queryKey: ["system"] });
    },
  });
}
