"""Offline tests of the SDK harness's hosting leg (w22/m986).

Needs the pinned render-sdk (python_sdk_version in scripts/render-sdk-compat.sh)
and runs as the scripts workflow runs it:

    python -m unittest discover -s scripts/render-sdk-compat -p 'test_*.py'

Each test answers the unmodified generated client from an in-process transport.
"""

import contextlib
import importlib
import inspect
import io
import pkgutil
import unittest

import httpx2
from render.public_api.client import AuthenticatedClient

import hosting

MARKER = "marker-of-a-field-value"  # no line of the report may carry it
OWNER = "tea-d0000000000000000000"
SERVICE = {
    "id": "srv-d0000000000000000000",
    "autoDeploy": "yes",
    "createdAt": "2026-12-01T00:00:00Z",
    "dashboardUrl": f"https://dashboard.bex.test/{MARKER}",
    "name": MARKER,
    "notifyOnFail": "default",
    "ownerId": OWNER,
    "rootDir": "",
    "slug": MARKER,
    "suspended": "not_suspended",
    "suspenders": [],
    "type": "web_service",
    "updatedAt": "2026-12-01T00:00:00Z",
    # A web service with no runtime: no `env`, `runtime` or `envSpecificDetails`.
    "serviceDetails": {"plan": "starter", "region": "oregon", "numInstances": 1, "url": f"https://{MARKER}.bex.test"},
}


class Answers:
    """An in-process bex-api: each path answers (status, JSON body); anything
    else is a 404 whose message is MARKER."""

    def __init__(self, routes):
        self.routes = routes
        self.requests = []

    def __call__(self, request):
        self.requests.append(request)
        route = self.routes.get(request.url.path)
        if callable(route):
            route = route(request)
        status, document = route or (404, {"id": "not_found", "message": MARKER})
        return httpx2.Response(status, json=document)


def walk(routes):
    answers = Answers(routes)
    client = AuthenticatedClient(
        base_url="http://bex.test/v1", token="t", httpx_args={"transport": httpx2.MockTransport(answers)}
    )
    return hosting.Walk(client, OWNER), answers


def report(grades):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        failed = hosting.report(grades)
    return failed, out.getvalue()


class ParseFailures(unittest.TestCase):
    def test_a_missing_key_fails_the_operation_with_its_model_and_path_and_no_value(self):
        w, _ = walk({"/v1/services": (200, [{"cursor": "c1", "service": SERVICE}])})
        items = w.list("services.list_services", owner_id=[OWNER])
        self.assertEqual(hosting.first(items), [SERVICE["id"]], "the walk reads ids from the raw answer")
        [failure] = w.grades["services.list_services"].failures
        self.assertTrue(
            failure.startswith("ServiceWithCursor: KeyError at $[*].service.serviceDetails.env (missing;"), failure
        )
        failed, out = report({"services.list_services": w.grades["services.list_services"]})
        self.assertEqual(failed, 1)
        self.assertIn("FAIL services.list_services: ServiceWithCursor: KeyError at $[*].service.serviceDetails.env", out)
        self.assertNotIn(MARKER, out)

    def test_a_value_outside_an_enum_names_the_enum_but_never_the_value(self):
        # The SDK's own message quotes the value: "'<value>' is not a valid ServiceEventType".
        event = {"id": "evt-1", "timestamp": "2026-12-01T00:00:00Z", "serviceId": SERVICE["id"], "type": MARKER, "details": {}}
        w, _ = walk({f"/v1/services/{SERVICE['id']}/events": (200, [{"cursor": "c1", "event": event}])})
        w.list("services.list_events", service_id=SERVICE["id"])
        failed, out = report({"services.list_events": w.grades["services.list_events"]})
        self.assertEqual(failed, 1)
        self.assertIn("ServiceEventWithCursor: ValueError at $[*].event.type (a string; not a ServiceEventType", out)
        self.assertNotIn(MARKER, out)

    def test_an_error_status_fails_the_operation_without_its_message(self):
        w, _ = walk({})
        self.assertIsNone(w.call("users.get_user"))
        failed, out = report({"users.get_user": w.grades["users.get_user"]})
        self.assertEqual(failed, 1)
        self.assertIn("FAIL users.get_user: HTTP 404 (1 of 1 calls)", out)
        self.assertNotIn(MARKER, out)

    def test_a_success_the_sdk_does_not_parse_fails(self):
        # Render's spec, and so the SDK, reads list-snapshots' answer only as 200
        # (201 until render-sdk 1.16.0).
        w, _ = walk({"/v1/disks/dsk-1/snapshots": (201, [])})
        w.items("disks.list_snapshots", disk_id="dsk-1")
        self.assertEqual(
            w.grades["disks.list_snapshots"].failures, {"HTTP 201, an answer the SDK does not parse": 1}
        )


class Paging(unittest.TestCase):
    def test_a_list_is_paged_to_its_last_page_and_no_further(self):
        deploys = [{"cursor": f"c{i}", "deploy": {"id": f"dep-{i}"}} for i in range(45)]

        def page(request):
            cursor = request.url.params.get("cursor")
            start = int(cursor[1:]) + 1 if cursor else 0
            return 200, deploys[start : start + int(request.url.params["limit"])]

        w, answers = walk({f"/v1/services/{SERVICE['id']}/deploys": page})
        items = w.list("deploys.list_deploys", service_id=SERVICE["id"])
        self.assertEqual(len(items), 45)
        self.assertEqual([r.url.params.get("cursor") for r in answers.requests], [None, "c19", "c39"])
        self.assertEqual(w.grades["deploys.list_deploys"].calls, 3)
        self.assertEqual(w.grades["deploys.list_deploys"].failures, {})
        self.assertEqual(len(hosting.first(items)), hosting.ITEMS, "only the first ITEMS items are retrieved")

    def test_a_clean_report_exits_zero(self):
        passed, skipped = hosting.Grade(), hosting.Grade()
        passed.calls = 2
        failed, out = report({"users.get_user": passed, "disks.retrieve_disk": skipped})
        self.assertEqual(failed, 0)
        self.assertIn("PASS users.get_user (2 calls)", out)
        self.assertIn("SKIP disks.retrieve_disk", out)


class Catalog(unittest.TestCase):
    def test_every_read_of_the_tags_is_walked_or_named_as_not_served(self):
        tags = {name.split(".")[0] for name in [*hosting.OPERATIONS, *hosting.NOT_SERVED]}
        reads = set()
        for tag in tags:
            package = importlib.import_module(f"render.public_api.api.{tag}")
            for module in pkgutil.iter_modules(package.__path__):
                source = inspect.getsource(importlib.import_module(f"{package.__name__}.{module.name}")._get_kwargs)
                if '"method": "get"' in source:
                    reads.add(f"{tag}.{module.name}")
        self.assertEqual(sorted(reads - set(hosting.OPERATIONS) - set(hosting.NOT_SERVED)), [], "reads the leg misses")
        self.assertEqual(sorted(set(hosting.OPERATIONS) - reads), [], "walked operations that are not reads")
        self.assertEqual(len(tags), 19)


if __name__ == "__main__":
    unittest.main()
