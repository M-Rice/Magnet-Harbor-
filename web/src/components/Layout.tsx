import { Outlet, Link, useNavigate, useLocation } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowDownToLine,
  LogOut,
  Magnet,
  Radio,
  HardDrive,
  ArrowUpRight,
} from "lucide-react";
import { request } from "../api/client";
import type { SystemStatus } from "../api/types";
import { bytes } from "../lib/format";
import { useTaskEvents } from "../hooks/useTaskEvents";
/** Owns the application shell and the single event stream. */
export function Layout() {
  const connected = useTaskEvents();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const location = useLocation();
  const system = useQuery({
    queryKey: ["system"],
    queryFn: () => request<SystemStatus>("/system/status"),
    refetchInterval: 30000,
  });
  const logout = useMutation({
    mutationFn: () => request("/auth/logout", { method: "POST", body: "{}" }),
    onSuccess: async () => {
      await qc.cancelQueries();
      qc.setQueryData(["session"], null);
      qc.removeQueries({
        predicate: (query) => query.queryKey[0] !== "session",
      });
      navigate("/login", { replace: true });
    },
  });
  return (
    <div className="app-shell">
      <a className="skip-link" href="#main">
        跳转到主要内容
      </a>
      <SiteHeader
        connected={connected}
        pathname={location.pathname}
        pending={logout.isPending}
        logout={() => logout.mutate()}
      />
      <div className="shell-content">
        {logout.error && (
          <div role="alert" className="error-message">
            {logout.error.message}
          </div>
        )}
        <main id="main">
          <Outlet context={system.data} />
        </main>
        <SiteFooter status={system.data} error={system.isError} />
      </div>
    </div>
  );
}

function SiteHeader({
  connected,
  pathname,
  pending,
  logout,
}: {
  connected: boolean;
  pathname: string;
  pending: boolean;
  logout: () => void;
}) {
  return (
    <header className="topbar">
      <Link to="/" className="brand" aria-label="磁力港首页">
        <span className="brand-mark">
          <Magnet size={23} />
        </span>
        <span>
          磁力港<small>MAGNET HARBOR</small>
        </span>
      </Link>
      <nav aria-label="主导航">
        <Link
          className={pathname === "/" ? "nav-link active" : "nav-link"}
          to="/"
        >
          <ArrowDownToLine size={17} />
          下载工作台
        </Link>
      </nav>
      <div className="header-actions">
        <span
          className={"connection " + (connected ? "online" : "")}
          title={connected ? "实时事件已连接" : "正在重连；任务继续运行"}
        >
          <Radio size={14} />
          {connected ? "实时连接" : "重新连接中"}
        </span>
        <button
          className="icon-button"
          title="退出登录"
          aria-label="退出登录"
          onClick={logout}
          disabled={pending}
        >
          <LogOut size={17} />
        </button>
      </div>
    </header>
  );
}

function SiteFooter({
  status,
  error,
}: {
  status?: SystemStatus;
  error: boolean;
}) {
  return (
    <footer>
      <span>
        磁力港 <span className="footer-dot">/</span> 个人下载与播放空间
      </span>
      <span className="disk-summary">
        <HardDrive size={13} />
        {status
          ? "剩余 " + bytes(status.diskFree)
          : error
            ? "存储状态不可用"
            : "正在读取存储状态"}
        <span className="footer-dot">·</span>仅下载和分享已获授权的内容
        <ArrowUpRight size={12} />
      </span>
    </footer>
  );
}
