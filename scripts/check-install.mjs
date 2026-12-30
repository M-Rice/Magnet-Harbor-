import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
import fs from "node:fs/promises";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(import.meta.dirname, "..");
const prebuilt = process.argv.includes("--prebuilt");
const docker = prebuilt || process.argv.includes("--compose");
const composeFile = prebuilt ? "compose.release.yaml" : "compose.yaml";
const binary = path.join(root, "dist", process.platform === "win32" ? "magnet-player.exe" : "magnet-player");
const port = await freePort();
const base = `http://127.0.0.1:${port}`;
// Synchronous Compose restarts can leave stale sockets in the Node HTTP pool.
const headersForService = { Connection: "close" };
const password = randomBytes(24).toString("hex");
const project = "harbor-check-" + randomBytes(6).toString("hex");
const dir = await fs.mkdtemp(path.join(os.tmpdir(), project));
const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !/^(MP_|COMPOSE_|HARBOR_)/i.test(key)));
const dotEnv = path.join(dir, ".env");
let child;
let cookie;

async function freePort() {
  const server = net.createServer().listen(0, "127.0.0.1");
  await once(server, "listening");
  const { port } = server.address();
  server.close();
  await once(server, "close");
  return port;
}

function compose(args, input) {
  return execFileSync("docker", ["compose", "-f", composeFile, "--env-file", dotEnv, "-p", project, ...args], {
    cwd: root, env, input, encoding: "utf8", stdio: ["pipe", input ? "pipe" : "inherit", "inherit"],
  });
}

async function configure() {
  const input = password + "\n";
  if (docker) {
    await fs.writeFile(dotEnv, `HARBOR_PORT=${port}\nMP_BT_LISTEN_PORT=${await freePort()}\n`, { mode: 0o600 });
    compose(["config", "--quiet"]);
    if (!prebuilt) compose(["build"]);
    const hash = compose(["run", "--rm", "--no-deps", "-T", "harbor", "hash-password"], input).trim();
    assert.ok(/^\$2[aby]\$\d\d\$.{53}$/.test(hash));
    await fs.appendFile(dotEnv, `MP_AUTH_ADMIN_PASSWORD_HASH='${hash}'\n`);
    return;
  }
  await fs.copyFile(path.join(root, "dist/config.example.yaml"), path.join(dir, "config.yaml"));
  env.MP_SERVER_LISTEN = `127.0.0.1:${port}`;
  env.MP_BT_LISTEN_PORT = "0";
  env.MP_AUTH_ADMIN_PASSWORD_HASH = execFileSync(binary, ["hash-password"], {
    cwd: dir, env, input, encoding: "utf8", windowsHide: true,
  }).trim();
}

async function start() {
  if (docker) compose(["up", "--wait", "--wait-timeout", "90"]);
  else child = spawn(binary, [], { cwd: dir, env, windowsHide: true, stdio: ["ignore", "ignore", "inherit"] });
  for (let i = 0; i < 100; i++) {
    if (child && child.exitCode !== null) throw Error(`Service exited with ${child.exitCode}`);
    try {
      const page = await fetch(base, { headers: headersForService, signal: AbortSignal.timeout(3000) });
      assert.match(await page.text(), /id="root"/);
      return;
    } catch (error) {
      if (error.cause?.code !== "ECONNREFUSED") throw error;
      await delay(100);
    }
  }
  throw Error("Service did not become ready");
}

async function stop(final) {
  if (docker) compose(final ? ["down", "--volumes"] : ["down"]);
  else if (child && child.exitCode === null && child.signalCode === null) {
    const done = once(child, "exit");
    child.kill();
    await done;
  }
}

async function request(route, status, method = "GET", body, headers) {
  const response = await fetch(base + "/api/" + route, {
    method, body, signal: AbortSignal.timeout(10000),
    headers: { ...headersForService, "Content-Type": "application/json", Cookie: cookie ?? "", Origin: base, ...headers },
  });
  assert.equal(response.status, status, `${method} ${route}: ${response.status}`);
  return response;
}

async function login() {
  cookie = undefined;
  await (await request("library", 401)).arrayBuffer();
  const login = await request("auth/login", 200, "POST", JSON.stringify({ username: "admin", password }));
  cookie = login.headers.get("set-cookie").split(";")[0];
  await login.arrayBuffer();
  assert.ok(cookie.startsWith("mp_session="));
  return (await (await request("library", 200)).json()).videos;
}

async function check() {
  await configure();
  await start();
  assert.deepEqual(await login(), []);
  // This checks byte transport only. browser-smoke.mjs decodes a real WebM.
  const sample = randomBytes(65536);
  sample.write("ftyp", 4);
  const upload = await request("library/upload", 201, "POST", sample, {
    "Content-Type": "application/octet-stream", "X-Video-Name": "check.mp4",
  });
  const { id } = await upload.json();
  console.log("PASS: fresh installation, authentication and upload. Recreating service with retained data.");
  await stop(false);
  await start();
  assert.deepEqual((await login()).map((video) => video.id), [id]);
  console.log("PASS: uploaded media survived recreation and is visible after login.");
  const file = `tasks/${id}/files/0/`;
  const range = await request(file + "stream", 206, "GET", undefined, { Range: "bytes=100-999" });
  assert.equal(range.headers.get("content-range"), "bytes 100-999/65536");
  assert.deepEqual(Buffer.from(await range.arrayBuffer()), sample.subarray(100, 1000));
  const download = await request(file + "download", 200);
  assert.match(download.headers.get("content-disposition"), /^attachment/);
  assert.deepEqual(Buffer.from(await download.arrayBuffer()), sample);
  await request("library/" + id, 204, "DELETE");
  console.log("PASS: login, upload, restart, persistence, HTTP 206, download and deletion");
}

try {
  await check();
} finally {
  try {
    await stop(true);
  } finally {
    await fs.rm(dir, { recursive: true, force: true, maxRetries: 3 });
  }
}
