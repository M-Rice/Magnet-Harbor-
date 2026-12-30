#!/usr/bin/env sh
set -eu
project_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$project_root/web"
pnpm install --frozen-lockfile
pnpm build
node "$project_root/scripts/embed.mjs"
mkdir -p "$project_root/dist"
cd "$project_root/server"
CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o "$project_root/dist/magnet-player" ./cmd/server
cp "$project_root/server/config.example.yaml" "$project_root/dist/config.example.yaml"
node "$project_root/scripts/licenses.mjs"
for doc in LICENSE THIRD_PARTY_NOTICES.md README.md; do
  cp "$project_root/$doc" "$project_root/dist/"
done
