import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { request } from "../../api/client";
import type { Task } from "../../api/types";
import { AddMagnetForm } from "./AddMagnetForm";
import {
  WorkspaceIntro,
  TransferSummary,
  TaskToolbar,
  TaskResults,
} from "./WorkspaceSections";
import { ErrorMessage, Loading } from "../../components/Feedback";
/** Presents real tasks, filtering and aggregate transfer rates. */
export default function TaskListPage() {
  const query = useQuery({
    queryKey: ["tasks"],
    queryFn: () => request<Task[]>("/tasks"),
    refetchInterval: 15000,
  });
  const [filter, setFilter] = useState("all");
  const [search, setSearch] = useState("");
  const tasks = query.data ?? [];
  const shown = tasks.filter(
    (t) =>
      (filter === "all" ||
        (filter === "active" &&
          [
            "metadata",
            "waiting",
            "queued",
            "downloading",
            "streaming",
          ].includes(t.status)) ||
        t.status === filter) &&
      t.name.toLowerCase().includes(search.toLowerCase()),
  );
  return (
    <>
      <WorkspaceIntro />
      <AddMagnetForm />
      <TransferSummary tasks={tasks} />
      <section className="task-section" aria-labelledby="task-heading">
        <TaskToolbar
          {...{ count: tasks.length, filter, search, setFilter, setSearch }}
        />
        <ErrorMessage error={query.error} retry={() => void query.refetch()} />
        {query.isPending ? (
          <Loading />
        ) : (
          !query.isError && <TaskResults tasks={shown} total={tasks.length} />
        )}
      </section>
    </>
  );
}
