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
cleanup() {
  status=$?
  set +e
  if [ "$status" != 0 ]; then compose logs --tail=6; fi
  if [ -n "$sim" ]; then
    xcrun simctl shutdown "$sim"
    xcrun simctl delete "$sim" || status=1
  fi
  compose down -v --timeout 5 || status=1
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
scripts/local/run.sh up
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$(compose ps -q db)")" = none
export NODE_EXTRA_CA_CERTS="$LOCAL_BUILD/root.crt"
web/node_modules/.bin/esbuild scripts/local/web-check.ts --platform=node --bundle --outfile="$tmp/web.cjs"
node "$tmp/web.cjs" create
scripts/local/run.sh restart
xcrun --sdk iphonesimulator swiftc -sdk "$(xcrun --sdk iphonesimulator --show-sdk-path)" -target "$(uname -m)-apple-ios18.0-simulator" -D DEBUG ios/Kavalan/LocalAPI.swift scripts/local/LocalStackCheck.swift -o "$tmp/read"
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
