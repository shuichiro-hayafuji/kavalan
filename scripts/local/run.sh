#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix://*) ;;
  *) echo "ローカルのDockerが必要です" >&2; exit 1 ;;
esac
export LOCAL_BUILD="${LOCAL_BUILD:-$PWD/.local-stack}"
export CADDY_ARCH="$(docker image inspect caddy:2 --format '{{.Architecture}}')"
project="${LOCAL_PROJECT:-kavalan-local}"
compose() { docker compose -p "$project" -f scripts/local/compose.yaml "$@"; }
case "${1:-up}" in
  down) compose down; exit ;;
  restart) compose restart api ;;
  up)
    arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
    mkdir -p "$LOCAL_BUILD/web"
    GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -tags localstack -o "$LOCAL_BUILD/api" ./cmd/demo
    npm --prefix web run build
    cp web/index.html web/app-icon.svg web/dist/app.{js,css} "$LOCAL_BUILD/web/"
    compose up --pull never --wait --wait-timeout 80 --force-recreate
    ;;
  *) exit 2 ;;
esac
for attempt in {1..45}; do
  if compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt > "$LOCAL_BUILD/root.crt" 2>/dev/null &&
     curl --max-time 3 --noproxy '*' -fsS --cacert "$LOCAL_BUILD/root.crt" https://127.0.0.1:19443/v1/setup 2>/dev/null | grep -q '"Ready":true'; then
    echo "https://127.0.0.1:19443"
    exit 0
  fi
  sleep 1
done
echo "統合環境の起動を確認できません" >&2
exit 1
