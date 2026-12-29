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
import json
import pkgutil
import unittest
from unittest import mock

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


class EventsWindow(unittest.TestCase):
    def test_the_events_read_sends_its_start_with_a_z(self):
        # Render's events list, and so bex's, refuses the +00:00 a plain
        # datetime is sent with (w6/430).
        w, answers = walk({f"/v1/services/{SERVICE['id']}/events": (200, [])})
        w.service(SERVICE["id"])
        [read] = [r for r in answers.requests if r.url.path.endswith("/events")]
        self.assertRegex(read.url.params["startTime"], r"^\d{4}-\d\d-\d\dT[\d:.]+Z$")


class RendersOwnRefusals(unittest.TestCase):
    """w6/319: Render refuses its parameter-override reads in an ordinary
    workspace; the same refusal from bex passes, and nothing else does."""

    OVERRIDES = "/v1/postgres/dpg-1/parameter-overrides"
    REFUSAL = (400, {"id": "bad_request", "error": "parameter overrides not allowed", "message": "parameter overrides not allowed"})

    def grade(self, answer, path=OVERRIDES, name="postgres.list_postgres_parameter_overrides"):
        w, _ = walk({path: answer})
        w.call(name, postgres_id="dpg-1")
        return report({name: w.grades[name]})

    def test_renders_refusal_passes(self):
        failed, out = self.grade(self.REFUSAL)
        self.assertEqual(failed, 0)
        self.assertIn("PASS postgres.list_postgres_parameter_overrides (1 calls; HTTP 400 as Render refuses it)", out)
        failed, out = self.grade(
            self.REFUSAL, path=f"{self.OVERRIDES}/available", name="postgres.list_available_postgres_parameter_overrides"
        )
        self.assertEqual(failed, 0, out)

    def test_another_status_or_message_still_fails(self):
        for answer in ((404, {"message": "parameter overrides not allowed"}), (400, {"message": MARKER}), (400, [])):
            failed, out = self.grade(answer)
            self.assertEqual(failed, 1, answer)
            self.assertIn(f"FAIL postgres.list_postgres_parameter_overrides: HTTP {answer[0]}", out)
            self.assertNotIn(MARKER, out)

    def test_the_refusal_passes_no_other_read(self):
        w, _ = walk({"/v1/users": self.REFUSAL})
        w.call("users.get_user")
        self.assertEqual(w.grades["users.get_user"].failures, {"HTTP 400": 1})

    def test_bexs_old_observed_rows_still_fail(self):
        failed, out = self.grade((200, [{"name": "work_mem", "setting": "4096", "unit": "kB", "source": "configuration file"}]))
        self.assertEqual(failed, 1)
        self.assertIn("FAIL postgres.list_postgres_parameter_overrides:", out)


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


POSTGRES_ID = "dpg-d0000000000000000000-a"
BUILD_SOURCE_ID = "bsr-d0000000000000000000"
STAMP = {"createdAt": "2026-12-01T00:00:00Z", "updatedAt": "2026-12-01T00:00:00Z"}
POSTGRES = {
    "id": POSTGRES_ID, **STAMP, "ipAllowList": [], "dashboardUrl": f"https://dashboard.bex.test/{MARKER}",
    "databaseName": "sdk_compat", "databaseUser": "sdk_compat", "highAvailabilityEnabled": False, "name": MARKER,
    "owner": {"id": OWNER, "name": MARKER, "email": "qa@bex.test", "type": "team"}, "plan": "free",
    "region": "oregon", "readReplicas": [], "role": "primary", "status": "available", "version": "18",
    "suspended": "not_suspended", "suspenders": [], "diskAutoscalingEnabled": False, "connectionPool": "none",
    "passwordEncryption": "scram-sha-256", "minorVersion": "18.1",
}
BUILD_SOURCE = {"id": BUILD_SOURCE_ID, "name": MARKER, "ownerId": OWNER, **STAMP, "serviceLinks": []}


class FixtureBex:
    """bex-api's answers to the fixture leg: each resource reads 404 once
    deleted, and the link answers per service as link_status says."""

    def __init__(self, link_status="not_linked"):
        self.link_status = link_status
        self.deleted = set()
        self.bodies = {}

    def resource(self, path, document, request):
        if request.method == "DELETE":
            self.deleted.add(path)
            return 204, None
        if path in self.deleted:
            return 404, {"id": "not_found", "message": MARKER}
        if request.method == "PATCH":
            self.bodies[path] = json.loads(request.content)
        return 200, document

    def link(self, request):
        body = json.loads(request.content)
        self.bodies["link"] = body
        return 200, {"services": [{"serviceId": sid, "status": self.link_status} for sid in body["serviceIds"]]}

    def routes(self):
        pg, bs = f"/v1/postgres/{POSTGRES_ID}", f"/v1/build-sources/{BUILD_SOURCE_ID}"
        return {
            "/v1/postgres": lambda r: (201, POSTGRES) if r.method == "POST" else (200, []),
            "/v1/build-sources": (201, BUILD_SOURCE),
            pg: lambda r: self.resource(pg, POSTGRES, r),
            bs: lambda r: self.resource(bs, BUILD_SOURCE, r),
            f"{bs}/services": self.link,
        }


def fixture_leg(bex):
    w, answers = walk(bex.routes())
    fixtures = hosting.Fixtures(w, "abc123", poll=0)
    fixtures.create()
    fixtures.writes()
    fixtures.delete()
    return w, answers


class FixtureLeg(unittest.TestCase):
    def test_the_fixtures_are_made_written_and_deleted_through_the_sdk(self):
        bex = FixtureBex()
        w, answers = fixture_leg(bex)
        for name in hosting.WRITES:
            self.assertEqual((w.grades[name].calls, w.grades[name].failures), (1, {}), name)
        self.assertEqual(bex.bodies[f"/v1/postgres/{POSTGRES_ID}"]["passwordEncryption"], "scram-sha-256")
        self.assertEqual(bex.bodies["link"]["serviceIds"], [hosting.MISSING_SERVICE])
        created = [json.loads(r.content) for r in answers.requests if r.method == "POST" and r.url.path == "/v1/postgres"]
        self.assertEqual([(c["plan"], c["databaseName"]) for c in created], [("free", "sdk_compat")])
        self.assertEqual(bex.deleted, {f"/v1/postgres/{POSTGRES_ID}", f"/v1/build-sources/{BUILD_SOURCE_ID}"})
        failed, out = report({name: w.grades[name] for name in hosting.WRITES})
        self.assertEqual(failed, 0)
        self.assertNotIn(MARKER, out)

    def test_a_link_that_links_a_missing_service_fails(self):
        w, _ = fixture_leg(FixtureBex(link_status="linked"))
        self.assertEqual(
            w.grades["build_sources.link_services_to_build_source"].failures,
            {"a service that does not exist is not one not_linked entry": 1},
        )

    def test_a_fixture_still_readable_after_its_delete_fails_its_delete(self):
        bex = FixtureBex()
        bex.resource = lambda path, document, request: (204, None) if request.method == "DELETE" else (200, document)
        with mock.patch.object(hosting, "GONE_WITHIN", 0), contextlib.redirect_stderr(io.StringIO()) as said:
            w, _ = fixture_leg(bex)
        self.assertEqual(w.grades["postgres.delete_postgres"].failures, {"still HTTP 200 0 s after the delete": 1})
        self.assertIn(f"cleanup: {POSTGRES_ID} was not deleted", said.getvalue())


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
