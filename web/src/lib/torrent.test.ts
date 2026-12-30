import { describe, expect, it } from "vitest";
import { encodeTorrent, maxTorrentMiB } from "./torrent";

describe("torrent upload encoding", () => {
  it("preserves binary bytes across encoding chunks", async () => {
    const data = Uint8Array.from({ length: 65537 }, (_, i) => i % 256);
    const encoded = await encodeTorrent(new File([data], "fixture.TORRENT"));
    expect(
      Uint8Array.from(atob(encoded), (byte) => byte.charCodeAt(0)),
    ).toEqual(data);
  });

  it("rejects video, empty and oversized files before reading", async () => {
    await expect(
      encodeTorrent(new File(["video"], "video.mp4")),
    ).rejects.toThrow(".torrent");
    await expect(encodeTorrent(new File([], "empty.torrent"))).rejects.toThrow(
      "不能为空",
    );
    await expect(
      encodeTorrent(
        new File(
          [new Uint8Array(maxTorrentMiB * 1024 * 1024 + 1)],
          "large.torrent",
        ),
      ),
    ).rejects.toThrow(`${maxTorrentMiB} MiB`);
  });
});
