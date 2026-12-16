#!/bin/bash
# 使い捨て環境だけを対象に、本人用の配布候補を起動して調べる。
set -euo pipefail
cd "$(dirname "$0")/../.."
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix://*) ;;
  *) exit 1 ;;
esac
export CADDY_ARCH="$(docker image inspect caddy:2 --format '{{.Architecture}}')"
project="kavalan-runtime-check-$(uuidgen | tr A-Z a-z)"
tmp=$(mktemp -d)
export OWNER_BUILD="$tmp"
compose() { docker compose -p "$project" -f scripts/owner/runtime.yaml "$@"; }
cleanup() {
  status=$?
  set +e
  if ((status)); then compose logs --tail=8 api db backup keys; fi
  compose down -v --timeout 6 || status=1
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
openssl rand -hex 32 > "$tmp/password"
echo '{"Host":"owner.example.invalid","Subject":"only-fixture","WebClient":"123-web.apps.googleusercontent.com","IOSClient":"123-ios.apps.googleusercontent.com"}' >"$tmp/owner.json"
bash scripts/owner/build.sh
compose config --format json | python3 -c '
import json,sys
services=json.load(sys.stdin)["services"]
assert set(services)=={"api","backup","db","keys","prepare","proxy"}
for name,s in services.items():
    if name!="proxy": assert s["network_mode"]=="none"
    assert not any(v["target"].endswith(".test") for v in s["volumes"])
assert {v["target"] for v in services["keys"]["volumes"]}=={"/verification","/run/verification"}
assert services["keys"]["entrypoint"]==["/verification"]
assert all(v["read_only"] for v in services["api"]["volumes"] if v["target"]!="/run/kavalan")
'
compose up --pull never -d --wait --wait-timeout 90 db
compose run --rm --no-deps prepare
for n in 1 2; do compose exec -T -u postgres db /pgmigrate; done
compose exec -T -u postgres db psql -U postgres -d kavalan -v ON_ERROR_STOP=1 -c 'GRANT SELECT ON schema_migrations,owners,records,record_photos,consultations TO archivist'
compose up --pull never -d api proxy keys backup
base=https://owner.example.invalid
request() {
  curl --noproxy '*' --max-time 5 --connect-to owner.example.invalid:443:127.0.0.1:19444 --cacert "$tmp/root.crt" -sS -o "$tmp/body" -w '%{http_code}' -H "Origin: $base" -H 'X-Kavalan-Client: web' "$@"
}
for n in {1..35}; do
  if compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >"$tmp/root.crt" 2>/dev/null && [[ -s "$tmp/root.crt" ]]; then break; fi
  sleep 1
done
for n in {1..35}; do
  if [[ "$(request "$base/v1/healthz")" == 204 ]]; then break; fi
  sleep 1
done
test "$(request "$base/v1/healthz")" = 204
test "$(request "$base/v1/cashflow")" = 401
test "$(request -X POST "$base/v1/login/start")" = 200
python3 -c 'import json,sys; assert len(json.load(sys.stdin)["Nonce"])==43' <"$tmp/body"
compose exec -T api test -S /run/verification/keys.sock
for n in {1..30}; do
  if compose exec -T backup test -s /witness/private/latest; then break; fi
  sleep 1
done
compose exec -T backup test -s /witness/private/latest
echo "Owner runtime without test binaries OK"
