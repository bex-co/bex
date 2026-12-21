"""Tests for scripts/tenant-roll-drill/report.py (w9/m1194).

The drill is a manual gate on a disposable CAPD cluster; its verdict is this
report's. These runs are synthetic: a clean roll passes, and each way the
2026-12-14 roll hurt a service fails it on its own.
"""

import importlib.util
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("tenant_drill_report", os.path.join(HERE, "tenant-roll-drill", "report.py"))
report = importlib.util.module_from_spec(spec)
spec.loader.exec_module(report)

T0 = 1_797_222_300  # 2026-12-14T04:25:00Z


class Run:
    """A synthetic roll of two nodes, old-1 and old-2: web-one is handed over
    and disk-one moves once, each to a new node, in a 200 s run."""

    def __init__(self):
        self.dir = tempfile.mkdtemp()
        # service, pod, node, created
        self.pods = [
            ("web-one", "web-one-a", "old-1", -60), ("web-one", "web-one-b", "new-1", 30),
            ("disk-one", "disk-one-a", "old-2", -60), ("disk-one", "disk-one-b", "new-2", 100),
            ("pg", "pg-0", "old-2", -60), ("pg", "pg-0", "new-2", 101),
            ("headroom", "headroom-a", "old-2", -10), ("headroom", "headroom-b", "old-1", 40),
            ("disk-prepull", "dskpul-disk-one-x", "new-2", 80),
        ]
        self.last = {("disk-one-a", -60): 100}  # each pod's last sample, else the run's
        self.down = {"web-one": set(), "disk-one": set(range(100, 110)), "pg": set(range(100, 115))}
        self.releases = {"ready": 2, "timeout": 0, "node_not_ready": 0, "no_node": 0}
        self.holds = 2
        self.relaxed = 0
        self.recorded = [(20, "DrainHeld", "m-1"), (45, "DrainReleased", "m-1"), (75, "DrainHeld", "m-2"), (98, "DrainReleased", "m-2")]

    def write(self):
        def put(name, lines):
            with open(f"{self.dir}/{name}", "w") as f:
                f.writelines(line + "\n" for line in lines)

        put("t0", [str(T0)])
        put("nodes-before.txt", ["old-1", "old-2"])
        put("pods.tsv", ["\t".join(str(v) for v in (T0 + self.last.get((p, c), 200), s, p, n, T0 + c, T0 + c, T0 + c + 8, T0 + c + 9, "Running")) for s, p, n, c in self.pods])
        put("prober.log", [f"{T0 + t} {s} {'down' if t in down else 'up'}" for t in range(-10, 200) for s, down in self.down.items()])
        put("metrics.txt", [f"bex_drain_guard_holds_total {self.holds}", f"bex_drain_guard_steering_relaxed_total {self.relaxed}"]
            + [f'bex_drain_guard_releases_total{{reason="{r}"}} {n}' for r, n in self.releases.items()])
        put("events.tsv", [f"{T0 + t}\t{reason}\t{machine}\tnote" for t, reason, machine in self.recorded])
        put("pod-events.tsv", [f"{T0 + t}\t{pod}\t{reason}\t-" for t, pod, reason in (
            (99, "disk-one-a", "Killing"), (102, "disk-one-b", "SuccessfulAttachVolume"), (103, "disk-one-b", "Pulling"),
            (107, "disk-one-b", "Pulled"), (108, "disk-one-b", "Started"))])
        return self.dir


class ReportTest(unittest.TestCase):
    def failures(self, run):
        return report.judge(run.write())[1]

    def assertOnly(self, run, want):
        got = self.failures(run)
        self.assertEqual(len(got), 1, got)
        self.assertIn(want, got[0])

    def test_a_clean_roll_passes_and_shows_where_the_outage_went(self):
        figures, failures = report.judge(Run().write())
        self.assertEqual(failures, [])
        self.assertIn("disk-one: 1 instance(s) replaced by 1, down t+100..109 s", figures)
        self.assertIn("  9 s from the old instance's end to Ready: detach, attach 2 s, mount, sandbox 1 s, image pull 4 s, start 1 s, first Ready 1 s", figures)

    def test_a_failed_request_to_a_rolling_service_fails(self):
        run = Run()
        run.down["web-one"] = {50}
        self.assertOnly(run, "web-one: failed requests at t+50..50 s")

    def test_a_disk_service_down_twice_fails(self):
        run = Run()
        run.down["disk-one"] |= set(range(150, 160))
        self.assertOnly(run, "disk-one: down 2 times")

    def test_a_disk_service_never_down_fails_the_drill_not_the_product(self):
        run = Run()
        run.down["disk-one"] = set()
        self.assertOnly(run, "disk-one: down 0 times")

    def test_a_service_handed_over_twice_fails(self):
        run = Run()
        run.pods.append(("web-one", "web-one-c", "new-2", 110))
        self.assertOnly(run, "web-one: 1 instance(s) replaced by 2")

    def test_a_replacement_on_an_outgoing_node_fails(self):
        run = Run()
        run.pods[1] = ("web-one", "web-one-b", "old-2", 30)
        self.assertOnly(run, "web-one-b (web-one) started on the outgoing node old-2")

    def test_a_pull_on_an_outgoing_node_fails(self):
        run = Run()
        run.pods[-1] = ("disk-prepull", "dskpul-disk-one-x", "old-1", 80)
        self.assertOnly(run, "dskpul-disk-one-x")

    def test_a_hold_that_timed_out_fails(self):
        run = Run()
        run.releases.update(ready=1, timeout=1)
        self.assertOnly(run, "timeout")

    def test_a_hold_missing_from_the_metrics_fails(self):
        run = Run()
        run.releases["ready"] = 1
        self.assertOnly(run, "2 holds and 1 releases")

    def test_a_release_missing_from_the_events_fails(self):
        run = Run()
        run.recorded.pop()
        self.assertOnly(run, "Events record 2 holds and 1 releases")

    def test_steering_given_up_fails(self):
        run = Run()
        run.relaxed = 1
        self.assertOnly(run, "reopened")

    def test_a_service_nobody_requested_fails(self):
        run = Run()
        del run.down["web-one"]
        self.assertOnly(run, "web-one was never requested")


if __name__ == "__main__":
    unittest.main()
