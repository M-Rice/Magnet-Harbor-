#!/usr/bin/env bash
set -euo pipefail

image=$(node scripts/release-compose.mjs)
tag=${image##*:}
prefix=magnet-harbor-$tag
linux=incoming/magnet-harbor-Linux-$GITHUB_SHA
windows=incoming/magnet-harbor-Windows-$GITHUB_SHA
container=incoming/container-$GITHUB_SHA
notes="releases/$tag.md"
test -s "$notes"
test "$(gh api "repos/$GITHUB_REPOSITORY/commits/main" --jq .sha)" = "$GITHUB_SHA"
for dir in "$linux" "$windows" "$container"; do
  (cd "$dir" && sha256sum -c SHA256SUMS)
done
cmp compose.release.yaml "$container/compose.yaml"
gzip -dc "$linux/source.tar.gz" > "$RUNNER_TEMP/source.tar"
test "$(git get-tar-commit-id < "$RUNNER_TEMP/source.tar")" = "$GITHUB_SHA"
unzip -tq "$windows/windows-amd64.zip"
mkdir release
cp "$linux/source.tar.gz" "release/$prefix-source.tar.gz"
cp "$linux/linux-amd64.tar.gz" "release/$prefix-linux-amd64.tar.gz"
cp "$windows/windows-amd64.zip" "release/$prefix-windows-amd64.zip"
cp "$container/docker-linux-amd64.tar.gz" "release/$prefix-docker-linux-amd64.tar.gz"
cp compose.release.yaml release/compose.yaml
cp .env.example release/env.example
(cd release && sha256sum * > SHA256SUMS)

if gh release view "$tag" >/dev/null 2>&1; then
  test "$(gh api "repos/$GITHUB_REPOSITORY/commits/$tag" --jq .sha)" = "$GITHUB_SHA"
  gh release download "$tag" -p SHA256SUMS -D "$RUNNER_TEMP"
  cmp release/SHA256SUMS "$RUNNER_TEMP/SHA256SUMS"
  exit 0
fi
cat "$notes" > "$RUNNER_TEMP/release.md"
printf '\n\n对应提交：`%s`\n' "$GITHUB_SHA" >> "$RUNNER_TEMP/release.md"
gh release create "$tag" release/* --target "$GITHUB_SHA" --title "Magnet Harbor $tag · 磁力港" \
  --notes-file "$RUNNER_TEMP/release.md" --latest
