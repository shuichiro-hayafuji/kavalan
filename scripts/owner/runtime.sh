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
    python3 -B scripts/owner/release.py record "$root"
    ;;
  up|down|status|health|retention|drill|stage|select) ;;
  *) exit 2 ;;
esac
project=$(cat "$root/project")
[[ "$project" =~ ^kavalan-runtime-[0-9a-f-]{36}$ ]] || exit 1
case "$action" in
  up|down|select|stage|drill)
    mkdir "$root/operation" || { echo '別の操作が進行中です' >&2; exit 1; }
    trap 'rmdir "$root/operation"' EXIT ;;
esac
export OWNER_STATE="$root"
release_dir() {
  if [[ $1 = initial ]]; then
    echo "$root"
  else
    [[ $1 =~ ^build-[0-9a-f-]{36}$ && -d "$root/$1" && ! -L "$root/$1" ]] || return 1
    echo "$root/$1"
  fi
}
active=initial
if [[ -e "$root/active" ]]; then active=$(cat "$root/active"); fi
# 成果物が欠けていても既存コンテナの停止・状態確認は可能にする。
case "$action" in
  down|status|health) ;;
  *) OWNER_BUILD=$(release_dir "$active") ;;
esac
case "$action" in
  drill) python3 -B scripts/owner/release.py restore-only "$OWNER_BUILD" ;;
  init|up) python3 -B scripts/owner/release.py verify "$OWNER_BUILD" ;;
esac
compose() { docker compose -p "$project" -f scripts/owner/runtime.yaml "$@"; }
case "$action" in
  stage)
    id="build-$(uuidgen | tr A-Z a-z)"
    mkdir "$root/$id"
    (umask 022; OWNER_BUILD="$root/$id" bash scripts/owner/build.sh)
    python3 -B scripts/owner/release.py record "$root/$id"
    python3 -B scripts/owner/release.py verify "$root/$id"
    echo "$id"
    exit ;;
  select)
    [[ $# = 2 ]] || exit 2
    candidate=$(release_dir "$2")
    containers=$(compose ps -aq)
    [[ -z "$containers" ]] || { echo "先にdownで停止してください" >&2; exit 1; }
    python3 -B scripts/owner/release.py compatible "$OWNER_BUILD" "$candidate"
    echo "$2" >"$root/operation/active"
    mv "$root/operation/active" "$root/active"
    echo "切り替え前 $active 切り替え後 $2"
    exit ;;
  down) compose down --timeout 12; exit ;;
  status) echo "選択中 $active"; compose ps; exit ;;
  drill)
    # 復元元の取り違えと、存在しないボリュームの自動作成を防ぐ。
    shift
    if [[ ${1:-} = --at ]]; then
      [[ $# = 3 && "$2" =~ ^[a-f0-9]{64}$ && -n "$3" ]] || exit 2
      set -- restore-at "$2" "$3"
    else
      [[ $# = 0 || ( $# = 1 && "$1" =~ ^[a-f0-9]{64}$ ) ]] || exit 2
      set -- restore "$@"
    fi
    for name in archive witness; do
      test "$(docker volume inspect -f '{{index .Labels "com.docker.compose.project"}}' "${project}_$name")" = "$project"
    done
    test -x "$OWNER_BUILD/pgbackup"
    docker run --rm --pull never --network none --label kavalan.drill="$project" \
      --mount "type=volume,src=${project}_archive,dst=/archive,readonly,volume-nocopy" \
      --mount "type=volume,src=${project}_witness,dst=/witness,readonly,volume-nocopy" \
      --mount "type=bind,src=$OWNER_BUILD/pgbackup,dst=/pgbackup,readonly" \
      --mount "type=bind,src=$PWD/scripts/owner/roles.sql,dst=/roles.sql,readonly" \
      --entrypoint sh postgres:16-alpine -ec '
        # DBは使い捨ての匿名ボリュームだけに作る。退避先はdaemonで読み取る。
        chown postgres:postgres "$PGDATA" /var/run/postgresql
        su-exec postgres initdb -D "$PGDATA" -U postgres --auth-local=peer --auth-host=reject >/dev/null
        printf "%s\n" "local all postgres peer map=drill" >"$PGDATA/pg_hba.conf"
        printf "%s\n" "drill postgres postgres" "drill daemon postgres" >"$PGDATA/pg_ident.conf"
        su-exec postgres pg_ctl -D "$PGDATA" -l "$PGDATA/log" -o "-c listen_addresses= -c unix_socket_directories=/var/run/postgresql" -w start
        su-exec postgres psql -X -v ON_ERROR_STOP=1 -d postgres -f /roles.sql
        su-exec daemon /pgbackup "$@"
        su-exec postgres pg_ctl -D "$PGDATA" -m fast -w stop
      ' drill "$@"
    exit ;;
  retention)
    [[ $# = 1 ]] || exit 2
    compose exec -T backup /pgbackup retention-owner
    exit ;;
  health)
    [[ $# = 1 || ( $# = 2 && "${2:-}" = --week ) ]] || exit 2
    failed=0
    if [[ $# = 2 ]]; then
      compose exec -T backup /pgbackup inspect-week || failed=1
    fi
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
