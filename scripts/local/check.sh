#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix://*) ;;
  *) exit 1 ;;
esac
python3 -c 'import socket; socket.socket().bind(("127.0.0.1",19443))'
tmp=$(mktemp -d)
export LOCAL_BUILD="$tmp/build" LOCAL_PROJECT="kavalan-check-$(uuidgen | tr A-Z a-z)"
export CADDY_ARCH="$(docker image inspect caddy:2 --format '{{.Architecture}}')"
compose() { docker compose -p "$LOCAL_PROJECT" -f scripts/local/compose.yaml "$@"; }
sim=
load_pid=
cleanup() {
  status=$?
  set +e
  if [[ -n "$load_pid" ]]; then touch "$tmp/complete"; wait "$load_pid" || status=1; fi
  if [ "$status" != 0 ]; then compose logs --tail=6; fi
  if [ -n "$sim" ]; then
    xcrun simctl shutdown "$sim"
    xcrun simctl delete "$sim" || status=1
  fi
  compose --profile restore down -v --timeout 5 || status=1
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
if [[ "${1:-}" == journey || "${1:-}" == device || "${1:-}" == device-ui || "${1:-}" == device-refresh || "${1:-}" == device-conflict ]]; then
  source scripts/local/journey.sh
  exit
fi
export LOCAL_SHORT_SESSION=1
if [[ "${1:-}" == readiness ]]; then export LOCAL_SHORT_SESSION=0; fi
scripts/local/run.sh up
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q db)")" = none
export NODE_EXTRA_CA_CERTS="$LOCAL_BUILD/root.crt"
web/node_modules/.bin/esbuild scripts/local/web-check.ts --platform=node --bundle --outfile="$tmp/web.cjs"
node "$tmp/web.cjs" create
if [[ "${1:-}" == recovery || "${1:-}" == readiness ]]; then
  node "$tmp/web.cjs" photo
  if [[ "$1" == readiness ]]; then
    source scripts/local/roll-back.sh
  fi
  compose stop backup
  if [[ "$1" == readiness ]]; then
    node "$tmp/web.cjs" load "$tmp" &
    load_pid=$!
    for n in {1..100}; do
      if [[ -f "$tmp/started" ]]; then break; fi
      sleep 0.1
    done
    test -f "$tmp/started"
    compose run --rm --no-deps --entrypoint sh backup -ec '/pgbackup capture; cd /sys/fs/cgroup; printf "backup "; cat memory.peak; grep -qx "oom_kill 0" memory.events'
    touch "$tmp/complete"
    wait "$load_pid"
    load_pid=
    for service in db api proxy; do
      printf "%s " "$service"
      compose exec -T "$service" sh -ec 'cd /sys/fs/cgroup; cat memory.peak; grep -qx "oom_kill 0" memory.events'
    done
  else
    compose run --rm --no-deps --entrypoint /pgbackup backup capture
  fi
  node "$tmp/web.cjs" later
  compose --profile restore up --pull never --wait drill
  compose exec -T drill /pgbackup restore
  sql="SELECT count(*) FROM records"
  count=$(compose exec -T drill psql -U postgres -d restored -Atc "$sql")
  test "$((count+1))" = "$(compose exec -T db psql -U postgres -Atc "$sql")"
  test "$(compose exec -T drill psql -U postgres -d restored -Atc 'SELECT count(*) FROM record_photos')" = 1
  if compose exec -T drill /pgbackup restore; then exit 1; fi
  compose run --rm --no-deps --entrypoint sh backup -ec 'rm /witness/private/latest'
  if compose run --rm --no-deps --entrypoint /pgbackup backup capture; then exit 1; fi
  compose run --rm --no-deps --entrypoint sh backup -ec 'printf corrupt > /witness/private/latest'
  if compose run --rm --no-deps --entrypoint /pgbackup backup capture; then exit 1; fi
  echo "Recovery OK"
  exit
fi
scripts/local/run.sh restart
xcrun --sdk iphonesimulator swiftc -sdk "$(xcrun --sdk iphonesimulator --show-sdk-path)" -target "$(uname -m)-apple-ios18.0-simulator" -D DEBUG -enable-bare-slash-regex ios/Kavalan/{LocalAPI,Cash,BudgetChat,FactInput}.swift scripts/local/LocalStackCheck.swift -o "$tmp/read"
sim=$(xcrun simctl create "$LOCAL_PROJECT" com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro com.apple.CoreSimulator.SimRuntime.iOS-26-5)
xcrun simctl bootstatus "$sim" -b
openssl x509 -in "$LOCAL_BUILD/root.crt" -outform DER -out "$tmp/root.cer"
xcrun simctl keychain "$sim" add-root-cert "$tmp/root.cer"
xcrun simctl spawn "$sim" "$tmp/read" -local-integration update
compose down
compose up --pull never --wait
scripts/local/run.sh restart
node "$tmp/web.cjs" verify
xcrun simctl spawn "$sim" "$tmp/read" -local-integration verify
scripts/local/run.sh restart
node "$tmp/web.cjs" weekly
