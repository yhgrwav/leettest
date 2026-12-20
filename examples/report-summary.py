#!/usr/bin/env python3
"""Summarize leettest run or compare JSON for a CI job's Markdown output."""

import argparse
import json
from pathlib import Path
import re


LATENCY_KEYS = {"p50", "p90", "p95", "p99", "p999"}
REASONS = {
    "not_comparable", "method_invalid", "invalid", "incomplete", "generator",
    "stream", "few_observations", "base_zero", "censored", "nothing_sent",
    "client_errors", "not_measured", "broke_at_first", "lower_bound", "run_limit",
}
VERDICTS = {"pass", "fail", "unknown"}


def label(value):
    """Keep a label inside one Markdown cell, including hostile report input."""
    if not isinstance(value, str) or not value:
        return "—"
    return "".join(
        c if c.isalnum() or c in " /.-" else f"&#{ord(c)};"
        for c in value if c.isprintable()
    )


def count(value):
    return value if type(value) is int and value >= 0 else None


def duration(value, divisor):
    if count(value) is None:
        return "—"
    # Render precisely from integer units, without rounding away nanoseconds.
    whole, remainder = divmod(value, divisor)
    fraction = str(remainder).zfill(len(str(divisor)) - 1).rstrip("0")
    return f"{whole}{'.' + fraction if fraction else ''} ms"


def quantile(value):
    if not isinstance(value, dict):
        return "—"
    if count(value.get("ns")) is not None:
        measured = duration(value["ns"], 1000000)
    else:
        measured = duration(value.get("us"), 1000)
    if value.get("lower_bound") is True and measured != "—":
        return "≥ " + measured
    return measured


def percent(value):
    if isinstance(value, str) and re.fullmatch(r"[0-9]{1,3}(?:\.[0-9]{1,3})?%", value):
        if float(value[:-1]) <= 100:
            return value
    return "—"


def share(row):
    if not isinstance(row, dict):
        return "—"
    bad, total = count(row.get("bad")), count(row.get("total"))
    if bad is None or total is None or total == 0 or bad > total:
        return "—"
    return f"{bad}/{total} (≈ {100 * bad / total:.6g}%)"


def capacity(row):
    if not isinstance(row, dict) or count(row.get("rps")) is None:
        return "—"
    symbols = {"exact": "", "lower": "≥ ", "upper": "< "}
    bound = row.get("bound")
    if not isinstance(bound, str) or bound not in symbols:
        return "—"
    return f"{symbols[bound]}{row['rps']} RPS"


def verdict(row):
    value = row.get("verdict")
    return value if isinstance(value, str) and value in VERDICTS else "unknown"


def compare_values(row):
    key = row.get("key")
    if key == "p99":
        values = (quantile(row.get("base_p99")), quantile(row.get("new_p99")))
    elif key == "errors":
        values = (share(row.get("base_errors")), share(row.get("new_errors")))
    elif key == "capacity":
        values = (capacity(row.get("base_capacity")), capacity(row.get("new_capacity")))
    else:
        return "—", "—"
    return " → ".join(values), percent(row.get("limit_percent"))


def run_values(row):
    key = row.get("key")
    if isinstance(key, str) and key in LATENCY_KEYS:
        return quantile(row.get("value")), duration(row.get("limit_us"), 1000)
    if key == "errors":
        return share(row), percent(row.get("limit_percent"))
    return "—", "—"


def reason(row, status):
    value = row.get("reason")
    if isinstance(value, str) and value in REASONS:
        return label(value)
    return {"pass": "Within limit", "fail": "Limit missed",
            "unknown": "Could not decide", "unchecked": "No configured limit"}[status]


def table(rows, compare, valid):
    if not rows:
        return []
    lines = ["", "| Method | Check | Measured | Limit | Result | Reason |",
             "| --- | --- | --- | --- | --- | --- |"]
    known_keys = {"p99", "errors", "capacity"} if compare else LATENCY_KEYS | {"errors"}
    for row in rows:
        key = row.get("key")
        if not isinstance(key, str) or key not in known_keys:
            continue
        measured, limit = compare_values(row) if compare else run_values(row)
        status = verdict(row) if limit != "—" else "unchecked"
        if not valid and status == "pass":
            status = "unknown"
        if measured == "—" or measured.startswith("— →") or measured.endswith("→ —"):
            if status == "pass":
                status = "unknown"
        lines.append(f"| {label(row.get('method'))} | {key} | {measured} | {limit} | "
                     f"{status.upper()} | {reason(row, status)} |")
    return lines if len(lines) > 3 else []


def observations(report):
    rows = read_rows(report, "methods")
    if not rows:
        return []
    lines = ["", "| Method | p99 | Failed / sent |", "| --- | --- | --- |"]
    for row in rows:
        latency = row.get("latency")
        p99 = quantile(latency.get("p99")) if isinstance(latency, dict) else "—"
        failed, sent = count(row.get("failed")), count(row.get("sent"))
        calls = f"{failed}/{sent}" if failed is not None and sent is not None else "—"
        lines.append(f"| {label(row.get('method'))} | {p99} | {calls} |")
    return lines


def read_rows(report, key):
    rows = report.get(key)
    if rows is None:
        return []
    if not isinstance(rows, list) or not all(isinstance(row, dict) for row in rows):
        raise ValueError("unsupported report")
    return rows


def summarize(report, exit_code, missing_baseline):
    if not isinstance(report, dict) or type(report.get("schema_version")) is not int or report["schema_version"] != 1:
        raise ValueError("unsupported report")
    mode = report.get("mode")
    if mode not in ("run", "compare"):
        raise ValueError("unsupported report")
    compare = mode == "compare"
    rows = read_rows(report, "checks" if compare else "thresholds")
    values = compare_values if compare else run_values
    checked = [row for row in rows if values(row)[1] != "—"]
    valid = report.get("comparable") is True if compare else report.get("outcome") == "complete"
    if compare and not valid:
        outcome = "UNKNOWN — Not comparable"
        action = "Repeat both runs under matching test conditions."
    elif not compare and not valid:
        outcome = "UNKNOWN — Run did not complete validly"
        action = "Investigate the run and repeat before making a decision."
    elif not checked:
        outcome = "No configured limits"
        action = "Choose limits before using the report as a release check."
    elif exit_code == 4 or any(verdict(row) == "fail" for row in checked):
        outcome = "FAIL — Configured limit missed"
        action = "Investigate the missed limit and repeat the check."
    elif (exit_code or any(verdict(row) != "pass" for row in checked)
          or (compare and report.get("verdict") != "pass")
          or any("—" in values(row)[0] for row in checked)):
        outcome = "UNKNOWN — Could not decide"
        action = "Resolve the undecided checks before relying on the result."
    else:
        outcome = "PASS — Configured limits met"
        action = "Use the checked limits to inform the next development step."
    if missing_baseline:
        lines = ["## LeetTest summary", "", "**Missing baseline — No comparison available**",
                 "", f"Current report – {outcome}"]
        action = "Record a comparable reference report and repeat the comparison."
    else:
        lines = ["## LeetTest summary", "", f"**{outcome}**"]
    lines.extend(table(rows, compare, valid))
    if not compare and not checked:
        lines.extend(observations(report))
    lines.extend(["", f"Next step — {action}"])
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--exit-code", type=int, required=True, choices=range(256),
                        metavar="CODE", help="exit code from leettest or leettest compare")
    parser.add_argument("--missing-baseline", action="store_true", help="no reference report exists yet")
    parser.add_argument("report", nargs="?", type=Path, help="run or compare JSON report")
    args = parser.parse_args()
    if args.report is None and args.missing_baseline:
        print("## LeetTest summary\n\n**Missing baseline — No comparison available**\n\n"
              "Next step — Record a comparable reference report.")
        return args.exit_code
    try:
        if args.report is None:
            raise ValueError("no report")
        report = json.loads(args.report.read_text(encoding="utf-8"))
        print(summarize(report, args.exit_code, args.missing_baseline))
    except (OSError, ValueError, UnicodeError, RecursionError, OverflowError):
        print("## LeetTest summary\n\n**Report unavailable**\n\n"
              "Next step — Check that the job produced readable JSON with a supported schema.")
        return args.exit_code or 1
    return args.exit_code

if __name__ == "__main__":
    raise SystemExit(main())
