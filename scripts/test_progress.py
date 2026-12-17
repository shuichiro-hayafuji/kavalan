import unittest
from fractions import Fraction
from unittest.mock import patch
import json
import progress as p


class Progress(unittest.TestCase):
    def setUp(self):
        self.readme = "毎回読むプロダクトポリシー 予定・食事・体重・家計 本人が決める"
        self.cards = {}
        for i,k in enumerate(sorted(p.EXPECTED),1):
            body = "利用目的 受け入れ条件 " + " ".join(p.DESIGN_ANCHORS.get(k,())) + "\n"
            body += "- [x] condition\n"*p.MIN_AC.get(k,1)
            if k in p.LIVE:
                body += "V1 LIVE 1 2026-12-17 case1\nV1 LIVE 2 2026-12-17 case2\n"
            self.cards[k] = dict(status="Done", agreement="合意済み",body=body,
                proof=f"PR #{i} main abcdef1 verify.py --swift --prs合格。\n実環境合格 2026-12-17 report")
        for k in p.FEATURES:
            self.add(f"V1 SAMPLE {k} abcdef1")

    def add(self,line):
        self.cards["S0"]["body"] += line+"\n"

    def result(self):
        return p.assess(self.cards,self.readme)[0]

    def test_scope_and_totals(self):
        self.assertEqual((len(p.FEATURES),len(p.P2),len(p.MIG),len(p.LOCAL)), (28,5,208,199))
        self.assertEqual(set(p.MIN_AC),p.MIG|p.FEATURES)
        self.assertEqual(set(p.DESIGN_ANCHORS),p.DESIGN)
        self.assertTrue(p.LATER < p.LOCAL)
        self.assertEqual(len(p.LATER),13)
        for name,r in self.result().items():
            self.assertEqual(sum(r["weights"].values()),1100 if name=="full" else 1000)
            self.assertEqual(sum(Fraction(100*w,sum(r["weights"].values())) for w in r["weights"].values()),100)
            self.assertTrue(r["complete"])
            self.assertEqual(r["score"],100)
            self.assertEqual(r["parts"],r["weights"])

    def test_unconfirmed_and_partial(self):
        c = self.cards["M14"]
        c.update(status="In Progress",proof="実環境未検証",body="- [x] 1\n- [ ] 2\n")
        self.assertEqual(self.result()["initial"]["parts"]["M14"],0)
        c["body"] += "V1 LIVE 1 2026-12-17 case\n"
        self.assertEqual(self.result()["initial"]["parts"]["M14"],Fraction(35,2))
        self.cards["E2-08"]["agreement"]="一部合意"
        self.assertEqual(self.result()["full"]["parts"]["requirements"],55)
        self.assertEqual(self.result()["initial"]["parts"]["requirements"],46)

    def test_mock_cannot_replace_live(self):
        self.cards["S22"]["proof"]="main abcdef1 模擬合格。実環境未検証"
        self.cards["S22"]["body"]="- [x] A\n- [x] B\n"
        result=self.result()["initial"]
        self.assertFalse(result["complete"])
        self.assertEqual(result["parts"]["S22"],0)
        self.assertEqual(result["parts"]["E4"],Fraction(39,2))

    def test_missing_evidence_and_regression(self):
        self.cards["M01"]["proof"]=""
        self.assertEqual(p.MIG - p.assess(self.cards,self.readme)[1], {"M01","M21"})
        self.cards["E1-02"]["body"]="- [x] one\n"
        self.assertEqual(self.result()["initial"]["parts"]["E1"],45)
        self.add("V1 HOLD E1-01 regression")
        self.assertEqual(self.result()["initial"]["parts"]["E1"],35)
        self.add("V1 CLEAR E1-01 tested")
        self.assertEqual(self.result()["initial"]["parts"]["E1"],45)

    def test_added_and_split(self):
        self.cards["X01"]=self.cards["M01"].copy()
        with self.assertRaises(ValueError):
            self.result()
        self.add("V1 SPLIT X01 M01 required part")
        self.assertEqual(self.result()["full"]["score"],100)
        self.cards["X01"]["status"]="Todo"
        self.assertLess(self.result()["full"]["score"],100)
        self.cards["X01"]["status"]="Done"
        self.add("V1 ADD X02 p2 required new")
        self.cards["X02"]=dict(self.cards["M02"],status="Todo")
        result=self.result()
        self.assertTrue(result["initial"]["complete"])
        self.assertFalse(result["full"]["complete"])
        self.assertEqual(result["full"]["score"],100)
        self.assertEqual(result["full"]["blockers"],["X02"])

    def test_omission_duplicate_and_rounding(self):
        self.cards["M02"]["proof"]=self.cards["M01"]["proof"]
        with self.assertRaises(ValueError):
            self.result()
        del self.cards["M02"]
        with self.assertRaises(ValueError):
            self.result()
        self.assertEqual(p.display(Fraction(1,200)),"0.01")

    def test_fetch_duplicates_across_pages(self):
        node = dict(content=dict(title="M01 sample",body=""),fieldValues=dict(
            pageInfo=dict(hasNextPage=False),nodes=[]))
        def page(more):
            items=dict(totalCount=2,nodes=[node],pageInfo=dict(hasNextPage=more,endCursor="end"))
            project=dict(id="PVT_kwHOBmYCis4BsYkn",updatedAt="stamp",items=items,readme="")
            return json.dumps(dict(data=dict(user=dict(projectV2=project))))
        with patch("progress.subprocess.run") as run:
            run.side_effect=[p.subprocess.CompletedProcess([],0,page(x)) for x in (True,False)]
            with self.assertRaisesRegex(ValueError,"Duplicate"):
                p.fetch()

    def test_baseline_and_independent_arithmetic(self):
        for k in ("D2","D3"):
            self.cards[k]["status"]="In Progress"
        for k in p.LIVE:
            self.cards[k].update(body="- [ ] first\n- [ ] second\n",status="In Progress")
        for k in p.EXTERNAL.keys()|{"E2-08","E5-04"}:
            self.cards[k]["status"]="In Progress"
        for k in ("E2-08","E5-04"):
            self.add("V1 REVOKE "+k+" untested")
        for k in ("E2-08","E2-09","E2-10","E2-11","E2-12"):
            self.cards[k]["agreement"]="一部合意"
        results,done,_ = p.assess(self.cards,self.readme)
        self.assertEqual(len(done),199)
        self.assertEqual(results["initial"]["score"],Fraction(645,10))
        self.assertEqual(results["full"]["score"],Fraction(1423,22))
        self.assertFalse(results["initial"]["complete"])
        self.assertEqual(p.display(results["full"]["score"]),"64.68")

    def test_review_and_local_gate(self):
        self.cards["M118"]["status"]="Todo"
        self.assertFalse(self.result()["initial"]["complete"])
        self.cards["D4"]["body"]=""
        self.assertEqual(self.result()["full"]["parts"]["review"],0)
        with patch.dict(p.WEIGHTS,{"E2":(131,20),"E3":(53,0)}):
            with self.assertRaises(ValueError):
                self.result()

    def test_unverified_label_is_not_evidence(self):
        for ref in ("承認待ち", "模擬", "未確認", "失敗", ""):
            self.assertFalse(p.confirmed("V1 LIVE 1 2026-12-17 " + ref, "V1 LIVE 1"))
        self.assertFalse(p.confirmed("実環境合格 2026-13-01 test", "実環境合格"))
