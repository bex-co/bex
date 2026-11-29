"""Offline unit tests for scripts/render_examples_live_weekly.py (w6/m663)."""

from __future__ import annotations

import base64
import datetime as dt
import io
import json
import os
import pathlib
import re
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from unittest import mock

SCRIPTS_DIR = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS_DIR))

import render_examples_live_weekly as weekly  # noqa: E402


def _b64(text: str) -> str:
    return base64.b64encode(text.encode("utf-8")).decode("ascii")


class FakeGH:
    """In-memory GitHub CLI stub for issue open, comment, close, and lost-create tests."""

    def __init__(self, *, lose_creates: int = 0) -> None:
        self.issues: list[dict] = []
        self.comments: dict[int, list[str]] = {}
        self.calls: list[list[str]] = []
        self.labels_created: list[str] = []
        self.lose_creates = lose_creates
        self._lost_so_far = 0

    def _arg(self, args: list[str], flag: str) -> str:
        idx = args.index(flag)
        return args[idx + 1]

    def __call__(self, args: list[str]) -> tuple[int, str, str]:
        self.calls.append(list(args))
        cmd = tuple(args[:2])
        if cmd == ("label", "create"):
            self.labels_created.append(args[2])
            return 0, "", ""
        if cmd == ("issue", "list"):
            label = self._arg(args, "--label")
            state = self._arg(args, "--state")
            matched = [
                {"number": it["number"], "title": it["title"]}
                for it in self.issues
                if it["state"] == state and label in it["labels"]
            ]
            return 0, json.dumps(matched), ""
        if cmd == ("issue", "create"):
            num = len(self.issues) + 1
            body = pathlib.Path(self._arg(args, "--body-file")).read_text(encoding="utf-8")
            self.issues.append(
                {
                    "number": num,
                    "title": self._arg(args, "--title"),
                    "labels": [self._arg(args, "--label")],
                    "state": "open",
                    "body": body,
                }
            )
            if self._lost_so_far < self.lose_creates:
                self._lost_so_far += 1
                return 1, "", "HTTP 502 Bad Gateway (response lost after create)"
            return 0, f"https://github.com/bex-co/bex/issues/{num}\n", ""
        if cmd == ("issue", "comment"):
            num = int(args[2])
            body = pathlib.Path(self._arg(args, "--body-file")).read_text(encoding="utf-8")
            self.comments.setdefault(num, []).append(body)
            return 0, "", ""
        if cmd == ("issue", "close"):
            num = int(args[2])
            comment = self._arg(args, "--comment")
            for it in self.issues:
                if it["number"] == num:
                    it["state"] = "closed"
                    self.comments.setdefault(num, []).append(comment)
                    return 0, "", ""
            return 1, "", f"issue #{num} not found"
        raise AssertionError(f"unexpected gh invocation: {args}")


class WeeklyConfigTest(unittest.TestCase):
    def test_committed_weekly_list_is_valid_and_under_budget(self) -> None:
        cfg = weekly.load_weekly_config(weekly.DEFAULT_LIST_FILE)
        self.assertGreaterEqual(len(cfg.fixed), 6)
        self.assertLess(len(cfg.fixed) + cfg.changed_cap, 12)
        self.assertEqual(cfg.changed_window_days, 7)

        # Every fixed template must have an explicit check entry in scripts/render-examples-live.sh.
        live_sh = weekly.LIVE_SCRIPT.read_text(encoding="utf-8")
        for name in cfg.fixed:
            self.assertRegex(
                live_sh,
                rf"(?m)^\s+{re.escape(name)}\)",
                f"fixed template {name!r} has no check entry in render-examples-live.sh",
            )

    def test_list_exceeding_max_creates_is_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            path = pathlib.Path(td) / "list.txt"
            path.write_text(
                "changed_window_days=7\nchanged_cap=4\n" + "\n".join(f"repo-{i}" for i in range(8)) + "\n",
                encoding="utf-8",
            )
            with self.assertRaisesRegex(ValueError, "exceeds max"):
                weekly.load_weekly_config(path)


class ChangedTemplateSelectionTest(unittest.TestCase):
    def test_manifest_eligibility_filters_values_workflows_and_previews(self) -> None:
        self.assertEqual(
            weekly.is_eligible_changed_manifest("services:\n  - type: web\n    name: app\n    runtime: node\n"),
            (True, ""),
        )
        # sync: false inside envVarGroups is ignored by Render and bex (w8/293), so still eligible.
        env_group_yaml = (
            "services:\n  - type: web\n    name: app\n    runtime: node\n"
            "envVarGroups:\n  - name: shared\n    envVars:\n      - key: TOKEN\n        sync: false\n"
        )
        self.assertEqual(weekly.is_eligible_changed_manifest(env_group_yaml), (True, ""))

        # Disabled previews remain eligible.
        previews_off = (
            "previews:\n  generation: off\npreviewsEnabled: false\n"
            "services:\n  - type: web\n    name: app\n    runtime: node\n    pullRequestPreviewsEnabled: false\n"
        )
        self.assertEqual(weekly.is_eligible_changed_manifest(previews_off), (True, ""))

        # Service-level sync: false (top-level and nested under projects) is excluded.
        nested_sync_false = (
            "projects:\n  - name: p\n    environments:\n      - name: prod\n        services:\n"
            "          - type: web\n            name: api\n            envVars:\n"
            "              - key: SECRET\n                sync: false\n"
        )
        ok, reason = weekly.is_eligible_changed_manifest(nested_sync_false)
        self.assertFalse(ok)
        self.assertIn("sync: false", reason)

        # type: workflow is excluded.
        workflow_yaml = "services:\n  - type: workflow\n    name: wf\n"
        ok, reason = weekly.is_eligible_changed_manifest(workflow_yaml)
        self.assertFalse(ok)
        self.assertIn("workflow", reason)

        # Enabled previews (automatic, manual, previewsEnabled: true) are excluded.
        for bad in (
            "previews:\n  generation: automatic\nservices:\n  - type: web\n    name: a\n",
            "previewsEnabled: true\nservices:\n  - type: web\n    name: a\n",
            "services:\n  - type: web\n    name: a\n    pullRequestPreviewsEnabled: true\n",
        ):
            ok, reason = weekly.is_eligible_changed_manifest(bad)
            self.assertFalse(ok)
            self.assertIn("previews", reason)

    def test_discover_changed_templates_filters_sorts_and_caps(self) -> None:
        now = dt.datetime(2026, 11, 29, 12, 0, 0, tzinfo=dt.timezone.utc)
        repos = [
            {"name": "express-hello-world", "archived": False, "pushed_at": "2026-11-29T10:00:00Z"},  # fixed
            {"name": "old-repo", "archived": False, "pushed_at": "2026-11-10T10:00:00Z"},  # too old
            {"name": "archived-repo", "archived": True, "pushed_at": "2026-11-29T11:00:00Z"},  # archived
            {"name": "no-yaml-touch", "archived": False, "pushed_at": "2026-11-29T09:00:00Z"},  # no render.yaml commit
            {"name": "needs-key", "archived": False, "pushed_at": "2026-11-29T08:00:00Z"},  # sync: false
            {"name": "wf-demo", "archived": False, "pushed_at": "2026-11-29T07:00:00Z"},  # type: workflow
            {"name": "ok-newest", "archived": False, "pushed_at": "2026-11-29T06:00:00Z"},  # #1
            {"name": "ok-tie-b", "archived": False, "pushed_at": "2026-11-28T06:00:00Z"},  # #3 (tie broken by name)
            {"name": "ok-tie-a", "archived": False, "pushed_at": "2026-11-28T06:00:00Z"},  # #2
            {"name": "ok-fourth", "archived": False, "pushed_at": "2026-11-27T06:00:00Z"},  # capped out
        ]
        manifests = {
            "needs-key": "services:\n  - type: web\n    name: a\n    envVars:\n      - key: API_KEY\n        sync: false\n",
            "wf-demo": "services:\n  - type: workflow\n    name: wf\n",
            "ok-newest": "services:\n  - type: web\n    name: n\n",
            "ok-tie-a": "services:\n  - type: web\n    name: a\n",
            "ok-tie-b": "services:\n  - type: web\n    name: b\n",
            "ok-fourth": "services:\n  - type: web\n    name: f\n",
        }
        commit_touched = {"needs-key", "wf-demo", "ok-newest", "ok-tie-a", "ok-tie-b", "ok-fourth"}

        def fake_api(endpoint: str) -> tuple[int, str, str]:
            if endpoint.startswith("orgs/render-examples/repos"):
                return 0, json.dumps(repos), ""
            m_commit = re.match(r"^repos/render-examples/([^/]+)/commits\?path=(render\.ya?ml)&", endpoint)
            if m_commit:
                name, path = m_commit.group(1), m_commit.group(2)
                if name in commit_touched and path == "render.yaml":
                    return 0, json.dumps([{"sha": "abc123"}]), ""
                return 0, "[]", ""
            m_file = re.match(r"^repos/render-examples/([^/]+)/contents/render\.ya?ml$", endpoint)
            if m_file:
                name = m_file.group(1)
                return 0, json.dumps({"content": _b64(manifests[name])}), ""
            raise AssertionError(f"unexpected endpoint: {endpoint}")

        selected, excluded = weekly.discover_changed_templates(
            fixed=["express-hello-world"],
            window_days=7,
            cap=3,
            now=now,
            gh_api=fake_api,
        )
        self.assertEqual(selected, ["ok-newest", "ok-tie-a", "ok-tie-b"])
        excl_map = dict(excluded)
        self.assertIn("sync: false", excl_map["needs-key"])
        self.assertIn("workflow", excl_map["wf-demo"])
        self.assertIn("cap (3) reached", excl_map["ok-fourth"])
        self.assertNotIn("express-hello-world", excl_map)
        self.assertNotIn("old-repo", excl_map)
        self.assertNotIn("no-yaml-touch", excl_map)


class SkipClassificationTest(unittest.TestCase):
    def _res(self, detail: str, *, rc: int = 1, outcome: str = "failed", stage: str = "plan", source: str = "fixed") -> weekly.RunResult:
        return weekly.RunResult(
            template="postgrest",
            source=source,
            returncode=rc,
            outcome=outcome,
            stage=stage,
            detail=detail,
            result_line=f"postgrest {outcome} {stage} {detail}",
            cleanup_line="cleanup: ok, deleted the Blueprint and 0 resource(s)",
        )

    def test_free_postgres_limit_both_wordings_are_skips(self) -> None:
        for msg in (
            "this workspace already has a free Postgres database (qa-db); delete it or choose a paid compute plan",
            "this workspace's free Postgres database (qa-db) is still being deleted; wait for its deletion to finish",
            "FREE_INSTANCE_LIMIT: workspace free slot taken",
        ):
            status, reason = weekly.classify_result(self._res(msg))
            self.assertEqual(status, "skip", msg)
            self.assertIn("one-free-Postgres", reason)

    def test_github_rate_limit_is_a_skip(self) -> None:
        for msg in (
            "POST /v1/blueprints answered 503: GitHub is rate-limiting bex right now. Try again in a few minutes.",
            "GITHUB_RATE_LIMITED: retry after 600s",
            "HTTP 403 secondary rate limit exceeded",
        ):
            status, reason = weekly.classify_result(self._res(msg, stage="validate"))
            self.assertEqual(status, "skip", msg)
            self.assertIn("w6/185", reason)

    def test_changed_template_asking_for_values_skips_but_fixed_fails(self) -> None:
        msg = "the plan asks for values (sync: false) that were not given: app:API_KEY"
        status_changed, reason = weekly.classify_result(self._res(msg, source="changed"))
        self.assertEqual(status_changed, "skip")
        self.assertIn("sync: false", reason)

        status_fixed, _ = weekly.classify_result(self._res(msg, source="fixed"))
        self.assertEqual(status_fixed, "fail")

    def test_cleanup_residue_is_always_a_failure(self) -> None:
        res = self._res("this workspace already has a free Postgres database (x)", rc=3, stage="cleanup")
        status, _ = weekly.classify_result(res)
        self.assertEqual(status, "fail")

    def test_ordinary_failure_and_pass(self) -> None:
        self.assertEqual(weekly.classify_result(self._res("GET / answered 502", stage="check")), ("fail", ""))
        self.assertEqual(
            weekly.classify_result(self._res("1 resource(s) up and every check passed", rc=0, outcome="live", stage="-")),
            ("pass", ""),
        )


class IssueReconciliationTest(unittest.TestCase):
    def test_open_comment_close_and_independent_templates(self) -> None:
        gh = FakeGH()
        fail_a = weekly.parse_run_output(
            "fastapi",
            "fixed",
            1,
            "fastapi failed check fastapi-example: GET https://redacted/ answered 503\ncleanup: ok, deleted the Blueprint and 1 resource(s)\n",
        )
        fail_b = weekly.parse_run_output(
            "vuepress",
            "fixed",
            1,
            "vuepress failed build vuepress-example: yarn failed\ncleanup: ok, deleted the Blueprint and 1 resource(s)\n",
        )
        pass_a = weekly.parse_run_output(
            "fastapi",
            "fixed",
            0,
            "fastapi live - 1 resource(s) up and every check passed\ncleanup: ok, deleted the Blueprint and 1 resource(s)\n",
        )

        # 1. First failure opens issue #1 for fastapi.
        act1 = weekly.reconcile_issue(
            fail_a, "fail", "2b53f15d5bfa", "https://github.com/bex-co/bex/actions/runs/1", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act1, "opened")
        self.assertEqual(len(gh.issues), 1)
        self.assertEqual(gh.issues[0]["title"], "render-examples-live: fastapi fails")
        self.assertIn("2b53f15d5bfa", gh.issues[0]["body"])
        self.assertIn("fastapi failed check", gh.issues[0]["body"])
        self.assertIn("`check`", gh.issues[0]["body"])

        # 2. Second failure comments on #1 instead of opening a second issue.
        act2 = weekly.reconcile_issue(
            fail_a, "fail", "999999999999", "https://github.com/bex-co/bex/actions/runs/2", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act2, "commented #1")
        self.assertEqual(len(gh.issues), 1)
        self.assertEqual(len(gh.comments[1]), 1)
        self.assertIn("999999999999", gh.comments[1][0])

        # 3. Another template failing opens its own issue #2.
        act_b = weekly.reconcile_issue(
            fail_b, "fail", "999999999999", "https://github.com/bex-co/bex/actions/runs/2", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act_b, "opened")
        self.assertEqual(len(gh.issues), 2)
        self.assertEqual(gh.issues[1]["title"], "render-examples-live: vuepress fails")

        # 4. A skip touches neither issue.
        act_skip = weekly.reconcile_issue(
            fail_a, "skip", "999999999999", "https://github.com/bex-co/bex/actions/runs/3", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act_skip, "skipped")
        self.assertEqual(gh.issues[0]["state"], "open")
        self.assertEqual(len(gh.comments[1]), 1)

        # 5. Passing fastapi closes #1 and leaves #2 open.
        act_close = weekly.reconcile_issue(
            pass_a, "pass", "aaaaaaaaaaaa", "https://github.com/bex-co/bex/actions/runs/4", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act_close, "closed #1")
        self.assertEqual(gh.issues[0]["state"], "closed")
        self.assertEqual(gh.issues[1]["state"], "open")

        # 6. Passing again with no open issue is a no-op.
        act_noop = weekly.reconcile_issue(
            pass_a, "pass", "aaaaaaaaaaaa", "https://github.com/bex-co/bex/actions/runs/5", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act_noop, "ok")

    def test_lost_create_response_does_not_open_duplicate(self) -> None:
        gh = FakeGH(lose_creates=1)
        fail_a = weekly.parse_run_output("fastapi", "fixed", 1, "fastapi failed check boom\n")
        act = weekly.reconcile_issue(
            fail_a, "fail", "2b53f15d5bfa", "", "bex-co/bex", gh, retry_delay=0
        )
        self.assertEqual(act, "opened #1")
        self.assertEqual(len(gh.issues), 1)


class EndToEndWeeklyRunnerTest(unittest.TestCase):
    def test_skip_does_not_fail_job_and_pin_is_resolved(self) -> None:
        gh = FakeGH()
        with tempfile.TemporaryDirectory() as td:
            list_file = pathlib.Path(td) / "weekly.txt"
            list_file.write_text("changed_window_days=7\nchanged_cap=1\nexpress-hello-world\npostgrest\n", encoding="utf-8")
            summary_file = pathlib.Path(td) / "summary.md"

            def fake_api(endpoint: str) -> tuple[int, str, str]:
                if endpoint.startswith("repos/bex-co/bex/commits"):
                    return 0, json.dumps([
                        {"commit": {"message": "docs: unrelated"}},
                        {"commit": {"message": "chore(deploy): pin platform images to 2b53f15d5bfa [skip ci]"}},
                    ]), ""
                return 0, "[]", ""

            def fake_run(template: str, _timeout: int, _checks: str) -> tuple[int, str]:
                if template == "express-hello-world":
                    return 0, "express-hello-world live - 1 resource(s) up and every check passed\ncleanup: ok\n"
                return (
                    1,
                    "postgrest failed plan this workspace already has a free Postgres database (other)\ncleanup: ok\n",
                )

            buf = io.StringIO()
            with redirect_stdout(buf):
                rc = weekly.execute_weekly_run(
                    list_file=list_file,
                    dispatch_templates="",
                    include_changed=False,
                    checks_override="",
                    timeout_minutes=20,
                    dry_run=False,
                    manage_issues=True,
                    repository="bex-co/bex",
                    run_url="https://github.com/bex-co/bex/actions/runs/99",
                    summary_path=summary_file,
                    now=dt.datetime(2026, 11, 29, 12, 0, 0, tzinfo=dt.timezone.utc),
                    gh_api=fake_api,
                    gh_exec=gh,
                    run_template=fake_run,
                    retry_delay=0,
                )
            self.assertEqual(rc, 0)
            self.assertEqual(len(gh.issues), 0)
            list_calls = [c for c in gh.calls if c[:2] == ["issue", "list"]]
            self.assertEqual(len(list_calls), 1, "open issues should be listed once per run, not per template")
            summary = summary_file.read_text(encoding="utf-8")
            self.assertIn("`2b53f15d5bfa`", summary)
            self.assertIn("1 passed, 1 skipped, 0 failed", summary)
            self.assertIn("one-free-Postgres limit", summary)

    def test_parse_run_output_forces_cleanup_failure_on_exit_3(self) -> None:
        res = weekly.parse_run_output(
            "postgrest",
            "fixed",
            3,
            "postgrest failed plan this workspace already has a free Postgres database (x)\n"
            "cleanup: LEFT dpg-123 — delete by hand\n",
        )
        self.assertEqual(res.stage, "cleanup")
        self.assertEqual(res.outcome, "failed")
        self.assertIn("LEFT dpg-123", res.detail)
        self.assertEqual(weekly.classify_result(res), ("fail", ""))

    def test_exchange_canary_token_env_handling(self) -> None:
        with mock.patch.dict(os.environ, {"BEX_API_TOKEN": "direct-bearer"}, clear=True):
            self.assertEqual(weekly._exchange_canary_token(verify_workspace=True), "direct-bearer")
        with mock.patch.dict(os.environ, {}, clear=True):
            with self.assertRaisesRegex(RuntimeError, "BEX_CANARY_API_KEY"):
                weekly._exchange_canary_token(verify_workspace=False)

    def test_checks_override_requires_single_template(self) -> None:
        gh = FakeGH()
        with tempfile.TemporaryDirectory() as td:
            list_file = pathlib.Path(td) / "weekly.txt"
            list_file.write_text("express-hello-world\nfastapi\n", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "single template"):
                weekly.execute_weekly_run(
                    list_file=list_file,
                    dispatch_templates="express-hello-world fastapi",
                    include_changed=False,
                    checks_override="http express-hello-world / nope",
                    timeout_minutes=20,
                    dry_run=True,
                    manage_issues=False,
                    repository="",
                    run_url="",
                    summary_path=None,
                    now=dt.datetime(2026, 11, 29, 12, 0, 0, tzinfo=dt.timezone.utc),
                    gh_api=lambda _: (0, "[]", ""),
                    gh_exec=gh,
                    run_template=lambda *_: (0, ""),
                    retry_delay=0,
                )


if __name__ == "__main__":
    unittest.main()
