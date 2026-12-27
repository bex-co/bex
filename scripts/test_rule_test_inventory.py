#!/usr/bin/env python3
"""Tests for scripts/rule_test_inventory.py (w37/m1140): moving a test group to
another file changes nothing, and dropping an assertion, an expected alert or an
expected sample shows as a dropped line. Needs yq, as gitops.yml installs it."""

import contextlib
import io
import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import rule_test_inventory as inv  # noqa: E402

HEAD = "rule_files:\n  - alerting_rules.yml\nevaluation_interval: 1m\ntests:\n"
FIRES = """  - name: fires
    interval: 1m
    input_series:
      - series: 'up{job="a"}'
        values: "0x30"
    alert_rule_test:
      - eval_time: 361m
        alertname: TargetDown
        exp_alerts:
          - exp_labels: { severity: warning, job: a, ready: "true" }
          - exp_labels: { severity: warning, job: b, ready: true }
      - eval_time: 5m
        alertname: TargetDown
        exp_alerts: []
"""
RECORDS = """  - name: records
    interval: 1m
    input_series: []
    promql_expr_test:
      - expr: bex:ratio
        eval_time: 1h
        exp_samples:
          - labels: 'bex:ratio{job="a"}'
            value: 0.5
      - expr: absent(up)
        eval_time: 2h
        exp_samples: []
"""


class InventoryTest(unittest.TestCase):
    def tree(self, files: dict[str, str]) -> pathlib.Path:
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)  # enterContext needs Python 3.11; macOS ships 3.9
        directory = pathlib.Path(temporary.name)
        for name, groups in files.items():
            (directory / name).write_text(HEAD + groups)
        return directory

    def test_lines_name_each_expectation_once_in_canonical_form(self):
        self.assertEqual(
            inv.inventory(self.tree({"a_test.yml": FIRES + RECORDS})),
            [
                "alert TargetDown @5m -",
                'alert TargetDown @6h1m {job="a",ready="true",severity="warning"}',
                'alert TargetDown @6h1m {job="b",ready="true",severity="warning"}',
                "promql absent(up) @2h -",
                'promql bex:ratio @1h bex:ratio{job="a"} = 0.5',
            ],
        )

    def test_moving_a_group_to_another_file_changes_nothing(self):
        one = inv.inventory(self.tree({"a_test.yml": FIRES + RECORDS}))
        split = inv.inventory(self.tree({"a_test.yml": RECORDS, "b_test.yml": FIRES.replace("361m", "6h1m")}))
        self.assertEqual(inv.compare(one, split), ([], []))

    def test_a_dropped_assertion_is_a_dropped_line(self):
        before = inv.inventory(self.tree({"a_test.yml": FIRES + RECORDS}))
        for name, edited in {
            "an eval_time": FIRES.replace("      - eval_time: 5m\n        alertname: TargetDown\n        exp_alerts: []\n", ""),
            "an expected alert": FIRES.replace("          - exp_labels: { severity: warning, job: b, ready: true }\n", ""),
            "a whole group": "",
        }.items():
            with self.subTest(name):
                dropped, added = inv.compare(before, inv.inventory(self.tree({"a_test.yml": edited + RECORDS})))
                self.assertTrue(dropped)
                self.assertEqual(added, [])
        dropped, _ = inv.compare(before, inv.inventory(self.tree({"a_test.yml": FIRES + RECORDS[: RECORDS.index("      - expr: absent")]})))
        self.assertEqual(dropped, ["promql absent(up) @2h -"])

    def test_a_repeated_assertion_counts_twice(self):
        once = inv.inventory(self.tree({"a_test.yml": FIRES}))
        twice = inv.inventory(self.tree({"a_test.yml": FIRES, "b_test.yml": FIRES}))
        self.assertEqual(len(inv.compare(twice, once)[0]), len(once))

    def test_a_moved_eval_time_is_a_change(self):
        dropped, added = inv.compare(
            inv.inventory(self.tree({"a_test.yml": FIRES})),
            inv.inventory(self.tree({"a_test.yml": FIRES.replace("eval_time: 5m", "eval_time: 6m")})),
        )
        self.assertEqual((dropped, added), (["alert TargetDown @5m -"], ["alert TargetDown @6m -"]))

    def test_the_command_prints_the_inventory_of_a_directory(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(inv.main([str(self.tree({"a_test.yml": RECORDS}))]), 0)
        self.assertEqual(out.getvalue().splitlines()[0], "promql absent(up) @2h -")

    def test_durations(self):
        self.assertEqual(inv.canonical_duration("1d"), "24h")
        self.assertEqual(inv.canonical_duration("90m"), "1h30m")
        self.assertEqual(inv.canonical_duration("0m"), "0s")
        with self.assertRaises(ValueError):
            inv.canonical_duration("5 minutes")


if __name__ == "__main__":
    unittest.main()
