import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import { waitForTask } from "./browser-task.mjs";

/** Checks a real nested two-video torrent without saving any download selection. */
export async function verifyFolderPlayback(page, base, magnet, output) {
  await openFolderResource(page, base, magnet);
  await page.getByRole("heading", { name: /文件目录/ }).waitFor();
  const id = magnet.split(":").at(-1);
  const initial = await (
    await page.request.get(base + "/api/tasks/" + id)
  ).json();
  assert.equal(initial.files.length, 2);
  assert.equal(initial.mode, "play_only");
  assert.ok(initial.files.every((file) => !file.selected));
  assert.equal(await page.getByRole("checkbox").count(), 0);
  await verifyPickerLayout(page, output);
  await verifyFileDownload(page, initial);
  const chosen = initial.files.find((file) =>
    file.path.endsWith("episode-02.webm"),
  );
  await page
    .getByRole("link", { name: "播放 episode-02.webm", exact: true })
    .click();
  await page.waitForURL(base + "/play/" + id + "/" + chosen.index);
  const current = await waitForTask(
    page,
    base,
    id,
    (task) =>
      task.mode === "play_only" && task.files.every((file) => !file.selected),
  );
  assert.deepEqual(
    current.files.filter((file) => file.selected).map((file) => file.index),
    [],
  );
  await page.reload();
  await page.locator("video").waitFor();
  await page.locator("video").evaluate((video) => {
    video.muted = true;
    void video.play();
  });
  await page.waitForFunction(
    () => document.querySelector("video")?.readyState >= 2,
    null,
    { timeout: 45000 },
  );
  const media = await page.locator("video").evaluate((video) => ({
    readyState: video.readyState,
    error: video.error?.message ?? null,
  }));
  assert.equal(media.error, null);
  await page.screenshot({
    path: path.join(output, "folder-video-player.png"),
    fullPage: true,
  });
  return {
    chosenIndex: chosen.index,
    selectedCount: 0,
    mode: current.mode,
    ...media,
  };
}

/** Opens a new folder torrent through the same public login and link form. */
async function openFolderResource(page, base, magnet) {
  await page.goto(base);
  await page.getByLabel("管理员账号").fill("admin");
  await page.getByLabel("管理员密码").fill("browser-fixture-only");
  await page.getByRole("button", { name: "进入工作台" }).click();
  await page
    .getByRole("textbox", { name: "磁力链接", exact: true })
    .fill(magnet);
  await page.getByRole("button", { name: "解析链接", exact: true }).click();
}

/** Downloads one episode through the browser and keeps the catalog open. */
async function verifyFileDownload(page, task) {
  const name = "episode-01.webm";
  const file = task.files.find((item) => item.path.endsWith(name));
  const before = page.url();
  const [download] = await Promise.all([
    page.waitForEvent("download"),
    page.getByRole("link", { name: "下载 " + name, exact: true }).click(),
  ]);
  assert.equal(download.suggestedFilename(), name);
  assert.equal(await download.failure(), null);
  assert.equal((await fs.stat(await download.path())).size, file.size);
  assert.equal(page.url(), before);
  await download.delete();
}

/** Verifies expanded folders remain usable on desktop and mobile. */
async function verifyPickerLayout(page, output) {
  await page.screenshot({
    path: path.join(output, "folder-video-picker.png"),
    fullPage: true,
  });
  await page.setViewportSize({ width: 375, height: 812 });
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await page.screenshot({
    path: path.join(output, "folder-video-picker-mobile.png"),
    fullPage: true,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
}
