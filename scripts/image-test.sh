#!/usr/bin/env bash
# Run a built image and check it: scripts/image-test.sh <image>
# It answers, it isn't root, and a restart keeps what's in the volume.
set -euo pipefail

image="${1:?image}"
name="spritewright-image-test-$$"
trap 'docker rm -f "$name" >/dev/null 2>&1; docker volume rm "$name" >/dev/null 2>&1 || true' EXIT

fail() { echo "FAIL  $*" >&2; docker logs "$name" >&2 || true; exit 1; }

start() {
  docker run -d --name "$name" --read-only -v "$name:/data" -p 127.0.0.1::3232 "$image" >/dev/null
  url="http://$(docker port "$name" 3232/tcp | head -1)"
  for _ in $(seq 50); do
    curl -fsS -o /dev/null "$url/healthz" 2>/dev/null && return
    sleep 0.2
  done
  fail "no healthy answer from $url"
}

start
[[ "$(curl -fsS "$url/")" == *"<script"* ]] || fail "the overlay page has no script: was the overlay built in?"
[[ "$(docker inspect -f '{{.Config.User}}' "$image")" =~ ^(65532|nonroot)$ ]] || fail "the image runs as root"
docker cp "$name:/data/spritewright.db" - >/dev/null || fail "no database in the volume"
echo "ok    healthy, not root, read-only apart from /data"

viewers='{"format":1,"viewers":[{"id":"twitch:image-test","color":"#ff0000","first_seen":"2026-01-01T00:00:00Z","last_seen":"2026-01-01T00:00:00Z"}]}'
# Something to lose, then a new container on the same volume.
docker exec -i "$name" /spritewright viewers import -db /data/spritewright.db <<<"$viewers" >/dev/null || fail "couldn't import a viewer"
SECONDS=0
docker stop "$name" >/dev/null
took=$SECONDS
((took < 5)) || fail "took ${took}s to stop"
docker rm "$name" >/dev/null
start
[[ "$(docker exec "$name" /spritewright viewers export -db /data/spritewright.db)" == *image-test* ]] || fail "a restart lost the saved viewer"
echo "ok    stopped in ${took}s, and a restart kept the saved viewer"
