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
export OWNER_STATE="$tmp"
configs=(-f scripts/owner/compose.yaml)
compose() { docker compose -p "$project" "${configs[@]}" "$@"; }
cleanup() {
  status=$?
  set +e
  if ((status)); then compose logs --tail=8 api db drill backup keys; fi
  compose down -v --timeout 6 || status=1
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
openssl rand -hex 32 > "$tmp/password"
echo '{"Host":"owner.example.invalid","Subject":"only-fixture","WebClient":"123-web.apps.googleusercontent.com","IOSClient":"123-ios.apps.googleusercontent.com"}' > "$tmp/owner.json"
seed=/fixture.test
if [[ $# = 1 && $1 = --compare ]]; then
  # M105の実装を固定し、試験だけは現行版と同じものを使う。
  previous_revision=2f20a5e1aab4f66c3705f9946ca010f313de928c
  git cat-file -e "$previous_revision^{commit}"
  mkdir "$tmp/previous"
  git archive "$previous_revision" go.mod go.sum consult forecast internal | tar -xf - -C "$tmp/previous"
  diff -r "$tmp/previous/internal/postgres/migrations" internal/postgres/migrations
  cp internal/postgres/owner_restore_test.go "$tmp/previous/internal/postgres/"
  (cd "$tmp/previous"; GOWORK=off GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go test -buildvcs=false -mod=readonly -c -tags=ownerchecks,postgreschecks -o "$tmp/previous.test" ./internal/postgres)
  cat >"$tmp/compare.yaml" <<'YAML'
services:
  db:
    volumes:
      - "${OWNER_BUILD:?}/previous.test:/previous.test:ro"
  drill:
    volumes:
      - "${OWNER_BUILD:?}/previous.test:/previous.test:ro"
YAML
  configs+=(-f "$tmp/compare.yaml")
  seed=/previous.test
elif [[ $# = 1 && $1 = --capacity ]]; then
  photos=24
elif [[ $# = 1 && $1 = --bounded ]]; then
  photos=90
  configs+=(-f scripts/owner/bounded.yaml)
elif [[ $# != 0 ]]; then
  exit 2
fi
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go test -c -tags=ownerchecks,postgreschecks -o "$tmp/fixture.test" ./internal/postgres
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go test -c -tags=ownerchecks -o "$tmp/keys.test" ./internal/identity/keyfeed
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go test -c -tags=ownerchecks,postgreschecks -o "$tmp/weekly.test" ./cmd/kavalan
bash scripts/owner/build.sh
compose up --pull never -d --wait --wait-timeout 90 db
compose run --rm --no-deps prepare
for n in 1 2; do compose exec -T -u postgres db /pgmigrate; done
compose exec -T -u postgres db psql -v ON_ERROR_STOP=1 -d kavalan -c 'GRANT SELECT ON schema_migrations,owners,records,record_photos,consultations TO archivist'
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
# 最初のCAだけを信頼する。再起動後は取得し直さない。
read_ca() {
  for n in {1..35}; do
    if compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >"$tmp/root.crt" 2>/dev/null && [[ -s "$tmp/root.crt" ]]; then break; fi
    sleep 1
  done
  openssl x509 -in "$tmp/root.crt" -noout
}
read_ca
ready() {
  for n in {1..35}; do
    if [[ "$(request "$base/v1/healthz")" == 204 ]]; then return; fi
    sleep 1
  done
  exit 1
}
ready
test "$(request "$base/")" = 200
cmp "$tmp/body" "$tmp/web/index.html"
grep -iq "^content-security-policy: default-src 'self'" "$tmp/head"
if grep -iq 'accounts.google.com' "$tmp/head"; then exit 1; fi
test "$(request "$base/microsoft/callback")" = 200
cmp "$tmp/body" "$tmp/web/index.html"
grep -iq "^referrer-policy: no-referrer" "$tmp/head"
grep -iq "^cache-control: no-store" "$tmp/head"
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
# Caddyのコンテナを交換しても最初の信頼設定で両端末の認証を開始できる。
previous=$(compose ps -q proxy)
compose up --pull never -d --force-recreate --no-deps proxy
current=$(compose ps -q proxy)
test -n "$previous"
test -n "$current"
test "$previous" != "$current"
ready
compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt | cmp "$tmp/root.crt" -
tls_volume=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$(compose ps -q proxy)")
test -n "$tls_volume"
for service in api db; do
  docker inspect -f '{{range .Mounts}}{{println .Name}}{{end}}' "$(compose ps -q "$service")" >"$tmp/mounts"
  if grep -Fxq "$tls_volume" "$tmp/mounts"; then exit 1; fi
done
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=unrelated.invalid -keyout "$tmp/unrelated.key" -out "$tmp/unrelated.crt" 2>/dev/null
rc=0
curl --noproxy '*' --max-time 5 --connect-to owner.example.invalid:443:127.0.0.1:19444 --cacert "$tmp/unrelated.crt" -s -o /dev/null "$base/v1/healthz" || rc=$?
test "$rc" = 60
test "$(auth -X POST "$base/v1/login/start")" = 200
python3 -c 'import json,sys; d=json.load(sys.stdin); assert sorted(d)==["Nonce","WebClient"] and len(d["Nonce"])==43' <"$tmp/body"
test "$(request -H 'X-Kavalan-Client: ios' -X POST "$base/v1/login/start")" = 200
python3 -c 'import json,sys; d=json.load(sys.stdin); assert sorted(d)==["Nonce"] and len(d["Nonce"])==43' <"$tmp/body"
test "$(request -H 'Host: other.example.invalid' "$base/v1/healthz")" != 204
for client in web ios; do
  test "$(request -H "X-Kavalan-Client: $client" "$base/v1/day")" = 401
done
echo "Owner TLS, DB permissions, login boundary and restart OK"

compose exec -T api sh -ec 'test ! -e /archive && test ! -e /witness'
denied archivist 'SELECT current_user'
compose exec -T -u nobody db "$seed" -test.run '^TestSeedOwner$' -test.v | grep '^--- PASS: TestSeedOwner '
# この試験で起動したAPIだけを強制停止し、残ったソケットから復旧する。
test "$(auth -X POST -c "$tmp/attempt" "$base/v1/login/start")" = 200
compose kill -s SIGKILL api
compose exec -T proxy test -S /run/kavalan/api.sock
compose start api
ready
test "$(auth -b "$tmp/attempt" -H 'Content-Type: application/json' -d '"expired"' "$base/v1/login/finish")" = 401
test "$(compose exec -T api psql -U kavalan -d kavalan -Atc 'SELECT count(*) FROM record_photos')" = 1
echo "Owner API crash recovery OK"
compose up --pull never -d backup
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q backup)")" = none
ready_backup() {
  for n in {1..30}; do
    if compose exec -T backup test -s /witness/private/latest; then return; fi
    sleep 1
  done
  compose logs --tail=5 backup
  exit 1
}
ready_backup
for role in archivist postgres kavalan; do
  if compose exec -T backup psql -v ON_ERROR_STOP=1 -U "$role" -d kavalan -c 'DELETE FROM consultations WHERE false' >"$tmp/deny" 2>&1; then exit 1; fi
  grep -Eq 'Peer authentication failed|permission denied' "$tmp/deny"
done
compose exec -T backup cat /witness/private/latest >"$tmp/latest"
compose restart -t 3 backup
ready_backup
compose exec -T backup cat /witness/private/latest | cmp "$tmp/latest" -
compose exec -T backup psql -U archivist -d kavalan -Atc "SELECT count(*) FROM record_photos" | grep -qx 1
if compose exec -T backup psql -v ON_ERROR_STOP=1 -U archivist -d kavalan -c "UPDATE records SET payload=payload WHERE false" >"$tmp/deny" 2>&1; then exit 1; fi
grep -q 'permission denied' "$tmp/deny"
# 監視を止め、2枚目を含む別世代を単独で取得する。
compose stop -t 3 backup
compose exec -T -u nobody db /fixture.test -test.run '^TestNextOwnerPhoto$' -test.v | grep '^--- PASS: TestNextOwnerPhoto '
compose exec -T -u nobody db /fixture.test -test.run '^TestOwnerRegistration$' -test.v | grep '^--- PASS: TestOwnerRegistration '
owner_digest() {
  compose exec -T api psql -U kavalan -d kavalan -XAt -v ON_ERROR_STOP=1 -c 'SELECT sha256(convert_to(to_jsonb(t)::text, $$UTF8$$)) FROM records t ORDER BY owner_id,revision' | shasum -a 256
}
original=$(owner_digest)
compose run --rm --no-deps --entrypoint /pgbackup backup capture-owner
# 架空DBの照合済み世代を暗号化する。書き出し側に秘密鍵を渡さない。
GOPROXY=off go run -tags=ownerchecks ./scripts/owner/fixturekey.go
encrypted_id=$(compose run --rm --no-deps -T --entrypoint cat backup /witness/private/latest | python3 -c 'import sys;print(sys.stdin.buffer.read().hex())')
[[ "$encrypted_id" =~ ^[a-f0-9]{64}$ ]]
offline=(--rm --pull never --network none --mount "type=bind,src=$tmp/pgbackup,dst=/pgbackup,readonly" --entrypoint sh)
docker run "${offline[@]}" \
  --mount "type=volume,src=${project}_archive,dst=/archive,readonly,volume-nocopy" \
  --mount "type=volume,src=${project}_witness,dst=/witness,readonly,volume-nocopy" \
  --mount "type=bind,src=$tmp/recipient,dst=/public,readonly" postgres:16-alpine -ec '
  umask 077
  mkdir -p /run/secrets /copy
  cat /public >/run/secrets/recipient
  chown daemon:daemon /copy /run/secrets /run/secrets/recipient
  test ! -e /run/secrets/identity
  su-exec daemon /pgbackup export "$1"
  cat "/copy/$1.age"
' export "$encrypted_id" >"$tmp/offline.age"
test -s "$tmp/offline.age"
# 復元側は元のDB、ダンプ、控えをマウントしない。切断時はDB作成前に止める。
docker run "${offline[@]}" \
  --mount "type=bind,src=$tmp/identity,dst=/secret,readonly" \
  --mount "type=bind,src=$tmp/offline.age,dst=/offline.age,readonly" \
  --mount "type=bind,src=$tmp/fixture.test,dst=/fixture.test,readonly" \
  --mount "type=bind,src=$PWD/scripts/owner/pg_hba.conf,dst=/pg_hba.conf,readonly" \
  --mount "type=bind,src=$PWD/scripts/owner/pg_ident.conf,dst=/pg_ident.conf,readonly" \
  --mount "type=bind,src=$PWD/scripts/owner/permissions.sql,dst=/permissions.sql,readonly" \
  --mount "type=bind,src=$PWD/scripts/owner/roles.sql,dst=/roles.sql,readonly" postgres:16-alpine -ec '
  test ! -e /archive && test ! -e /witness
  umask 077
  mkdir -p /run/secrets /staging /copy
  cat /secret >/run/secrets/identity
  head -c 128 /offline.age >"/copy/$1.age"
  chown -R postgres:postgres /run/secrets /staging /copy "$PGDATA" /var/run/postgresql
  if su-exec postgres /pgbackup unpack "$1"; then exit 1; fi
  test ! -e "/staging/$1"
  cat /offline.age >"/copy/$1.age"
  su-exec postgres /pgbackup unpack "$1"
  mv "/staging/$1/archive" /archive
  mv "/staging/$1/witness" /witness
  su-exec postgres initdb -D "$PGDATA" -U postgres --auth-local=peer --auth-host=reject >/dev/null
  su-exec postgres pg_ctl -D "$PGDATA" -l "$PGDATA/log" -o "-c listen_addresses= -c unix_socket_directories=/var/run/postgresql -c hba_file=/pg_hba.conf -c ident_file=/pg_ident.conf" -w start
  su-exec postgres psql -X -v ON_ERROR_STOP=1 -d postgres -f /roles.sql
  if su-exec postgres /pgbackup restore-at "$1" 2000-01-01T00:00:00Z; then exit 1; fi
  # 次の復元で新規DBを作成できれば、障害後に完成した世代はDB作成前に拒否された。
  sleep 1
  incident=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  su-exec postgres /pgbackup restore-at "$1" "$incident"
  test "$(su-exec postgres psql -X -d restored -Atc "SELECT count(*) FROM record_photos")" = 2
  su-exec postgres psql -X -v ON_ERROR_STOP=1 -d postgres -c "ALTER DATABASE restored RENAME TO kavalan"
  su-exec postgres psql -X -v ON_ERROR_STOP=1 -d kavalan -f /permissions.sql
  for check in TestReadCorrectedOwner TestWriteAfterOfflineRestore; do
    su-exec nobody /fixture.test -test.run "^$check$" -test.v > /tmp/result || { cat /tmp/result; exit 1; }
    grep "^--- PASS: $check " /tmp/result
  done
  su-exec postgres pg_ctl -D "$PGDATA" -m fast -w stop
' unpack "$encrypted_id"
echo "Owner encrypted generation independent restore OK"
first=$(python3 -c 'import sys;print(sys.stdin.buffer.read().hex())' <"$tmp/latest")
compose up --pull never -d --wait --wait-timeout 90 drill
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q drill)")" = none
compose exec -T drill sh -ec 'cp -R /source/archive /source/witness /; chown -R postgres:postgres /archive /witness'
# 隔離した作業用コピーで検証する。失敗時は復元先のDBを作らない。
compose exec -T -u postgres drill sh -ec '
  reject() {
    if /pgbackup restore "$@"; then exit 1; fi
    test "$(psql -XAt -v ON_ERROR_STOP=1 -d postgres -c "SELECT count(*) FROM pg_database WHERE datname = \$\$restored\$\$")" = 0
  }
  cd /witness/private
  mv "$1.proof" saved
  reject
  mv saved "$1.proof"
  cd /archive/private
  chmod 0644 ./*.dump
  reject
  reject "$1"
  chmod 0600 ./*.dump
  for f in ./*.dump; do mv "$f" "$f.original"; ln -s "$f.original" "$f"; done
  reject
  reject "$1"
  for f in ./*.dump; do test -L "$f"; unlink "$f"; mv "$f.original" "$f"; done
' check "$encrypted_id"
echo "Owner invalid restore inputs rejected before database creation"
compose exec -T -u postgres drill /pgbackup restore
if compose exec -T -u postgres drill /pgbackup restore; then exit 1; fi
test "$(compose exec -T -u postgres drill psql -d restored -Atc 'SELECT count(*) FROM record_photos')" = 2
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d postgres -c 'ALTER DATABASE restored RENAME TO verified_latest'
# 復元作業用のコピーだけを壊す。無指定では自動で前の世代を選ばない。
compose exec -T -u postgres drill sh -ec 'printf broken > /witness/private/latest'
if compose exec -T -u postgres drill /pgbackup restore; then exit 1; fi
compose exec -T -u postgres drill /pgbackup restore "$first"
if compose exec -T -u postgres drill /pgbackup restore "$first"; then exit 1; fi
test "$(compose exec -T -u postgres drill psql -d restored -Atc 'SELECT count(*) FROM record_photos')" = 1
test "$(compose exec -T api psql -U kavalan -d kavalan -Atc 'SELECT count(*) FROM record_photos')" = 2
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d postgres -c 'ALTER DATABASE restored RENAME TO kavalan'
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d kavalan -f /permissions.sql
compose restart -t 6 drill
compose up --pull never -d --wait --wait-timeout 90 drill
compose exec -T -u nobody drill /fixture.test -test.run '^TestReadOwner$' -test.v | grep '^--- PASS: TestReadOwner '
if compose exec -T -u nobody drill psql -v ON_ERROR_STOP=1 -U kavalan -d kavalan -c 'DELETE FROM records WHERE false' >"$tmp/deny" 2>&1; then exit 1; fi
grep -q 'permission denied' "$tmp/deny"
test "$(compose exec -T api psql -U kavalan -d kavalan -Atc 'SELECT turn FROM consultations')" = 1
# 元DBに接続できない復元環境で、訂正済みの世代を同じアプリ権限で開く。
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d postgres -c 'ALTER DATABASE kavalan RENAME TO verified_first'
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d postgres -c 'ALTER DATABASE verified_latest RENAME TO kavalan'
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d kavalan -f /permissions.sql
compose exec -T -u nobody drill /fixture.test -test.run '^TestReadCorrectedOwner$' -test.v | tee "$tmp/corrected-result"
grep -q '^--- PASS: TestReadCorrectedOwner ' "$tmp/corrected-result"
if [[ $seed = /previous.test ]]; then
  compose exec -T -u nobody drill /previous.test -test.run '^TestReadCorrectedOwner$' -test.v | grep '^--- PASS: TestReadCorrectedOwner '
  echo "Owner database compatibility $previous_revision to $(git rev-parse HEAD) and back OK"
fi
test "$original" = "$(owner_digest)"
echo "Owner read-only backup and independent restore OK"

# 署名鍵のあるコンテナは外部通信なし。APIには公開鍵専用ソケットだけを渡す。
compose up --pull never -d keys
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q keys)")" = none
keys_ready() {
  for n in {1..30}; do
    if compose exec -T keys /keys.test -test.run '^TestFixtureReady$' 2>/dev/null | grep -qx PASS; then return 0; fi
    sleep 1
  done
  return 1
}
keys_ready
docker inspect -f '{{range .Mounts}}{{println .Destination}}{{end}}' "$(compose ps -q keys)" |
  python3 -c 'import sys; mounts=set(sys.stdin.read().split()); assert {"/keys.test","/run/verification"} <= mounts <= {"/keys.test","/run/verification","/tmp","/var/lib/postgresql/data"}'
compose exec -T keys sh -ec 'test ! -e /run/secrets/owner.json && test ! -S /var/run/postgresql/.s.PGSQL.5432 && test ! -e /archive && test ! -e /run/kavalan/api.sock'
compose exec -T api sh -ec 'test -S /run/verification/keys.sock && test ! -e /tmp/fixture-key && test ! -e /keys.test'
if compose exec -T api touch /run/verification/unexpected >"$tmp/deny" 2>&1; then exit 1; fi
grep -qi 'read-only file system' "$tmp/deny"
test "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/run/verification"}}{{.RW}}{{end}}{{end}}' "$(compose ps -q api)")" = false
compose restart api
ready
client_request() {
  local client=$1
  shift
  if [[ "$client" = web ]]; then
    auth "$@"
  else
    request -H 'X-Kavalan-Client: ios' "$@"
  fi
}
begin_fixture() {
  local client=$1 kind=$2 jar="$tmp/$1.jar"
  test "$(client_request "$client" -X POST -c "$jar" "$base/v1/login/start")" = 200
  python3 -c 'import json,sys; print(json.dumps(dict(Nonce=json.load(sys.stdin)["Nonce"],Client=sys.argv[1],Case=sys.argv[2])))' "$client" "$kind" <"$tmp/body" |
    compose exec -T keys /keys.test -test.run '^TestFixtureToken$' |
    python3 -c 'import json,sys; token=json.loads(sys.stdin.readline()); assert isinstance(token,str) and sys.stdin.read().strip()=="PASS"; print(json.dumps(token))' >"$tmp/token"
}
finish_fixture() {
  local client=$1 expected=$2 jar="$tmp/$1.jar"
  test "$(client_request "$client" -b "$jar" -c "$jar" -H 'Content-Type: application/json' --data-binary "@$tmp/token" "$base/v1/login/finish")" = "$expected"
  : >"$tmp/token"
}
login_fixture() {
  begin_fixture "$1" "$2"
  finish_fixture "$1" "$3"
}
read_day() {
  test "$(client_request "$1" -b "$tmp/$1.jar" "$base/v1/day?date=2032-02-14")" = 200
  python3 -c 'import sys,json; d=json.load(sys.stdin); assert d["Revision"]==int(sys.argv[1]) and d["Grams"]==int(sys.argv[2]) and len(d["Photos"])==2' "$2" "$3" <"$tmp/body"
}
save_weight() {
  test "$(client_request "$1" -b "$tmp/$1.jar" -H 'Content-Type: application/json' -d "$2" "$base/v1/day")" = "$3"
}
for client in web ios; do
  for kind in other bad; do
    login_fixture "$client" "$kind" 401
    test "$(client_request "$client" -b "$tmp/$client.jar" "$base/v1/day?date=2032-02-14")" = 401
  done
  login_fixture "$client" owner 204
  read_day "$client" 2 0
done
test "$(client_request ios -b "$tmp/web.jar" "$base/v1/session")" = 401
save_weight ios '{"OperationID":"ios-scale","Date":"2032-02-14","Grams":63000,"Revision":2}' 200
read_day web 3 63000
save_weight web '{"OperationID":"web-old","Date":"2032-02-14","Grams":62000,"Revision":2}' 409
save_weight web '{"OperationID":"web-scale","Date":"2032-02-14","OriginalDate":"2032-02-14","Grams":63500,"Revision":3}' 200
read_day ios 4 63500
compose restart api
ready
for client in web ios; do
  test "$(client_request "$client" -b "$tmp/$client.jar" "$base/v1/session")" = 401
  login_fixture "$client" owner 204
  read_day "$client" 4 63500
done
echo "Owner signed Web and iOS requests, shared records and re-login OK"

# 発行済みセッションは維持し、再ログイン時には配信中の鍵だけを使う。
begin_fixture web owner
compose restart -t 2 keys
keys_ready
finish_fixture web 401
read_day ios 4 63500
login_fixture web owner 204
read_day web 4 63500
begin_fixture ios owner
compose stop -t 2 keys
finish_fixture ios 401
read_day web 4 63500
compose start keys
keys_ready
login_fixture ios owner 204
read_day ios 4 63500
echo "Owner key rotation, outage and recovery OK"
node scripts/owner/browser.mjs "$project" "$tmp"
read_day ios 5 64500
if [[ ${1:-} = --capacity || ${1:-} = --bounded ]]; then
  capacity_metrics() {
    local phase=$1 service
    shift
    for service in "$@"; do
      compose exec -T "$service" sh -ec '
        cd /sys/fs/cgroup
        printf "capacity %s %s peak_bytes=%s current_bytes=%s\n" "$1" "$2" "$(cat memory.peak)" "$(cat memory.current)"
        grep -E "^(anon|file|shmem) " memory.stat
        grep -E "^(max|oom|oom_kill) " memory.events
        grep -qx "oom 0" memory.events
        grep -qx "oom_kill 0" memory.events' sh "$phase" "$service"
    done
  }
  compose restart api
  ready
  for client in web ios; do login_fixture "$client" owner 204; done
  python3 -B scripts/owner/capacity.py "$tmp" register "$photos"
  capacity_metrics register api db proxy keys
  compose restart api
  ready
  for client in web ios; do login_fixture "$client" owner 204; done
  python3 -B scripts/owner/capacity.py "$tmp" restart
  capacity_metrics restart api db proxy keys
  original=$(owner_digest)
  if [[ $1 = --bounded ]]; then
    # 設定値だけでなくLinux側で有効になった上限を確認する。
    check_memory_limit() {
      compose exec -T "$1" sh -ec 'cd /sys/fs/cgroup; test "$(cat memory.max)" = "$1"; test "$(cat memory.swap.max)" = 0' sh "$(($2 * 1048576))"
    }
    check_memory_limit api 128
    check_memory_limit db 320
    check_memory_limit proxy 96
    check_memory_limit keys 32
    check_memory_limit drill 512
  fi
  python3 -B scripts/owner/capacity.py "$tmp" concurrent "$project" "$1"
  capacity_metrics capture api db proxy keys
  compose exec -T drill sh -ec '
    mv /archive /earlier-archive
    mv /witness /earlier-witness
    cp -R /source/archive /source/witness /
    chown -R postgres:postgres /archive /witness'
  compose exec -T -u postgres drill /pgbackup restore
  test "$(compose exec -T -u postgres drill psql -X -d restored -Atc 'SELECT count(*) FROM record_photos')" = "$((photos + 2))"
  test "$original" = "$(owner_digest)"
  capacity_metrics restore drill
fi
# 台帳作成の試験は空の別プロジェクトで始める。最初の一時環境はここで片付ける。
compose down -v --timeout 6
project="kavalan-owner-$(uuidgen | tr A-Z a-z)"
compose up --pull never -d --wait --wait-timeout 90 db
compose run --rm --no-deps prepare
compose exec -T -u postgres db /pgmigrate
compose up --pull never -d keys api proxy
keys_ready
read_ca
ready
node scripts/owner/browser.mjs "$project" "$tmp" opening
compose restart api
ready
login_fixture ios owner 204
ios_balance() {
  test "$(client_request ios -b "$tmp/ios.jar" "$base/v1/cashflow")" = 200
  python3 -c 'import json,sys; data=json.load(sys.stdin)
assert data["Balance"]==dict(AsOf="2032-02-13T12:00:00+09:00",Yen=49,Source="見本の口座")
days=data["Required"]["Days"]
assert [(d["Closing"],d["Additional"]) for d in days[:4]]==[(-30,30),(-30,0),(-10,0),(-50,20)]
assert days[2]["DebitFirstGap"]==130 and days[3]["Cumulative"]==50
assert len(data["Entries"])==7 and days[5]["Closing"]==25
assert {e["Category"] for e in data["Entries"] if e["Date"]=="2032-02-18"}=={"選択分"}
assert {e["Category"]:e["Reason"] for e in data["Entries"] if e["Reason"]}=={"過去":"基準残高に反映済み","反映済み":"基準残高に反映済み"}' <"$tmp/body"
}
ios_balance
test "$(client_request ios -b "$tmp/ios.jar" -H 'Content-Type: application/json' -d '{"Balance":{"AsOf":"2032-02-13T12:00:00+09:00","Yen":1,"Source":"replacement"}}' "$base/v1/setup")" = 409
ios_balance
echo "Owner iOS initial balance and conflict OK"

# 配布用APIでの確認後、外部通信できない試験用APIでのみMicrosoft連携を有効化する。
cat >"$tmp/graph.yaml" <<'YAML'
services:
  api:
    entrypoint: ["/weekly.test", "-test.run=^TestMicrosoftGateway$", "-test.timeout=3m"]
    environment:
      OWNER_GRAPH_FIXTURE: isolated
    volumes:
      - "${OWNER_BUILD:?}/weekly.test:/weekly.test:ro"
YAML
configs+=(-f "$tmp/graph.yaml")
compose up --pull never -d --no-deps api
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q api)")" = none
ready
node scripts/owner/browser.mjs "$project" "$tmp" graph

# 2番目の架空の家計を独立したDBに復元し、週の判断と日別の試算を比較する。
compose stop -t 4 api
compose exec -T -u nobody db /weekly.test -test.run '^TestSeedWeeklyDrill$' -test.v | tee "$tmp/weekly-before"
grep '^--- PASS: TestSeedWeeklyDrill ' "$tmp/weekly-before"
compose exec -T -u postgres db psql -v ON_ERROR_STOP=1 -d kavalan -c 'GRANT SELECT ON schema_migrations,owners,records,record_photos,consultations TO archivist'
compose run --rm --no-deps --entrypoint /pgbackup backup capture-owner
compose up --pull never -d --wait --wait-timeout 90 drill
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q drill)")" = none
compose exec -T drill sh -ec 'cp -R /source/archive /source/witness /; chown -R postgres:postgres /archive /witness'
compose exec -T -u postgres drill /pgbackup restore
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d postgres -c 'ALTER DATABASE restored RENAME TO kavalan'
compose exec -T -u postgres drill psql -v ON_ERROR_STOP=1 -d kavalan -f /permissions.sql
compose exec -T -u nobody drill /weekly.test -test.run '^TestReadWeeklyDrill$' -test.v | tee "$tmp/weekly-after"
grep '^--- PASS: TestReadWeeklyDrill ' "$tmp/weekly-after"
grep -E '^WEEKLY [0-9a-f]{64}$' "$tmp/weekly-before" >"$tmp/weekly-digest"
grep -E '^WEEKLY [0-9a-f]{64}$' "$tmp/weekly-after" | cmp "$tmp/weekly-digest" -
echo "Owner restored weekly choices and day trial OK"
