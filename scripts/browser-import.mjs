import fs from "node:fs/promises";
import path from "node:path";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { spawnSync } from "node:child_process";
import { recordFixture } from "./browser-fixture.mjs";
import { startHarness, login } from "./import-harness.mjs";
import {
  importFromHome,
  recoverMagnet,
  playImported,
} from "./browser-import-steps.mjs";
import { waitForTask } from "./browser-task.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const require = createRequire(path.join(root, "web", "package.json"));
const { chromium } = require("playwright");
const dir = path.join(root, ".test-browser", "import-" + Date.now());
const output = path.join(root, "verification");
await fs.mkdir(path.join(dir, "seed"), { recursive: true });
await fs.mkdir(output, { recursive: true });
const binary = path.join(dir, process.platform === "win32" ? "e2e.exe" : "e2e");
const build = spawnSync(
  "go",
  ["build", "-tags=e2e", "-o", binary, "./cmd/e2e"],
  {
    cwd: path.join(root, "server"),
    env: { ...process.env, CGO_ENABLED: "0" },
    encoding: "utf8",
    windowsHide: true,
  },
);
if (build.status !== 0) throw new Error(build.stderr || "Fixture build failed");
const browser = await chromium.launch({
  headless: true,
  executablePath: process.env.MP_BROWSER_EXECUTABLE || undefined,
});
let harness;
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 1000 },
    reducedMotion: "reduce",
  });
  const errors = [];
  let streams = 0;
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (request) => {
    if (/\/files\/\d+\/stream$/.test(new URL(request.url()).pathname))
      streams++;
  });
  const fixture = path.join(dir, "seed", "harbor.webm");
  await recordFixture(page, fixture);
  const singleDir = path.join(dir, "single");
  harness = await startHarness(binary, fixture, singleDir, true);
  await login(page, harness.base);
  const id = await importFromHome(page, harness, output);
  assert.equal(streams, 0);
  await recoverMagnet(page, harness, id, output);
  assert.equal(streams, 0);
  await harness.stop();
  harness = await startHarness(binary, fixture, singleDir, true);
  await login(page, harness.base);
  const restored = await waitForTask(
    page,
    harness.base,
    id,
    (task) => task.files.length === 1,
  );
  assert.equal(restored.peers, 0);
  assert.equal(restored.status, "waiting");
  await page.goto(harness.base + "/tasks/" + id);
  await page
    .getByRole("link", { name: "播放 harbor.webm", exact: true })
    .waitFor();
  assert.equal(streams, 0);
  await harness.stop();
  harness = await startHarness(binary, fixture, singleDir);
  await login(page, harness.base);
  await page.goto(harness.base + "/tasks/" + id);
  const singleMedia = await playImported(page, harness, id, output);
  await page.goto(harness.base);
  await harness.stop();
  const folder = path.join(dir, "seed", "series");
  await fs.mkdir(path.join(folder, "season-01"), { recursive: true });
  await fs.mkdir(path.join(folder, "season-02"), { recursive: true });
  await fs.copyFile(fixture, path.join(folder, "season-01", "episode-01.webm"));
  await fs.copyFile(fixture, path.join(folder, "season-02", "episode-02.webm"));
  harness = await startHarness(binary, folder, path.join(dir, "folder"));
  await login(page, harness.base);
  const before = streams;
  const folderId = await importFromHome(page, harness, output, true);
  assert.equal(streams, before);
  const folderMedia = await playImported(
    page,
    harness,
    folderId,
    output,
    "episode-02.webm",
  );
  assert.deepEqual(errors, []);
  const report = {
    passed: true,
    browser: browser.version(),
    singleMedia,
    folderMedia,
    checks: [
      "torrent-upload-single",
      "torrent-upload-folder",
      "failed-magnet-recovery",
      "wrong-hash-rejected",
      "offline-cache-after-restart",
      "no-media-before-click",
      "play-only-no-download",
      "seek",
      "375px-layout",
    ],
    consoleErrors: errors,
  };
  await fs.writeFile(
    path.join(output, "torrent-import-results.json"),
    JSON.stringify(report, null, 2),
  );
  console.log(JSON.stringify(report, null, 2));
} finally {
  await browser.close();
  if (harness) await harness.stop();
}
