#!/bin/bash
# 指定した発行元の公開鍵だけを取得する。通常のローカル起動と必須検証は外部に接続しない。
set -euo pipefail
[[ $# = 1 ]] || exit 2
case "$1" in
  --google) source_name=google ;;
  --microsoft) source_name=microsoft ;;
  *) echo '公開鍵の取得先を --google または --microsoft で指定してください' >&2; exit 2 ;;
esac
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
[[ "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" = unix://* ]] || exit 1
image=postgres:16-alpine
arch=$(docker image inspect "$image" --format '{{.Architecture}}')
work=$(mktemp -d)
volume=
server=
project=
compose() {
  docker compose -p "$project" -f scripts/owner/runtime.yaml -f scripts/owner/google-keys.yaml "$@"
}
cleanup() {
  status=$?
  set +e
  if [[ -n "$project" ]]; then
    compose down -v --timeout 6 || status=1
  elif [[ -n "$server" ]]; then
    docker stop -t 5 "$server" >/dev/null || status=1
    docker rm -v "$server" >/dev/null || status=1
  fi
  if [[ -z "$project" && -n "$volume" ]]; then docker volume rm "$volume" >/dev/null || status=1; fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT
export GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off
go build -o "$work/verification" ./cmd/verification
go test -tags=keychecks -c -o "$work/reader" ./internal/identity
chmod 755 "$work/verification" "$work/reader"

if [[ "$source_name" = google ]]; then
  export OWNER_BUILD="$work" OWNER_STATE="$work" CADDY_ARCH="$arch"
  project="kavalan-google-$(uuidgen | tr A-Z a-z)"
  compose create --no-build --pull never keys
  volume="${project}_verification"
  [[ "$(docker volume inspect "$volume" --format '{{index .Labels "com.docker.compose.project"}}')" = "$project" ]]
else
  volume=$(docker volume create)
fi
docker run --pull never --rm --network none -v "$volume:/run/verification" --entrypoint sh "$image" \
  -ec 'chmod 0700 /run/verification; chown 65534:65534 /run/verification'
opts=(--pull never --read-only --cap-drop ALL --user 65534:65534)
if [[ -n "$project" ]]; then
  compose start keys
  server=$(compose ps -q keys)
  [[ "$(docker inspect "$server" --format '{{json .Args}}')" = '["--google-only"]' ]]
else
  server=$(docker run "${opts[@]}" --detach -v "$volume:/run/verification" \
  -v "$work/verification:/verification:ro" --entrypoint /verification "$image")
fi
for n in {1..30}; do
  if docker exec "$server" test -S /run/verification/keys.sock; then break; fi
  sleep 0.2
done
docker run "${opts[@]}" --network none --rm -v "$volume:/run/verification:ro" \
  -v "$work/reader:/reader:ro" -e "OWNER_KEY_SOURCE=$source_name" --entrypoint /reader "$image" \
  -test.v -test.run '^TestPublicKeyDelivery$' -test.timeout=12s | tee "$work/result"
grep -q '^--- PASS: TestPublicKeyDelivery ' "$work/result"
