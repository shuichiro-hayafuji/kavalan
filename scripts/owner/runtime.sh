#!/bin/bash
# ローカル検証用。外部通信、実データ、実際のGoogle認証は使わない。
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix://*) ;;
  *) exit 1 ;;
esac
export CADDY_ARCH="$(docker image inspect caddy:2 --format '{{.Architecture}}')"
export OWNER_BUILD="${KAVALAN_RUNTIME_DIR:-$PWD/.owner-local}"
root=$OWNER_BUILD
[[ "$root" = /* && ! -L "$root" ]] || exit 1
action=${1:-status}
case "$action" in
  init)
    mkdir "$root"
    echo "kavalan-runtime-$(uuidgen | tr A-Z a-z)" >"$root/project"
    openssl rand -hex 32 > "$root/password"
    echo '{"Host":"owner.example.invalid","Subject":"only-fixture","WebClient":"123-web.apps.googleusercontent.com","IOSClient":"123-ios.apps.googleusercontent.com"}' >"$root/owner.json"
    (umask 022; bash scripts/owner/build.sh)
    ;;
  up|down|status|health) ;;
  *) exit 2 ;;
esac
project=$(cat "$root/project")
[[ "$project" =~ ^kavalan-runtime-[0-9a-f-]{36}$ ]] || exit 1
compose() { docker compose -p "$project" -f scripts/owner/runtime.yaml "$@"; }
case "$action" in
  down) compose down --timeout 12; exit ;;
  status) compose ps; exit ;;
  health)
    failed=0
    compose exec -T backup /pgbackup inspect-owner || failed=1
    compose exec -T db df -Pk /var/lib/postgresql/data | awk '
      NR==2 && $4 ~ /^[0-9]+$/ {seen=1; if ($4<1048576) {print "DB空き容量不足";exit 1} print "DB空き容量正常"}
      END {if (!seen) {print "DB容量不明";exit 1}}' || failed=1
    exit "$failed" ;;
esac
owner=$(shasum -a 256 "$root/owner.json" | cut -d' ' -f1)
if [[ "$action" = up ]]; then
  test "$owner" = "$(cat "$root/owner.sha256")" || { echo "本人設定が異なります" >&2; exit 1; }
  for name in pgdata archive witness tls; do
    docker volume inspect "${project}_$name" >/dev/null
  done
fi
compose up --pull never -d --wait --wait-timeout 90 db
dbid=$(compose exec -T -u postgres db psql -XAt -v ON_ERROR_STOP=1 -U postgres -d kavalan -c 'SELECT system_identifier FROM pg_control_system()')
[[ "$dbid" =~ ^[0-9]+$ ]] || exit 1
if [[ "$action" = init ]]; then
  echo "$dbid" >"$root/dbid"
  echo "$owner" >"$root/owner.sha256"
else
  test "$dbid" = "$(cat "$root/dbid")" || { echo "DBの識別子が異なります" >&2; exit 1; }
fi
if [[ "$action" = up && -n "$(compose ps -q api)" ]]; then echo "再起動前にdownで停止してください" >&2; exit 1; fi
compose run --rm --no-deps prepare
compose exec -T -u postgres db /pgmigrate
compose exec -T -u postgres db psql -U postgres -d kavalan -v ON_ERROR_STOP=1 -c 'GRANT SELECT ON schema_migrations,owners,records,record_photos,consultations TO archivist'
compose up --pull never -d api proxy keys backup
for n in {1..35}; do
  if [[ "$action" = init ]]; then
    compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >"$root/root.crt" 2>/dev/null || true
  fi
  if curl --noproxy '*' --connect-to owner.example.invalid:443:127.0.0.1:19444 --max-time 3 --cacert "$root/root.crt" -fsS https://owner.example.invalid/v1/healthz -o /dev/null 2>/dev/null; then
    echo "本人用APIのローカル起動を確認しました"
    exit 0
  fi
  sleep 1
done
exit 1
