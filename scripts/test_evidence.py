import unittest

import evidence
import verify


class EvidenceTests(unittest.TestCase):
    def test_merged_and_independent_tips(self):
        rows = [dict(number=n, headRefOid=str(n)) for n in range(1, 6)]
        graph = {"2": ["1"], "3": ["1"], "4": ["2", "3"], "5": ["1"]}
        self.assertEqual(verify.git_tips(rows, graph, [2, 4, 5]), [4, 5])

    def test_missing_or_duplicate_row(self):
        source = "| [E1-01](one) |\n| [E1-02](two) |"
        one = "| E1-01 | case | consult.TestA | gap |\n"
        two = "| E1-02 | case | — | gap |\n"
        self.assertEqual(evidence.matrix(source, one + two)["E1-02"], [])
        for review in (one, one + two + one, one + two.replace("gap", "")):
            with self.assertRaises(ValueError):
                evidence.matrix(source, review)

    def test_requires_named_test_and_no_skipped_subtest(self):
        rows = {"E1-01": ["consult.TestA"]}
        event = dict(Action="pass", Package=evidence.MODULE + "consult", Test="TestA")
        evidence.check(rows, [event])
        for events in ([], [dict(event, Package=evidence.MODULE + "other")],
                       [dict(event, Action="skip")], [dict(event, Test="TestA/one")],
                       [event, dict(event, Test="TestA/one", Action="skip")],
                       [event, dict(event, Action="fail")]):
            with self.assertRaises(ValueError):
                evidence.check(rows, events)
