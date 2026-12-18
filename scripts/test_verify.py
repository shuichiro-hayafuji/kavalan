import argparse
import contextlib
import io
import unittest
from unittest.mock import patch

import verify


def pr(number, parent):
    return dict(number=number, headRefName=str(number), headRefOid=str(number),
                baseRefName=parent, baseRefOid=parent, isCrossRepository=False)


class VerificationTests(unittest.TestCase):
    def setUp(self):
        self.rows = [pr(2, "main"), pr(3, "2"), pr(4, "2")]
        self.graph = {"4": ["2"], "3": ["2"], "2": ["main"], "5": ["3", "4"]}

    def test_merged_branches(self):
        self.assertEqual(verify.audit(self.rows, "main", self.graph, "5"), [3, 4])

    def test_missing_branch(self):
        with self.assertRaisesRegex(ValueError, "#3: head missing"):
            verify.audit(self.rows, "main", self.graph, "4")

    def test_included_but_wrong_parent(self):
        self.rows[1] = pr(3, "4")
        with self.assertRaisesRegex(ValueError, "#3: base"):
            verify.audit(self.rows, "main", self.graph, "5")

    def test_changed_parent(self):
        self.rows[1]["baseRefOid"] = "main"
        with self.assertRaisesRegex(ValueError, "changed base"):
            verify.audit(self.rows, "main", self.graph, "5")

    def test_duplicates_and_cap(self):
        for rows in (self.rows * 2, self.rows * verify.LIMIT):
            with self.assertRaises(ValueError):
                verify.audit(rows, "main", self.graph, "5")

    def test_stop_after_failure(self):
        args = argparse.Namespace(prs_only=False, prs=True, swift=False)
        log = io.StringIO()
        with patch.object(verify, "clean_head", return_value="5"), \
                patch.object(verify, "read", return_value="file.go"), \
                patch.object(verify, "run", side_effect=OSError("missing")) as run, \
                patch.object(verify, "pull_requests") as prs, \
                contextlib.redirect_stderr(log), contextlib.redirect_stdout(log):
            self.assertEqual(verify.verify(args), 1)
            run.assert_called_once()
            prs.assert_not_called()
            self.assertIn("FAILED Whitespace", log.getvalue())

class DomainDependencies(unittest.TestCase):
    def test_package_roles(self):
        module = verify.MODULE
        core = [module + name for name in sorted(verify.BUSINESS)]
        good = core + [module + "internal/postgres " + module + "internal/finance/application"]
        verify.package_dependencies(good)
        for package, dep in (
                ("internal/newarea", "time"),
                ("internal/finance/domain/new", "time"),
                ("internal/finance/domain", "net/http"),
                ("internal/finance/application", module + "consult"),
                ("internal/plan/skills", "net/http"),
                ("internal/plan/skills", module + "internal/postgres"),
                ("internal/postgres", module + "consult"),
                ("consult", module + "internal/plan"), ("consult", "os"),
                ("internal/identity", module + "internal/identity/internal/testoidc")):
            with self.subTest(package=package, dep=dep), self.assertRaises(ValueError):
                verify.package_dependencies(good + [module + package + " " + dep])
        verify.package_dependencies(good + [module + "internal/identity " +
                                             module + "internal/identity/internal/testoidc"], fixtures=True)

    def test_boundaries(self):
        module = "github.com/shuichiro-hayafuji/kavalan/"
        core = module + "forecast"
        domain = module + "internal/finance/domain"
        app = module + "internal/finance/application"
        valid = [core + " time", domain + " " + core, app + " " + domain]
        health = module + "internal/health/domain"
        meals = module + "internal/health/application"
        valid += [health + " time", meals + " " + health]
        plan = module + "internal/dayplan"
        delivery = plan + "/application"
        valid += [plan + " unicode/utf8", delivery + " context " + plan]
        consultation = module + "internal/consultation/domain"
        session = module + "internal/consultation/application"
        valid += [consultation + " strings", session + " encoding/json io " + consultation]
        fact_input = module + "internal/finance/input"
        pay_input = fact_input + "/pay"
        valid += [pay_input + " regexp strconv strings"]
        valid += [" ".join([fact_input, pay_input, "regexp strconv unicode/utf8", app, domain])]
        weekly = module + "internal/weekly/application"
        valid += [" ".join([weekly, domain, health, plan])]
        candidates = plan + "/input"
        dates = module + "internal/datetext"
        valid += [dates + " regexp time", candidates + " " + plan + " " + dates]
        verify.domain_dependencies(valid)
        for package, dep in [(candidates, fact_input), (candidates, "net/http"),
                             (candidates, module + "internal/msgraph"), (dates, plan),
                             (pay_input, module + "consult"), (pay_input, "net/http"),
                             (pay_input, fact_input), (pay_input, "database/sql"), (weekly, "net/http"), (weekly, "database/sql"), (weekly, delivery),
                             (weekly, module + "consult"), (weekly, session), (weekly, module + "internal/postgres"),
                             (fact_input, module + "consult"), (fact_input, "net/http"), (fact_input, "database/sql"),
                             (fact_input, fact_input + "/httpapi"), (fact_input, module + "internal/plan"),
                             (consultation, session), (session, "net/http"),
                             (session, app), (consultation, "encoding/json"), (plan, delivery), (plan, "context"), (delivery, "os"),
                             (delivery, module + "internal/msgraph"), (health, "image"), (health, meals), (meals, "net/http"),
                             (meals, "database/sql"), (meals, domain), (app, health),
                             (core, "net/http"), (domain, app), (app, "database/sql"),
                             (domain, module + "consult"), (app, module + "internal/plan"),
                             (domain + "/nested", "os"), (app, module + "internal/finance/adapter")]:
            with self.subTest(package=package, dep=dep), self.assertRaises(ValueError):
                verify.domain_dependencies(valid + [package + " " + dep])
        with self.assertRaises(ValueError):
            verify.domain_dependencies(valid[:-1])
