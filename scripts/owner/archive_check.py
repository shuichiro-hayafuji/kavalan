"""Xcodeの配布候補、本人設定、HTTPS設定候補をMac内で照合する。"""
import plistlib
import subprocess
import sys
import tempfile
from pathlib import Path

from https_candidate import HERE, candidate


def application(archive):
    root = archive.resolve(strict=True)
    app = root / "Products/Applications/Kavalan.app"
    for path in (root / "Info.plist", app / "Info.plist", app / "Kavalan"):
        if path.resolve(strict=True) != path or not path.is_file() or not path.stat().st_size:
            raise ValueError
    metadata = plistlib.loads((root / "Info.plist").read_bytes())
    props = metadata["ApplicationProperties"]
    info = plistlib.loads((app / "Info.plist").read_bytes())
    if (metadata["SchemeName"] != "Kavalan" or props["ApplicationPath"] != "Applications/Kavalan.app"
            or props["Architectures"] != ["arm64"] or info["CFBundleExecutable"] != "Kavalan"):
        raise ValueError
    for key in ("CFBundleIdentifier", "CFBundleVersion", "CFBundleShortVersionString"):
        if not isinstance(info[key], str) or not info[key] or props[key] != info[key]:
            raise ValueError
    return app / "Info.plist"


def check(archive, owner, caddy):
    plist = application(archive)
    with tempfile.TemporaryDirectory() as work:
        binary = Path(work) / "check"
        subprocess.run(["xcrun", "swiftc", "-enable-bare-slash-regex", "ios/Kavalan/LocalAPI.swift",
                        "ios/Checks/OwnerConfigurationCheck.swift", "-o", binary],
                       cwd=HERE.parent.parent, check=True, capture_output=True)
        public = subprocess.run([binary, plist], check=True, capture_output=True).stdout
    if candidate(owner, public).encode() != caddy.read_bytes():
        raise ValueError


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit("使い方: archive_check.py Kavalan.xcarchive 本人設定 Caddyfile")
    try:
        check(*map(Path, sys.argv[1:]))
    except (OSError, ValueError, TypeError, KeyError, RecursionError, RuntimeError,
            plistlib.InvalidFileException, subprocess.SubprocessError):
        sys.exit("配布候補を照合できません。アーカイブ、本人設定、HTTPS設定、ローカルの検証環境を確認してください。")
    print("アーカイブと本人用の接続設定が一致しました。署名、登録、配布は未確認です。")
