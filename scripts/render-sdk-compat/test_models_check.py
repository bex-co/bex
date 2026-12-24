"""Offline tests of the corpus check (w22/m987): the pinned render-sdk parses
each recorded response, and the check fails on an unlisted failure and on a
listed one that lapsed.

Needs the pinned render-sdk (python_sdk_version in scripts/render-sdk-compat.sh)
and runs as the scripts workflow runs it:

    python -m unittest discover -s scripts/render-sdk-compat -p 'test_*.py'
"""

import contextlib
import enum
import io
import json
import os
import tempfile
import unittest
from unittest import mock

import render.public_api.models.service as service_model

import models_check

MARKER = "marker-of-a-field-value"  # no line of the output may carry it
SERVICE = {
    "id": "srv-d0000000000000000000",
    "autoDeploy": "yes",
    "createdAt": "2026-12-01T00:00:00Z",
    "dashboardUrl": f"https://dashboard.bex.test/{MARKER}",
    "name": MARKER,
    "notifyOnFail": "default",
    "ownerId": "tea-d0000000000000000000",
    "rootDir": "",
    "slug": MARKER,
    "suspended": "not_suspended",
    "suspenders": [],
    "type": "web_service",
    "updatedAt": "2026-12-01T00:00:00Z",
    "serviceDetails": {
        "buildPlan": "starter",
        "env": "node",
        "envSpecificDetails": {"buildCommand": MARKER, "startCommand": MARKER},
        "healthCheckPath": "",
        "numInstances": 1,
        "openPorts": [],
        "plan": "starter",
        "region": "oregon",
        "runtime": "node",
        "url": f"https://{MARKER}.bex.test",
    },
}
# A web service with no runtime: no `env`, `runtime` or `envSpecificDetails`.
RUNTIMELESS = {
    **SERVICE,
    "serviceDetails": {
        k: v for k, v in SERVICE["serviceDetails"].items() if k not in ("env", "runtime", "envSpecificDetails")
    },
}
RUNTIMELESS_FAILURE = "Service: KeyError at $.serviceDetails.env (missing; in CronJobDetails, the last type of a union)"


def record(operation, status, body, test="TestFixture"):
    return {"operationId": operation, "status": status, "body": body if isinstance(body, str) else json.dumps(body),
            "test": test}


class Check(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.corpus = os.path.join(scratch.name, "corpus")
        os.mkdir(self.corpus)
        self.known = os.path.join(scratch.name, "known.txt")
        self.lists([])

    def records(self, *records, pid=1):
        with open(os.path.join(self.corpus, f"corpus-{pid}.jsonl"), "a", encoding="utf-8") as handle:
            for r in records:
                handle.write(json.dumps(r) + "\n")

    def lists(self, lines):
        with open(self.known, "w", encoding="utf-8") as handle:
            handle.write("# a comment\n\n" + "".join(f"{line}\n" for line in lines))

    def run_check(self):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            status = models_check.main([self.corpus, "--known", self.known])
        text = out.getvalue() + err.getvalue()
        self.assertNotIn(MARKER, text, "a field value reached the output")
        return status, text

    def test_a_corpus_the_sdk_reads_passes(self):
        self.records(
            record("retrieve-service", 200, SERVICE),
            record("list-services", 200, [{"cursor": "c1", "service": SERVICE}]),
            # A documented error status reads as Render's error model.
            record("retrieve-service", 404, {"id": "not_found", "message": MARKER}),
            # A status the operation does not document is the caller's to read.
            record("retrieve-service", 409, {"message": MARKER}),
        )
        self.records(record("retrieve-service", 200, SERVICE), pid=2)  # a second test binary
        status, out = self.run_check()
        self.assertEqual(status, 0, out)
        self.assertIn("models: 5 responses of 2 operations parsed, 0 distinct failures", out)

    def test_an_unlisted_failure_fails_with_its_operation_model_and_path(self):
        self.records(record("retrieve-service", 200, RUNTIMELESS), record("retrieve-service", 200, RUNTIMELESS))
        status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn(f"FAIL retrieve-service: {RUNTIMELESS_FAILURE} (2 responses; first in TestFixture)", out)
        self.assertIn("fix the response bex sends", out)

    def test_a_listed_failure_passes_and_names_its_owner(self):
        self.records(record("retrieve-service", 200, RUNTIMELESS))
        self.lists([f"retrieve-service | {RUNTIMELESS_FAILURE} | w10/m373"])
        status, out = self.run_check()
        self.assertEqual(status, 0, out)
        self.assertIn(f"KNOWN retrieve-service: {RUNTIMELESS_FAILURE} (1 responses; w10/m373)", out)

    def test_a_listed_failure_no_response_reproduces_fails(self):
        self.records(record("retrieve-service", 200, SERVICE))
        self.lists([f"retrieve-service | {RUNTIMELESS_FAILURE} | w10/m373"])
        status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn(f"LAPSED retrieve-service: {RUNTIMELESS_FAILURE} (w10/m373)", out)
        self.assertIn("remove the line", out)

    def test_a_value_outside_an_enum_names_the_enum_but_never_the_value(self):
        event = {"id": "evt-1", "timestamp": "2026-12-01T00:00:00Z", "serviceId": SERVICE["id"], "type": MARKER,
                 "details": {}}
        self.records(record("list-events", 200, [{"cursor": "c1", "event": event}]))
        status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn("FAIL list-events: ServiceEventWithCursor: ValueError at $[*].event.type (a string; not a "
                      "ServiceEventType", out)

    def test_a_removed_enum_value_turns_the_check_red(self):
        # The mutation of the definition of done: the SDK model loses a value bex answers.
        reduced = enum.StrEnum("ServiceType", {m.name: m.value for m in service_model.ServiceType if m.value != "web_service"})
        self.records(record("retrieve-service", 200, SERVICE))
        self.assertEqual(self.run_check()[0], 0)
        with mock.patch.object(service_model, "ServiceType", reduced):
            status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn("FAIL retrieve-service: Service: ValueError at $.type (a string; not a ServiceType)", out)

    def test_a_success_the_sdk_does_not_parse_fails(self):
        # Render's spec, and so the SDK, reads list-snapshots' answer only as 200
        # (201 until render-sdk 1.16.0).
        self.records(record("list-snapshots", 201, []))
        status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn("FAIL list-snapshots: HTTP 201, an answer the SDK does not parse", out)

    def test_a_body_that_is_not_json_fails_without_the_body(self):
        self.records(record("retrieve-service", 500, MARKER))
        status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn("FAIL retrieve-service: HTTP 500, and its error body: JSONDecodeError: the body is not JSON", out)

    def test_a_failure_names_the_first_test_that_got_it(self):
        self.records(record("retrieve-service", 200, RUNTIMELESS, test="TestRuntimeless/web"))
        self.records(record("retrieve-service", 200, {**RUNTIMELESS, "name": "other"}, test="TestLater"), pid=2)
        status, out = self.run_check()
        self.assertEqual(status, 1, out)
        self.assertIn(f"FAIL retrieve-service: {RUNTIMELESS_FAILURE} (2 responses; first in TestRuntimeless/web)", out)

    def test_a_status_documented_with_no_body_reads_whatever_bex_sends(self):
        # Render documents resume-key-value's 202 with no body, so the SDK
        # parses none, and a body bex sends with it is not a failure.
        self.records(record("resume-key-value", 202, {"id": MARKER}), record("resume-key-value", 202, ""))
        status, out = self.run_check()
        self.assertEqual(status, 0, out)

    def test_an_operation_the_sdk_lacks_is_skipped(self):
        self.records(record("retrieve-service", 200, SERVICE), record("a-bex-only-route", 200, {"name": MARKER}))
        status, out = self.run_check()
        self.assertEqual(status, 0, out)
        self.assertIn("skipped, no module in the SDK: a-bex-only-route (1)", out)

    def test_an_empty_corpus_is_unusable(self):
        status, out = self.run_check()
        self.assertEqual(status, 2)
        self.assertIn("was BEX_RENDERTEST_CORPUS set", out)

    def test_a_list_line_must_name_a_board_item(self):
        self.records(record("retrieve-service", 200, RUNTIMELESS))
        for line, problem in [
            (f"retrieve-service | {RUNTIMELESS_FAILURE} | someone", "is not a board item id"),
            (f"retrieve-service | {RUNTIMELESS_FAILURE}", "want `<operationId> | <failure> | <owner>`"),
        ]:
            with self.subTest(line=line):
                self.lists([line])
                status, out = self.run_check()
                self.assertEqual(status, 2, out)
                self.assertIn(problem, out)


class Catalog(unittest.TestCase):
    def test_render_operation_ids_find_their_sdk_module(self):
        modules = models_check.sdk_modules()
        for operation, module in [
            ("list-custom-domains", "custom_domains.list_custom_domains"),
            ("retrieve-service", "services.retrieve_service"),
            ("get-cpu", "metrics.get_cpu"),
        ]:
            self.assertEqual(modules[models_check.key(operation)], f"render.public_api.api.{module}")

    def test_the_known_list_parses(self):
        known = models_check.read_known(models_check.KNOWN)
        # Every entry line must land in the dict: a parser that silently
        # dropped lines would still "parse" without raising. Count the
        # file's entry lines independently (blank and comment lines aside).
        with open(models_check.KNOWN, encoding="utf-8") as handle:
            entries = [line for line in handle if line.strip() and not line.startswith("#")]
        self.assertEqual(len(known), len(entries))


if __name__ == "__main__":
    unittest.main()
