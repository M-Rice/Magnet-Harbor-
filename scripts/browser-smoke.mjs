import fs from "node:fs/promises";
import path from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { spawn, spawnSync } from "node:child_process";
import net from "node:net";
import assert from "node:assert/strict";
import { recordFixture } from "./browser-fixture.mjs";
import { verifyFolderPlayback } from "./browser-playback.mjs";
import {
  createTask,
  playTask,
  mobileView,
  deleteTask,
} from "./browser-steps.mjs";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const require = createRequire(path.join(root, "web", "package.json"));
const { chromium } = require("playwright");
const dir = path.join(root, ".test-browser", "run-" + Date.now());
const output = path.join(root, "verification");
await fs.mkdir(path.join(dir, "seed"), { recursive: true });
await fs.mkdir(output, { recursive: true });
const binary = path.join(dir, process.platform === "win32" ? "e2e.exe" : "e2e");
const built = spawnSync(
  "go",
  ["build", "-tags=e2e", "-o", binary, "./cmd/e2e"],
  {
    cwd: path.join(root, "server"),
    env: { ...process.env, CGO_ENABLED: "0" },
    encoding: "utf8",
    windowsHide: true,
  },
);
if (built.status !== 0) throw new Error(built.stderr || "e2e Go build failed");
const browser = await chromium.launch({
  headless: true,
  executablePath: process.env.MP_BROWSER_EXECUTABLE || undefined,
});
let child;
try {
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
    reducedMotion: "reduce",
  });
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const fixture = path.join(dir, "seed", "harbor.webm");
  await recordFixture(page, fixture);
  const port = await freePort();
  const base = "http://127.0.0.1:" + port;
  child = spawn(
    binary,
    ["-fixture", fixture, "-dir", dir, "-listen", "127.0.0.1:" + port],
    {
      cwd: path.join(root, "server"),
      windowsHide: true,
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  let logs = "";
  child.stdout.on("data", (chunk) => (logs += chunk));
  child.stderr.on("data", (chunk) => (logs += chunk));
  await waitForServer(base, child, () => logs);
  const { magnet } = JSON.parse(
    await fs.readFile(path.join(dir, "fixture.json"), "utf8"),
  );
  await createTask(page, base, magnet, output);
  const media = await playTask(page, output);
  await mobileView(context, base, output);
  await deleteTask(page, base, magnet, dir, output);
  const stopped = new Promise((resolve) => child.once("exit", resolve));
  child.kill();
  await stopped;
  const folder = path.join(dir, "seed", "series");
  await fs.mkdir(path.join(folder, "season-01"), { recursive: true });
  await fs.mkdir(path.join(folder, "season-02"), { recursive: true });
  await fs.copyFile(fixture, path.join(folder, "season-01", "episode-01.webm"));
  await fs.copyFile(fixture, path.join(folder, "season-02", "episode-02.webm"));
  const folderDir = path.join(dir, "folder-state");
  await fs.mkdir(folderDir, { recursive: true });
  const folderPort = await freePort();
  const folderBase = "http://127.0.0.1:" + folderPort;
  logs = "";
  child = spawn(
    binary,
    [
      "-fixture",
      folder,
      "-dir",
      folderDir,
      "-listen",
      "127.0.0.1:" + folderPort,
    ],
    {
      cwd: path.join(root, "server"),
      windowsHide: true,
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  child.stdout.on("data", (chunk) => (logs += chunk));
  child.stderr.on("data", (chunk) => (logs += chunk));
  await waitForServer(folderBase, child, () => logs);
  const folderFixture = JSON.parse(
    await fs.readFile(path.join(folderDir, "fixture.json"), "utf8"),
  );
  const folderMedia = await verifyFolderPlayback(
    page,
    folderBase,
    folderFixture.magnet,
    output,
  );
  const folderId = folderFixture.magnet.split(":").at(-1);
  await fs.access(path.join(folderDir, "data", "stream-cache", folderId));
  await assert.rejects(
    fs.access(path.join(folderDir, "downloads", folderId)),
    { code: "ENOENT" },
  );
  assert.deepEqual(errors, []);
  const report = {
    passed: true,
    browser: browser.version(),
    media,
    folderMedia,
    checks: [
      "login",
      "invalid-magnet",
      "metadata",
      "single-video-click-to-play",
      "no-player-before-click",
      "folder-video-picker",
      "browser-file-download",
      "play-only-no-download",
      "pause-resume",
      "playback-seek",
      "375px-layout",
      "landscape-layout",
      "search",
      "keep-files-delete",
      "permanent-delete",
      "logout",
    ],
    consoleErrors: errors,
  };
  await fs.writeFile(
    path.join(output, "browser-results.json"),
    JSON.stringify(report, null, 2),
  );
  console.log(JSON.stringify(report, null, 2));
} finally {
  await browser.close();
  if (child && child.exitCode === null) {
    child.kill();
    await new Promise((resolve) => child.once("exit", resolve));
  }
}

/** Selects an unused loopback port for the isolated harness. */
async function freePort() {
  const server = net.createServer();
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address();
  await new Promise((resolve) => server.close(resolve));
  return port;
}
/** Waits for startup while surfacing crashes and keeping a fixed timeout. */
async function waitForServer(base, child, logs) {
  const deadline = Date.now() + 20000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error(logs());
    try {
      const result = await fetch(base + "/api/auth/me");
      if (result.status === 401) return;
    } catch (error) {
      if (error.name !== "TypeError") throw error;
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error("Local server startup timed out: " + logs());
}
