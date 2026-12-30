import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import { waitForTask } from "./browser-task.mjs";

/** Imports a torrent in play-only mode and checks details stay idle. */
export async function importFromHome(page, harness, output, folder = false) {
  await page.getByRole("button", { name: "种子文件", exact: true }).click();
  assert.equal(
    await page
      .getByRole("button", { name: "导入种子", exact: true })
      .isDisabled(),
    true,
  );
  await page
    .getByLabel("种子文件", { exact: true })
    .setInputFiles(harness.torrent);
  await page.setViewportSize({ width: 375, height: 812 });
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await page.screenshot({
    path: path.join(output, "torrent-import-mobile.png"),
    fullPage: true,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({
    path: path.join(output, "torrent-import-desktop.png"),
    fullPage: true,
  });
  await page.getByRole("button", { name: "导入种子", exact: true }).click();
  const id = harness.magnet.split(":").at(-1);
  await page.waitForURL(harness.base + "/tasks/" + id);
  const task = await waitForTask(
    page,
    harness.base,
    id,
    (t) => t.status === "waiting",
  );
  assert.equal(task.files.length, folder ? 2 : 1);
  assert.equal(task.mode, "play_only");
  assert.ok(task.files.every((file) => !file.selected && file.completed === 0));
  assert.equal(await page.locator("video").count(), 0);
  return id;
}

/** Restores a failed magnet from its matching torrent and rejects a wrong hash. */
export async function recoverMagnet(page, harness, id, output) {
  const deleted = await page.request.delete(harness.base + "/api/tasks/" + id, {
    data: {},
  });
  assert.equal(deleted.status(), 204);
  await assert.rejects(
    fs.access(
      path.join(
        path.dirname(harness.torrent),
        "data",
        "metainfo",
        id + ".torrent",
      ),
    ),
    { code: "ENOENT" },
  );
  await rejectWrongHash(page, harness);
  await page.request.post(harness.base + "/api/tasks", {
    data: { magnet: harness.magnet, mode: "play_only" },
  });
  await waitForTask(page, harness.base, id, (task) => task.status === "failed");
  await page.goto(harness.base + "/tasks/" + id);
  await page.getByText("已有种子文件？补充资源信息", { exact: true }).click();
  await page.getByLabel("补充种子文件").setInputFiles(harness.torrent);
  await page.screenshot({
    path: path.join(output, "torrent-recovery.png"),
    fullPage: true,
  });
  await page.getByRole("button", { name: "补充资源信息", exact: true }).click();
  await page
    .getByRole("status")
    .filter({ hasText: "已导入种子目录" })
    .waitFor();
  const task = await waitForTask(
    page,
    harness.base,
    id,
    (task) => task.status === "waiting",
  );
  assert.equal(task.files.length, 1);
  assert.ok(!task.error);
  assert.equal(task.mode, "play_only");
  assert.equal(await page.locator("video").count(), 0);
  await fs.access(
    path.join(
      path.dirname(harness.torrent),
      "data",
      "metainfo",
      id + ".torrent",
    ),
  );
}

async function rejectWrongHash(page, harness) {
  const wrong = "a".repeat(40);
  await page.request.post(harness.base + "/api/tasks", {
    data: { magnet: "magnet:?xt=urn:btih:" + wrong, mode: "play_only" },
  });
  await page.goto(harness.base + "/tasks/" + wrong);
  await page.getByText("已有种子文件？补充资源信息", { exact: true }).click();
  await page.getByLabel("补充种子文件").setInputFiles(harness.torrent);
  await page.getByRole("button", { name: "补充资源信息", exact: true }).click();
  await page.getByRole("alert").filter({ hasText: "磁力哈希不一致" }).waitFor();
  assert.equal(new URL(page.url()).pathname, "/tasks/" + wrong);
  const wrongDeleted = await page.request.delete(
    harness.base + "/api/tasks/" + wrong,
    { data: {} },
  );
  assert.equal(wrongDeleted.status(), 204);
}

/** Plays and seeks real generated WebM only after the explicit link click. */
export async function playImported(
  page,
  harness,
  id,
  output,
  filename = "harbor.webm",
) {
  assert.equal(await page.locator("video").count(), 0);
  await page
    .getByRole("link", { name: "播放 " + filename, exact: true })
    .click();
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
  await page.locator("video").evaluate((video) => {
    video.currentTime = 2.5;
  });
  await page.waitForFunction(
    () => {
      const v = document.querySelector("video");
      return v && v.readyState >= 2 && v.currentTime >= 2.5;
    },
    null,
    { timeout: 45000 },
  );
  const media = await page.locator("video").evaluate((video) => ({
    readyState: video.readyState,
    currentTime: video.currentTime,
    error: video.error?.message ?? null,
  }));
  assert.equal(media.error, null);
  await page.screenshot({
    path: path.join(output, "torrent-player-" + filename + ".png"),
    fullPage: true,
  });
  const task = await waitForTask(
    page,
    harness.base,
    id,
    (task) => task.mode === "play_only",
  );
  assert.ok(task.files.every((file) => !file.selected));
  await assert.rejects(
    fs.access(path.join(path.dirname(harness.torrent), "downloads", id)),
    { code: "ENOENT" },
  );
  return media;
}
