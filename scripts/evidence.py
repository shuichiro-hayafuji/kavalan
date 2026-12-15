"""Map observed Go test results to the examples in docs/review.md."""
import json
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MODULE = "github.com/shuichiro-hayafuji/kavalan/"


def matrix(acceptance, review):
    expected = re.findall(r"^\| \[(E\d+-\d+)\]", acceptance, re.M)
    if not expected or len(set(expected)) != len(expected):
        raise ValueError("Empty or duplicate acceptance list")
    rows = {}
    for line in review.splitlines():
        if not line.startswith("| E"):
            continue
        key, description, refs, gap = [s.strip() for s in line.strip("|").split("|")]
        if key in rows or not description or not refs or not gap:
            raise ValueError("Incomplete or duplicate review entry: " + key)
        tests = [] if refs == "—" else refs.split()
        if any(not re.fullmatch(r"[a-z0-9/]+\.Test\w+", ref) for ref in tests):
            raise ValueError("Invalid test reference: " + key)
        rows[key] = tests
    if set(expected) != set(rows):
        raise ValueError("PBI mismatch: " + str(sorted(set(expected) ^ set(rows))))
    return rows


def check(rows, events):
    passed, skipped = set(), set()
    for e in events:
        package = e.get("Package", "")
        if not package.startswith(MODULE):
            continue
        test = e.get("Test", "")
        ref = package[len(MODULE):] + "." + test.split("/")[0]
        action = e["Action"]
        if action in ("skip", "fail"):
            skipped.add(ref)
        elif action == "pass" and "/" not in test:
            passed.add(ref)
    missing = {ref for refs in rows.values() for ref in refs} - (passed - skipped)
    if missing:
        raise ValueError("Missing, skipped or failed tests: " + ", ".join(sorted(missing)))
    return [(key, len(refs)) for key, refs in rows.items()]


def report(rows, events):
    counts = check(rows, events)
    for key, count in counts:
        print(key, "representative tests passed:", count if count else "not mapped")
    gaps = [key for key, count in counts if not count]
    print("PBI with representative Go tests:", len(rows) - len(gaps), "/", len(rows),
          "No mapped test:", ", ".join(gaps) or "none", "(not acceptance)")


def go_tests():
    rows = matrix(*((ROOT / "docs" / name).read_text(encoding="utf-8")
                    for name in ("acceptance.md", "review.md")))
    args = ["go", "test", "-json", "-race", "-count=1", "./..."]
    result = subprocess.run(args, cwd=ROOT, text=True, stdout=subprocess.PIPE)
    events = [json.loads(line) for line in result.stdout.splitlines()]
    for event in events:
        if event["Action"] == "output" and (result.returncode or not event.get("Test")):
            print(event.get("Output", ""), end="")
    result.check_returncode()
    report(rows, events)
