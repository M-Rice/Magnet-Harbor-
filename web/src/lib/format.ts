/** Formats byte amounts consistently without claiming unavailable metrics. */
export function bytes(n: number) {
  if (!Number.isFinite(n) || n <= 0) return "0 B";
  const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), 4);
  return (
    (n / 1024 ** i).toLocaleString("zh-CN", {
      maximumFractionDigits: i === 0 ? 0 : 1,
    }) +
    " " +
    ["B", "KiB", "MiB", "GiB", "TiB"][i]
  );
}
/** Formats a duration expressed in seconds. */
export function duration(n?: number) {
  if (n === undefined || !Number.isFinite(n) || n <= 0) return "等待节点";
  if (n < 60) return Math.ceil(n) + " 秒";
  if (n < 3600) return Math.ceil(n / 60) + " 分钟";
  return (n / 3600).toFixed(1) + " 小时";
}
/** Validates the URI query independently of parameter order. */
export function validMagnet(raw: string) {
  try {
    const u = new URL(raw.trim());
    if (u.protocol.toLowerCase() !== "magnet:") return false;
    for (const [k, v] of u.searchParams) {
      if (
        k.toLowerCase() === "xt" &&
        /^urn:btih:([0-9a-f]{40}|[a-z2-7]{32})$/i.test(v)
      )
        return true;
    }
    return false;
  } catch {
    return false;
  }
}
