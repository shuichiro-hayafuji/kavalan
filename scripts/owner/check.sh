#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix://*) ;;
  *) exit 1 ;;
esac
python3 -c 'import socket; socket.socket().bind(("127.0.0.1",19444))'
export CADDY_ARCH="$(docker image inspect caddy:2 --format '{{.Architecture}}')"
arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
project="kavalan-owner-$(uuidgen | tr A-Z a-z)"
tmp=$(mktemp -d)
export OWNER_BUILD="$tmp"
compose() { docker compose -p "$project" -f scripts/owner/compose.yaml "$@"; }
cleanup() {
  status=$?
  set +e
  if ((status)); then compose logs --tail=8 api db; fi
  compose down -v --timeout 6 || status=1
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
openssl rand -hex 32 > "$tmp/password"
echo '{"Host":"owner.example.invalid","Subject":"only-fixture","WebClient":"123-web.apps.googleusercontent.com","IOSClient":"123-ios.apps.googleusercontent.com"}' > "$tmp/fixture"
for cmd in kavalan pgmigrate; do
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -o "$tmp/$cmd" "./cmd/$cmd"
done
mv "$tmp/kavalan" "$tmp/api"
npm --prefix web run build:owner
mkdir "$tmp/web"
cp web/dist/private/{index.html,app.js,app.css,login.html,login.js,login.css,app-icon.svg} "$tmp/web/"
compose up --pull never -d --wait --wait-timeout 90 db
compose run --rm --no-deps prepare
for n in 1 2; do compose exec -T -u postgres db /pgmigrate; done
compose up --pull never -d api proxy
for service in api db; do
  test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q "$service")")" = none
done
compose exec -T api psql -U kavalan -d kavalan -Atc "SELECT current_user" | grep -qx kavalan
denied() {
  if compose exec -T api psql -v ON_ERROR_STOP=1 -U "$1" -d kavalan -c "$2" >"$tmp/deny" 2>&1; then exit 1; fi
  grep -Eq 'Peer authentication failed|permission denied' "$tmp/deny"
}
denied postgres 'SELECT current_user'
denied kavalan 'CREATE TABLE unexpected (id int)'
denied kavalan 'DELETE FROM records WHERE false'
denied kavalan 'UPDATE owners SET id=id WHERE false'
denied kavalan 'UPDATE schema_migrations SET digest=digest WHERE false'
base=https://owner.example.invalid
request() {
  curl --noproxy '*' --max-time 5 --connect-to owner.example.invalid:443:127.0.0.1:19444 --cacert "$tmp/root.crt" -sS -o "$tmp/body" -D "$tmp/head" -w '%{http_code}' "$@"
}
ready() {
  for n in {1..35}; do
    if compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >"$tmp/root.crt" 2>/dev/null &&
      [[ "$(request "$base/v1/healthz")" == 204 ]]; then return; fi
    sleep 1
  done
  exit 1
}
ready
test "$(request "$base/")" = 200
cmp "$tmp/body" "$tmp/web/index.html"
grep -iq "^content-security-policy: default-src 'self'" "$tmp/head"
if grep -iq 'accounts.google.com' "$tmp/head"; then exit 1; fi
test "$(request "$base/login.html")" = 200
grep -iq '^cross-origin-opener-policy: same-origin-allow-popups' "$tmp/head"
grep -iq '^content-security-policy: .*accounts.google.com/gsi/client' "$tmp/head"
for file in login.js app.js login.css app.css; do
  test "$(request "$base/$file")" = 200
  cmp "$tmp/body" "$tmp/web/$file"
done
test "$(request "$base/owner.json")" = 404
test "$(request -H 'Host: other.example.invalid' "$base/v1/healthz")" != 204
request -H 'Host: other.example.invalid' -H 'X-Kavalan-Client: ios' -X POST "$base/v1/login/start" >/dev/null
if grep -iq 'set-cookie:' "$tmp/head" || grep -q Nonce "$tmp/body"; then exit 1; fi
auth() { request -H "Origin: $base" -H 'X-Kavalan-Client: web' "$@"; }
for route in setup health cashflow day; do test "$(auth "$base/v1/$route")" = 401; done
test "$(auth -X POST "$base/v1/mock-account")" = 401
test "$(request -X POST -H 'Origin: https://other.example.invalid' -H 'X-Kavalan-Client: web' "$base/v1/login/start")" = 403
test "$(auth -X POST -c "$tmp/cookies" "$base/v1/login/start")" = 200
grep -iq 'set-cookie: .*HttpOnly.*Secure.*SameSite=Strict' "$tmp/head"
python3 -c 'import json,sys; d=json.load(sys.stdin); assert sorted(d)==["Nonce","WebClient"] and len(d["Nonce"])==43 and d["WebClient"]=="123-web.apps.googleusercontent.com"' <"$tmp/body"
compose restart api
ready
test "$(auth -b "$tmp/cookies" -H 'Content-Type: application/json' -d '"expired"' "$base/v1/login/finish")" = 401
test "$(auth -X POST "$base/v1/login/start")" = 200
echo "Owner TLS, DB permissions, login boundary and restart OK"
