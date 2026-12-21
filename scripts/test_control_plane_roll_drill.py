"""Tests for scripts/control-plane-roll-drill/report.py (w9/m1192).

The drill is a manual gate on a disposable CAPD cluster; its verdict is this
report's. These runs are synthetic: a clean roll passes, and each way the
2026-12-11 roll hurt the workers fails it on its own.
"""

import datetime
import importlib.util
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("drill_report", os.path.join(HERE, "control-plane-roll-drill", "report.py"))
report = importlib.util.module_from_spec(spec)
spec.loader.exec_module(report)

T0 = 1_796_979_540  # 2026-12-11T08:59:00Z


def iso(t):
    return datetime.datetime.fromtimestamp(t, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000000Z")


class Run:
    """A synthetic run: two workers renewing every 10 s for 300 s, sampled
    every 5 s, both web endpoints always ready and every request answered."""

    def __init__(self):
        self.dir = tempfile.mkdtemp()
        self.renew_gaps = {}  # node -> (from, to): no renewal in between
        self.ready = {}  # (node, t) -> status
        self.taints = set()
        self.no_endpoint_at = set()
        self.failed_requests = set()
        self.replaced = False
        self.dropped_samples = set()
        self.unread = set()

    def write(self):
        with open(f"{self.dir}/t0", "w") as f:
            f.write(f"{T0}\n")
        with open(f"{self.dir}/rolled_at", "w") as f:
            f.write(f"{T0 + 240}\n")
        with open(f"{self.dir}/leases.tsv", "w") as f:
            for t in range(T0 - 15, T0 + 300, 5):
                if t in self.dropped_samples:
                    continue
                for node in ("w1", "w2"):
                    lo, hi = self.renew_gaps.get(node, (0, 0))
                    renew = (t // 10) * 10
                    if lo <= renew < hi:
                        renew = (lo // 10) * 10
                    renewed = "-" if node in self.unread else iso(renew)
                    taint = "1" if (node, t) in self.taints else "0"
                    f.write(f"{t}\t{node}\t{renewed}\t{self.ready.get((node, t), 'True')}\t{taint}\n")
        with open(f"{self.dir}/endpoints.tsv", "w") as f:
            for t in range(T0 - 15, T0 + 300, 5):
                f.write(f"{t}\t{1 if t in self.no_endpoint_at else 2}\n")
        with open(f"{self.dir}/prober.log", "w") as f:
            for t in range(T0 - 15, T0 + 300):
                f.write(f"{t} {'503' if t in self.failed_requests else '200'}\n")
        with open(f"{self.dir}/workers-before.txt", "w") as f:
            f.write("md-0-a\nmd-0-b\n")
        with open(f"{self.dir}/workers-after.txt", "w") as f:
            f.write("md-0-a\nmd-0-c\n" if self.replaced else "md-0-a\nmd-0-b\n")
        open(f"{self.dir}/missed.tsv", "w").close()
        return self.dir


class ReportTest(unittest.TestCase):
    def failures(self, run):
        _, failures = report.judge(run.write(), 20)
        return failures

    def test_a_clean_roll_passes(self):
        figures, failures = report.judge(Run().write(), 20)
        self.assertEqual(failures, [])
        # Renewals every 10 s, samples every 5 s: never seen older than 5 s.
        self.assertIn("worker w1: longest lease gap 5 s", figures[0])

    def test_a_lease_gap_over_the_limit_fails(self):
        run = Run()
        # 2026-12-11: a worker's lease stopped for about 80 s.
        run.renew_gaps["w2"] = (T0 + 30, T0 + 110)
        failures = self.failures(run)
        self.assertEqual(len(failures), 1, failures)
        self.assertIn("worker w2's lease went 75 s without a renewal", failures[0])

    def test_one_missed_renewal_passes(self):
        run = Run()
        run.renew_gaps["w1"] = (T0 + 30, T0 + 50)  # the 40 s renewal missed: seen 15 s old
        self.assertEqual(self.failures(run), [])

    def test_two_missed_renewals_fail(self):
        run = Run()
        run.renew_gaps["w1"] = (T0 + 30, T0 + 60)  # seen 25 s old
        self.assertEqual(len(self.failures(run)), 1)

    def test_missed_samples_cost_resolution_not_a_false_gap(self):
        run = Run()
        run.dropped_samples = set(range(T0 + 20, T0 + 40, 5))  # four reads in a row fail
        self.assertEqual(self.failures(run), [])

    def test_a_lease_never_read_fails(self):
        run = Run()
        run.unread.add("w2")
        self.assertIn("worker w2's lease went inf s without a renewal", self.failures(run)[0])

    def test_a_lease_that_stops_for_good_fails(self):
        run = Run()
        run.renew_gaps["w1"] = (T0 + 200, T0 + 10_000)
        self.assertTrue(any("w1's lease went" in f for f in self.failures(run)))

    def test_an_unknown_node_fails(self):
        run = Run()
        run.ready[("w1", T0 + 85)] = "Unknown"
        run.ready[("w1", T0 + 90)] = "Unknown"
        self.assertEqual(self.failures(run), ["worker w1 was Ready=Unknown in 2 samples, from t+85 s to t+90 s"])

    def test_a_node_that_joins_during_the_roll_is_not_a_worker(self):
        run = Run()
        run.write()
        with open(f"{run.dir}/leases.tsv", "a") as f:
            f.write(f"{T0 + 100}\tcp-new\t-\tFalse\t0\n")  # before kubeadm labels it control-plane
        _, failures = report.judge(run.dir, 20)
        self.assertEqual(failures, [])

    def test_an_unreachable_taint_fails(self):
        run = Run()
        run.taints.add(("w2", T0 + 90))
        self.assertEqual(self.failures(run), ["worker w2 was tainted node.kubernetes.io/unreachable"])

    def test_a_lost_endpoint_fails(self):
        run = Run()
        run.no_endpoint_at.add(T0 + 90)
        self.assertEqual(self.failures(run), ["the web workload lost a ready endpoint in 1 samples"])

    def test_a_failed_request_fails(self):
        run = Run()
        run.failed_requests.add(T0 + 91)
        self.assertEqual(len(self.failures(run)), 1)

    def test_a_failure_before_the_roll_does_not_count(self):
        run = Run()
        run.failed_requests.add(T0 - 5)
        self.assertEqual(self.failures(run), [])

    def test_a_replaced_worker_fails(self):
        run = Run()
        run.replaced = True
        self.assertIn("worker Machines changed during the roll", self.failures(run)[0])

    def test_main_exits_one_on_failure(self):
        run = Run()
        run.renew_gaps["w1"] = (T0 + 30, T0 + 110)
        self.assertEqual(report.main(["report.py", run.write(), "20"]), 1)
        self.assertEqual(report.main(["report.py", Run().write()]), 0)


if __name__ == "__main__":
    unittest.main()
