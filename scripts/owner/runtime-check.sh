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
work=$(mktemp -d)
export KAVALAN_RUNTIME_DIR="$work/local"
tmp=$KAVALAN_RUNTIME_DIR
export OWNER_BUILD="$tmp"
export OWNER_STATE="$tmp"
runtime() { bash scripts/owner/runtime.sh "$@"; }
compose() { docker compose -p "$(cat "$tmp/project")" -f scripts/owner/runtime.yaml "$@"; }
cleanup() {
  status=$?
  set +e
  if [[ -s "$tmp/project" && "$(cat "$tmp/project")" =~ ^kavalan-runtime-[0-9a-f-]{36}$ ]]; then
    if ((status)); then compose logs --tail=8 api db backup keys; fi
    compose down -v --timeout 6 || status=1
  fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT
runtime init
# ローカル用のホストと本人用の設定を混在させない。既存の出力も壊さない。
https_candidate() {
  printf '["https://%s","123-web.apps.googleusercontent.com","123-ios.apps.googleusercontent.com"]' "$1" |
    python3 -B scripts/owner/https_candidate.py "$2" "$work/Caddyfile"
}
(umask 077; sed 's/owner.example.invalid/finance.example.org/' "$tmp/owner.json" > "$work/trial.json")
if https_candidate owner.example.invalid "$tmp/owner.json" 2>"$work/local-err"; then exit 1; fi
if https_candidate wrong.example.org "$work/trial.json" 2>"$work/mismatch-err"; then exit 1; fi
test ! -e "$work/Caddyfile"
https_candidate finance.example.org "$work/trial.json"
grep -Fxq 'https://finance.example.org {' "$work/Caddyfile"
grep -Fq 'reverse_proxy unix//run/kavalan/api.sock' "$work/Caddyfile"
grep -Fq 'same-origin-allow-popups' "$work/Caddyfile"
if grep -Eq 'only-fixture|googleusercontent|tls internal|disable_redirects|owner.example.invalid' "$work/Caddyfile" "$work/"*-err; then exit 1; fi
echo existing > "$work/Caddyfile"
if https_candidate finance.example.org "$work/trial.json" 2>"$work/exists-err"; then exit 1; fi
grep -Fxq existing "$work/Caddyfile"
echo "Owner HTTPS candidate and mismatch checks OK"
compose config --format json > "$work/base.json"
compose -f scripts/owner/google-keys.yaml config --format json | python3 -c '
import json,sys
with open(sys.argv[1]) as file:
    expected=json.load(file)
expected["services"]["keys"].update(network_mode="bridge",command=["--google-only"])
assert json.load(sys.stdin)==expected, "Google公開鍵の取得以外に構成差分があります"
' "$work/base.json"
compose config --format json | python3 -c '
import json,sys
services=json.load(sys.stdin)["services"]
assert set(services)=={"api","backup","db","keys","prepare","proxy"}
for name,s in services.items():
    if name!="proxy": assert s["network_mode"]=="none"
    assert not any(v["target"].endswith(".test") for v in s["volumes"])
assert {v["target"] for v in services["keys"]["volumes"]}=={"/verification","/run/verification"}
assert services["keys"]["entrypoint"]==["/verification"]
for name,service in services.items():
    assert not service.get("privileged") and not service.get("secrets")
    if name != "proxy":
        assert not service.get("ports")
    for v in service["volumes"]:
        assert "docker.sock" not in v["source"]
        if v["target"] == "/run/secrets":
            assert name in {"api","prepare"}
        if v["target"] in {"/witness","/archive"}:
            assert name in {"backup","prepare"}
        if v["target"] == "/data":
            assert name == "proxy"
assert {v["target"] for v in services["proxy"]["volumes"]}=={"/srv","/data","/run/kavalan","/etc/caddy/Caddyfile"}
assert {v["target"] for v in services["backup"]["volumes"]}=={"/archive","/witness","/pgbackup","/var/run/postgresql"}
assert [(p["host_ip"],p["target"],str(p["published"])) for p in services["proxy"]["ports"]]==[("127.0.0.1",443,"19444")]
assert all(v["read_only"] for v in services["api"]["volumes"] if v["target"]!="/run/kavalan")
'
base=https://owner.example.invalid
request() {
  curl --noproxy '*' --max-time 5 --connect-to owner.example.invalid:443:127.0.0.1:19444 --cacert "$tmp/root.crt" -sS -o "$tmp/body" -w '%{http_code}' -H "Origin: $base" -H 'X-Kavalan-Client: web' "$@"
}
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

# 台帳投入は試験用の一時コンテナだけで行う。通常起動のマウントは変えない。
arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go test -c -tags=ownerchecks,postgreschecks -o "$work/fixture.test" ./internal/postgres
fixture() {
  compose run --rm -T --no-deps -v "$work/fixture.test:/fixture.test:ro" --entrypoint /fixture.test api -test.run "^$1$" -test.v | grep "^--- PASS: $1 "
}
compose stop api backup
fixture TestSeedOwner
compose run --rm -T --no-deps --entrypoint /pgbackup backup capture-owner
compose run --rm -T --no-deps --entrypoint cat backup /witness/private/latest >"$work/latest"
cp "$tmp/root.crt" "$work/root.crt"
runtime down
# 成果物が欠けた場合や別の内容になった場合は、DBの起動前に止まる。
reject_release() {
  if runtime "$1" >"$work/rejected" 2>&1; then exit 1; fi
  grep -q '配布ファイルを照合できません' "$work/rejected"
  test -z "$(compose ps -aq)"
}
mv "$tmp/api" "$work/saved-api"
reject_release up
mv "$work/saved-api" "$tmp/api"
cp "$tmp/web/app.js" "$work/saved-js"
echo 'broken' >>"$tmp/web/app.js"
reject_release up
cp "$work/saved-js" "$tmp/web/app.js"
mv "$tmp/pgbackup" "$work/saved-pgbackup"
ln -s "$work/saved-pgbackup" "$tmp/pgbackup"
reject_release drill
unlink "$tmp/pgbackup"
mv "$work/saved-pgbackup" "$tmp/pgbackup"
test "$(python3 -c 'import json,sys;print(len(json.load(sys.stdin)["files"]))' <"$tmp/release.json")" = 11
cp "$tmp/release.json" "$work/intact"
for name in Caddyfile runtime.yaml pg_hba.conf pg_ident.conf roles.sql permissions.sql; do
  python3 - "$work/intact" "$tmp/release.json" "$name" <<'CHECK'
import json,sys
from pathlib import Path
data=json.loads(Path(sys.argv[1]).read_text())
assert sys.argv[3] in data["runtime"]
data["runtime"][sys.argv[3]]="0"*64
Path(sys.argv[2]).write_text(json.dumps(data))
CHECK
  reject_release up
done
cp "$work/intact" "$tmp/release.json"
echo "Owner build manifest checks OK"
cp "$tmp/owner.json" "$work/original"
echo '{}' >"$tmp/owner.json"
if runtime up >"$work/mismatch" 2>&1; then exit 1; fi
grep -q '本人設定が異なります' "$work/mismatch"
cp "$work/original" "$tmp/owner.json"
cp "$tmp/dbid" "$work/dbid"
echo 0 >"$tmp/dbid"
if runtime up >"$work/mismatch" 2>&1; then exit 1; fi
grep -q 'DBの識別子が異なります' "$work/mismatch"
cp "$work/dbid" "$tmp/dbid"
runtime up
cmp "$tmp/root.crt" "$work/root.crt"
test "$(request "$base/v1/healthz")" = 204
# 再開中に定時退避が走っても、停止前の世代と照合する。
key=$(python3 -c 'import sys; data=open(sys.argv[1],"rb").read(); assert len(data)==32; print(data.hex())' "$work/latest")
compose exec -T backup cat "/witness/private/$key.proof" | cmp - "$work/latest"
runtime health
if runtime health --week >"$work/week" 2>&1; then exit 1; fi
grep -E '^週次点検 7日 最古の退避完了前=[1-9][0-9]*h.* 完了後の空白=0s$' "$work/week"
grep -q '週次点検で7日間の復元条件を確認できませんでした。' "$work/week"
grep -q '^復元点=正常 .*同容量の退避後の予備領域=確保 ' "$work/week"
grep -q '^DB空き容量正常' "$work/week"
runtime health --invalid && exit 1 || test "$?" = 2
runtime retention >"$work/retention"
for policy in "保持方針 3日" "参考 7日" "参考 30日"; do
  grep -E "^${policy} 24時間以内の復元点を確認できない時間=[1-9][0-9]*h.*$" "$work/retention"
  grep -E "^${policy} 復元点=([2-9]|[1-9][0-9]+) 保護対象の写真=[1-9][0-9]*枚.* 対象ダンプ=[1-9][0-9]*バイト 削除なし$" "$work/retention"
done
echo "Owner persistent restart and identity checks OK"
# TestReadOwner は相談を1ターン進める。実行前に復元試験の前後で元DBを照合する。
fingerprint() {
  compose exec -T -u postgres db psql -XAt -v ON_ERROR_STOP=1 -d kavalan -c '
    SELECT sha256(convert_to(to_jsonb(t)::text, $$UTF8$$)) FROM records t ORDER BY owner_id,revision;
    SELECT sha256(convert_to(to_jsonb(t)::text, $$UTF8$$)) FROM record_photos t ORDER BY owner_id,revision;
    SELECT sha256(convert_to(to_jsonb(t)::text, $$UTF8$$)) FROM consultations t ORDER BY owner_id,thread_id;
  ' | shasum -a 256
}
before=$(fingerprint)
runtime drill
runtime drill "$key"
# 模擬障害を退避後に記録し、実際に使われた判定時刻を確認する。
incident=$(compose exec -T backup date -u +%Y-%m-%dT%H:%M:%SZ)
runtime drill --at "$key" "$incident" >"$work/at" 2>&1
grep -F "判定基準=$incident 取得=" "$work/at"
runtime drill --at "$key" && exit 1 || test "$?" = 2
if runtime drill --at "$key" 2000-01-01T00:00:00Z >"$work/too-early" 2>&1; then exit 1; fi
grep -q "退避または復元を停止" "$work/too-early"
if runtime drill "$(printf '%064d' 0)" >"$work/invalid-point" 2>&1; then exit 1; fi
grep -q "退避または復元を停止" "$work/invalid-point"
test -z "$(docker ps -aq --filter "label=kavalan.drill=$(cat "$tmp/project")")"
compose exec -T backup cat "/witness/private/$key.proof" | cmp - "$work/latest"
runtime health
test "$before" = "$(fingerprint)"
echo "Owner runtime isolated restore OK"
runtime stage >"$work/stage"
id=$(tail -1 "$work/stage")
[[ $id =~ ^build-[0-9a-f-]{36}$ ]]
if runtime select "$id" >"$work/rejected" 2>&1; then exit 1; fi
grep -q '先にdown' "$work/rejected"
runtime down
cp "$tmp/$id/release.json" "$work/manifest"
python3 - "$tmp/$id/release.json" <<'PY'
import json,sys
from pathlib import Path
path=Path(sys.argv[1])
data=json.loads(path.read_text())
data["schema"]="0"*64
path.write_text(json.dumps(data))
PY
if runtime select "$id" >"$work/rejected" 2>&1; then exit 1; fi
grep -q 'スキーマ' "$work/rejected"
test ! -e "$tmp/active"
cp "$work/manifest" "$tmp/$id/release.json"
runtime select "$id"
runtime up
test "$(cat "$tmp/active")" = "$id"
test "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/api"}}{{.Source}}{{end}}{{end}}' "$(compose ps -q api)")" = "$tmp/$id/api"
test "$before" = "$(fingerprint)"
runtime health
runtime down
runtime select initial
runtime up
test "$(cat "$tmp/active")" = initial
test "$before" = "$(fingerprint)"
compose exec -T backup cat "/witness/private/$key.proof" | cmp - "$work/latest"
runtime health
echo "Owner version switch and rollback OK"
fixture TestReadOwner
