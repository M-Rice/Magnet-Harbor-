import fs from "node:fs/promises";
import net from "node:net";
import path from "node:path";
import { spawn } from "node:child_process";

/** Starts one isolated real service and surfaces startup errors. */
export async function startHarness(binary, fixture, dir, noPeer = false) {
  await fs.mkdir(dir, { recursive: true });
  const port = await freePort();
  const base = "http://127.0.0.1:" + port;
  const args = [
    "-fixture",
    fixture,
    "-dir",
    dir,
    "-listen",
    "127.0.0.1:" + port,
  ];
  if (noPeer) args.push("-no-peer");
  const child = spawn(binary, args, {
    windowsHide: true,
    stdio: ["ignore", "pipe", "pipe"],
  });
  let logs = "";
  child.stdout.on("data", (chunk) => (logs += chunk));
  child.stderr.on("data", (chunk) => (logs += chunk));
  const stop = async () => {
    if (child.exitCode !== null) return;
    const stopped = new Promise((resolve) => child.once("exit", resolve));
    child.kill();
    await stopped;
  };
  try {
    await waitForServer(base, child, () => logs);
    const { magnet } = JSON.parse(
      await fs.readFile(path.join(dir, "fixture.json"), "utf8"),
    );
    return { base, magnet, torrent: path.join(dir, "fixture.torrent"), stop };
  } catch (error) {
    await stop();
    throw error;
  }
}

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address();
  await new Promise((resolve) => server.close(resolve));
  return port;
}

async function waitForServer(base, child, logs) {
  const deadline = Date.now() + 20000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error(logs());
    try {
      if ((await fetch(base + "/api/auth/me")).status === 401) return;
    } catch (error) {
      if (error.name !== "TypeError") throw error;
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error("Harness startup timed out: " + logs());
}

/** Logs into a newly started fixture origin. */
export async function login(page, base) {
  await page.goto(base);
  if ((await page.request.get(base + "/api/auth/me")).ok()) {
    await page.getByRole("heading", { name: "下载工作台." }).waitFor();
    return;
  }
  await page.getByLabel("管理员账号").fill("admin");
  await page.getByLabel("管理员密码").fill("browser-fixture-only");
  await page.getByRole("button", { name: "进入工作台" }).click();
  await page.getByRole("heading", { name: "下载工作台." }).waitFor();
}
