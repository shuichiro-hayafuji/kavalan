# check.sh の一時プロジェクトでだけ実行する。
[[ "$LOCAL_PROJECT" =~ ^kavalan-check-[a-f0-9-]{36}$ && "$LOCAL_BUILD" = "$tmp/build" ]] || exit 1
arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
mkdir -p "$LOCAL_BUILD/web"
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go test -c -tags=localstack,postgreschecks -o "$LOCAL_BUILD/api" ./cmd/kavalan
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -o "$LOCAL_BUILD/pgbackup" ./cmd/pgbackup
device=false
if [[ "$1" == device || "$1" == device-ui || "$1" == device-refresh || "$1" == device-conflict ]]; then device=true; fi
(cd web && node_modules/.bin/esbuild owner-demo.tsx --define:KAVALAN_DEVICE_TRIAL="$device" --define:KAVALAN_DEMO=false --bundle --minify --outfile="$LOCAL_BUILD/web/app.js")
cp web/index.html web/app-icon.svg "$LOCAL_BUILD/web/"

cat >"$tmp/journey.yaml" <<'YAML'
services:
  api:
    command: ["-test.run=^TestJourneyServer$", "-test.timeout=10m"]
    environment:
      KAVALAN_TRIAL: ${TRIAL_DB:-empty}
    volumes:
      - "${TRIAL_SOCKET:-socket}:/var/run/postgresql:ro"
  drill:
    volumes:
      - restoredsocket:/var/run/postgresql
volumes:
  restoredsocket:
YAML
compose() { docker compose -p "$LOCAL_PROJECT" -f scripts/local/compose.yaml -f "$tmp/journey.yaml" "$@"; }
export TRIAL_DB=empty TRIAL_SOCKET=socket
if [[ "$device" == true ]]; then export TRIAL_DB=device; fi
compose up --pull never -d --wait --wait-timeout 80 db api proxy
ready() {
  for n in {1..45}; do
    if compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >"$LOCAL_BUILD/root.crt" 2>/dev/null &&
      curl --max-time 3 --noproxy '*' --cacert "$LOCAL_BUILD/root.crt" -fsS https://127.0.0.1:19443/v1/healthz -o /dev/null 2>/dev/null; then return 0; fi
    sleep 1
  done
  return 1
}
ready
browser() { node scripts/owner/browser.mjs "$LOCAL_PROJECT" "$LOCAL_BUILD" "$1"; }
if [[ "$device" == true ]]; then
  if [[ "$1" == device || "$1" == device-ui ]]; then browser device; fi
else
  browser create
  compose restart api
  ready
fi
trial_flag=""
if [[ "$device" == true ]]; then trial_flag="-DDEVICE_TRIAL"; fi
xcrun --sdk iphonesimulator swiftc -sdk "$(xcrun --sdk iphonesimulator --show-sdk-path)" -target "$(uname -m)-apple-ios18.0-simulator" -D DEBUG $trial_flag -enable-bare-slash-regex ios/Kavalan/{LocalAPI,Cash,BudgetChat,FactInput,Weekly,OwnerTask,OwnerCalendar}.swift scripts/local/Journey.swift -o "$tmp/read"
sim=$(xcrun simctl create "$LOCAL_PROJECT" com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro com.apple.CoreSimulator.SimRuntime.iOS-26-5)
xcrun simctl bootstatus "$sim" -b >"$tmp/boot"
openssl x509 -in "$LOCAL_BUILD/root.crt" -outform DER -out "$tmp/root.cer"
xcrun simctl keychain "$sim" add-root-cert "$tmp/root.cer"
phone() { xcrun simctl spawn "$sim" "$tmp/read" -local-integration "$1"; }
if [[ "$device" == true ]]; then
  if [[ "$1" == device-conflict ]]; then
    LOCAL_SIM="$sim" browser device-conflict
    phone check-budget
  elif [[ "$1" == device-refresh ]]; then
    LOCAL_SIM="$sim" browser device-refresh
    phone adopted
  elif [[ "$1" == device-ui ]]; then
    xcodebuild -project ios/Kavalan.xcodeproj -scheme Kavalan -configuration Debug \
      -destination "platform=iOS Simulator,id=$sim" -derivedDataPath "$tmp/ui" \
      -disableAutomaticPackageResolution -parallel-testing-enabled NO \
      -only-testing:KavalanUITests/DiaryTests/testDeviceResume \
      'SWIFT_ACTIVE_COMPILATION_CONDITIONS=$(inherited) DEVICE_TRIAL' test >"$tmp/ui.log" 2>&1 || {
        tail -60 "$tmp/ui.log"
        exit 1
      }
    grep -E "Test Case .*testDeviceResume.* passed" "$tmp/ui.log"
    phone after-ui
  else
    phone device
  fi
  return
fi
phone correct
browser compare
compose stop api
compose run --rm -T --no-deps --entrypoint /pgbackup backup capture
compose up --pull never -d --wait --wait-timeout 80 drill
compose exec -T drill /pgbackup restore
export TRIAL_DB=restore TRIAL_SOCKET=restoredsocket
compose up --pull never -d --no-deps --force-recreate api
ready
# 元DBを停止し、両端末が復元先だけを参照することを確認する。
compose stop db
browser restored
phone restored
browser disconnected
echo "Owner journey restored OK"
