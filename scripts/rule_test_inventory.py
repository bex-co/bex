#!/usr/bin/env python3
"""rule_test_inventory.py — list every assertion the alert-rule unit tests make.

The promtool tests in deploy/gitops/base/rules/*_test.yml are split and moved to
keep scripts/gitops-validate.sh fast (w37/m1140). This prints what they assert,
one sorted line per expectation, so a reorganisation can show it dropped none:

  alert <alertname> @<eval_time> -  |  alert <alertname> @<eval_time> {labels}
  promql <expr> @<eval_time> -      |  promql <expr> @<eval_time> <labels> = <value>

The file and group are left out, so moving a group changes nothing, and an
eval_time is spelled one way (361m is 6h1m). Reads YAML with yq.

  python3 scripts/rule_test_inventory.py [DIR]          # print the inventory
  python3 scripts/rule_test_inventory.py --against REV  # compare with git REV; exit 1 on a difference
"""

import argparse
import collections
import json
import pathlib
import re
import subprocess
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
RULES = "deploy/gitops/base/rules"
_MS = {"y": 31536000000, "w": 604800000, "d": 86400000, "h": 3600000, "m": 60000, "s": 1000, "ms": 1}


def canonical_duration(text) -> str:
    parts = re.findall(r"(\d+)(ms|[ywdhms])", str(text))
    if not parts or "".join(n + u for n, u in parts) != str(text).strip():
        raise ValueError(f"not a Prometheus duration: {text!r}")
    ms, out = sum(int(n) * _MS[u] for n, u in parts), ""
    for unit in ("h", "m", "s", "ms"):
        if ms >= _MS[unit]:
            out, ms = out + f"{ms // _MS[unit]}{unit}", ms % _MS[unit]
    return out or "0s"


def _labels(labels) -> str:
    text = {k: "true" if v is True else "false" if v is False else str(v) for k, v in (labels or {}).items()}
    return "{" + ",".join(f"{k}={json.dumps(v)}" for k, v in sorted(text.items())) + "}"


def assertions(test_file: dict) -> list[str]:
    """The inventory lines of one parsed test file."""
    lines = []
    for group in test_file.get("tests") or []:
        for case in group.get("alert_rule_test") or []:
            head = f"alert {case['alertname']} @{canonical_duration(case['eval_time'])}"
            lines += [f"{head} {_labels(a.get('exp_labels'))}" for a in case.get("exp_alerts") or []] or [f"{head} -"]
        for case in group.get("promql_expr_test") or []:
            head = f"promql {' '.join(str(case['expr']).split())} @{canonical_duration(case['eval_time'])}"
            samples = case.get("exp_samples") or []
            lines += [f"{head} {' '.join(str(s.get('labels', '')).split())} = {s.get('value')}" for s in samples] or [
                f"{head} -"
            ]
    return lines


def inventory(directory: pathlib.Path) -> list[str]:
    lines = []
    for path in sorted(directory.glob("*_test.yml")):
        out = subprocess.run(["yq", "-o=json", "-I=0", ".", str(path)], capture_output=True, text=True, check=True)
        lines += assertions(json.loads(out.stdout or "{}") or {})
    if not lines:
        raise SystemExit(f"rule_test_inventory: no assertions in {directory}/*_test.yml")
    return sorted(lines)


def inventory_at(rev: str) -> list[str]:
    names = subprocess.run(["git", "ls-tree", "--name-only", f"{rev}:{RULES}"], cwd=ROOT, capture_output=True,
                           text=True, check=True).stdout.split()
    with tempfile.TemporaryDirectory() as tmp:
        for name in (n for n in names if n.endswith("_test.yml")):
            blob = subprocess.run(["git", "show", f"{rev}:{RULES}/{name}"], cwd=ROOT, capture_output=True, check=True)
            (pathlib.Path(tmp) / name).write_bytes(blob.stdout)
        return inventory(pathlib.Path(tmp))


def compare(before: list[str], after: list[str]) -> tuple[list[str], list[str]]:
    """The lines before holds more often than after (dropped), and the reverse (added)."""
    b, a = collections.Counter(before), collections.Counter(after)
    return sorted((b - a).elements()), sorted((a - b).elements())


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("directory", nargs="?", default=str(ROOT / RULES))
    parser.add_argument("--against", metavar="REV", help="compare DIRECTORY with the test files at git REV")
    args = parser.parse_args(argv)
    now = inventory(pathlib.Path(args.directory))
    if not args.against:
        print("\n".join(now))
        return 0
    dropped, added = compare(inventory_at(args.against), now)
    print("".join(f"- {line}\n" for line in dropped) + "".join(f"+ {line}\n" for line in added), end="")
    alerts = sum(line.startswith("alert ") for line in now)
    verdict = "differs from" if dropped or added else "identical to"
    print(f"{verdict} {args.against}: {len(now)} assertions ({alerts} alert, {len(now) - alerts} promql), "
          f"{len(dropped)} dropped, {len(added)} added")
    return 1 if dropped or added else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
