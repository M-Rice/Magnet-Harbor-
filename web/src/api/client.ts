export class APIError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}
/** Calls same-origin APIs with cookie credentials and actionable errors. */
export async function request<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const response = await fetch("/api" + path, {
    ...init,
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", ...init.headers },
  });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new APIError(
      response.status,
      body?.error?.code ?? "network_error",
      body?.error?.message ?? "服务暂时不可用，请重试",
    );
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}
