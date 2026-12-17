"""本人用ローカル環境の配布物を、ビルド時の一覧と照合する。"""
import hashlib
import json
import re
import stat
import subprocess
import sys
from pathlib import Path

BINARIES = ("api", "pgbackup", "pgmigrate", "verification")
WEB = ("index.html", "app.js", "app.css", "app-icon.svg", "login.html", "login.js", "login.css")


def inventory(root):
    web = root / "web"
    if not stat.S_ISDIR(web.lstat().st_mode) or {p.name for p in web.iterdir()} != set(WEB):
        raise ValueError
    hashes = {}
    for name in (*BINARIES, *(f"web/{name}" for name in WEB)):
        path = root / name
        info = path.lstat()
        if not stat.S_ISREG(info.st_mode) or not info.st_size:
            raise ValueError
        if name in BINARIES and info.st_mode & 0o111 != 0o111:
            raise ValueError
        with path.open("rb") as f:
            digest = hashlib.sha256()
            for block in iter(lambda: f.read(1024 * 1024), b""):
                digest.update(block)
        hashes[name] = digest.hexdigest()
    return hashes


def runtime_files():
    root = Path(__file__).parent
    names = ("runtime.yaml", "Caddyfile", "pg_hba.conf", "pg_ident.conf",
             "roles.sql", "permissions.sql")
    result = {}
    for name in names:
        path = root / name
        if not stat.S_ISREG(path.lstat().st_mode) or not path.stat().st_size:
            raise ValueError
        result[name] = hashlib.sha256(path.read_bytes()).hexdigest()
    return result


def schema():
    digest = hashlib.sha256()
    files = sorted(Path("internal/postgres/migrations").glob("*.sql"))
    if not files:
        raise ValueError
    for sql in files:
        digest.update(sql.name.encode())
        digest.update(hashlib.sha256(sql.read_bytes()).digest())
    return digest.hexdigest()


def main(action, root):
    path = root / "release.json"
    files = inventory(root)
    if action == "record":
        revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
        changed = subprocess.check_output(["git", "status", "--porcelain", "--", "cmd", "internal",
                                           "forecast", "consult", "web", "go.mod", "go.sum", "scripts/owner"])
        with path.open("x", encoding="utf-8") as f:
            json.dump({"revision": revision, "dirty": bool(changed), "schema": schema(), "runtime": runtime_files(), "files": files}, f, sort_keys=True)
            f.write("\n")
    elif action in ("verify", "restore-only"):
        info = path.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_size > 4096:
            raise ValueError
        data = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(data, dict) or set(data) - {"schema", "runtime"} != {"revision", "dirty", "files"}:
            raise ValueError
        # 旧版からも隔離した復旧試験は行える。通常の起動では構成を照合する。
        if (action == "verify" or "runtime" in data) and data.get("runtime") != runtime_files():
            raise ValueError
        if data["files"] != files or not isinstance(data["dirty"], bool):
            raise ValueError
        if not isinstance(data["revision"], str) or not re.fullmatch("[a-f0-9]{40}", data["revision"]):
            raise ValueError
        if "schema" in data and (not isinstance(data["schema"], str) or not re.fullmatch("[a-f0-9]{64}", data["schema"])):
            raise ValueError
        print("ビルド元", data["revision"], "未コミットの変更あり" if data["dirty"] else "照合済み")
        return data.get("schema")
    else:
        raise ValueError


if __name__ == "__main__":
    try:
        if sys.argv[1] == "compatible":
            current = main("restore-only", Path(sys.argv[2]))
            if not current or current != main("verify", Path(sys.argv[3])):
                sys.exit("スキーマの変更を含む版には切り替えられません。")
        else:
            main(sys.argv[1], Path(sys.argv[2]))
    except (OSError, ValueError, IndexError, subprocess.CalledProcessError):
        sys.exit("配布ファイルを照合できません。ビルド時の記録と成果物を確認してください。")
