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
  down) compose --profile restore down; exit ;;
  restart) compose restart api ;;
  up)
    arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
    mkdir -p "$LOCAL_BUILD/web"
    GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -tags localstack -o "$LOCAL_BUILD/api" ./cmd/demo
    GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -o "$LOCAL_BUILD/pgbackup" ./cmd/pgbackup
    npm --prefix web run build:owner-demo
    cp web/index.html web/app-icon.svg "$LOCAL_BUILD/web/"
    for ext in css js; do cp "web/dist/owner.$ext" "$LOCAL_BUILD/web/app.$ext"; done
    compose up --pull never --wait --wait-timeout 80 --force-recreate db api proxy
    ;;
  *) exit 2 ;;
esac
for attempt in {1..45}; do
  if compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt > "$LOCAL_BUILD/root.crt" 2>/dev/null &&
     curl --max-time 3 --noproxy '*' -fsS --cacert "$LOCAL_BUILD/root.crt" https://127.0.0.1:19443/v1/healthz -o /dev/null 2>/dev/null; then
    if [[ "${1:-up}" == up ]]; then
      compose up --pull never -d --no-deps --force-recreate backup
      for n in {1..45}; do
        if compose exec -T backup test -s /witness/private/latest; then break; fi
        sleep 1
      done
      compose exec -T backup test -s /witness/private/latest || exit 1
    fi
    echo "https://127.0.0.1:19443"
    exit 0
  fi
  sleep 1
done
echo "統合環境の起動を確認できません" >&2
exit 1
