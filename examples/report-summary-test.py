"""Contract checks for the example's Markdown and exit status."""

import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).with_name("report-summary.py")


def run_report(verdict="pass", outcome="complete"):
    return {
        "schema_version": 1, "mode": "run", "outcome": outcome,
        "target": "secret.example", "labels": {"token": "SECRET"},
        "thresholds": [{
            "method": "/wallet.Pay/Send", "key": "p99", "verdict": verdict,
            "reason": "generator" if verdict == "unknown" else None,
            "limit_us": 100000,
            "value": {"ns": 80000000, "us": 80000, "lower_bound": False},
        }],
    }


def comparison(verdict="fail", comparable=True):
    return {
        "schema_version": 1, "mode": "compare", "compared_mode": "run",
        "comparable": comparable, "verdict": verdict,
        "base": {"path": "SECRET", "labels": {"token": "SECRET"}},
        "new": {"path": "SECRET"},
        "differences": [] if comparable else [{"field": "target", "base": "SECRET", "new": "SECRET"}],
        "checks": [{
            "method": "/wallet.Pay/Send", "key": "p99", "verdict": verdict,
            "reason": "not_comparable" if not comparable else None,
            "why": "SECRET", "limit_percent": "20%",
            "base_p99": {"ns": 80000000, "us": 80000, "lower_bound": False},
            "new_p99": {"ns": 104000000, "us": 104000, "lower_bound": False},
        }],
    }


class SummaryTest(unittest.TestCase):
    def invoke(self, report, code=0, *flags):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "SECRET.json"
            if report is not None:
                path.write_text(report if isinstance(report, str) else json.dumps(report))
            process = subprocess.run(
                [sys.executable, str(SCRIPT), "--exit-code", str(code), *flags, str(path)],
                text=True, capture_output=True, check=False,
            )
        self.assertNotIn("SECRET", process.stdout + process.stderr)
        self.assertNotIn("secret.example", process.stdout + process.stderr)
        return process

    def test_run_pass(self):
        result = self.invoke(run_report())
        self.assertEqual(result.returncode, 0)
        for value in ("PASS", "/wallet.Pay/Send", "80 ms", "100 ms"):
            self.assertIn(value, result.stdout)

    def test_run_fail_and_invalid(self):
        failure = self.invoke(run_report("fail"), 4)
        self.assertEqual(failure.returncode, 4)
        self.assertIn("FAIL", failure.stdout)
        invalid = self.invoke(run_report("unknown", "invalid"), 2)
        self.assertEqual(invalid.returncode, 2)
        self.assertIn("UNKNOWN", invalid.stdout)
        self.assertIn("generator", invalid.stdout)

    def test_compare_regression_and_pass(self):
        result = self.invoke(comparison(), 4)
        self.assertEqual(result.returncode, 4)
        for value in ("FAIL", "80 ms", "104 ms", "20%", "Next step"):
            self.assertIn(value, result.stdout)
        good = comparison("pass")
        good["checks"][0]["limit_percent"] = "30%"
        self.assertIn("PASS", self.invoke(good).stdout)

    def test_incomparable(self):
        result = self.invoke(comparison("unknown", False), 2)
        self.assertEqual(result.returncode, 2)
        self.assertIn("Not comparable", result.stdout)
        self.assertIn("UNKNOWN", result.stdout)
        self.assertNotIn("PASS", result.stdout)

    def test_no_limit_or_baseline(self):
        report = run_report()
        report["thresholds"] = None
        report["methods"] = [{"method": "/wallet.Pay/Send", "failed": 0, "sent": 200,
                              "latency": {"p99": {"ns": 80000000}}}]
        result = self.invoke(report)
        self.assertIn("No configured limits", result.stdout)
        self.assertIn("80 ms", result.stdout)
        self.assertIn("0/200", result.stdout)
        result = self.invoke(report, 0, "--missing-baseline")
        self.assertIn("Missing baseline", result.stdout)
        self.assertNotIn("PASS", result.stdout)
        compare = comparison(None)
        compare["checks"][0]["limit_percent"] = None
        self.assertIn("No configured limits", self.invoke(compare).stdout)

    def test_incomparable_and_invalid_never_print_pass(self):
        for report in (comparison("pass", False), run_report("pass", "invalid")):
            with self.subTest(report=report):
                result = self.invoke(report, 2)
                self.assertNotIn("PASS", result.stdout)
                self.assertIn("UNKNOWN", result.stdout)

    def test_censored_quantiles_keep_bound(self):
        report = comparison("unknown")
        report["checks"][0]["new_p99"]["lower_bound"] = True
        report["checks"][0]["reason"] = "censored"
        result = self.invoke(report, 2)
        self.assertIn("≥ 104 ms", result.stdout)
        self.assertIn("censored", result.stdout)
        self.assertNotIn("PASS", result.stdout)

    def test_capacity_comparison_and_error_check(self):
        report = comparison("unknown")
        report["compared_mode"] = "breakpoint"
        report["checks"] = [{"key": "capacity", "method": "wallet.Pay/Send",
                             "limit_percent": "20%", "verdict": "unknown",
                             "base_capacity": {"rps": 100, "bound": "lower"},
                             "new_capacity": {"rps": 80, "bound": "exact"},
                             "reason": "lower_bound"}]
        result = self.invoke(report, 2)
        self.assertIn("≥ 100 RPS → 80 RPS", result.stdout)
        report = run_report("fail")
        report["thresholds"] = [{"method": "/wallet.Pay/Send", "key": "errors", "bad": 5,
                                 "total": 100, "verdict": "fail", "limit_percent": "1%"}]
        result = self.invoke(report, 4)
        self.assertIn("5/100 (≈ 5%)", result.stdout)

    def test_error_share_near_threshold_is_marked_approximate(self):
        report = run_report("fail")
        report["thresholds"] = [{"method": "/wallet.Pay/Send", "key": "errors", "bad": 1000001,
                                 "total": 100000000, "verdict": "fail", "limit_percent": "1%"}]
        result = self.invoke(report, 4)
        self.assertIn("1000001/100000000 (≈ 1%", result.stdout)
        self.assertIn("FAIL", result.stdout)

    def test_read_errors(self):
        for invalid in (None, "{bad", {"schema_version": 2, "mode": "run"}):
            with self.subTest(invalid=invalid):
                result = self.invoke(invalid, 1)
                self.assertEqual(result.returncode, 1)
                self.assertIn("Report unavailable", result.stdout)
                self.assertNotIn("PASS", result.stdout)
        self.assertEqual(self.invoke(None).returncode, 1)

    def test_escape_and_allowlist(self):
        report = comparison()
        report["checks"][0]["method"] = "|<img src=x>\n[click](https://bad) `x`"
        report["checks"][0]["reason"] = "SECRET"
        result = self.invoke(report, 4)
        self.assertNotIn("<img", result.stdout)
        self.assertNotIn("[click](https://bad)", result.stdout)
        self.assertNotIn("`x`", result.stdout)
        self.assertIn("&#124;", result.stdout)


if __name__ == "__main__":
    unittest.main()
