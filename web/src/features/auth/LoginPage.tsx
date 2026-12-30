import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { ArrowRight, Magnet } from "lucide-react";
import { request } from "../../api/client";
import { ErrorMessage } from "../../components/Feedback";
import { LoginFields } from "./LoginFields";
function LoginForm() {
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const qc = useQueryClient();
  const navigate = useNavigate();
  const login = useMutation({
    mutationFn: () =>
      request("/auth/login", {
        method: "POST",
        body: JSON.stringify({ username: username.trim(), password }),
      }),
    onSuccess: async () => {
      setPassword("");
      await qc.invalidateQueries({ queryKey: ["session"] });
      navigate("/");
    },
  });
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        login.mutate();
      }}
    >
      <LoginFields
        username={username}
        password={password}
        setUsername={setUsername}
        setPassword={setPassword}
      />
      <ErrorMessage error={login.error} />
      <button
        className="primary-button login-submit"
        disabled={!username.trim() || !password || login.isPending}
      >
        {login.isPending ? "正在验证…" : "进入工作台"}
        <ArrowRight size={18} />
      </button>
    </form>
  );
}
/** Authenticates without storing passwords or session tokens in browser storage. */
export default function LoginPage() {
  return (
    <main className="login-page">
      <div className="login-art" aria-hidden="true">
        <div className="orbit orbit-one" />
        <div className="orbit orbit-two" />
        <Magnet size={74} strokeWidth={1} />
        <span>连接资源，留住精彩。</span>
      </div>
      <section className="login-panel">
        <span className="eyebrow">MAGNET HARBOR</span>
        <h1>
          欢迎回到
          <br />
          你的磁力港。
        </h1>
        <p className="muted">登录个人工作台，管理下载与在线播放。</p>
        <LoginForm />
        <p className="caption">私有部署 · 安全会话 · 无需注册</p>
      </section>
    </main>
  );
}
