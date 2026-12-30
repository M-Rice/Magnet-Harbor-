import { readFile, writeFile } from "node:fs/promises";

const version = JSON.parse(await readFile(new URL("../web/package.json", import.meta.url))).version;
if (!/^\d+\.\d+\.\d+$/.test(version)) throw Error("Expected a stable release version");
const source = await readFile(new URL("../compose.yaml", import.meta.url), "utf8");
const image = `ghcr.io/m-rice/magnet-harbor:v${version}`;
const config = source.replace(/^    build: \.$/m, `    image: ${image}`);
if (config === source || /^\s*build:/m.test(config)) throw Error("Unexpected Compose build configuration");
await writeFile(new URL("../compose.release.yaml", import.meta.url), config);
console.log(image);
