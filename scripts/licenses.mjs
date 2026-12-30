import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";

const notices = new Map();
const root = path.resolve(import.meta.dirname, "..");
const server = path.join(root, "server");

function collect(name, dir) {
  const files = fs.readdirSync(dir, { withFileTypes: true })
    .filter((f) => f.isFile() && /^(licen[sc]e|copying|notice)(?:[.-].*)?$/i.test(f.name))
    .map((f) => f.name).sort();
  if (!files.length) throw Error(`Missing license: ${name}`);
  const body = files.map((file) => fs.readFileSync(path.join(dir, file), "utf8")).join("\n");
  notices.set(name, body.replaceAll("\r\n", "\n"));
}

function frontend(dir) {
  const pkg = JSON.parse(fs.readFileSync(path.join(dir, "package.json"), "utf8"));
  const name = `${pkg.name}@${pkg.version}`;
  if (notices.has(name)) return;
  if (dir !== path.join(root, "web")) collect(name, dir);
  for (const dep of Object.keys(pkg.dependencies ?? {})) {
    let base = dir;
    while (!fs.existsSync(path.join(base, "node_modules", dep, "package.json"))) {
      if (base === root || base === path.dirname(base)) throw Error(`Missing dependency: ${dep}`);
      base = path.dirname(base);
    }
    frontend(fs.realpathSync(path.join(base, "node_modules", dep)));
  }
}

function backend() {
  const go = (...args) => execFileSync("go", args, {
    cwd: server, encoding: "utf8", env: { ...process.env, CGO_ENABLED: "0" },
  }).trim();
  collect(go("env", "GOVERSION"), go("env", "GOROOT"));
  const format = "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}@{{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}";
  const modules = go("list", "-deps", "-f", format, "./cmd/server");
  for (const entry of new Set(modules.split(/\r?\n/).filter(Boolean))) {
    const [name, dir] = entry.split("|");
    collect(name, dir);
  }
}

const part = process.argv[2] ?? "all";
if (part === "web" || part === "all") frontend(path.join(root, "web"));
if (part === "server" || part === "all") backend();
if (!notices.size) throw Error("No dependencies found");
const output = path.join(root, "dist");
fs.mkdirSync(output, { recursive: true });
const text = [...notices.keys()].sort().map((name) => `=== ${name} ===\n\n${notices.get(name)}\n`).join("\n");
fs.writeFileSync(path.join(output, `licenses-${part}.txt`), text);
console.log(`Collected ${notices.size} third-party notices (${part}).`);
