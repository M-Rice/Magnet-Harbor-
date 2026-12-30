import { LockKeyhole, UserRound } from "lucide-react";

type Props = {
  username: string;
  password: string;
  setUsername: (value: string) => void;
  setPassword: (value: string) => void;
};

/** Provides labeled account and password inputs with browser autofill support. */
export function LoginFields({
  username,
  password,
  setUsername,
  setPassword,
}: Props) {
  return (
    <>
      <label htmlFor="username">管理员账号</label>
      <div className="password-field account-field">
        <UserRound size={18} />
        <input
          autoFocus
          id="username"
          value={username}
          onChange={(event) => setUsername(event.target.value)}
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          required
          maxLength={64}
          placeholder="输入管理员账号"
        />
      </div>
      <label htmlFor="password">管理员密码</label>
      <div className="password-field">
        <LockKeyhole size={18} />
        <input
          id="password"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          autoComplete="current-password"
          required
          maxLength={72}
          placeholder="输入管理员密码"
        />
      </div>
    </>
  );
}
