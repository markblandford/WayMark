#!/usr/bin/env bash
# Builds WayMark's Docker image from this repository, for compose.yaml
# (docs/deploy.md). Run it from anywhere:
#   /path/to/waymark/deploy/build-image.sh
# It tags the image twice:
#   waymark:local      what compose.yaml runs
#   waymark:<commit>   the same image, kept for rolling back
#                      (docker tag waymark:<commit> waymark:local)
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo"

command -v docker >/dev/null || { echo "docker is not installed or not on PATH" >&2; exit 1; }

commit="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
if [ -n "$(git status --porcelain --untracked-files=no 2>/dev/null)" ]; then
  echo "note: the repository has uncommitted changes; they are included in the image" >&2
  commit="$commit-dirty"
fi

echo "building waymark:local from $repo (commit $commit)"
docker build \
  --label "org.opencontainers.image.revision=$commit" \
  -t waymark:local \
  -t "waymark:$commit" \
  .

echo
echo "built waymark:local (also tagged waymark:$commit)"
echo "next, in the folder with compose.yaml:  docker compose up -d"
