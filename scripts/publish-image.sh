#!/usr/bin/env bash
set -euo pipefail

image=$(node scripts/release-compose.mjs)
tag=${image##*:}
docker load -i "release/magnet-harbor-$tag-docker-linux-amd64.tar.gz"
original=$(docker image inspect --format '{{.Id}}' "$image")
test "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$image")" = "$GITHUB_SHA"
printf '%s' "$GH_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin
trap 'docker logout ghcr.io' EXIT
docker push --platform linux/amd64 "$image"
docker image rm "$image"
docker pull --platform linux/amd64 "$image"
test "$(docker image inspect --format '{{.Id}}' "$image")" = "$original"
node scripts/check-install.mjs --prebuilt
docker tag "$image" "${image%:*}:latest"
docker push --platform linux/amd64 "${image%:*}:latest"
