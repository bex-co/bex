"""Read every hosting resource of a workspace with the unmodified Render Python
SDK's generated client (w22/m986).

`bash scripts/render-sdk-compat.sh` runs this instead of the sandbox walks when
SDK_COMPAT_HOSTING=1. It calls each list and retrieve operation of
`render.public_api` in OPERATIONS, the ones bex serves in 19 hosting tags,
through the operation's own `sync_detailed`, as a program using `render-sdk`
would. It pages each list to its end, PAGE items a page, and reads the
retrieves of its first ITEMS items, the Postgres and Key Value connection info
included. It creates and changes nothing, so it can read a
real workspace.

Each operation gets one line: PASS; SKIP when the workspace holds nothing to
call it on; or FAIL with each distinct failure, which is a status other than
2xx or an answer the SDK cannot parse; a read Render itself refuses in an
ordinary workspace (RENDER_REFUSES) passes on Render's own status and message.
A parse failure names the model the SDK was building, the exception's type and
the JSON path. No line carries a field value: the exception's message, which
can quote one, is never printed, and the path comes from parsing the captured
body again with each object marked by its place in the document. The exit
status is the number of failing operations.

With SDK_COMPAT_HOSTING_FIXTURES=1 it first creates, through the SDK's own
creates, what a workspace may lack for these reads: a free Postgres and an
image build source (w6/m1153). The reads then reach the Postgres, and after
them it calls the writes render-sdk 1.15.0 added on the two and deletes both,
checking each is gone. Those writes change nothing that outlives the run, so
use a disposable or fixture workspace with no free Postgres yet.

Reads RENDER_API_KEY (a bex bearer token), RENDER_WORKSPACE_ID and BEX_API_URL
(the bare origin), as scenario.py does.
"""

import datetime
import enum
import importlib
import json
import linecache
import os
import re
import secrets
import sys
import time

from render import Render
from render.public_api.api.build_sources import get_build_source
from render.public_api.api.postgres import retrieve_postgres
from render.public_api.models import (
    BuildSourceImage,
    BuildSourcePOSTInput,
    LinkServicesToBuildSourceBody,
    PostgresPATCHInput,
    PostgresPlans,
    PostgresPOSTInput,
    PostgresVersion,
)
from render.public_api.models.list_logs_values_label import ListLogsValuesLabel

PAGE = 20
ITEMS = 20
MAX_PAGES = 50
# A service's events are read over the last 30 days, the longest window bex
# accepts; Render's default is the last hour, which often holds none.
EVENTS_WINDOW = datetime.timedelta(hours=719)


class ZuluTime(datetime.datetime):
    """A UTC time the SDK writes with a Z. It sends start_time.isoformat(),
    which ends in +00:00, and Render's events list refuses every offset (read
    live 2026-12-27, w6/430), so bex does too."""

    def isoformat(self, sep="T", timespec="auto"):
        return super().isoformat(sep, timespec).replace("+00:00", "Z")


# Every read of the 19 hosting tags that bex serves, in the order printed.
# NOT_SERVED names the rest; test_hosting.py checks the two cover every read.
OPERATIONS = [
    "users.get_user",
    "workspaces.list_owners",
    "workspaces.retrieve_owner",
    "workspaces.retrieve_owner_members",
    "notification_settings.retrieve_owner_notification_settings",
    "notification_settings.list_notification_overrides",
    "notification_settings.retrieve_service_notification_overrides",
    "services.list_services",
    "services.retrieve_service",
    "services.get_env_vars_for_service",
    "services.retrieve_env_var",
    "services.list_secret_files_for_service",
    "services.retrieve_secret_file",
    "services.list_instances",
    "services.retrieve_service_outbound_ips",
    "services.list_events",
    "events.retrieve_event",
    "deploys.list_deploys",
    "deploys.retrieve_deploy",
    "custom_domains.list_custom_domains",
    "custom_domains.retrieve_custom_domain",
    "services_routes.list_routes",
    "services_headers.list_headers",
    "environment_groups.list_env_groups",
    "environment_groups.retrieve_env_group",
    "environment_groups.retrieve_env_group_env_var",
    "environment_groups.retrieve_env_group_secret_file",
    "projects_environments.list_projects",
    "projects_environments.retrieve_project",
    "projects_environments.list_environments",
    "projects_environments.retrieve_environment",
    "postgres.list_postgres",
    "postgres.retrieve_postgres",
    "postgres.retrieve_postgres_connection_info",
    "postgres.retrieve_postgres_recovery_info",
    "postgres.list_postgres_export",
    "postgres.list_postgres_users",
    "postgres.list_postgres_parameter_overrides",
    "postgres.list_available_postgres_parameter_overrides",
    "postgres.list_postgres_processes",
    "postgres.list_postgres_sizes",
    "postgres.list_postgres_table_scans",
    "postgres.list_postgres_top_queries",
    "key_value.list_key_value",
    "key_value.retrieve_key_value",
    "key_value.retrieve_key_value_connection_info",
    "registry_credentials.list_registry_credentials",
    "registry_credentials.retrieve_registry_credential",
    "webhooks.list_webhooks",
    "webhooks.retrieve_webhook",
    "webhooks.list_webhook_events",
    "blueprints.list_blueprints",
    "blueprints.retrieve_blueprint",
    "blueprints.list_blueprint_syncs",
    "disks.list_disks",
    "disks.retrieve_disk",
    "disks.list_snapshots",
    "logs.list_logs",
    "logs.list_logs_values",
    "metrics.get_cpu",
    "metrics.get_cpu_limit",
    "metrics.get_cpu_target",
    "metrics.get_memory",
    "metrics.get_memory_limit",
    "metrics.get_memory_target",
    "metrics.get_instance_count",
    "metrics.get_http_requests",
    "metrics.get_http_latency",
    "metrics.get_bandwidth",
    "metrics.get_bandwidth_sources",
    "metrics.get_disk_usage",
    "metrics.get_disk_capacity",
    "metrics.get_active_connections",
    "metrics.get_replication_lag",
    "metrics.get_postgres_database_size",
    "metrics.get_postgres_load",
    "metrics.get_postgres_replication_slot_active",
    "metrics.get_postgres_replication_slot_lag",
    "metrics.get_postgres_replication_slot_retained_wal",
    "metrics.get_postgres_transaction_id_exhaustion",
    "metrics.get_postgres_transaction_id_exhaustion_limit",
    "metrics.list_application_filter_values",
    "metrics.list_http_filter_values",
    "metrics.list_path_filter_values",
]

NOT_SERVED = {
    "logs.get_owner_log_stream": "ADR018 § Render operation omissions: external telemetry streams",
    "logs.get_resource_log_stream": "ADR018 § Render operation omissions: external telemetry streams",
    "logs.list_resource_log_streams": "ADR018 § Render operation omissions: external telemetry streams",
    "logs.subscribe_logs": "a WebSocket stream, not a list or a retrieve",
    "metrics.get_owner_metrics_stream": "ADR018 § Render operation omissions: external telemetry streams",
    "metrics.get_task_runs_completed": "ADR018 § Render operation omissions: Render Workflows",
    "metrics.get_task_runs_queued": "ADR018 § Render operation omissions: Render Workflows",
}

# The reads Render refuses in an ordinary workspace, with its status and
# message; bex answering the same passes. Every Postgres of the reference
# account, Starter or Basic, available or suspended, answered both of these
# (read-only, 2026-12-22, w6/319): parameter overrides are a per-workspace
# experiment on Render.
RENDER_REFUSES = {
    "postgres.list_postgres_parameter_overrides": (400, "parameter overrides not allowed"),
    "postgres.list_available_postgres_parameter_overrides": (400, "parameter overrides not allowed"),
}

# Which metrics each kind of resource is read with.
SERVICE_METRICS = [
    "get_cpu", "get_cpu_limit", "get_cpu_target", "get_memory", "get_memory_limit", "get_memory_target",
    "get_instance_count", "get_http_requests", "get_http_latency", "get_bandwidth", "get_bandwidth_sources",
    "get_disk_usage", "get_disk_capacity", "list_application_filter_values", "list_http_filter_values",
    "list_path_filter_values",
]
POSTGRES_METRICS = [
    "get_cpu", "get_cpu_limit", "get_memory", "get_memory_limit", "get_disk_usage", "get_disk_capacity",
    "get_active_connections", "get_replication_lag",
    "get_postgres_database_size", "get_postgres_load", "get_postgres_replication_slot_active", "get_postgres_replication_slot_lag", "get_postgres_replication_slot_retained_wal", "get_postgres_transaction_id_exhaustion", "get_postgres_transaction_id_exhaustion_limit",
]
KEY_VALUE_METRICS = ["get_cpu", "get_cpu_limit", "get_memory", "get_memory_limit", "get_active_connections"]
LOG_LABELS = ["host", "instance", "level", "method", "statusCode", "type"]


# --- where a parse failure happened ----------------------------------------


class Tracked(dict):
    """A JSON object that knows its path in the document."""

    path = "$"


def track(value, path="$"):
    if isinstance(value, dict):
        out = Tracked({k: track(v, f"{path}.{k}") for k, v in value.items()})
        out.path = path
        return out
    if isinstance(value, list):
        return [track(v, f"{path}[*]") for v in value]
    return value


class Replay:
    """A captured answer, as an operation's _parse_response reads one."""

    def __init__(self, status_code, document):
        self.status_code = status_code
        self.document = document

    def json(self, **_):
        return self.document


MISSING = object()
# How a generated from_dict reads a field: d.pop("key"…), d.get("key"…), d["key"].
FIELD_READ = re.compile(r'\bd(?:\.pop\(|\.get\(|\[)"([^"]+)"')


def json_type(value):
    if value is MISSING:
        return "missing"
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "a boolean"
    if isinstance(value, (int, float)):
        return "a number"
    if isinstance(value, str):
        return "a string"
    return "an array" if isinstance(value, list) else "an object"


def statement(tb):
    """The source of the expression a traceback entry stopped in."""
    code = tb.tb_frame.f_code
    start, end = list(code.co_positions())[tb.tb_lasti // 2][:2]
    start = start or tb.tb_lineno
    return "".join(linecache.getline(code.co_filename, n) for n in range(start, (end or start) + 1))


def field_of(exc, tb, raised_here):
    """The key of the object a from_dict was reading when exc was raised, and
    the value it held there (MISSING when absent)."""
    frame = tb.tb_frame
    obj = frame.f_locals["src_dict"]
    if raised_here and isinstance(exc, KeyError) and exc.args and isinstance(exc.args[0], str):
        return exc.args[0], obj.get(exc.args[0], MISSING)
    text = statement(tb)
    read = FIELD_READ.search(text)
    if read:
        return read.group(1), obj.get(read.group(1), MISSING)
    # A value popped by an earlier statement (an enum or a list item): find
    # the object's field that holds the very value the statement names.
    names = set(re.findall(r"[A-Za-z_]\w*", text)) - {"d", "src_dict", "cls"}
    for name, value in frame.f_locals.items():
        if name not in names:
            continue
        for key, held in obj.items():
            if held is value:
                return key, held
            if isinstance(held, list) and any(item is value for item in held):
                return f"{key}[*]", value
    return None, MISSING


def describe(exc):
    """A parse failure, raised while parsing a tracked document, as
    `<model>: <exception> at <path> (<details>)` with no field value."""
    entries = []
    tb = exc.__traceback__
    while tb is not None:
        entries.append(tb)
        tb = tb.tb_next
    models = [
        i for i, tb in enumerate(entries)
        if tb.tb_frame.f_code.co_name == "from_dict" and isinstance(tb.tb_frame.f_locals.get("src_dict"), Tracked)
    ]
    kind = type(exc).__name__
    if not models:
        return f"{kind} at $"
    first, last = entries[models[0]], entries[models[-1]]
    key, value = field_of(exc, last, last is entries[-1])
    path = last.tb_frame.f_locals["src_dict"].path + (f".{key}" if key else "")
    details = [json_type(value)] if key else []
    for tb in entries[models[-1]:]:
        owner = tb.tb_frame.f_locals.get("cls")
        if isinstance(owner, type) and issubclass(owner, enum.Enum):
            details.append(f"not {'an' if owner.__name__[0] in 'AEIOU' else 'a'} {owner.__name__}")
            break
    if key and "fromisoformat(" in statement(last):
        details.append("not an ISO 8601 time")
    if last is not first:
        inner = last.tb_frame.f_locals["cls"].__name__
        # A union's members are tried in a nested _parse_<field>; the last
        # one's failure is the one that escapes.
        caller = entries[models[-1] - 1].tb_frame.f_code.co_name
        details.append(f"in {inner}" + (", the last type of a union" if caller.startswith("_parse_") else ""))
    model = first.tb_frame.f_locals["cls"].__name__
    return f"{model}: {kind} at {path}" + (f" ({'; '.join(details)})" if details else "")


def diagnose(module, client, status, content, exc):
    """Locate a failure of module's parse of an answer by parsing it again."""
    prefix = "" if 200 <= status < 300 else f"HTTP {status}, and its error body: "
    try:
        document = track(json.loads(content))
    except ValueError:
        return f"{prefix}{type(exc).__name__}: the body is not JSON"
    try:
        module._parse_response(client=client, response=Replay(status, document))
    except Exception as again:  # noqa: BLE001 - the same failure, now locatable
        return prefix + describe(again)
    return f"{prefix}{type(exc).__name__}"


# --- the walk ---------------------------------------------------------------


class Grade:
    """What one operation's calls came to."""

    def __init__(self):
        self.calls = 0
        self.failures = {}
        self.notes = []

    def fail(self, failure):
        self.failures[failure] = self.failures.get(failure, 0) + 1


def body(content):
    try:
        return json.loads(content) if content else None
    except ValueError:
        return None


def unwrap(item):
    """A list item's resource: Render wraps each one as {"<name>": {…}, "cursor": …}."""
    if isinstance(item, dict) and "cursor" in item:
        inner = [v for k, v in item.items() if k != "cursor" and isinstance(v, dict)]
        if len(inner) == 1:
            return inner[0]
    return item if isinstance(item, dict) else {}


def first(items, field="id"):
    """The field of each of a list's first ITEMS items."""
    found = (unwrap(item).get(field) for item in items[:ITEMS])
    return [value for value in found if isinstance(value, str) and value]


class Walk:
    def __init__(self, client, owner):
        self.client = client
        self.owner = owner
        self.grades = {name: Grade() for name in OPERATIONS}
        self.answer = None
        client.get_httpx_client().event_hooks["response"].append(self.keep)

    def keep(self, response):
        self.answer = response

    def call(self, name, about="", **args):
        """One call; returns the answer's JSON, or None for a status other than
        2xx. about names what the call read when its failures differ by that."""
        module = importlib.import_module(f"render.public_api.api.{name}")
        grade = self.grades[name]

        def fail(failure):
            grade.fail(f"{failure} [{about}]" if about else failure)

        for attempt in range(6):
            self.answer = None
            try:
                resp = module.sync_detailed(client=self.client, **args)
            except Exception as exc:  # noqa: BLE001 - every failure is a grade
                grade.calls += 1
                if self.answer is None:
                    fail(f"{type(exc).__name__} before any answer")
                    return None
                status = self.answer.status_code
                if self.refused_as_render(name, status, self.answer.content):
                    return None
                fail(diagnose(module, self.client, status, self.answer.content, exc))
                return body(self.answer.content) if 200 <= status < 300 else None
            if resp.status_code == 429 and attempt < 5:
                wait = resp.headers.get("retry-after", "")
                time.sleep(int(wait) if wait.isdigit() else 10)
                continue
            break
        grade.calls += 1
        status = int(resp.status_code)
        if not 200 <= status < 300:
            if not self.refused_as_render(name, status, resp.content):
                fail(f"HTTP {status}")
            return None
        if resp.parsed is None and resp.content:
            fail(f"HTTP {status}, an answer the SDK does not parse")
        return body(resp.content)

    def refused_as_render(self, name, status, content):
        """Whether an answer is Render's own refusal of the read (RENDER_REFUSES)."""
        document = body(content)
        message = document.get("message") if isinstance(document, dict) else None
        if RENDER_REFUSES.get(name) != (status, message):
            return False
        self.grades[name].notes.append(f"HTTP {status} as Render refuses it")
        return True

    def list(self, name, **args):
        """Every item of a list, paged to its end by the last item's cursor."""
        items, cursor = [], None
        for _ in range(MAX_PAGES):
            page = self.call(name, limit=PAGE, **({"cursor": cursor} if cursor else {}), **args)
            if not isinstance(page, list):
                return items
            items += page
            if len(page) < PAGE:
                return items
            cursor = page[-1].get("cursor") if isinstance(page[-1], dict) else None
            if not cursor:
                self.grades[name].notes.append("a full page with no cursor to page on")
                return items
        self.grades[name].notes.append(f"stopped after {MAX_PAGES} pages")
        return items

    def items(self, name, **args):
        """A list Render does not page."""
        page = self.call(name, **args)
        return page if isinstance(page, list) else []

    def run(self):
        owner = self.owner
        self.call("users.get_user")
        owners = first(self.list("workspaces.list_owners")) or [owner]
        for owner_id in owners:
            self.call("workspaces.retrieve_owner", owner_id=owner_id)
            self.call("workspaces.retrieve_owner_members", owner_id=owner_id)
        self.call("notification_settings.retrieve_owner_notification_settings", owner_id=owner)
        self.list("notification_settings.list_notification_overrides", owner_id=[owner])

        services = first(self.list("services.list_services", owner_id=[owner]))
        for service in services:
            self.service(service)

        groups = first(self.list("environment_groups.list_env_groups", owner_id=[owner]))
        for group in groups:
            read = self.call("environment_groups.retrieve_env_group", env_group_id=group) or {}
            for key in first(read.get("envVars") or [], "key"):
                self.call("environment_groups.retrieve_env_group_env_var", env_group_id=group, env_var_key=key)
            for name in first(read.get("secretFiles") or [], "name"):
                self.call("environment_groups.retrieve_env_group_secret_file", env_group_id=group, env_var_key=name)

        for project in first(self.list("projects_environments.list_projects", owner_id=[owner])):
            self.call("projects_environments.retrieve_project", project_id=project)
            for environment in first(self.list("projects_environments.list_environments", project_id=[project])):
                self.call("projects_environments.retrieve_environment", environment_id=environment)

        databases = first(self.list("postgres.list_postgres", owner_id=[owner]))
        for database in databases:
            for read in ("retrieve_postgres", "retrieve_postgres_connection_info", "retrieve_postgres_recovery_info",
                         "list_postgres_export", "list_postgres_users", "list_postgres_parameter_overrides",
                         "list_available_postgres_parameter_overrides",
                         "list_postgres_processes", "list_postgres_sizes", "list_postgres_table_scans",
                         "list_postgres_top_queries"):
                self.call(f"postgres.{read}", postgres_id=database)

        stores = first(self.list("key_value.list_key_value", owner_id=[owner]))
        for store in stores:
            self.call("key_value.retrieve_key_value", redis_id=store)
            self.call("key_value.retrieve_key_value_connection_info", redis_id=store)

        for credential in first(self.list("registry_credentials.list_registry_credentials", owner_id=[owner])):
            self.call("registry_credentials.retrieve_registry_credential", registry_credential_id=credential)
        for webhook in first(self.list("webhooks.list_webhooks", owner_id=[owner])):
            self.call("webhooks.retrieve_webhook", webhook_id=webhook)
            self.list("webhooks.list_webhook_events", webhook_id=webhook)
        for blueprint in first(self.list("blueprints.list_blueprints", owner_id=[owner])):
            self.call("blueprints.retrieve_blueprint", blueprint_id=blueprint)
            self.list("blueprints.list_blueprint_syncs", blueprint_id=blueprint)
        for disk in first(self.list("disks.list_disks", owner_id=[owner])):
            self.call("disks.retrieve_disk", disk_id=disk)
            self.items("disks.list_snapshots", disk_id=disk)

        resources = services + databases + stores
        if resources:
            self.logs(resources)
        for kind, metrics, ids in (("a service", SERVICE_METRICS, services), ("a Postgres", POSTGRES_METRICS, databases),
                                   ("a Key Value", KEY_VALUE_METRICS, stores)):
            for resource in ids:
                for metric in metrics:
                    self.call(f"metrics.{metric}", kind, resource=resource)

    def service(self, service):
        self.call("services.retrieve_service", service_id=service)
        for key in first(self.list("services.get_env_vars_for_service", service_id=service), "key"):
            self.call("services.retrieve_env_var", service_id=service, env_var_key=key)
        for name in first(self.list("services.list_secret_files_for_service", service_id=service), "name"):
            self.call("services.retrieve_secret_file", service_id=service, env_var_key=name)
        self.items("services.list_instances", service_id=service)
        self.call("services.retrieve_service_outbound_ips", service_id=service)
        since = ZuluTime.now(datetime.timezone.utc) - EVENTS_WINDOW
        for event in first(self.list("services.list_events", service_id=service, start_time=since)):
            self.call("events.retrieve_event", event_id=event)
        for deploy in first(self.list("deploys.list_deploys", service_id=service)):
            self.call("deploys.retrieve_deploy", service_id=service, deploy_id=deploy)
        for domain in first(self.list("custom_domains.list_custom_domains", service_id=service)):
            self.call("custom_domains.retrieve_custom_domain", service_id=service, custom_domain_name_or_id=domain)
        self.call("notification_settings.retrieve_service_notification_overrides", service_id=service)
        self.list("services_routes.list_routes", service_id=service)
        self.list("services_headers.list_headers", service_id=service)

    def logs(self, resources):
        """The workspace's logs over the server's default window, paged by
        Render's nextStartTime and nextEndTime, and each label's values."""
        window = {}
        for _ in range(MAX_PAGES):
            page = self.call("logs.list_logs", owner_id=self.owner, resource=resources, limit=PAGE, **window)
            if not isinstance(page, dict) or not page.get("hasMore"):
                break
            try:
                window = {
                    "start_time": datetime.datetime.fromisoformat(page["nextStartTime"]),
                    "end_time": datetime.datetime.fromisoformat(page["nextEndTime"]),
                }
            except (KeyError, TypeError, ValueError):
                break
        else:
            self.grades["logs.list_logs"].notes.append(f"stopped after {MAX_PAGES} pages")
        for label in LOG_LABELS:
            self.call("logs.list_logs_values", f"label {label}", owner_id=self.owner, label=ListLogsValuesLabel(label),
                      resource=resources)


# --- the fixtures and the writes on them (w6/m1153) --------------------------

# In the order they run. The PATCH switches the new database to SCRAM, which a
# PostgreSQL 18 database already uses, and the link names a service that does
# not exist, which Render answers per service.
WRITES = [
    "postgres.create_postgres",
    "build_sources.create_build_source",
    "postgres.update_postgres",
    "build_sources.link_services_to_build_source",
    "build_sources.delete_build_source",
    "postgres.delete_postgres",
]
FIXTURE_IMAGE = "docker.io/library/caddy:2-alpine"
MISSING_SERVICE = "srv-d0000000000000000000"
READY_WITHIN = 600  # seconds for the new Postgres to become available
GONE_WITHIN = 300  # seconds for a deleted fixture to read 404
POLL = 10


class Fixtures:
    """A free Postgres and an image build source the walk reads, writes and
    deletes. Waiting and checking deletions read through the SDK too, but are
    not graded as the walk's reads."""

    def __init__(self, walk, run, poll=POLL):
        self.walk = walk
        self.run = run
        self.poll = poll
        self.postgres = None
        self.build_source = None
        walk.grades.update({name: Grade() for name in WRITES})

    def status(self, module, **args):
        resp = module.sync_detailed(client=self.walk.client, **args)
        return int(resp.status_code), body(resp.content) or {}

    def create(self):
        w = self.walk
        # databaseName and databaseUser are given: the SDK's defaults send the
        # placeholder "randomly generated", which Render's validator refuses
        # and bex refuses with it (w6/320).
        made = w.call("postgres.create_postgres", body=PostgresPOSTInput(
            name=f"sdk-compat-pg-{self.run}", owner_id=w.owner, plan=PostgresPlans("free"),
            version=PostgresVersion("18"), database_name="sdk_compat", database_user="sdk_compat"))
        self.postgres = (made or {}).get("id")
        made = w.call("build_sources.create_build_source", body=BuildSourcePOSTInput(
            owner_id=w.owner, name=f"sdk-compat-bs-{self.run}",
            image=BuildSourceImage(owner_id=w.owner, image_url=FIXTURE_IMAGE)))
        self.build_source = (made or {}).get("id")
        if self.postgres:
            self.wait_available()

    def wait_available(self):
        deadline = time.monotonic() + READY_WITHIN
        while True:
            code, read = self.status(retrieve_postgres, postgres_id=self.postgres)
            if code == 200 and read.get("status") == "available":
                return
            if time.monotonic() >= deadline:
                self.walk.grades["postgres.create_postgres"].fail(
                    f"not available after {READY_WITHIN} s (HTTP {code}, status {read.get('status')})")
                return
            time.sleep(self.poll)

    def writes(self):
        w = self.walk
        if self.postgres:
            patched = w.call("postgres.update_postgres", postgres_id=self.postgres,
                             body=PostgresPATCHInput(password_encryption="scram-sha-256"))
            if patched is not None and patched.get("passwordEncryption") != "scram-sha-256":
                w.grades["postgres.update_postgres"].fail("the answer's passwordEncryption is not scram-sha-256")
        if self.build_source:
            linked = w.call("build_sources.link_services_to_build_source", build_source_id=self.build_source,
                            body=LinkServicesToBuildSourceBody(service_ids=[MISSING_SERVICE]))
            entries = [(e.get("serviceId"), e.get("status")) for e in (linked or {}).get("services") or []]
            if linked is not None and entries != [(MISSING_SERVICE, "not_linked")]:
                w.grades["build_sources.link_services_to_build_source"].fail(
                    "a service that does not exist is not one not_linked entry")

    def delete(self):
        for name, read, key, resource in (
            ("build_sources.delete_build_source", get_build_source, "build_source_id", self.build_source),
            ("postgres.delete_postgres", retrieve_postgres, "postgres_id", self.postgres),
        ):
            if not resource:
                continue
            self.walk.call(name, **{key: resource})
            deadline = time.monotonic() + GONE_WITHIN
            while (code := self.status(read, **{key: resource})[0]) != 404:
                if time.monotonic() >= deadline:
                    self.walk.grades[name].fail(f"still HTTP {code} {GONE_WITHIN} s after the delete")
                    print(f"cleanup: {resource} was not deleted; delete it by hand", file=sys.stderr, flush=True)
                    break
                time.sleep(self.poll)


def report(grades):
    """One line per operation; returns the number that failed."""
    failed = skipped = 0
    for name, grade in grades.items():
        notes = "".join(f"; {note}" for note in dict.fromkeys(grade.notes))
        if not grade.calls:
            skipped += 1
            print(f"SKIP {name}: the workspace holds nothing it reads", flush=True)
        elif grade.failures:
            failed += 1
            listed = "; ".join(f"{failure} ({count} of {grade.calls} calls)" for failure, count in grade.failures.items())
            print(f"FAIL {name}: {listed}{notes}", flush=True)
        else:
            print(f"PASS {name} ({grade.calls} calls{notes})", flush=True)
    print(f"hosting: {len(grades) - failed - skipped} passed, {failed} failed, {skipped} not called", flush=True)
    return failed


def main():
    client = Render(base_url=os.environ["BEX_API_URL"]).client.internal
    walk = Walk(client, os.environ["RENDER_WORKSPACE_ID"])
    fixtures = Fixtures(walk, secrets.token_hex(3)) if os.environ.get("SDK_COMPAT_HOSTING_FIXTURES") else None
    try:
        if fixtures:
            fixtures.create()
        walk.run()
        if fixtures:
            fixtures.writes()
    finally:
        if fixtures:
            fixtures.delete()
    return min(report(walk.grades), 100)


if __name__ == "__main__":
    sys.exit(main())
