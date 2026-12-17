"""Read Project #4 in memory. Print identifiers and scores only."""
import json
import re
import subprocess
from datetime import date
from fractions import Fraction as F

VERSION = "v1"
BASE = "90a09a7610c2a1c6c4f146329eb5b1e285e626e4"
FEATURES = {f"E{i}-{j:02}" for i, n in enumerate((5, 12, 4, 3, 4), 1)
            for j in range(1, n + 1)}
P2 = {k for k in FEATURES if k.startswith("E5-")} | {"E2-08"}
DESIGN = {"D1", "D2", "D3", "D4"}
MIG = {f"M{i:02}" for i in range(1,187)} | {f"S{i:02}" for i in range(1,23)}
LIVE = {"M14":35, "M16":45, "S20":25, "S21":20, "S22":32, "M19":40,
        "S19":34, "M20":26, "M21":32}
LOCAL = MIG - LIVE.keys()
LATER = {f"M{i}" for i in (*range(118,128),133,134,135)}
EXPECTED = FEATURES | DESIGN | MIG | {"S0"}
# Initial effort and additional P2 effort. Never derive weights from status.
WEIGHTS = {"concept":(20,0), "requirements":(46,10), "design":(56,0),
           "E1":(50,0), "E2":(132,20), "E3":(52,0), "E4":(39,0), "E5":(0,50),
           "migration":(180,13), "review":(46,2), "tests":(90,5),
           **{k:(w,0) for k,w in LIVE.items()}}
QUERY = """query($cursor:String){user(login:"shuichiro-hayafuji"){projectV2(number:4){
 id readme updatedAt items(first:50,after:$cursor){totalCount pageInfo{hasNextPage endCursor}
 nodes{content{...on DraftIssue{title body}} fieldValues(first:30){pageInfo{hasNextPage}
 nodes{...on ProjectV2ItemFieldSingleSelectValue{name field{...on ProjectV2SingleSelectField{name}}}
 ...on ProjectV2ItemFieldTextValue{text field{...on ProjectV2Field{name}}}}}}}}}}"""


def fetch():
    cursor = None
    nodes = []
    stamp = None
    while True:
        data = json.dumps(dict(query=QUERY, variables=dict(cursor=cursor)))
        raw = subprocess.run(["gh","api","graphql","--input","-"], input=data,
                             text=True, capture_output=True, check=True).stdout
        reply = json.loads(raw)
        if reply.get("errors"):
            raise ValueError("Project read failed")
        project = reply["data"]["user"]["projectV2"]
        if project["id"] != "PVT_kwHOBmYCis4BsYkn" or (stamp and stamp != project["updatedAt"]):
            raise ValueError("Project changed during read")
        stamp = project["updatedAt"]
        page = project["items"]
        nodes.extend(page["nodes"])
        if not page["pageInfo"]["hasNextPage"]:
            break
        cursor = page["pageInfo"]["endCursor"]
    if len(nodes) != page["totalCount"]:
        raise ValueError("Incomplete Project")
    cards = {}
    for item in nodes:
        d = item["content"]
        if not d or not d.get("title") or item["fieldValues"]["pageInfo"]["hasNextPage"]:
            raise ValueError("Unreadable card")
        key = d["title"].split()[0]
        if key in cards:
            raise ValueError("Duplicate card ID")
        fields = {x["field"]["name"]:x.get("name",x.get("text",""))
                  for x in item["fieldValues"]["nodes"] if x.get("field")}
        cards[key] = dict(body=d["body"], status=fields.get("Status",""),
                          agreement=fields.get("要件合意",""), proof=fields.get("検証記録",""))
    return cards, project["readme"], stamp

MIN_AC = {k:4 if k in {f"M{i:02}" for i in range(1,19)} & LOCAL else 2 for k in MIG}
for group, counts in enumerate(("45343","444343334334","4333","333","4433"),1):
    for i, n in enumerate(counts,1):
        MIN_AC[f"E{group}-{i:02}"] = int(n)
DESIGN_ANCHORS = {"D1":("SwiftUI","React"), "D2":("DDD","ドメインファースト"),
                  "D3":("エピック1〜4",), "D4":("AIに委譲","必須チェック")}
EXTERNAL = {"E1-04":"S19", "E1-05":"S22", "E2-07":"S20", "E2-11":"M16",
            "E3-01":"S21", **{f"E4-0{i}":"S22" for i in range(1,4)}}
EPICS = {f"{i}." for i in range(1,6)}


def register(body):
    samples, holds, extras = set(), set(), {}
    for line in body.splitlines():
        if not line.startswith("V1 "):
            continue
        parts = line.split()
        if len(parts) < 4:
            raise ValueError("Incomplete V1 record")
        _, kind, key, *args = parts
        if kind == "SAMPLE" and key in FEATURES and re.fullmatch("[a-f0-9]{7,40}",args[0]):
            samples.add(key)
        elif kind == "REVOKE" and key in FEATURES:
            samples.discard(key)
        elif kind in ("HOLD","CLEAR") and key in EXPECTED | {"concept"}:
            if kind == "HOLD":
                holds.add(key)
            else:
                holds.discard(key)
        elif (kind in ("ADD","SPLIT") and re.fullmatch("X[0-9]+",key) and key not in extras
              and len(args) >= 3 and (args[1] == "required" or kind == "ADD" and args[1] == "optional")
              and (args[0] in ("initial","p2") if kind == "ADD" else args[0] in EXPECTED-{"S0"})):
            extras[key] = (kind,args[0],args[1])
        else:
            raise ValueError("Invalid V1 record")
    return samples, holds, extras


def confirmed(text, prefix):
    for line in text.splitlines():
        if not line.startswith(prefix + " "):
            continue
        fields = line[len(prefix)+1:].split()
        if len(fields) < 2 or any(word in line for word in
                                  ("未確認", "未検証", "模擬", "承認待ち", "未実施", "失敗", "取消")):
            continue
        try:
            if date.fromisoformat(fields[0]).isoformat() == fields[0]:
                return True
        except ValueError:
            pass
    return False


def assess(cards, readme):
    if not EXPECTED <= cards.keys():
        raise ValueError("Missing baseline card")
    samples, holds, extras = register(cards["S0"]["body"])
    if cards.keys()-EPICS != EXPECTED | extras.keys():
        raise ValueError("Register additions and splits before calculating")
    if "S0" in holds:
        raise ValueError("Baseline under review")

    def closed(k):
        c = cards[k]
        body = c["body"]
        return (c["status"] == "Done" and k not in holds and "- [ ]" not in body
                and body.count("- [x]") >= MIN_AC.get(k,1)
                and (bool(re.search(r"main [a-f0-9]{7}|#\d+", c["proof"]))
                     or confirmed(c["proof"], "実環境合格")))

    added = {}
    for k,(kind,parent,importance) in extras.items():
        if kind == "ADD":
            added[k] = (parent, importance, closed(k))
        elif not closed(k):
            holds.add(parent)

    done, review, tests, live = set(),set(),set(),{}
    seen = set()
    for k in LOCAL:
        proof = cards[k]["proof"]
        match = re.search(r"#(\d+).*main ([a-f0-9]{7,40})",proof)
        if match and cards[k]["status"] == "Done" and k not in holds:
            if match[1] in seen:
                raise ValueError("Repeated integration evidence")
            seen.add(match[1])
            if "必須チェック" in cards["D4"]["body"] and "D4" not in holds:
                review.add(k)
            if "verify.py --swift --prs合格" in proof:
                tests.add(k)
                if closed(k):
                    done.add(k)
    for k in LIVE:
        c = cards[k]
        flags = re.findall(r"^- \[([ x])\]", c["body"],re.M)
        if len(flags) != 2:
            raise ValueError("Keep two fixed live criteria per card")
        passed = 0
        if k not in holds and c["status"] in ("In Progress", "Done"):
            passed = sum(flag == "x" and confirmed(c["body"], f"V1 LIVE {i}")
                         for i, flag in enumerate(flags, 1))
        if passed == 2 and closed(k) and confirmed(c["proof"], "実環境合格"):
            done.add(k)
        live[k] = F(passed if k in done else min(1,passed),2)

    # All local migration gates still apply, even for weekly UI scored under P2.
    if MIG - {"M21"} - done:
        done.discard("M21")
        live["M21"] = F()
    results = {}
    for full in (False,True):
        features = FEATURES if full else FEATURES-P2
        parts = {stage: F() for stage in WEIGHTS}
        allocated = {stage: F() for stage in WEIGHTS}
        units = set()
        pending = set()
        def award(stage, key, rate, weight):
            if (stage,key) in units or not 0 <= rate <= 1:
                raise ValueError("Invalid or duplicate scoring unit")
            units.add((stage,key))
            allocated[stage] += weight
            parts[stage] += rate * weight
            if rate < 1:
                pending.add(stage+"/"+key)
        policy = all(s in readme for s in ("毎回読むプロダクトポリシー","予定・食事・体重・家計","本人が決める"))
        award("concept","policy",policy and "concept" not in holds,20)
        for k in DESIGN:
            c = cards[k]
            decided = c["status"] in ("In Progress","Done") and k not in holds and all(t in c["body"] for t in DESIGN_ANCHORS[k])
            award("design",k,F(int(decided)*(1+int(c["status"]=="Done")),2),14)
        for k in features:
            c = cards[k]
            scoped = (k not in holds and c["agreement"] in ("一部合意","合意済み")
                      and "利用目的" in c["body"] and "受け入れ条件" in c["body"])
            award("requirements",k,int(scoped)*(1+int(c["agreement"]=="合意済み"))/F(2),2)
            sample = (k in samples and k not in holds and bool(c["proof"].strip())
                      and c["status"] in ("In Progress","Done"))
            accepted = closed(k) and (k not in EXTERNAL or EXTERNAL[k] in done)
            if k in ("E2-08","E5-04"):
                accepted = accepted and confirmed(c["proof"], "実環境合格")
            group = k[:2]
            effort = 20 if k=="E2-08" else F(25,2) if group=="E5" else {"E1":10,"E2":12,"E3":13,"E4":13}[group]
            award(group,k,F(int(sample)+int(accepted),2),effort)
        for stage, passed in (("migration",done),("review",review),("tests",tests)):
            for i,keys in enumerate((LOCAL-LATER,LATER)):
                if i and not full:
                    continue
                for k in keys:
                    award(stage,k,k in passed,F(WEIGHTS[stage][i],len(keys)))
        for k,w in LIVE.items():
            award(k,k,live[k],w)
        blockers = {k for k,(scope,importance,ok) in added.items()
                    if not ok and importance=="required" and (full or scope=="initial")}
        weights = {k:w[0]+full*w[1] for k,w in WEIGHTS.items()}
        total = sum(weights.values())
        if total != (1100 if full else 1000) or allocated != weights:
            raise ValueError("Invalid work allocation")
        score = 100*sum(parts.values())/total
        results["full" if full else "initial"] = dict(score=score, parts=parts, weights=weights,
            pending=sorted(pending), blockers=sorted(blockers), complete=score==100 and not pending and not blockers)
    return results,done,added


def display(value):
    # Round half up at two decimals, without converting to float.
    n = int(F(value)*100 + F(1,2))
    return f"{n//100}.{n%100:02}"


def summary(cards, readme, stamp):
    results, done, added = assess(cards,readme)
    print(VERSION, BASE, "Project updated", stamp)
    print("migration",len(done),"/ 208",display(F(100*len(done),208)),
          "local",len(done & LOCAL),"/ 199 live",len(done & LIVE.keys()),"/ 9")
    for name, result in results.items():
        weights = result["weights"]
        total = sum(weights.values())
        print(name, "earned", str(sum(result["parts"].values())), "/", total, "percent",display(result["score"]), "complete",result["complete"])
        print("stage weight(%) completion(%) contribution(pt)")
        for key,w in weights.items():
            if w:
                earned = result["parts"][key]
                print(key,display(F(100*w,total)),display(100*earned/w),display(100*earned/total))
        print("pending",*result["pending"])
        print("extra blockers",*result["blockers"])
    print("daily ready", results["initial"]["complete"])
    print("additional passed/total",sum(ok for _,_,ok in added.values()),len(added))
    for key in sorted(added):
        print(key,*added[key])


if __name__ == "__main__":
    try:
        summary(*fetch())
    except (ValueError, KeyError, TypeError, subprocess.CalledProcessError) as error:
        raise SystemExit("Project not scored. Check access, card coverage and V1 records. "
                         + type(error).__name__) from None
