"""Local verification. Never updates pull requests or branches."""
import argparse
import json
from pathlib import Path
import subprocess
import sys

from evidence import go_tests

ROOT = Path(__file__).resolve().parents[1]
LIMIT = 1000


def run(*args, capture=False):
    return subprocess.run(args, cwd=ROOT, check=True, text=True,
                          stdout=subprocess.PIPE if capture else None).stdout


def read(*args):
    return run(*args, capture=True).strip()


def ancestors(graph, head):
    seen = set()
    pending = [head]
    while pending:
        oid = pending.pop()
        if oid not in seen:
            seen.add(oid)
            pending.extend(graph.get(oid, []))
    return seen


def audit(rows, main, graph, head):
    if len(rows) >= LIMIT:
        raise ValueError("PR listing may be truncated")
    included = ancestors(graph, head)
    if main not in included:
        raise ValueError("HEAD does not include remote main")
    refs = {"main": main}
    for row in rows:
        name = row["headRefName"]
        if row["isCrossRepository"] or name in refs:
            raise ValueError(f'#{row["number"]}: external or duplicate head')
        refs[name] = row["headRefOid"]
    errors = []
    for row in rows:
        oid = row["headRefOid"]
        base = row["baseRefOid"]
        if oid not in included:
            errors.append(f'#{row["number"]}: head missing from HEAD')
        if refs.get(row["baseRefName"]) != base or not base:
            errors.append(f'#{row["number"]}: unknown or changed base')
        elif base == oid or base not in ancestors(graph, oid):
            errors.append(f'#{row["number"]}: base is not a strict ancestor')
    if errors:
        raise ValueError("\n".join(errors))
    bases = {r["baseRefName"] for r in rows}
    return [r["number"] for r in rows if r["headRefName"] not in bases]


def git_tips(rows, graph, leaves):
    # A merged side branch can still be a leaf in the GitHub base/head graph.
    by_number = {r["number"]: r["headRefOid"] for r in rows}
    contained = set()
    for number in leaves:
        oid = by_number[number]
        contained.update(ancestors(graph, oid) - {oid})
    return sorted(n for n in leaves if by_number[n] not in contained)


def pull_requests():
    fields = ("number,headRefName,headRefOid,baseRefName,baseRefOid,"
              "isDraft,isCrossRepository,statusCheckRollup")
    rows = json.loads(read("gh", "pr", "list", "--state", "open", "--limit",
                           str(LIMIT), "--json", fields))
    main = read("git", "ls-remote", "--exit-code", "origin", "refs/heads/main").split()[0]
    graph = {}
    for line in read("git", "rev-list", "--parents", "HEAD").splitlines():
        oid, *parents = line.split()
        graph[oid] = parents
    leaves = audit(rows, main, graph, read("git", "rev-parse", "HEAD"))
    print("Open:", len(rows), "Draft:", sum(r["isDraft"] for r in rows),
          "PR base graph tips:", sorted(leaves),
          "Git tips among PRs:", git_tips(rows, graph, leaves))
    print("No GitHub checks reported:", sum(not r["statusCheckRollup"] for r in rows),
          "(ancestry only, check results not evaluated)")


def clean_head():
    if read("git", "status", "--porcelain"):
        raise ValueError("Working tree changed or uncommitted")
    return read("git", "rev-parse", "HEAD")


def domain_dependencies(lines):
    module = "github.com/shuichiro-hayafuji/kavalan/"
    core = module + "forecast"
    domain = module + "internal/finance/domain"
    application = module + "internal/finance/application"
    allowed = {core: set(), domain: {core}, application: {domain, core}}
    fact_input = module + "internal/finance/input"
    pay_input = fact_input + "/pay"
    allowed[pay_input] = set()
    dates = module + "internal/datetext"
    allowed[dates] = set()
    allowed[fact_input] = {application, domain, pay_input, dates}
    health = module + "internal/health/domain"
    allowed[health] = set()
    allowed[module + "internal/health/application"] = {health}
    plan = module + "internal/dayplan"
    delivery = plan + "/application"
    candidates = plan + "/input"
    allowed[candidates] = {plan, dates}
    allowed[plan] = set()
    allowed[delivery] = {plan}
    consultation = module + "internal/consultation/domain"
    session = module + "internal/consultation/application"
    allowed[consultation] = set()
    allowed[session] = {consultation}
    weekly = module + "internal/weekly/application"
    allowed[weekly] = {domain, health, plan}
    pure = {"errors", "fmt", "math", "math/big", "sort", "slices", "strings", "time"}
    seen = set()
    for line in lines:
        package, *imports = line.split()
        root = max((r for r in allowed if package == r or package.startswith(r + "/")),
                   key=len, default=None)
        if root is None:
            raise ValueError("Unexpected package " + package)
        seen.add(package)
        for dep in imports:
            if root == pay_input:
                if dep in ("regexp", "strconv", "strings"):
                    continue
                raise ValueError(f"Forbidden dependency {package} -> {dep}")
            if root in (fact_input, candidates, dates):
                if dep in pure or dep in allowed[root] or dep in ("regexp", "strconv", "unicode/utf8"):
                    continue
                raise ValueError(f"Forbidden dependency {package} -> {dep}")
            if root == domain and dep == "unicode/utf8":
                continue
            if root == session and dep in ("encoding/json", "io"):
                continue
            if root == weekly:
                if dep in pure or dep in allowed[weekly]:
                    continue
                raise ValueError(f"Forbidden dependency {package} -> {dep}")
            if root in (plan, delivery):
                if dep in pure or dep == "unicode/utf8" or root == delivery and dep in (plan, "context"):
                    continue
                raise ValueError(f"Forbidden dependency {package} -> {dep}")
            if dep in pure or any(dep == r or dep.startswith(r + "/") for r in allowed[root] | {root}):
                continue
            raise ValueError(f"Forbidden dependency {package} -> {dep}")
    if not allowed.keys() <= seen:
        raise ValueError("Missing domain package")


MODULE = "github.com/shuichiro-hayafuji/kavalan/"
# 純粋層は domain_dependencies で標準ライブラリも含めて検査する。
BUSINESS = {
    "internal/datetext", "internal/dayplan/input",
    "forecast", "internal/finance/domain", "internal/finance/application",
    "internal/finance/input", "internal/finance/input/pay", "internal/health/domain",
    "internal/health/application", "internal/consultation/domain",
    "internal/consultation/application", "internal/dayplan",
    "internal/dayplan/application", "internal/weekly/application",
}
# アダプターはモジュール内で直接参照できるパッケージを限定する。
ADAPTERS = {
    "internal/dayplan/input/httpapi": {"consult", "internal/dayplan/input"},
    "consult": BUSINESS - {"internal/dayplan/application", "internal/dayplan/input", "internal/datetext"} | {"internal/statement", "internal/localjournal"},
    "internal/localjournal": set(),
    "internal/finance/input/httpapi": {"consult", "internal/finance/input"},
    "internal/identity": {"internal/identity/keyfeed"},
    "internal/identity/keyfeed": set(),
    "internal/identity/internal/testoidc": set(),
    "internal/msgraph": {"internal/dayplan", "internal/dayplan/application",
                         "internal/weekly/application"},
    "internal/msgraph/httpapi": {"internal/dayplan", "internal/dayplan/application",
                                 "internal/msgraph"},
    "internal/onboarding": {"consult"},
    "internal/plan": {"consult", "internal/plan/skills"},
    "internal/plan/skills": {"internal/consultation/application"},
    "internal/postgres": {"internal/consultation/application", "internal/finance/application"},
    "internal/recovery": set(),
    "internal/recovery/portable": {"internal/recovery"},
    "internal/statement": set(),
    "internal/transfer": {"consult", "internal/msgraph", "internal/postgres"},
    "internal/unixhttp": set(),
    "internal/weekly": {"consult", "internal/dayplan", "internal/msgraph",
                        "internal/weekly/application"},
}
COMMANDS = {"cmd/" + name for name in (
    "demo", "googlecandidate", "graphcheck", "kavalan", "pgbackup", "pgmigrate", "recovery",
    "statement", "verification",
)} | {"scripts/owner"}


def package_dependencies(lines, fixtures=False):
    business = []
    classified = BUSINESS | ADAPTERS.keys() | COMMANDS
    for line in lines:
        path, *imports = line.split()
        package = path.removeprefix(MODULE)
        if not path.startswith(MODULE) or package not in classified:
            raise ValueError("Unclassified package " + path)
        if package in BUSINESS:
            business.append(line)
            continue
        if package in COMMANDS:
            continue
        if package == "consult" and {"os", "path/filepath"} & set(imports):
            raise ValueError("Local storage belongs in the journal adapter")
        for dep in imports:
            if not dep.startswith(MODULE):
                if package == "internal/plan/skills" and dep not in {"strings", "fmt"}:
                    raise ValueError(f"Forbidden dependency {package} -> {dep}")
                continue
            target = dep.removeprefix(MODULE)
            if fixtures and package == "internal/identity" and target == "internal/identity/internal/testoidc":
                continue
            if target not in ADAPTERS[package]:
                raise ValueError(f"Forbidden dependency {package} -> {target}")
    domain_dependencies(business)


def check_domains():
    listing = ["go", "list", "-f", '{{.ImportPath}} {{join .Imports " "}}']
    package_dependencies(read(*listing, "./...").splitlines())
    tags = "localstack,postgreschecks,ownerchecks,swiftchecks,uichecks,ownerdemo,recoverychecks"
    package_dependencies(read(*listing, "-tags=" + tags, "./...").splitlines(), fixtures=True)
    package_dependencies(read("env", "GOOS=linux", "CGO_ENABLED=0", *listing, "./...").splitlines())
    allowed = {"cmd/verification", "internal/identity/keyfeed", "internal/unixhttp"}
    for prefix in ([], ["env", "GOOS=linux", "CGO_ENABLED=0"]):
        for dep in read(*prefix, "go", "list", "-deps", "./cmd/verification").splitlines():
            if dep.startswith(MODULE) and dep.removeprefix(MODULE) not in allowed:
                raise ValueError("Unexpected verification dependency: " + dep)
        demo_only = {"internal/identity/internal/testoidc", "cmd/demo", "internal/plan"}
        for dep in read(*prefix, "go", "list", "-deps", "./cmd/kavalan").splitlines():
            if dep.removeprefix(MODULE) in demo_only:
                raise ValueError("Demo or simulator dependency in owner server: " + dep)


def local(swift):
    yield "Whitespace", lambda: run("git", "diff", "--check", "origin/main...HEAD")
    files = read("git", "ls-files", "-z", "*.go").rstrip("\0").split("\0")

    def formatted():
        if read("gofmt", "-l", *files):
            raise ValueError("Run gofmt on tracked Go files")

    yield "Verification tests", lambda: run(sys.executable, "-B", "-m", "unittest", "discover", "-s", "scripts")
    yield "Go format", formatted
    yield "Domain dependencies", check_domains
    yield "Go vet", lambda: run("go", "vet", "./...")
    yield "Go race tests", go_tests
    yield "Local API vet", lambda: run("go", "vet", "-tags=localstack", "./cmd/demo")
    yield "Local API", lambda: run("go", "test", "-tags=localstack", "-run", "^TestLocalProxy(Health)?$", "./cmd/demo")
    yield "PostgreSQL vet", lambda: run("go", "vet", "-tags=postgreschecks,ownerchecks", "./internal/postgres", "./cmd/kavalan", "./internal/identity/keyfeed")
    yield "PostgreSQL integration", lambda: run(sys.executable, "-B", "scripts/postgres_check.py")
    yield "UI fixture vet", lambda: run("go", "vet", "-tags=uichecks", "./cmd/demo", "./internal/plan")
    yield "UI fixtures", lambda: run(
        "go", "test", "-race", "-tags=uichecks", "-count=1", "-run",
        "^TestUI(Connection|Book|BalanceReview|WebPeriods)$", "./cmd/demo")
    yield "Web status tests", lambda: run("npm", "--prefix", "web", "test")
    yield "Web", lambda: run("npm", "--prefix", "web", "run", "build")
    yield "Web owner and private API", lambda: run("bash", "scripts/owner/check.sh")
    yield "Owner runtime", lambda: run("bash", "scripts/owner/runtime-check.sh")
    if swift:
        yield "Swift integration vet", lambda: run("go", "vet", "-tags=swiftchecks", "./cmd/demo", "./internal/plan")
        yield "Swift integration", lambda: run(
            "go", "test", "-tags=swiftchecks", "-timeout=15m", "-count=1",
            "-run", "^(TestSwiftChecks|TestSimulatorSwift)$", "-v", "./cmd/demo", "./internal/plan")
        yield "iOS build", lambda: run(
            "xcodebuild", "-quiet", "-project", "ios/Kavalan.xcodeproj",
            "-scheme", "Kavalan", "-destination", "generic/platform=iOS Simulator",
            "build-for-testing")


def verify(args):
    stage = "Initial revision"
    try:
        head = clean_head()
        print("HEAD", head, flush=True)
        stages = [] if args.prs_only else list(local(args.swift))
        if args.prs or args.prs_only:
            stages.append(("PR ancestry", pull_requests))
        for stage, action in stages:
            print("RUN", stage, flush=True)
            action()
            print("PASS", stage, flush=True)
        stage = "Final revision"
        if clean_head() != head:
            raise ValueError("HEAD changed")
        print("Verified", head)
        return 0
    except (OSError, subprocess.CalledProcessError, ValueError, KeyError) as error:
        print("FAILED", stage, error, file=sys.stderr)
        return 1


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--swift", action="store_true")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--prs", action="store_true")
    group.add_argument("--prs-only", action="store_true")
    options = parser.parse_args()
    if options.swift and options.prs_only:
        parser.error("--swift requires local verification")
    sys.exit(verify(options))
