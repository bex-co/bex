#!/usr/bin/env python3
"""Split internal/controller's Ginkgo suite (TestControllers) into balanced shards.

operator-test.yml runs the suite, about 17 minutes on one runner, as several
jobs. Each job prints its share of the package's test files as
-ginkgo.focus-file flags. Every job computes the same split, and the split
covers each *_test.go file in the package exactly once. So no spec is left out
when files come and go; only the balance depends on the recorded times.

    python3 hack/controller_shard.py SHARD TOTAL          # SHARD from 1; one flag per line
    python3 hack/controller_shard.py --update REPORT.json  # record times from a Ginkgo JSON report

A file with no recorded time counts as the median of the recorded ones.
Record the times again when the shards' run times drift apart:

    go test ./internal/controller -run '^TestControllers$' -args -ginkgo.json-report=/tmp/report.json
"""

from __future__ import annotations

import collections
import json
import pathlib
import statistics
import sys

HACK = pathlib.Path(__file__).resolve().parent
PACKAGE = HACK.parent / "internal" / "controller"
TIMES = HACK / "controller-spec-seconds.json"


def test_files() -> list[str]:
    return sorted(path.name for path in PACKAGE.glob("*_test.go"))


def split(files: list[str], times: dict[str, float], total: int) -> list[list[str]]:
    """Longest first onto the least loaded shard; ties go to the lower shard."""
    recorded = [seconds for seconds in times.values() if seconds > 0]
    default = statistics.median(recorded) if recorded else 1.0
    weight = {name: times.get(name, default) for name in files}
    shards: list[list[str]] = [[] for _ in range(total)]
    load = [0.0] * total
    for name in sorted(files, key=lambda name: (-weight[name], name)):
        i = load.index(min(load))
        shards[i].append(name)
        load[i] += weight[name]
    return shards


def update(report: str) -> None:
    seconds: collections.Counter = collections.Counter({name: 0.0 for name in test_files()})
    for suite in json.loads(pathlib.Path(report).read_text()):
        for spec in suite.get("SpecReports", []):
            if spec.get("LeafNodeType") == "It":
                name = pathlib.Path(spec["LeafNodeLocation"]["FileName"]).name
                seconds[name] += spec["RunTime"] / 1e9
    TIMES.write_text(json.dumps({name: round(value, 1) for name, value in sorted(seconds.items())}, indent=1) + "\n")


def main(argv: list[str]) -> int:
    if len(argv) == 2 and argv[0] == "--update":
        update(argv[1])
        return 0
    if len(argv) != 2 or not all(arg.isdigit() for arg in argv) or not 1 <= int(argv[0]) <= int(argv[1]):
        print(__doc__, file=sys.stderr)
        return 2
    shard, total = int(argv[0]), int(argv[1])
    for name in split(test_files(), json.loads(TIMES.read_text()), total)[shard - 1]:
        print("-ginkgo.focus-file=/" + name.replace(".", r"\.") + "$")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
