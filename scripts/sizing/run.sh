#!/bin/bash
# 架空データ専用。外部ポート、既存のDB、ネットワーク接続は使わない。
set -euo pipefail
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix://*) ;;
  *) echo "ローカルのDockerが必要です" >&2; exit 1 ;;
esac
arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
CADDY_ARCH=$(docker image inspect caddy:2 --format '{{.Architecture}}')
export CADDY_ARCH
docker image inspect caddy:2 --format 'Caddy: {{.Architecture}} {{.Id}}'
docker image inspect postgres:16-alpine --format 'PostgreSQL: {{.Architecture}} {{.Id}}'
work=$(mktemp -d)
export SIZING_BIN="$work/demo"
project="kavalan-sizing-$(basename "$work" | tr -dc 'a-z0-9' | tail -c 10)-$$"
compose() { docker compose -p "$project" -f scripts/sizing/compose.yaml "$@"; }
cleanup() {
  compose down -v --timeout 5
  if [ -n "$(docker ps -aq --filter "label=com.docker.compose.project=$project")" ]; then
    compose down -v --timeout 5
  fi
  unlink "$SIZING_BIN" || true
  rmdir "$work"
}
trap cleanup EXIT
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -o "$SIZING_BIN" ./cmd/demo
compose up --wait --wait-timeout 65
compose exec -T db sh -eu <<'TEST'
export PGUSER=postgres
psql -v ON_ERROR_STOP=1 -c "create table sample as select n, repeat(md5(n::text),8) as payload from generate_series(1,100000) n"
psql -Atc "select pg_total_relation_size('sample') as bytes"
TEST
memory() {
  for service in db api proxy; do
    echo "$1 $service"
    compose exec -T "$service" sh -ec 'cd /sys/fs/cgroup; cat memory.current memory.peak; grep "^oom_kill " memory.events; grep -qx "oom_kill 0" memory.events'
  done
}
memory initial
compose exec -T db sh -eu <<'TEST'
export PGUSER=postgres
query() {
  wget -q -T 8 -O - --header='Origin: http://127.0.0.1:18471' --header='Content-Type: application/json' --post-data='{"Question":"4月14日まで、4月5日に旅行費5万円なら？"}' http://127.0.0.1:8080/v1/consult/chat | grep -q '"ExpensePlans"'
}
query
load_api() {
  for i in $(seq 1 200); do query || exit 1; done
}
load_api &
a=$!
load_api &
b=$!
pg_dump -Fc postgres -f /tmp/sizing.dump
wc -c /tmp/sizing.dump
wait "$a"
wait "$b"
echo 'requests=400'
TEST
memory backup
compose exec -T db sh -eu <<'TEST'
export PGUSER=postgres
createdb restored
pg_restore --exit-on-error -d restored /tmp/sizing.dump
for db in postgres restored; do
  psql -At -v ON_ERROR_STOP=1 -d "$db" -c "select count(*),md5(string_agg(md5(n::text||':'||payload),'' order by n)) from sample" > "/tmp/$db.result"
done
grep -q '^100000|' /tmp/postgres.result
cmp /tmp/postgres.result /tmp/restored.result
cat /tmp/restored.result
TEST
memory final
