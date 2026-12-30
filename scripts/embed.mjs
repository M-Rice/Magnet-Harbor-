import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const target = path.join(root, "server", "web", "dist");
const parent = await fs.realpath(path.dirname(target));
if (path.relative(await fs.realpath(root), parent) !== path.join("server", "web"))
  throw new Error("Unsafe output path");
await fs.access(path.join(root, "web", "dist", "index.html"));
await fs.rm(target, { recursive: true, force: true });
await fs.cp(path.join(root, "web", "dist"), target, { recursive: true });
