const fileErrors: Partial<Record<number, string>> = {
  401: "登录已过期，请重新登录。",
  404: "文件已不存在，请返回任务详情。",
  409: "文件暂未就绪，请检查任务状态后重试。",
  429: "此文件的连接过多，请稍后重试。",
  502: "无法读取视频，请检查源站、文件版本或本地副本。",
  504: "等待超时，节点暂未提供这个文件的数据。请稍后重试。",
};

/** Checks the requested file's first byte before handing it to browser media or downloads. */
export async function checkFileAvailability(
  src: string,
  signal: AbortSignal,
): Promise<void> {
  const response = await fetch(src, {
    headers: { Range: "bytes=0-0" },
    signal,
    cache: "no-store",
  });
  if (
    response.status === 206 &&
    response.headers.get("Content-Range")?.startsWith("bytes 0-0/")
  ) {
    const firstByte = await response.arrayBuffer();
    if (firstByte.byteLength === 1) return;
  } else {
    await response.body?.cancel();
  }
  throw new Error(
    fileErrors[response.status] ?? "无法读取文件数据，请稍后重试。",
  );
}
