#!/usr/bin/env bash
# Disposable Linux lab only. No host ports, external network or existing data.
set -euo pipefail
umask 077
here=$(cd "$(dirname "$0")" && pwd)
good=${1:?Pass a locally available image tag or registry digest}
mode=${2:-rollback}
[[ $mode == smoke || $mode == rollback ]]
[[ $(id -u) != 0 ]] || { echo 'Use a non-root user with Docker access' >&2; exit 1; }
good_id=$(docker image inspect "$good" --format '{{.Id}}')
lab=$(mktemp -d -t aibot-XXXXXXXXXXXX)
project=$(basename "$lab" | tr '[:upper:]' '[:lower:]')
[[ $project =~ ^aibot-[a-z0-9]{12}$ ]]
bad="$project:unhealthy"
export AIBOT_IMAGE="$good" AIBOT_STATE="$lab/state"
AIBOT_UID=$(id -u)
AIBOT_GID=$(id -g)
export AIBOT_UID AIBOT_GID
compose() {
  docker compose --project-name "$project" --env-file /dev/null -f "$here/compose.yaml" "$@"
}
cleanup() {
  local status=$?
  trap - EXIT
  if ((status != 0)); then
    compose ps --all || true
    compose logs --tail 80 bot | grep -Ei 'panic:|fatal|error|failed|denied|not found|no such|\.go:[0-9]+|失败' || true
  fi
  compose down --timeout 15 || status=1
  if [[ $mode == rollback ]]; then
    docker image rm "$bad" "$project:base" >/dev/null 2>&1 || true
  fi
  rm -rf -- "$lab"
  exit "$status"
}
trap cleanup EXIT
mkdir -p "$AIBOT_STATE/.local"
cp "$here/lab.json" "$AIBOT_STATE/.local/config.json"
if [[ $# -ge 3 ]]; then
  mkdir "$AIBOT_STATE/data"
  while read -r _ file; do
    install -Dm600 "$3/$file" "$AIBOT_STATE/data/$file"
  done < "$here/assets.sha256"
else
  bash "$here/assets.sh" "$AIBOT_STATE/data"
fi
(cd "$AIBOT_STATE/data" && sha256sum --check --strict "$here/assets.sha256")
echo 'snapshot-original' > "$AIBOT_STATE/marker"

check_good() {
  local id
  id=$(compose ps -q bot)
  [[ $(docker inspect --format '{{.Image}} {{.State.Health.Status}} {{.HostConfig.NetworkMode}}' "$id") == "$good_id healthy none" ]]
  [[ $(cat "$AIBOT_STATE/marker") == snapshot-original ]]
  cmp "$here/lab.json" "$AIBOT_STATE/.local/config.json"
  timeout 25s docker compose --project-name "$project" --env-file /dev/null -f "$here/compose.yaml" \
    exec -T bot node --input-type=module < "$here/probe.mjs"
  echo "PASS healthy container $id from $good_id"
}

compose config --quiet
compose up -d --wait --wait-timeout 90
check_good
if [[ $mode == smoke ]]; then exit 0; fi

# Inject a separate local-only image with a running process but no HTTP service.
# It modifies a sentinel to prove the rollback restores state as well as the image.
docker image tag "$good_id" "$project:base"
docker build --network=none --pull=false --build-arg "BASE=$project:base" -t "$bad" - <<'EOF'
ARG BASE
FROM ${BASE}
ENTRYPOINT ["/bin/sh","-ec","echo snapshot-broken > marker; exec sleep 180"]
EOF
compose stop bot
cp -a "$AIBOT_STATE" "$lab/snapshot"
export AIBOT_IMAGE="$bad"
if compose up -d --wait --wait-timeout 60; then
  echo 'FAIL an unhealthy release was accepted' >&2
  exit 1
fi
failed=$(compose ps --all -q bot)
[[ $(docker inspect --format '{{.State.Health.Status}}' "$failed") == unhealthy ]]
[[ $(cat "$AIBOT_STATE/marker") == snapshot-broken ]]
echo 'PASS the health gate rejected a running but unresponsive release'

compose down
mv "$AIBOT_STATE" "$lab/rejected"
cp -a "$lab/snapshot" "$AIBOT_STATE"
diff -qr "$lab/snapshot" "$AIBOT_STATE"
export AIBOT_IMAGE="$good"
compose up -d --wait --wait-timeout 90
check_good
echo "PASS rollback restored the stopped snapshot and the original image: $good"
