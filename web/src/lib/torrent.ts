export const maxTorrentMiB = 32;
const maxTorrentSize = maxTorrentMiB * 1024 * 1024;

/** Checks size before reading and encodes bounded torrent bytes for JSON upload. */
export async function encodeTorrent(file: File): Promise<string> {
  if (!file.name.toLowerCase().endsWith(".torrent")) {
    throw new Error("请选择 .torrent 种子文件，不能上传视频或图片");
  }
  if (file.size === 0 || file.size > maxTorrentSize) {
    throw new Error(`种子文件不能为空，且不能超过 ${maxTorrentMiB} MiB`);
  }
  const data = new Uint8Array(await file.arrayBuffer());
  const chunks: string[] = [];
  for (let offset = 0; offset < data.length; offset += 32768) {
    chunks.push(String.fromCharCode(...data.subarray(offset, offset + 32768)));
  }
  return btoa(chunks.join(""));
}
