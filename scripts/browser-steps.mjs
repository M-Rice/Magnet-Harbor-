import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import { waitForTask } from "./browser-task.mjs";

/** Runs the login and task creation flow against the actual Go application. */
export async function createTask(page, base, magnet, output) {
  let mediaRequests = 0;
  page.on("request", (request) => {
    if (/\/files\/\d+\/stream$/.test(new URL(request.url()).pathname))
      mediaRequests++;
  });
  await page.goto(base);
  await page.getByRole("button", { name: "进入工作台" }).waitFor();
  await page.screenshot({
    path: path.join(output, "desktop-login.png"),
    fullPage: true,
  });
  await page.getByLabel("管理员账号").fill("admin");
  await page.getByLabel("管理员密码").fill("browser-fixture-only");
  await page.getByRole("button", { name: "进入工作台" }).click();
  await page.getByRole("heading", { name: "下载工作台." }).waitFor();
  await page.getByRole("button", { name: "退出登录" }).click();
  await page.getByRole("button", { name: "进入工作台" }).waitFor();
  await page.getByLabel("管理员账号").fill("admin");
  await page.getByLabel("管理员密码").fill("browser-fixture-only");
  await page.getByRole("button", { name: "进入工作台" }).click();
  await page.getByRole("heading", { name: "下载工作台." }).waitFor();
  await page.screenshot({
    path: path.join(output, "desktop-workspace.png"),
    fullPage: true,
  });
  await page
    .getByRole("textbox", { name: "磁力链接", exact: true })
    .fill("magnet:?xt=bad");
  await page.getByRole("button", { name: "解析链接", exact: true }).click();
  await page
    .getByRole("alert")
    .filter({ hasText: "请输入含有效 btih" })
    .waitFor();
  await page
    .getByRole("textbox", { name: "磁力链接", exact: true })
    .fill(magnet);
  await page.getByRole("button", { name: "解析链接", exact: true }).click();
  await page
    .getByRole("link", { name: "播放 harbor.webm", exact: true })
    .waitFor();
  assert.match(new URL(page.url()).pathname, /^\/tasks\/[a-f0-9]{40}$/);
  assert.equal(await page.locator("video").count(), 0);
  assert.equal(mediaRequests, 0);
  await page.getByRole("link", { name: "返回工作台", exact: true }).click();
  await page.locator(".task-title").click();
  await page
    .getByRole("link", { name: "播放 harbor.webm", exact: true })
    .waitFor();
  assert.equal(await page.locator("video").count(), 0);
  assert.equal(mediaRequests, 0);
}

/** Verifies real decoding and seeking without selecting a server download. */
export async function playTask(page, output) {
  await page
    .getByRole("link", { name: "播放 harbor.webm", exact: true })
    .click();
  await page.locator("video").waitFor();
  await page.reload();
  await page.locator("video").waitFor();
  await page.locator("video").evaluate(async (video) => {
    video.muted = true;
    await video.play();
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
      const video = document.querySelector("video");
      return video && video.readyState >= 2 && video.currentTime >= 2.5;
    },
    null,
    { timeout: 45000 },
  );
  await page.screenshot({
    path: path.join(output, "desktop-player.png"),
    fullPage: true,
  });
  return page.locator("video").evaluate((video) => ({
    readyState: video.readyState,
    currentTime: video.currentTime,
    error: video.error?.message ?? null,
  }));
}

/** Checks narrow and landscape viewports and filtered empty results. */
export async function mobileView(context, base, output) {
  const mobile = await context.newPage();
  await mobile.setViewportSize({ width: 375, height: 812 });
  await mobile.goto(base);
  await mobile.getByRole("heading", { name: "下载工作台." }).waitFor();
  assert.ok(
    await mobile.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    "mobile horizontal overflow",
  );
  await mobile.screenshot({
    path: path.join(output, "mobile-workspace.png"),
    fullPage: true,
  });
  await mobile
    .getByRole("textbox", { name: "搜索任务" })
    .fill("no-matching-task");
  await mobile.getByRole("heading", { name: "没有匹配的任务" }).waitFor();
  await mobile.setViewportSize({ width: 812, height: 375 });
  assert.ok(
    await mobile.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    "landscape overflow",
  );
  await mobile.close();
}

/** Verifies both deletion policies and session invalidation. */
export async function deleteTask(page, base, magnet, dir, output) {
  const id = magnet.split(":").at(-1);
  await page.getByRole("link", { name: "返回资源详情" }).click();
  await createServerDownload(page, base, magnet, id);
  await page.getByRole("button", { name: "删除任务", exact: true }).click();
  await page.getByRole("dialog").waitFor();
  await page.screenshot({
    path: path.join(output, "delete-confirmation.png"),
    fullPage: true,
  });
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "删除任务", exact: true })
    .click();
  await page.waitForURL(base + "/");
  await fs.access(path.join(dir, "downloads", id, "harbor.webm"));
  await page
    .getByRole("textbox", { name: "磁力链接", exact: true })
    .fill(magnet);
  await page.getByRole("button", { name: "解析链接", exact: true }).click();
  await page
    .getByRole("link", { name: "播放 harbor.webm", exact: true })
    .waitFor();
  await page.getByRole("button", { name: "删除任务", exact: true }).click();
  await page.getByRole("dialog").getByRole("checkbox").check();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "删除任务", exact: true })
    .click();
  await page.waitForURL(base + "/");
  await assert.rejects(fs.access(path.join(dir, "downloads", id)), {
    code: "ENOENT",
  });
  await page.getByRole("button", { name: "退出登录" }).click();
  await page.waitForURL(base + "/login");
  const status = await page.evaluate(async () => {
    const response = await fetch("/api/tasks");
    return response.status;
  });
  assert.equal(status, 401);
}

/** Exercises the server download API before verifying its deletion policies. */
async function createServerDownload(page, base, magnet, id) {
  const route = base + "/api/tasks/" + id;
  assert.equal((await page.request.delete(route, { data: {} })).status(), 204);
  const created = await page.request.post(base + "/api/tasks", {
    data: { magnet, mode: "download" },
  });
  assert.equal(created.status(), 201);
  await waitForTask(page, base, id, (task) => task.status === "waiting");
  assert.equal(
    (
      await page.request.put(route + "/files", { data: { selected: [0] } })
    ).status(),
    200,
  );
  assert.equal(
    (await page.request.post(route + "/pause", { data: {} })).status(),
    200,
  );
  assert.equal(
    (await page.request.post(route + "/resume", { data: {} })).status(),
    200,
  );
  await waitForTask(
    page,
    base,
    id,
    (task) => task.status === "completed",
    30000,
  );
  await page.reload();
}
