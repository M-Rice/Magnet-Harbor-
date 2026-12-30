import { lazy, Suspense } from "react";
import { Navigate, Route, Routes, Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { APIError, request } from "./api/client";
import type { Session } from "./api/types";
import { Layout } from "./components/Layout";
import { Loading, ErrorMessage } from "./components/Feedback";
const LoginPage = lazy(() => import("./features/auth/LoginPage"));
const TaskListPage = lazy(() => import("./features/tasks/TaskListPage"));
const TaskDetailPage = lazy(() => import("./features/tasks/TaskDetailPage"));
const PlayerPage = lazy(() => import("./features/player/PlayerPage"));
const LibraryPage = lazy(() => import("./features/library/LibraryPage"));
/** Guards application routes with server-side session validation. */
export function App() {
  const session = useQuery<Session | null>({
    queryKey: ["session"],
    queryFn: async () => {
      try {
        return await request<Session>("/auth/me");
      } catch (e) {
        if (e instanceof APIError && e.status === 401) return null;
        throw e;
      }
    },
    retry: false,
    staleTime: 30000,
  });
  if (session.isPending)
    return (
      <div className="standalone-loading">
        <Loading />
      </div>
    );
  if (session.isError)
    return (
      <main className="standalone-loading">
        <h1>暂时无法连接磁力港</h1>
        <ErrorMessage
          error={session.error}
          retry={() => void session.refetch()}
        />
      </main>
    );
  return (
    <Suspense
      fallback={
        <div className="standalone-loading">
          <Loading />
        </div>
      }
    >
      <ApplicationRoutes authenticated={!!session.data} />
    </Suspense>
  );
}

function ApplicationRoutes({ authenticated }: { authenticated: boolean }) {
  return (
    <Routes>
      <Route
        path="/login"
        element={authenticated ? <Navigate to="/" replace /> : <LoginPage />}
      />
      <Route
        element={authenticated ? <Layout /> : <Navigate to="/login" replace />}
      >
        <Route index element={<TaskListPage />} />
        <Route path="library" element={<LibraryPage />} />
        <Route path="tasks/:id" element={<TaskDetailPage />} />
        <Route path="play/:id/:index" element={<PlayerPage />} />
        <Route
          path="*"
          element={
            <section className="empty-state">
              <h1>页面不存在</h1>
              <Link className="primary-button" to="/">
                返回工作台
              </Link>
            </section>
          }
        />
      </Route>
    </Routes>
  );
}
