#!/bin/bash
# 署名、配布、外部登録を行わずに、実機向けReleaseビルドの前提を確認する。
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
xcrun swiftc -enable-bare-slash-regex ios/Kavalan/LocalAPI.swift ios/Checks/OwnerConfigurationCheck.swift -o "$work/check"
"$work/check"
xcodebuild -quiet -project ios/Kavalan.xcodeproj -scheme Kavalan -configuration Release \
  -destination generic/platform=iOS -derivedDataPath "$work" -disableAutomaticPackageResolution \
  KAVALAN_HOST=finance.example.org KAVALAN_IOS_CLIENT=123-ios.apps.googleusercontent.com \
  KAVALAN_WEB_CLIENT=123-web.apps.googleusercontent.com KAVALAN_GOOGLE_SCHEME=com.googleusercontent.apps.123-ios \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO -archivePath "$work/Kavalan.xcarchive" archive
archive="$work/Kavalan.xcarchive"
app="$archive/Products/Applications/Kavalan.app"
test -f "$app/Kavalan"
python3 - "$app" "$work/Build/Intermediates.noindex/ArchiveIntermediates/Kavalan/IntermediateBuildFilesPath" <<'PY'
import pathlib,plistlib,subprocess,sys
app=pathlib.Path(sys.argv[1])
info=plistlib.loads((app/'Info.plist').read_bytes())
icon = info.get('CFBundleIcons', {}).get('CFBundlePrimaryIcon', {})
if icon.get('CFBundleIconName') != 'AppIcon' or not (app/'Assets.car').is_file():
    raise SystemExit('配布用アプリのアイコン設定またはアセットがありません')
names = icon.get('CFBundleIconFiles', [])
if not any((app/(name + '@2x.png')).is_file() for name in names):
    raise SystemExit('iPhone用のアイコンがアプリに含まれていません')
source = 'ios/Kavalan/Assets.xcassets/AppIcon.appiconset/AppIcon.png'
properties = subprocess.check_output(['sips', '-g', 'pixelWidth', '-g', 'pixelHeight', '-g', 'hasAlpha', source], text=True)
if not {'pixelWidth: 1024', 'pixelHeight: 1024', 'hasAlpha: no'} <= set(line.strip() for line in properties.splitlines()):
    raise SystemExit('配布用アイコンには透明度のない1024×1024の画像が必要です')
print('iPhone app icon and opaque 1024px source OK')
if info['CFBundleSupportedPlatforms'] != ['iPhoneOS'] or not info.get('NSCameraUsageDescription'):
    raise SystemExit('実機向け設定を確認してください')
if info.get("CFBundleIdentifier") != "dev.kavalan.Kavalan" or info.get("NSAppTransportSecurity",{}).get("NSAllowsArbitraryLoads"):
    raise SystemExit("仮の配布識別子かHTTPS設定が一致しません")
if (app/"embedded.mobileprovision").exists() or (app/"_CodeSignature").exists():
    raise SystemExit("署名なしの検証用アプリに署名情報があります")
binary=(app/'Kavalan').read_bytes()
print('Unsigned iOS release build OK')
# GTMSessionFetcherのIsLocalhostに比較用のIPがある。アプリ自身の全オブジェクトは単独のIPも禁止する。
build=pathlib.Path(sys.argv[2])
objects=list(build.glob("Kavalan.build/Release-iphoneos/Kavalan.build/Objects-normal/*/*.o"))
if not objects or not any(b'unconfigured.invalid' in p.read_bytes() for p in objects):
    raise SystemExit('アプリ本体のオブジェクトを確認できません')
local=b'127.0.0.1'
if any(local in p.read_bytes() for p in objects):
    raise SystemExit('アプリ本体にループバックアドレスが残っています')
if local in binary:
    sdk=list(build.rglob('GTMSessionFetcher.o'))
    if not any(local in p.read_bytes() for p in sdk) or binary.count(local) != binary.count(b'\0'+local+b'\0'):
        raise SystemExit('依存ライブラリの判定用文字列以外にループバックアドレスがあります')
    print('Loopback comparison only in GTMSessionFetcher, app objects clean:', len(objects))
if (info.get('KavalanHost') != 'finance.example.org' or
    info.get('GIDClientID') != '123-ios.apps.googleusercontent.com' or
    info.get('GIDServerClientID') != '123-web.apps.googleusercontent.com' or
    info['CFBundleURLTypes'][0]['CFBundleURLSchemes'] != ['com.googleusercontent.apps.123-ios']):
    raise SystemExit('本人用の設定を確認してください')
print('Owner settings and app identifier OK')
print('Distribution and signing not tested')
PY

# 架空の本人設定と実際のビルド成果物を比較する。APIやDBは起動しない。
GOPROXY=off go build -o "$work/api" ./cmd/kavalan
(umask 077; echo '{"Host":"finance.example.org","Subject":"fixture","WebClient":"123-web.apps.googleusercontent.com","IOSClient":"123-ios.apps.googleusercontent.com"}' > "$work/owner.json")
"$work/check" "$app/Info.plist" | "$work/api" check-client "$work/owner.json"
# 実際のMacの本人設定から隔離し、架空の候補で初回設定を通す。
GOPROXY=off go build -o "$work/candidate" ./cmd/googlecandidate
private="$work/home/Library/Application Support/Kavalan"
mkdir -p -m 700 "$private"
(umask 077; echo fixture > "$private/google-subject.candidate")
"$work/check" "$app/Info.plist" | HOME="$work/home" "$work/candidate" draft
"$work/check" "$app/Info.plist" | "$work/api" check-client "$private/owner.draft.json"
test ! -e "$private/owner.json"
# 配布候補の接続先だけをCaddyに渡す。証明書の取得、公開、実ログインは行わない。
"$work/check" "$app/Info.plist" | python3 -B scripts/owner/https_candidate.py "$private/owner.draft.json" "$work/Caddyfile"
grep -Fxq 'https://finance.example.org {' "$work/Caddyfile"
if grep -Eq 'fixture|googleusercontent|tls internal|owner.example.invalid' "$work/Caddyfile"; then exit 1; fi
for pair in CFBundleIdentifier:dev.kavalan.demo.Kavalan CFBundleSupportedPlatforms.0:iPhoneSimulator CFBundlePackageType:BNDL; do
  cp "$app/Info.plist" "$work/wrong-app.plist"
  plutil -replace "${pair%%:*}" -string "${pair#*:}" "$work/wrong-app.plist"
  if "$work/check" "$work/wrong-app.plist" > "$work/public.json"; then exit 1; fi
  test ! -s "$work/public.json"
done
echo "Non-release application metadata rejected"
cp "$app/Info.plist" "$work/mismatch.plist"
plutil -replace GIDServerClientID -string 123-other.apps.googleusercontent.com "$work/mismatch.plist"
"$work/check" "$work/mismatch.plist" > "$work/public.json"
if "$work/api" check-client "$work/owner.json" < "$work/public.json" 2>"$work/rejected"; then
  exit 1
fi
if python3 -B scripts/owner/https_candidate.py "$private/owner.draft.json" "$work/wrong-caddy" < "$work/public.json" 2>"$work/rejected-https"; then exit 1; fi
test ! -e "$work/wrong-caddy"
grep -q 'アプリとサーバーの接続設定を確認できません' "$work/rejected"
if grep -Eq 'fixture|googleusercontent|example.invalid|finance.example.org' "$work/rejected"; then exit 1; fi
plutil -replace CFBundleURLTypes.0.CFBundleURLSchemes.0 -string com.googleusercontent.apps.123-other "$work/mismatch.plist"
if "$work/check" "$work/mismatch.plist" > "$work/public.json"; then exit 1; fi
test ! -s "$work/public.json"
echo "Owner app and server configuration comparison OK"

# 署名なしの使い捨てアーカイブで、設定の更新漏れと別アプリの混入を検出する。
archive_check() {
  python3 -B scripts/owner/archive_check.py "$archive" "$private/owner.draft.json" "$1"
}
archive_check "$work/Caddyfile"
reject_archive() {
  if archive_check "$1" >"$work/archive-result" 2>&1; then exit 1; fi
  grep -q '配布候補を照合できません' "$work/archive-result"
  if grep -Eq 'fixture|finance.example.org|googleusercontent' "$work/archive-result"; then exit 1; fi
}
# 選択したアーカイブの中身も検査する。名前を変えた試験データも拒否する。
bundle="$app/GoogleSignIn_GoogleSignIn.bundle"
for file in ios/Checks/receipt-trial/{0..5}.png ios/Checks/receipt-trial/expected.json; do
  cp "$file" "$bundle/renamed.dat"
  reject_archive "$work/Caddyfile"
  rm "$bundle/renamed.dat"
done
for file in owner.draft.json owner.json sample.p8; do
  echo fixture >"$bundle/$file"
  reject_archive "$work/Caddyfile"
  rm "$bundle/$file"
done
ln -s "$work/owner.json" "$bundle/linked"
reject_archive "$work/Caddyfile"
unlink "$bundle/linked"
mkdir "$bundle/unreadable"
chmod 000 "$bundle/unreadable"
reject_archive "$work/Caddyfile"
chmod 700 "$bundle/unreadable"
rmdir "$bundle/unreadable"
cp "$app/Kavalan" "$work/clean-executable"
printf '%s' '-fixture-camera' >>"$app/Kavalan"
reject_archive "$work/Caddyfile"
cp "$work/clean-executable" "$app/Kavalan"
mkdir "$work/Extra.xcassets" "$work/Extra.xcassets/Receipt.imageset"
cp ios/Checks/receipt-trial/0.png "$work/Extra.xcassets/Receipt.imageset/test.png"
echo '{"info":{"version":1,"author":"xcode"}}' >"$work/Extra.xcassets/Contents.json"
echo '{"images":[{"filename":"test.png","idiom":"universal","scale":"1x"}],"info":{"version":1,"author":"xcode"}}' >"$work/Extra.xcassets/Receipt.imageset/Contents.json"
mkdir "$work/compiled"
xcrun actool ios/Kavalan/Assets.xcassets "$work/Extra.xcassets" --platform iphoneos --minimum-deployment-target 18.0 --target-device iphone --app-icon AppIcon --output-partial-info-plist "$work/assets.plist" --compile "$work/compiled" >"$work/actool.log"
mv "$app/Assets.car" "$work/original.car"
cp "$work/compiled/Assets.car" "$app/Assets.car"
reject_archive "$work/Caddyfile"
mv "$work/original.car" "$app/Assets.car"
archive_check "$work/Caddyfile"
echo "Trial data, extra asset and camera fixture rejected"
sed 's/finance.example.org/old.example.org/' "$work/Caddyfile" > "$work/old"
reject_archive "$work/old"
cp "$app/Info.plist" "$work/original"
plutil -replace GIDServerClientID -string 123-other.apps.googleusercontent.com "$app/Info.plist"
reject_archive "$work/Caddyfile"
cp "$work/original" "$app/Info.plist"
plutil -replace ApplicationProperties.CFBundleVersion -string wrong "$archive/Info.plist"
reject_archive "$work/Caddyfile"
echo "Archive mismatch checks OK"
