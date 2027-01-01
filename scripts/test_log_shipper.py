"""Exercise the Helm-rendered log pipelines in the chart's actual Alloy image.

Run: python3 -m unittest scripts/test_log_shipper.py -v
Requires Docker, Helm, and yq v4; no cluster or credentials.
"""

from collections import Counter, deque
import hashlib
import json
import os
from datetime import datetime, timezone
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time
import unittest
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parent))
from docker_isolated import isolate_docker  # noqa: E402

isolate_docker()

ROOT = Path(__file__).resolve().parents[1]


def run(*args, **kwargs):
    return subprocess.check_output(args, cwd=ROOT, text=True, **kwargs).strip()


def scrape_metrics(test, container):
    # Read inside the container: works with a remote Docker daemon without a
    # public port or a second helper image.
    response = run("docker", "exec", container, "bash", "-c",
                   "exec 3<>/dev/tcp/127.0.0.1/12345; "
                   "printf 'GET /metrics HTTP/1.0\\r\\nHost: localhost\\r\\n\\r\\n' >&3; cat <&3")
    test.assertIn("200 OK", response.splitlines()[0])
    return response


def render_chart(tmp, chart, application, release, *extra):
    """Render a locked chart with its GitOps Application's values into tmp."""
    archive = run("bash", "scripts/ops/helm-artifact.sh", "pull", chart, str(tmp))
    values = tmp / f"{chart}-values.yaml"
    values.write_text(run("yq", "-r", ".spec.source.helm.values", f"deploy/gitops/base/{application}"))
    rendered = tmp / f"{chart}-rendered.yaml"
    rendered.write_text(run("helm", "template", release, archive, "-n", "monitoring", "-f", str(values), *extra))
    return rendered


def render_alloy(tmp):
    rendered = render_chart(tmp, "alloy", "log-shipper.yaml", "log-shipper")
    config = run("yq", "-r", 'select(.kind == "ConfigMap") | .data["config.alloy"]', str(rendered))
    image = run("yq", "-r", 'select(.kind == "DaemonSet") | .spec.template.spec.containers[] | select(.name == "alloy") | .image', str(rendered))
    # BEX_ALLOY_IMAGE replays a candidate collector (e.g. a local
    # deploy/log-shipper build) before its digest is pinned.
    return config, os.environ.get("BEX_ALLOY_IMAGE", image)


CRI_LINE = re.compile(r"^\S+ (stdout|stderr) [PF] ")


# Stamps each line with its own fixture_time, then fans out as the %s source does.
FIXTURE_CLOCK = '''loki.process "fixture_clock" {
  stage.json { expressions = { fixture_time = "fixture_time" } }
  stage.timestamp {
    source = "fixture_time"
    format = "RFC3339Nano"
  }
  %s
}
'''


def cri_frame(lines):
    """Frame plain lines as the kubelet's CRI file does; framed lines pass as-is."""
    return [line if CRI_LINE.match(line) else f"2026-10-05T00:00:{i % 60:02d}.{i:09d}Z stdout F {line}"
            for i, line in enumerate(lines)]


def run_pipeline(test, pipeline_name, lines, receiver_type, target='database = "dpg-test"', relabel=None, expect=None, cri=False):
    """Render the chart, keep one production loki.process block, feed it lines
    in the chart's own Alloy image, and return {entry: labels} per echoed line.

    relabel=(block_name, [target meta labels]) instead routes one line per
    synthetic pod target through that production discovery.relabel block."""
    with tempfile.TemporaryDirectory(prefix="bex-log-shipper-") as tmp:
        tmp = Path(tmp)
        config, image = render_alloy(tmp)
        pipeline = re.search(r'^loki\.process "%s" \{\n.*?^\}' % pipeline_name, config, re.M | re.S)
        test.assertIsNotNone(pipeline, f"rendered chart is missing the {pipeline_name} pipeline")
        # Keep every production stage; replace only the input and sink.
        pipeline = pipeline.group().replace("loki.write.default.receiver", "loki.echo.test.receiver")
        # A final sentinel proves a single-file pipeline consumed the entire
        # fixture before we assert that earlier noise was dropped.
        barrier = "bex-log-shipper-done-" + uuid.uuid4().hex
        if pipeline_name == "request_logs":
            barrier = json.dumps({"ServiceName": "default-barrier-8080@kubernetes",
                                  "DownstreamStatus": 200, "RequestPath": "/" + barrier})
        # render_sandbox_logs ships only the exec wrapper's marked lines.
        body = [*lines, "\x1eo" + barrier if pipeline_name == "render_sandbox_logs" else barrier]
        files = {"lines.log": "\n".join(cri_frame(body) if cri else body) + "\n"}
        if relabel:
            block_name, pods = relabel
            block = re.search(r'^discovery\.relabel "%s" \{\n.*?^\}' % block_name, config, re.M | re.S)
            test.assertIsNotNone(block, f"rendered chart is missing discovery.relabel {block_name}")
            targets = []
            for i, (meta, line) in enumerate(zip(pods, lines)):
                files[f"pod{i}.log"] = line + "\n"
                fields = dict(meta, __path__=f"/tmp/pod{i}.log")
                targets.append("{" + ", ".join(f"{k} = {json.dumps(v)}" for k, v in fields.items()) + "}")
            source = block.group().replace("discovery.kubernetes.pods.targets", "[" + ", ".join(targets) + "]")
            # A file-tailed block points __path__ at the kubelet's pod-log glob;
            # drop that one rule so each synthetic pod reads its fixture file.
            source = re.sub(r'^[ \t]*rule \{\n(?:(?![ \t]*(?:rule \{|\})\n)[^\n]*\n)*?[ \t]*target_label\s*=\s*"__path__"\n'
                            r'(?:(?![ \t]*(?:rule \{|\})\n)[^\n]*\n)*?[ \t]*\}\n', '', source, flags=re.M)
            source += '''
loki.source.file "test" {
  targets = discovery.relabel.%s.output
  forward_to = [loki.process.%s.receiver]
}
''' % (block_name, pipeline_name)
        else:
            source = '''loki.source.file "test" {
  targets = [{__path__ = "/tmp/lines.log", %s}]
  forward_to = [loki.process.%s.receiver]
}
''' % (target, pipeline_name)
        (tmp / "config.alloy").write_text('''logging {
  format = "json"
}
loki.echo "test" {}
''' + source + pipeline)
        for filename, content in files.items():
            (tmp / filename).write_text(content)
        expect = len(lines) if expect is None else expect
        name = "bex-log-shipper-" + uuid.uuid4().hex[:12]
        run("docker", "create", "--name", name, "--network", "none", image,
            "run", "--storage.path=/tmp/alloy", "/tmp/config.alloy")
        try:
            # docker cp also works when CI uses a separate Docker daemon.
            for filename in ["config.alloy", *files]:
                run("docker", "cp", str(tmp / filename), f"{name}:/tmp/{filename}")
            run("docker", "start", name)
            # The loop leaves as soon as the fixture is consumed; the budget only
            # matters on a loaded runner, where 30s ran out with one line of an
            # otherwise correct fixture still unread (w1/m174).
            deadline = time.monotonic() + 90
            actual = {}
            output = ""
            completed = False
            while time.monotonic() < deadline:
                output = run("docker", "logs", name, stderr=subprocess.STDOUT)
                for line in output.splitlines():
                    try:
                        entry = json.loads(line)
                    except json.JSONDecodeError:
                        continue
                    # Alloy names the echo component `receiver` (<=1.11) or `component_id`.
                    if (entry.get("receiver") or entry.get("component_id")) == "loki.echo.test":
                        if entry["entry"] == barrier:
                            completed = True
                            continue
                        labels = dict(re.findall(r'(\w+)="([^"\\]*)"', entry["labels"]))
                        if cri:
                            labels["__ts"] = entry.get("entry_timestamp")
                        # None: the pipeline ships more than one type.
                        if receiver_type is not None:
                            test.assertEqual(labels.get("type"), receiver_type)
                        actual[entry["entry"]] = labels
                if completed or (relabel and len(actual) >= expect):
                    break
                if run("docker", "inspect", "-f", "{{.State.Running}}", name) != "true":
                    test.fail(f"Alloy exited before processing the fixture:\n{output}")
                time.sleep(0.25)
            if not relabel:
                test.assertTrue(completed, f"Alloy did not finish the fixture:\n{output}")
            if pipeline_name == "request_logs":
                metrics = scrape_metrics(test, name)
                output += "\n" + "\n".join(line for line in metrics.splitlines()
                                            if line.startswith("loki_process_dropped_lines_total{"))
            return actual, output
        finally:
            run("docker", "rm", "-f", name)


# w5/m122: the tenant-log classification table the Go direct reads are tested
# against too (lego/backend/internal/logs, datastorelogs), so the two cannot
# drift. An entry with a message is kept with it (and its level); one without
# is dropped.
TENANT_LOG_LINES = json.loads((ROOT / "lego/backend/internal/logs/testdata/tenant-log-lines.json").read_text())
BUILD_LINE_LEVELS = json.loads((ROOT / "lego/backend/internal/logs/testdata/build-line-levels.json").read_text())

# w4/m174: one fast cron run's CRI file, replayed from kind (2026-10-06 UTC). The
# stderr line was written LAST but stamped before the two stdout lines ahead of
# it; Alloy's kubelet-API tailer drops any line not stamped after the previous
# one, so this is the run that lost `error: GAMMA` in production.
OUT_OF_ORDER_RUN = [
    "2026-10-06T01:03:45.158665208Z stdout F ALPHA-x one",
    "2026-10-06T01:03:45.158694666Z stdout F BETA-x two",
    '2026-10-06T01:03:45.158695958Z stdout F {"level":"warn","msg":"DELTA-x"}',
    "2026-10-06T01:03:45.158697625Z stdout F 100%-x under_score-x",
    "2026-10-06T01:03:45.158672875Z stderr F error: GAMMA-x three",
]

APP_TARGET = 'namespace = "tenant", app = "web", pod = "web-1", container = "app"'
PG_TARGET = 'namespace = "tenant", database = "dpg-test", pod = "dpg-test-1", container = "postgres"'
KV_TARGET = 'namespace = "tenant", keyvalue = "red-test", pod = "red-test-0", container = "valkey"'
# A major upgrade's Job pod (w3/m676).
UPGRADE_TARGET = ('namespace = "tenant", database = "dpg-test", pod = "dpg-test-1-major-upgrade-x7k2p", '
                  'container = "major-upgrade"')
BUILD_TARGET = 'namespace = "tenant", app = "web", pod = "web-build-1", container = "build"'
# stage.cri's max_partial_line_size in every tenant pipeline (CRI LINE CAP).
CRI_LINE_CAP = 200000


class RequestLogAttributionTest(unittest.TestCase):
    def test_ingress_refusals_and_existing_streams_keep_trusted_attribution(self):
        tenant = "tea-d98210cbbpdc73dcrkvg"
        victim = "tea-e0123456789012345678"
        app = tenant + "-web"
        static = tenant + "-static"
        base = {"RequestMethod": "GET", "RequestHost": "web.onbex.co"}
        # Traefik v3.7.5, production field allowlist, real Kubernetes Ingress +
        # IPAllowList, captured on dev-8 2026-10-18. Refusals carry the selected
        # ingress but NO ServiceName because the middleware never calls it.
        blocked = {"DownstreamStatus": 403, "OriginStatus": 0,
                   "KubernetesIngressNamespace": tenant, "KubernetesIngressName": app}
        cases = [
            ("routed", {"ServiceName": f"{tenant}-{app}-8080@kubernetes", "DownstreamStatus": 200}, tenant, app, ""),
            ("app-404", {"ServiceName": f"{tenant}-{app}-8080@kubernetes", "DownstreamStatus": 404, "OriginStatus": 404}, tenant, app, ""),
            ("static", {"ServiceName": f"{tenant}-bex-static-{static}-8080@kubernetes", "KubernetesIngressName": static, "DownstreamStatus": 200}, tenant, static, ""),
            ("blocked-web", blocked, tenant, app, ""),
            ("blocked-static", dict(blocked, KubernetesIngressName=static), tenant, static, ""),
            ("blocked-empty-service", dict(blocked, ServiceName=""), tenant, app, ""),
            ("blocked-default", dict(blocked, KubernetesIngressNamespace="default", KubernetesIngressName="web"), "default", "web", ""),
            # The App's wildcard custom domains' own Ingress (w4/m326 t012).
            ("wildcard", {"ServiceName": f"{tenant}-{app}-8080@kubernetes", "KubernetesIngressNamespace": tenant,
                          "KubernetesIngressName": app + ".wildcard", "DownstreamStatus": 200}, tenant, app, ""),
            # An App whose own name ends like a redirect child keeps its name.
            ("redirect-like-name", dict(blocked, KubernetesIngressName=app + "-host-redirects"), tenant, app + "-host-redirects", ""),
            # A Host supplied by the client never selects a tenant stream.
            ("spoofed-host", dict(blocked, RequestHost=victim + ".onbex.co"), tenant, app, ""),
            ("spoofed-platform-host", dict(blocked, RequestHost="api.bex.co"), tenant, app, ""),
            ("unknown-host", {"RequestHost": victim + ".onbex.co", "DownstreamStatus": 404}, "", "", ""),
            ("unknown-namespace", dict(blocked, KubernetesIngressNamespace=tenant + "-evil"), "", "", ""),
            ("missing-ingress", {"KubernetesIngressNamespace": tenant, "DownstreamStatus": 403}, "", "", ""),
            ("platform", {"ServiceName": "bex-system-bex-api-8090@kubernetes", "KubernetesIngressName": "bex-api", "KubernetesIngressNamespace": "bex-system", "RequestHost": "api.bex.co", "DownstreamStatus": 503}, "bex-system", "", "bex-api"),
            # The dashboard's host serves Kratos under /kratos/ and bex-api at
            # /graphql and under /v1/: those lines are Kratos's and bex-api's.
            ("dashboard-kratos", {"RequestHost": "dashboard.bex.co", "RequestPath": "/kratos/self-service/login?flow=1",
                                  "ServiceName": "auth-kratos-public-http@kubernetescrd", "DownstreamStatus": 429}, "auth", "", "kratos"),
            ("dashboard-graphql", {"RequestHost": "dashboard.bex.co", "RequestPath": "/graphql",
                                   "ServiceName": "bex-system-bex-api-80@kubernetescrd", "DownstreamStatus": 200}, "bex-system", "", "bex-api"),
            ("dashboard-graphql-query", {"RequestHost": "dashboard.bex.co", "RequestPath": "/graphql?op=Me", "DownstreamStatus": 200},
             "bex-system", "", "bex-api"),
            ("dashboard-v1", {"RequestHost": "dashboard.bex.co", "RequestPath": "/v1/logs/subscribe?resource=srv-1", "DownstreamStatus": 200},
             "bex-system", "", "bex-api"),
            ("dashboard-page", {"RequestHost": "dashboard.bex.co", "RequestPath": "/settings", "DownstreamStatus": 200}, "dashboard", "", "dashboard"),
            ("dashboard-kratos-lookalike", {"RequestHost": "dashboard.bex.co", "RequestPath": "/kratosx/a", "DownstreamStatus": 307},
             "dashboard", "", "dashboard"),
            ("dashboard-graphql-lookalike", {"RequestHost": "dashboard.bex.co", "RequestPath": "/graphql-docs", "DownstreamStatus": 404},
             "dashboard", "", "dashboard"),
            ("dashboard-v1-bare", {"RequestHost": "dashboard.bex.co", "RequestPath": "/v1", "DownstreamStatus": 404}, "dashboard", "", "dashboard"),
            ("auth-prefixed", {"RequestHost": "auth.bex.co", "RequestPath": "/graphql", "DownstreamStatus": 404}, "auth", "", "kratos"),
        ]
        expected = {}
        lines = []
        for name, fields, namespace, app_name, service in cases:
            line = json.dumps({**base, "RequestPath": "/" + name, **fields})
            lines.append(line)
            if namespace:
                status = str(fields["DownstreamStatus"])
                # Render's level for the status class (w4/584).
                level = {"5": "error", "4": "warning"}.get(status[0], "info")
                labels = {"namespace": namespace, "method": "GET", "status": status, "type": "request", "level": level}
                if app_name:
                    labels["app"] = app_name
                if service:
                    labels["service"] = service
                expected[line] = labels
        lines += ["plain Traefik startup message", '{"level":"info","msg":"configuration loaded"}']
        actual, output = run_pipeline(self, "request_logs", lines, "request", 'job = "traefik"', expect=len(expected))
        self.assertEqual(set(actual), set(expected), f"lost or misattributed request lines:\n{output}")
        for line, labels in actual.items():
            # filename belongs only to this file input; production uses the
            # Kubernetes source. Everything else is the exact Loki vocabulary.
            self.assertEqual({k: v for k, v in labels.items() if k != "filename"}, expected[line], line)
        for reason, count in [("not_an_access_line", 2), ("not_a_tenant_app", 3)]:
            values = [float(value) for labels, value in re.findall(
                r'^loki_process_dropped_lines_total\{([^}]+)\} (\S+)$', output, re.M)
                if f'reason="{reason}"' in labels]
            self.assertEqual(sum(values), count, f"wrong drop reason {reason}:\n{output}")


    def test_lines_the_edge_cache_answered_never_ship(self):
        # w1/m1201: Render leaves a cached response out of request logs and
        # request metrics. The tier's Service (edgeCacheTierName) and the
        # answer's CF-Cache-Status say which lines those are.
        tenant = "tea-d98210cbbpdc73dcrkvg"
        app = tenant + "-web"
        tier = f"{tenant}-bex-edge-cache-{app}-http@kubernetes"
        cases = [("tier-" + s, tier, s, s not in ("HIT", "STALE", "UPDATING"))
                 for s in ("HIT", "STALE", "UPDATING", "MISS", "EXPIRED", "REVALIDATED", "BYPASS", "DYNAMIC")]
        cases += [
            ("tier-no-status", tier, None, True),  # the tier answered 502 or was gone
            ("static-HIT", f"{tenant}-bex-static-{app}-8080@kubernetes", "HIT", True),
            ("app-sets-HIT", f"{tenant}-{app}-10000@kubernetes", "HIT", True),
            ("client-sends-HIT", tier, None, True),
        ]
        lines, expected = [], set()
        for name, service, status, ships in cases:
            fields = {"RequestMethod": "GET", "RequestHost": "web.onbex.co", "RequestPath": "/" + name, "DownstreamStatus": 200,
                      "ServiceName": service, "KubernetesIngressNamespace": tenant, "KubernetesIngressName": app}
            if status:
                fields["downstream_Cf-Cache-Status"] = status
            if name == "client-sends-HIT":
                fields["request_Cf-Cache-Status"] = "HIT"
            lines.append(json.dumps(fields))
            if ships:
                expected.add(name)
        actual, output = run_pipeline(self, "request_logs", lines, "request", 'job = "traefik"', expect=len(expected))
        self.assertEqual({json.loads(line)["RequestPath"][1:] for line in actual}, expected, output)
        self.assertIn('reason="served_from_edge_cache"', output)
        for labels in actual.values():
            self.assertEqual(labels["app"], app)
            self.assertNotIn("cache_status", labels)

    def test_requests_the_edge_answered_itself_never_ship(self):
        # w8-routine/509: on Render Cloudflare answers these before the proxy
        # that writes the request log, so none is listed. The client-identity
        # plugin marks its own refusals in the request the access log records
        # (edgeRefusalHeader); a proxy refusal Render does log (an IP rule's
        # 403, w8-routine/m115), a redirect and an app's answer stay.
        tenant = "tea-d98210cbbpdc73dcrkvg"
        app = tenant + "-web"
        routed = {"ServiceName": f"{tenant}-{app}-10000@kubernetes", "OriginStatus": 200}
        refused = {"OriginStatus": 0, "request_X-Bex-Edge-Refusal": "1"}
        cases = [
            ("trace", "TRACE", 405, refused, False),
            ("purge", "PURGE", 400, refused, False),
            ("nul", "GET", 400, refused, False),
            ("loop", "GET", 403, refused, False),
            ("fields", "GET", 400, refused, False),
            ("unknown-method", "FOO", 405, refused, False),
            ("platform-trace", "TRACE", 405, dict(refused, RequestHost="api.bex.co", KubernetesIngressNamespace="bex-system",
                                                   KubernetesIngressName="bex-api"), False),
            ("app", "GET", 200, routed, True),
            ("app-405", "TRACK", 405, dict(routed, OriginStatus=405), True),
            ("ip-rule", "GET", 403, {"OriginStatus": 0}, True),
            ("plain-http-redirect", "GET", 301, {"OriginStatus": 0}, True),
        ]
        lines, expected = [], set()
        for name, method, status, fields, ships in cases:
            line = {"RequestMethod": method, "RequestHost": "web.onbex.co", "RequestPath": "/" + name, "DownstreamStatus": status,
                    "KubernetesIngressNamespace": tenant, "KubernetesIngressName": app, "request_Rndr-Id": "303516bf-4995-4cb9"}
            lines.append(json.dumps(dict(line, **fields)))
            if ships:
                expected.add(name)
        actual, output = run_pipeline(self, "request_logs", lines, "request", 'job = "traefik"', expect=len(expected))
        self.assertEqual({json.loads(line)["RequestPath"][1:] for line in actual}, expected, output)
        values = [float(value) for labels, value in re.findall(
            r'^loki_process_dropped_lines_total\{([^}]+)\} (\S+)$', output, re.M) if 'reason="answered_by_the_edge"' in labels]
        self.assertEqual(sum(values), 7, output)
        for labels in actual.values():
            self.assertEqual(labels["app"], app)
            self.assertNotIn("edge_refusal", labels)

    def test_status_and_method_labels_are_a_fixed_set(self):
        # Whatever code an app answers and whatever method it is asked with,
        # every line ships with its own of both and labels one of the listed
        # values (lego/backend/internal/core/requestlabels.go, which
        # TestShipperRequestLabelsAreTheFixedSet holds the pipeline to).
        listed_methods = ("GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS")
        methods = listed_methods + ("PROPFIND", "MKCOL", "VERSION-CONTROL", "get")
        cases = [(status, methods[status % len(methods)]) for status in (0, *range(100, 1000))]
        cases += [(status, method) for status in (200, 418) for method in methods]
        lines = [json.dumps({"RequestMethod": method, "RequestHost": "web.onbex.co", "RequestPath": f"/{i}", "DownstreamStatus": status,
                             "ServiceName": "default-web-8080@kubernetes"}) for i, (status, method) in enumerate(cases)]
        actual, output = run_pipeline(self, "request_logs", lines, "request", 'job = "traefik"')
        self.assertEqual(set(actual), set(lines), "lost or changed request lines")
        own = {}
        for line, labels in actual.items():
            fields = json.loads(line)
            status, method = str(fields["DownstreamStatus"]), fields["RequestMethod"]
            with self.subTest(status=status, method=method):
                self.assertIn(labels["status"], (status, status[0] + "xx"))
                self.assertEqual(labels["method"], method if method in listed_methods else "other")
                self.assertEqual(labels["level"], {"5": "error", "4": "warning"}.get(status[0], "info"))
            own.setdefault(labels["status"], set()).add(status)
        self.assertEqual(len(own), 38, sorted(own))
        self.assertEqual({label for label, codes in own.items() if codes != {label}}, {f"{n}xx" for n in range(1, 10)})


class AppLogLevelsTest(unittest.TestCase):
    def test_out_of_order_cri_lines_all_ship_with_write_timestamps(self):
        actual, output = run_pipeline(self, "app_logs", OUT_OF_ORDER_RUN, "app", APP_TARGET, cri=True)
        levels = {"ALPHA-x one": "info", "BETA-x two": "info",
                  '{"level":"warn","msg":"DELTA-x"}': "warning",
                  "100%-x under_score-x": "info", "error: GAMMA-x three": "info"}
        self.assertEqual(set(actual), set(levels), f"App lines lost or still CRI-framed:\n{output}")
        for line, level in levels.items():
            with self.subTest(line=line):
                # Exactly bex's label vocabulary: the file source's node path
                # (filename) and the CRI stream never become stream labels.
                self.assertEqual({k: v for k, v in actual[line].items() if k != "__ts"},
                                 {"namespace": "tenant", "app": "web", "pod": "web-1",
                                  "container": "app", "type": "app", "level": level})
        self.assertEqual(actual["error: GAMMA-x three"]["__ts"], "2026-10-06T01:03:45.158672875Z",
                         "the stderr line must keep its CRI write timestamp, not the read time")

    def test_structured_severity_and_bounded_labels(self):
        cases = {
            '{"level":"error","msg":"json error"}': "error",
            '{"severity":"ERROR","msg":"json severity"}': "error",
            '{"level":"info","msg":"level=error is only a message"}': "info",
            '{"msg":"level=error is only a message"}': "info",
            'level=error msg=logfmt-error': "error",
            'time=2026-09-22T00:41:37.000Z level=ERROR msg="request failed" path=/x': "error",
            'severity=ERROR msg="severity alias"': "error",
            'level="ERROR" msg="quoted severity"': "error",
            'level=info severity=error msg="level takes precedence"': "info",
            'msg="level=error is only a message"': "info",
            'level=info msg="error in an info message"': "info",
            'ERROR plaintext error': "info",
            'plain text mentioning error': "info",
            'msg="no severity"': "info",
            'level=custom-value msg="unrecognized severity"': "info",
            # w7/m155: quoted text and JSON are not logfmt. Before the logfmt
            # stage was gated these produced Alloy's "failed to decode logfmt"
            # error per line (8,979 in one production day).
            'GET "/healthz" 200 12ms': "info",
            '{"level":"warn","msg":"quoted \\"json\\" value"}': "warning",
            '{"level":"error","msg":"truncated json"': "info",
            '  {"msg":"indented json without a severity"}': "info",
            'ts=2026-09-28T06:09:24Z level=warn msg="spaced \\"escaped\\" quotes"': "warning",
            '{"level":"alert","message":"json alert"}': "alert",
            '{"severity":"EMERGENCY","message":"json severity emergency"}': "emergency",
            # pino (Fastify, nestjs-pino) and bunyan: numeric JSON levels (w8/195).
            '{"level":10,"msg":"pino trace"}': "debug",
            '{"level":20,"msg":"pino debug"}': "debug",
            '{"msg":"json without a severity"}': "info",
            '{"level":40,"msg":"pino warn"}': "warning",
            '{"level":50,"msg":"pino error"}': "error",
            '{"level":60,"msg":"pino fatal"}': "error",
            '{"level":"30","msg":"numeric level as a string"}': "info",
            '{"level":35,"msg":"between the scale\'s steps"}': "info",
            '{"level":0,"msg":"zero is no level"}': "info",
            '{"level":70,"msg":"above the scale"}': "info",
            # w4/838: a line with no severity, an empty one or one not
            # recognized reads Render's `info`, as its log API labels a native
            # service's plain output and tracebacks (ADR018 logs, Build logs).
            '{"level":"","msg":"an empty level"}': "info",
            '{"level":"","severity":"","msg":"both empty"}': "info",
            '{"level":"","severity":"warn","msg":"an empty level defers"}': "warning",
            'level= msg="empty logfmt level"': "info",
            "\x1b[32m\x1b[1m==>\x1b(B\x1b[m \x1b[1mRunning 'node server.js'\x1b(B\x1b[m": "info",
            "RuntimeError: another event worker owns the allocation": "info",
        }
        # Render's eight level names, each stored as itself (w3/086), the
        # values the pinned CLI's --level sends: warnings ship as `warning`
        # (w8/031); `fatal` and `panic` stay `error`.
        for value, expected in {
            "err": "error", "fatal": "error", "panic": "error",
            "critical": "critical", "crit": "critical", "warn": "warning",
            "WARNING": "warning", "info": "info", "notice": "notice", "NOTICE": "notice",
            "DEBUG": "debug", "trace": "debug",
            # The pinned CLI's --level alert/emergency (w8/097).
            "alert": "alert", "emergency": "emergency", "ALERT": "alert", "EMERGENCY": "emergency",
            "emerg": "emergency",
            # pino and bunyan write the level as a number (w8/195).
            "10": "debug", "20": "debug", "30": "info", "40": "warning",
            "50": "error", "60": "error",
        }.items():
            for key in ("level", "severity"):
                cases[f'{key}={value} msg="normalization"'] = expected

        # discovery.relabel.app_pods drops every pod without app.bex.co/app,
        # so every production app_logs entry carries these labels.
        actual, output = run_pipeline(self, "app_logs", list(cases), "app", APP_TARGET, cri=True)
        self.assertEqual(set(actual), set(cases), f"missing or changed log lines:\n{output}")
        for line, expected in cases.items():
            with self.subTest(line=line):
                self.assertEqual(actual[line].get("level"), expected)
        # Render's eight and nothing else: every App line carries one (w4/838).
        self.assertEqual({labels.get("level") for labels in actual.values()},
                         {"debug", "info", "notice", "warning", "error", "critical",
                          "alert", "emergency"})
        # Every supported format parses without a stage diagnostic: expected
        # mismatches must not bury genuine ingestion errors.
        diagnostics = [line for line in output.splitlines()
                       if '"component_id":"loki.process.app_logs"' in line
                       and re.search(r'"level":"(error|warn)"', line)]
        self.assertEqual(diagnostics, [], "app_logs emitted parse diagnostics")

    def test_a_build_line_ships_the_level_its_word_names(self):
        # w6/m1163: Render reads a build line's level from the first of its
        # level words that stands alone in it, else info (ADR018 logs, Build
        # logs). The table is the one bex-api's buildLevel is tested against,
        # so the tail and history agree.
        want = {case["line"]: case["level"] for case in BUILD_LINE_LEVELS}
        want["\x1b[34m\x1b[1m==>\x1b(B\x1b[m \x1b[1mRunning build command 'npm ci'...\x1b(B\x1b[m"] = "info"
        lines = list(want)
        actual, output = run_pipeline(self, "build_logs", lines, "build", BUILD_TARGET, cri=True)
        self.assertEqual(set(actual), set(lines), f"missing or changed build lines:\n{output}")
        for line, level in want.items():
            with self.subTest(line=line):
                self.assertEqual(actual[line].get("level"), level)


class TenantDatastoreLogsTest(unittest.TestCase):
    """w8/030: CNPG's instance-manager chatter is dropped, and PostgreSQL's own
    records are unwrapped into its stderr shape with a level."""

    def test_postgres_follows_the_shared_table(self):
        cases = TENANT_LOG_LINES["postgres"]
        want = {case["message"]: case.get("level") for case in cases if case.get("message")}
        actual, output = run_pipeline(self, "database_logs", [case["line"] for case in cases], "app",
                                      PG_TARGET, cri=True)
        self.assertEqual(set(actual), set(want), f"unexpected Postgres lines:\n{output}")
        for line, level in want.items():
            with self.subTest(line=line):
                # Render labels a database's lines type app (w6/326).
                labels = {"namespace": "tenant", "database": "dpg-test", "pod": "dpg-test-1",
                          "container": "postgres", "type": "app"}
                if level is not None:
                    labels["level"] = level
                self.assertEqual({key: value for key, value in actual[line].items() if key != "__ts"}, labels)

    def test_postgres_upgrade_job_lines_are_kept(self):
        """w3/m676: a major upgrade runs in its own Job pod, whose
        major-upgrade container is CNPG's instance manager running initdb and
        pg_upgrade. Its JSON lines are the upgrade's log: each is kept as its
        message, after the program that wrote it, with CNPG's level, where the
        postgres container's instance-manager JSON is dropped."""
        lines = [
            '{"level":"info","ts":"2026-11-27T04:53:17.156317594Z","msg":"Starting the upgrade process",'
            '"logging_pod":"dpg-test-1-major-upgrade"}',
            '{"level":"info","ts":"2026-11-27T04:53:17.357684802Z","logger":"initdb",'
            '"msg":"creating subdirectories ... ok","pipe":"stdout","logging_pod":"dpg-test-1-major-upgrade"}',
            '{"level":"info","ts":"2026-11-27T04:53:19.1Z","logger":"pg_upgrade",'
            '"msg":"Checking for presence of required libraries                fatal","pipe":"stdout",'
            '"logging_pod":"dpg-test-1-major-upgrade"}',
            '{"level":"error","ts":"2026-11-27T04:53:19.2Z","msg":"Error while executing pg_upgrade",'
            '"error":"exit status 1","logging_pod":"dpg-test-1-major-upgrade"}',
            "a line that is not JSON",
        ]
        want = {
            "Starting the upgrade process": "info",
            "initdb: creating subdirectories ... ok": "info",
            "pg_upgrade: Checking for presence of required libraries                fatal": "info",
            "Error while executing pg_upgrade": "error",
            "a line that is not JSON": None,
        }
        actual, output = run_pipeline(self, "database_logs", lines, "app", UPGRADE_TARGET, cri=True)
        self.assertEqual(set(actual), set(want), f"unexpected upgrade lines:\n{output}")
        for line, level in want.items():
            with self.subTest(line=line):
                labels = {"namespace": "tenant", "database": "dpg-test", "pod": "dpg-test-1-major-upgrade-x7k2p",
                          "container": "major-upgrade", "type": "app"}
                if level is not None:
                    labels["level"] = level
                self.assertEqual({key: value for key, value in actual[line].items() if key != "__ts"}, labels)

    def test_keyvalue_follows_the_shared_table(self):
        cases = TENANT_LOG_LINES["keyvalue"]
        actual, output = run_pipeline(self, "keyvalue_logs", [case["line"] for case in cases], "keyvalue",
                                      KV_TARGET, cri=True)
        want = {case["message"]: case.get("level") for case in cases}
        self.assertEqual(set(actual), set(want), f"unexpected Key Value lines:\n{output}")
        # The stream labels stay those of the API source the pipeline replaced:
        # the file source's node path and CRI stream never become labels, and
        # the severity marker's temporary label is dropped (w5/m139).
        for line, level in want.items():
            with self.subTest(line=line):
                labels = {"namespace": "tenant", "keyvalue": "red-test", "pod": "red-test-0",
                          "container": "valkey", "type": "keyvalue"}
                if level is not None:
                    labels["level"] = level
                self.assertEqual({key: value for key, value in actual[line].items() if key != "__ts"}, labels)

    def test_tenant_pipelines_read_only_container_files(self):
        """The kubelet's own answers once a container's log is gone (the table's
        kubelet entries) come from its log API, never a container's file. A
        tenant pipeline fed only by file sources cannot show them, so none
        needs a message-text filter (w5/m122)."""
        self.assertTrue(TENANT_LOG_LINES["kubelet"])
        with tempfile.TemporaryDirectory(prefix="bex-log-shipper-") as tmp:
            config, _ = render_alloy(Path(tmp))
        blocks = re.findall(r'^(loki\.source\.\w+) "[^"]+" \{\n(.*?)^\}', config, re.M | re.S)
        for pipeline in ("app_logs", "build_logs", "database_logs", "keyvalue_logs"):
            with self.subTest(pipeline=pipeline):
                sources = [kind for kind, body in blocks if f"loki.process.{pipeline}.receiver" in body]
                self.assertEqual(sources, ["loki.source.file"], f"{pipeline} must read container files only")


class FileDiscoveryTest(unittest.TestCase):
    """w32/128: the kubelet removes a crash loop's first run's file soon after
    the second run dies, 1 to 6 s after it appeared, and a container restart
    changes no target, so only local.file_match's own sweep can find that file.
    Every file pipeline must find, and ship, a file that lives 1 s at the
    kubelet's path for a pod its production discovery.relabel keeps."""

    LIFETIME, ROUNDS, SPACING = 1.0, 4, 2.5
    # A pod each production block keeps: namespace, name, container, pod labels.
    PODS = {
        "app_pods": ("tea-d98210cbbpdc73dcrkvg", "web-7f9c6d5b8-x2k4q", "app", {"app_bex_co_app": "web"}),
        "database_pods": ("tea-d98210cbbpdc73dcrkvg", "dpg-test-1", "postgres", {"app_bex_co_component": "database"}),
        "keyvalue_pods": ("tea-d98210cbbpdc73dcrkvg", "red-test-0", "valkey", {"app_bex_co_keyvalue": "red-test"}),
        "build_pods": ("tea-d98210cbbpdc73dcrkvg", "web-build-1-abcde", "build", {"app_bex_co_component": "build"}),
        "sandbox_pods": ("tea-d98210cbbpdc73dcrkvg-sandbox", "sbx-d4b2c0j5lhkc73a1b2d0-0", "sandbox",
                         {"bex_co_agent_session": "ags-d4b2c0j5lhkc73a1b2c0"}),
        "render_sandbox_pods": ("tea-d98210cbbpdc73dcrkvg-sandbox", "os-render-1-0", "sandbox",
                                {"bex_co_sandbox_id": "sbx-d4b2c0j5lhkc73a1b2e0",
                                 "__meta_kubernetes_pod_container_init": "false"}),
        "snapshot_job_pods": ("opensandbox-snapshot", "os-1-pause-unpause-0a1b2c3d-x7k2p", "commit", {}),
    }

    def test_every_file_pipeline_ships_a_file_that_lives_1_second(self):
        with tempfile.TemporaryDirectory(prefix="bex-log-shipper-") as directory:
            tmp = Path(directory)
            config, image = render_alloy(tmp)
            blocks = re.findall(r'^local\.file_match "(\w+)" \{\n.*?^\}', config, re.M | re.S)
            self.assertEqual(sorted(blocks), sorted(self.PODS), "every file pipeline needs a pod here")
            # Each production relabel and file_match block as is; only the
            # discovered pods are synthetic and the consumer is echo.
            fixture = 'logging { format = "json" }\nloki.echo "test" {}\n'
            dirs = {}
            for pipeline, (namespace, pod, container, labels) in self.PODS.items():
                uid = str(uuid.uuid4())
                meta = {"__meta_kubernetes_namespace": namespace, "__meta_kubernetes_pod_name": pod,
                        "__meta_kubernetes_pod_uid": uid, "__meta_kubernetes_pod_container_name": container,
                        **{(k if k.startswith("__") else "__meta_kubernetes_pod_label_" + k): v for k, v in labels.items()}}
                target = "{" + ", ".join(f"{k} = {json.dumps(v)}" for k, v in meta.items()) + "}"
                for kind in ("discovery.relabel", "local.file_match"):
                    block = re.search(r'^%s "%s" \{\n.*?^\}' % (re.escape(kind), pipeline), config, re.M | re.S).group()
                    fixture += block.replace("discovery.kubernetes.pods.targets", f"[{target}]") + "\n"
                fixture += '''loki.source.file "%s" {
  targets    = local.file_match.%s.targets
  forward_to = [loki.echo.test.receiver]
}
''' % (pipeline, pipeline)
                dirs[pipeline] = f"/var/log/pods/{namespace}_{pod}_{uid}/{container}"
            (tmp / "config.alloy").write_text(fixture)
            # A live run's file in each kubelet directory proves its pipeline
            # runs. Then each round writes a run's file per pipeline and
            # removes it LIFETIME seconds later, as the kubelet removes a first run's.
            ready = "; ".join(f"mkdir -p {d} && echo ready-{p} > {d}/0.log" for p, d in dirs.items())
            rounds = "; ".join(
                "".join(f"echo run-{p}-r{k} > {d}/{k}.log; " for p, d in dirs.items())
                + f"sleep {self.LIFETIME}; " + "".join(f"rm {d}/{k}.log; " for d in dirs.values())
                + f"sleep {self.SPACING - self.LIFETIME}"
                for k in range(1, self.ROUNDS + 1))
            want = {f"run-{p}-r{k}" for p in dirs for k in range(1, self.ROUNDS + 1)}
            name = "bex-log-shipper-" + uuid.uuid4().hex[:12]
            run("docker", "create", "--name", name, "--network", "none", image,
                "run", "--storage.path=/tmp/alloy", "/tmp/config.alloy")
            try:
                run("docker", "cp", str(tmp / "config.alloy"), f"{name}:/tmp/config.alloy")
                run("docker", "start", name)
                run("docker", "exec", "-u", "0", name, "bash", "-c", ready)

                def shipped():
                    output = run("docker", "logs", name, stderr=subprocess.STDOUT)
                    entries = set()
                    for line in output.splitlines():
                        try:
                            entry = json.loads(line)
                        except json.JSONDecodeError:
                            continue
                        if (entry.get("receiver") or entry.get("component_id")) == "loki.echo.test":
                            entries.add(entry["entry"])
                    return entries, output

                deadline = time.monotonic() + 90  # as run_pipeline: a loaded runner starts slowly
                while not {f"ready-{p}" for p in dirs} <= shipped()[0]:
                    self.assertLess(time.monotonic(), deadline, "Alloy never shipped the ready files (%s):\n%s" % (
                        run("docker", "inspect", "-f", "{{.State.Status}} {{.State.ExitCode}} {{.State.Error}}", name),
                        shipped()[1]))
                    time.sleep(0.25)
                run("docker", "exec", "-u", "0", name, "bash", "-c", rounds)
                # Every file was read while it existed; allow for the echo.
                deadline = time.monotonic() + 15
                while not want <= shipped()[0] and time.monotonic() < deadline:
                    time.sleep(0.5)
                entries, output = shipped()
                self.assertEqual(sorted(want - entries), [], f"runs no pipeline shipped:\n{output}")
            finally:
                run("docker", "rm", "-f", name)


class CriPartialTimestampTest(unittest.TestCase):
    """w4/m199: a record the runtime wrote in CRI partial (P) chunks carries its
    FIRST chunk's timestamp, as the kubelet's pod-log API (the live tail) does,
    so history and live agree and the dashboard renders it once."""

    PG_CASE = next(c for c in TENANT_LOG_LINES["postgres"] if c["name"] == "record")
    PG_RECORD = json.loads(PG_CASE["line"])
    PIPELINES = {
        "app_logs": ("app", APP_TARGET, "qa-m199-app"),
        "build_logs": ("build", BUILD_TARGET, "qa-m199-build"),
        "keyvalue_logs": ("keyvalue", KV_TARGET, "qa-m199-kv"),
    }

    def assert_first_chunk_stamps(self, pipeline, receiver, target, chunks, want):
        actual, output = run_pipeline(self, pipeline, chunks, receiver, target, cri=True)
        self.assertEqual({line: labels["__ts"] for line, labels in actual.items()}, want,
                         f"{pipeline} lost, split or re-stamped a record:\n{output}")
        return actual

    def test_every_cri_pipeline_keeps_the_first_chunk_timestamp(self):
        for pipeline, (receiver, target, marker) in self.PIPELINES.items():
            with self.subTest(pipeline=pipeline):
                self.assert_first_chunk_stamps(pipeline, receiver, target, [
                    # One P then F 120 ms later, as a delayed second write produces.
                    f"2026-10-11T10:35:00.100000001Z stdout P {marker}-first-",
                    "2026-10-11T10:35:00.220000002Z stdout F last",
                    # A single F keeps its own stamp.
                    f"2026-10-11T10:35:00.300000003Z stdout F {marker}-control",
                    # Repeated P across a second boundary, with an independent
                    # stderr record (its own buffer key) completing in between.
                    f"2026-10-11T10:35:00.900000004Z stdout P {marker}-multi-a-",
                    f"2026-10-11T10:35:00.950000005Z stderr P {marker}-err-",
                    f"2026-10-11T10:35:01.000000006Z stdout P b-",
                    "2026-10-11T10:35:01.050000007Z stderr F done",
                    "2026-10-11T10:35:01.400000008Z stdout F c",
                ], {
                    f"{marker}-first-last": "2026-10-11T10:35:00.100000001Z",
                    f"{marker}-control": "2026-10-11T10:35:00.300000003Z",
                    f"{marker}-multi-a-b-c": "2026-10-11T10:35:00.900000004Z",
                    f"{marker}-err-done": "2026-10-11T10:35:00.950000005Z",
                })

    def test_postgres_record_split_across_chunks_unwraps_with_first_stamp(self):
        line = json.dumps(self.PG_RECORD, separators=(",", ":"))
        cut = len(line) // 2
        actual = self.assert_first_chunk_stamps(
            "database_logs", "app", PG_TARGET,
            [f"2026-10-11T10:35:00.100000001Z stdout P {line[:cut]}",
             f"2026-10-11T10:35:00.220000002Z stdout F {line[cut:]}"],
            {self.PG_CASE["message"]: "2026-10-11T10:35:00.100000001Z"})
        self.assertEqual(next(iter(actual.values())).get("level"), "info")

    def test_partial_size_cap_still_truncates_with_first_stamp(self):
        chunk = 120000
        head = "qa-m199-cap-".ljust(chunk, "x")
        actual = self.assert_first_chunk_stamps(
            "app_logs", "app", APP_TARGET,
            [f"2026-10-11T10:35:00.100000001Z stdout P {head}",
             f"2026-10-11T10:35:00.200000002Z stdout P {'y' * chunk}",
             "2026-10-11T10:35:00.300000003Z stdout F tail-dropped"],
            {(head + "y" * chunk)[:CRI_LINE_CAP]: "2026-10-11T10:35:00.100000001Z"})
        self.assertEqual(len(next(iter(actual))), CRI_LINE_CAP)


class PlatformLogsTest(unittest.TestCase):
    """w7/m157: bex-api, the operator manager, the SSH gateway and every
    opensandbox-system pod ship as type=platform under a closed service=
    vocabulary; other bex-system components stay out. w10/m1183: so do the
    cluster autoscaler and the node fence in bex-capi and CAPH in
    caph-system, the autoscaler's klog lines with their own severity."""

    def test_core_services_collected_with_closed_labels(self):
        def pod(ns, name, container, **labels):
            meta = {"__meta_kubernetes_namespace": ns, "__meta_kubernetes_pod_name": name,
                    "__meta_kubernetes_pod_container_name": container}
            meta.update({"__meta_kubernetes_pod_label_" + k: v for k, v in labels.items()})
            return meta
        pods = [
            (pod("bex-system", "bex-api-1", "api", app_kubernetes_io_name="bex-api"),
             "2026/09/28 05:08:12 usage: rolled up window m157-api-marker"),
            (pod("bex-system", "bex-controller-manager-1", "manager",
                 app_kubernetes_io_name="control-plane", control_plane="controller-manager"),
             '2026-09-28T01:09:31Z\tERROR\tm157-operator-marker\t{"controller": "app"}'),
            (pod("bex-system", "bex-static-server-1", "static-server", app_bex_co_component="static-server"),
             '{"level":"warn","msg":"m157-static-marker"}'),
            (pod("dashboard", "dashboard-1", "dashboard"), "m157-dashboard-marker"),
            (pod("bex-system", "bex-static-server-2", "static-server", app_bex_co_component="static-server"),
             '{"level":"emergency","msg":"w8-097-platform-emergency"}'),
            (pod("bex-system", "bex-activator-1", "activator", app_bex_co_component="activator"),
             "m157-activator-must-not-ship"),
            (pod("bex-system", "bex-ssh-gateway-1", "ssh-gateway", app_kubernetes_io_name="bex-ssh-gateway"),
             "sandbox exec target not ready (sandbox=sbx-1): its node may be NotReady"),
            (pod("opensandbox-system", "osb-controller-manager-1", "manager", control_plane="controller-manager"),
             "opensandbox controller marker"),
            (pod("opensandbox-system", "opensandbox-server-1", "server", app_kubernetes_io_name="opensandbox-server"),
             "opensandbox server marker"),
            # The node capacity path (w10/m1183), with the 2026-12-15 refusal.
            (pod("bex-capi", "cluster-autoscaler-clusterapi-cluster-autoscaler-6c7d8-qwert",
                 "clusterapi-cluster-autoscaler", app_kubernetes_io_name="clusterapi-cluster-autoscaler",
                 app_kubernetes_io_instance="cluster-autoscaler"),
             "W1215 04:40:02.512345       1 clusterstate.go:337] Disabling scale-up for node group "
             "MachineDeployment/bex-capi/bex-tenant-0 until 2026-12-15 04:45:02; errorClass=Other; errorCode=timeout"),
            (pod("bex-capi", "cluster-autoscaler-clusterapi-cluster-autoscaler-6c7d8-qwert",
                 "clusterapi-cluster-autoscaler", app_kubernetes_io_name="clusterapi-cluster-autoscaler"),
             "I1215 04:24:02.400000       1 executor.go:164] Scale-up: setting group "
             "MachineDeployment/bex-capi/bex-tenant-0 size to 8"),
            (pod("bex-capi", "bex-node-fence-5d9c7-abcde", "fence", app_bex_co_component="node-fence"),
             '2026-12-15T04:24:00Z\tINFO\tm1183-node-fence-marker'),
            (pod("caph-system", "caph-controller-manager-7f9b8-zxcvb", "manager", control_plane="controller-manager"),
             '{"level":"ERROR","time":"2026-12-15T04:24:31.000Z","message":"failed to create HCloud server '
             '\\"bex-tenant-0-m1183\\" in \\"fsn1\\" (type \\"cx33\\"): error during placement '
             '(resource_unavailable, 0a1b2c3d)"}'),
            (pod("bex-capi", "capi-unlisted-1", "manager", control_plane="controller-manager"),
             "m1183-unlisted-bex-capi-pod-must-not-ship"),
            # What a node roll did (w9/m1194).
            (pod("bex-system", "bex-drain-guard-6f5d4-mnbvc", "drain-guard", app_bex_co_component="drain-guard"),
             '2026-12-14T05:11:07Z\tINFO\tm1194-releasing-the-pre-drain-hook\t{"reason": "ready"}'),
        ]
        actual, output = run_pipeline(self, "platform_logs", [line for _, line in pods], "platform",
                                      relabel=("platform_pods", [meta for meta, _ in pods]), expect=13)
        want = {
            pods[0][1]: ("bex-api", "bex-system", "bex-api-1", "api", "unknown"),
            pods[1][1]: ("operator", "bex-system", "bex-controller-manager-1", "manager", "error"),
            pods[2][1]: ("static-server", "bex-system", "bex-static-server-1", "static-server", "warning"),
            pods[3][1]: ("dashboard", "dashboard", "dashboard-1", "dashboard", "unknown"),
            pods[4][1]: ("static-server", "bex-system", "bex-static-server-2", "static-server", "error"),
            pods[6][1]: ("ssh-gateway", "bex-system", "bex-ssh-gateway-1", "ssh-gateway", "unknown"),
            pods[7][1]: ("opensandbox", "opensandbox-system", "osb-controller-manager-1", "manager", "unknown"),
            pods[8][1]: ("opensandbox", "opensandbox-system", "opensandbox-server-1", "server", "unknown"),
            pods[9][1]: ("cluster-autoscaler", "bex-capi", "cluster-autoscaler-clusterapi-cluster-autoscaler-6c7d8-qwert",
                         "clusterapi-cluster-autoscaler", "warning"),
            pods[10][1]: ("cluster-autoscaler", "bex-capi", "cluster-autoscaler-clusterapi-cluster-autoscaler-6c7d8-qwert",
                          "clusterapi-cluster-autoscaler", "info"),
            pods[11][1]: ("node-fence", "bex-capi", "bex-node-fence-5d9c7-abcde", "fence", "info"),
            pods[12][1]: ("caph", "caph-system", "caph-controller-manager-7f9b8-zxcvb", "manager", "error"),
            pods[14][1]: ("drain-guard", "bex-system", "bex-drain-guard-6f5d4-mnbvc", "drain-guard", "info"),
        }
        self.assertEqual(set(actual), set(want), f"unexpected platform lines:\n{output}")
        for line, (service, ns, pod_name, container, level) in want.items():
            with self.subTest(line=line):
                labels = actual[line]
                self.assertEqual((labels.get("service"), labels.get("namespace"), labels.get("pod"),
                                  labels.get("container"), labels.get("level")),
                                 (service, ns, pod_name, container, level))
                self.assertNotIn("app", labels, "platform streams must stay outside tenant selectors")
        diagnostics = [line for line in output.splitlines()
                       if '"component_id":"loki.process.platform_logs"' in line
                       and re.search(r'"level":"(error|warn)"', line)]
        self.assertEqual(diagnostics, [], "platform_logs emitted parse diagnostics")


SANDBOX_TARGET = ('namespace = "tea-d98210cbbpdc73dcrkvg-sandbox", agent_session = "ags-d4b2c0j5lhkc73a1b2c0", '
                  'pod = "sbx-d4b2c0j5lhkc73a1b2d0-0", container = "sandbox"')
# stage.cri's max_partial_line_size in sandbox_logs: the kubelet's own line.
SANDBOX_LINE_CAP = 16384


class SandboxLogsTest(unittest.TestCase):
    """Agent-session sandbox pods ship from their CRI files under closed
    labels, with long lines capped and credential-looking lines dropped."""

    def test_collects_agent_sandbox_pods_only(self):
        def pod(ns, name, container, **labels):
            meta = {"__meta_kubernetes_namespace": ns, "__meta_kubernetes_pod_name": name,
                    "__meta_kubernetes_pod_container_name": container,
                    "__meta_kubernetes_pod_uid": "uid-" + name}
            meta.update({"__meta_kubernetes_pod_label_" + k: v for k, v in labels.items()})
            return meta
        session, ns = "ags-d4b2c0j5lhkc73a1b2c0", "tea-d98210cbbpdc73dcrkvg-sandbox"
        pods = [
            (pod(ns, "sbx-d4b2c0j5lhkc73a1b2d0-0", "sandbox", bex_co_agent_session=session),
             "2026-11-12T13:06:00.000000001Z stderr F driver marker: ACP agent exited (code=137)"),
            (pod(ns, "sbx-d4b2c0j5lhkc73a1b2e0-0", "sandbox"),
             "2026-11-12T12:00:00.000000001Z stdout F a tenant Render sandbox must not ship"),
            (pod("bex-system", "bex-ssh-gateway-1", "ssh-gateway", app_kubernetes_io_name="bex-ssh-gateway"),
             "2026-11-12T12:22:30.000000001Z stderr F the gateway ships with the platform pods"),
        ]
        actual, output = run_pipeline(self, "sandbox_logs", [line for _, line in pods], "sandbox",
                                      relabel=("sandbox_pods", [meta for meta, _ in pods]), expect=1)
        self.assertEqual(set(actual), {"driver marker: ACP agent exited (code=137)"},
                         f"unexpected sandbox lines:\n{output}")
        got = next(iter(actual.values()))
        self.assertEqual((got.get("service"), got.get("namespace"), got.get("pod"), got.get("container"),
                          got.get("agent_session")),
                         ("agent-sandbox", ns, "sbx-d4b2c0j5lhkc73a1b2d0-0", "sandbox", session))
        self.assertNotIn("app", got, "sandbox streams must stay outside tenant selectors")

    def test_bounds_lines_and_drops_credentials(self):
        long_line = "long-line-".ljust(20000, "x")
        safe = [
            "safe: driver turn 3 started",
            "safe: sandbox exec stream failed (sandbox=sbx-1): context deadline exceeded",
            "safe: max_tokens=4096 secret store not configured",
            "safe: disk-usage-percentage-for-volume-is-high-now",
            "safe: task-runner-abcdefghijklmnopqrstuvwxyz started",
        ]
        credentials = [
            "Authorization: Bearer abcdefghijklmnopqrstuvwxyz012345",
            "authorization: deadbeefcafe",
            "Cookie: session=abc123",
            "Set-Cookie: sid=xyz; HttpOnly",
            "export ANTHROPIC_API_KEY=sk-ant-api03-abcdefghijklmnopqrstuvwx",
            '{"token":"0123456789abcdef0123"}',
            "password = hunter2hunter2",
            "remote: https://x-access-token:ghs_abcdefghij@github.com/acme/app.git",
            "using ghp_abcdefghijklmnopqrstuvwxyz0123456789",
            "stripe sk_live_51HxABCDEFGHIJKLMNOPQRS",
            "stripe rk_live_abcdefghij1234567890",
            "maps key AIza" + "B" * 35,
            "aws AKIAABCDEFGHIJKLMNOP configured",
            "jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sig",
            "OPEN-SANDBOX-API-KEY: osk-1",
            # A whole PEM block, line by line.
            "-----BEGIN RSA PRIVATE KEY-----",
            "MIIEowIBAAKCAQEAu1SU1LfVLPHCozMxH2Mo4lgOEePzNm0tRgeLezV6ffAt0gunVTLw",
            "7mUQ4C2b8Yw0rP+Xk/1eV3pZ5Qq7aT9cLr2Hn0QwYb6xNs8EeKz1Jm4Wd3Vt",
            "Xk/1eV3pZ==",
            "-----END RSA PRIVATE KEY-----",
        ]
        lines = [*safe, *credentials,
                 f"2026-11-12T13:06:00.100000001Z stdout P {long_line[:15000]}",
                 f"2026-11-12T13:06:00.200000002Z stdout F {long_line[15000:]}"]
        actual, output = run_pipeline(self, "sandbox_logs", lines, "sandbox", SANDBOX_TARGET, cri=True)
        self.assertEqual(set(actual), {*safe, long_line[:SANDBOX_LINE_CAP]},
                         f"sandbox_logs shipped a credential or lost a line:\n{output}")
        with tempfile.TemporaryDirectory(prefix="bex-log-shipper-") as tmp:
            config, _ = render_alloy(Path(tmp))
        self.assertIn('loki.source.file "sandbox_pods"', config)
        self.assertNotIn('loki.source.kubernetes "sandbox_pods"', config)
        pipeline = re.search(r'^loki\.process "sandbox_logs" \{\n.*?^\}', config, re.M | re.S).group()
        for required in ('stage.limit {', 'by_label_name = "pod"', 'drop          = true',
                         'drop_counter_reason = "credential_like"'):
            self.assertIn(required, pipeline)
        self.assertLess(pipeline.index("stage.limit {"), pipeline.index("stage.drop {"),
                        "a flooding pod must be rate-limited before the credential match")


RENDER_SANDBOX_TARGET = 'namespace = "tea-d98210cbbpdc73dcrkvg-sandbox", sandbox = "sbx-d4b2c0j5lhkc73a1b2e0"'


class SandboxSaveLogsTest(unittest.TestCase):
    """The Jobs that save a sandbox's disk ship as platform logs (w38/m1064):
    the controller deletes each within seconds of its end, and why a save was
    slow or failed is written nowhere else."""

    def test_collects_the_snapshot_jobs_only(self):
        def pod(ns, name, container):
            return {"__meta_kubernetes_namespace": ns, "__meta_kubernetes_pod_name": name,
                    "__meta_kubernetes_pod_container_name": container, "__meta_kubernetes_pod_uid": "uid-" + name}
        pods = [
            (pod("opensandbox-snapshot", "os-1-pause-commit-0a1b2c3d-x7k2p", "commit"),
             "2026-12-24T13:06:00.000000001Z stdout F === Step 6: Push all images ==="),
            (pod("tea-d98210cbbpdc73dcrkvg-sandbox", "os-1-0", "sandbox"),
             "2026-12-24T13:06:00.000000001Z stdout F a sandbox's own output is another pipeline's"),
        ]
        actual, output = run_pipeline(self, "snapshot_job_logs", [line for _, line in pods], "platform",
                                      relabel=("snapshot_job_pods", [meta for meta, _ in pods]), expect=1)
        self.assertEqual(set(actual), {"=== Step 6: Push all images ==="}, f"unexpected lines:\n{output}")
        got = next(iter(actual.values()))
        self.assertEqual({k: got.get(k) for k in ("type", "service", "namespace", "pod", "container", "level")},
                         {"type": "platform", "service": "sandbox-save", "namespace": "opensandbox-snapshot",
                          "pod": "os-1-pause-commit-0a1b2c3d-x7k2p", "container": "commit", "level": "info"})


class RenderSandboxLogsTest(unittest.TestCase):
    """w1/m757: a Render sandbox's command output ships from its pod's CRI
    file: only the lines bex-api's exec wrapper marked (RS, then o or e),
    unmarked, under the namespace and the pod's sandbox id, never anything a
    line says."""

    def test_collects_render_sandbox_command_output_only(self):
        def pod(ns, name, container, init="false", **labels):
            meta = {"__meta_kubernetes_namespace": ns, "__meta_kubernetes_pod_name": name,
                    "__meta_kubernetes_pod_container_name": container,
                    "__meta_kubernetes_pod_container_init": init,
                    "__meta_kubernetes_pod_uid": "uid-" + name}
            meta.update({"__meta_kubernetes_pod_label_" + k: v for k, v in labels.items()})
            return meta
        ns, sbx = "tea-d98210cbbpdc73dcrkvg-sandbox", "sbx-d4b2c0j5lhkc73a1b2e0"
        stamp = "2026-12-03T12:00:00.000000001Z"
        pods = [
            (pod(ns, "os-render-1-0", "sandbox", bex_co_sandbox_id=sbx), f"{stamp} stdout F \x1eohello from a command"),
            (pod(ns, "os-render-1-0", "sandbox", bex_co_sandbox_id=sbx), f"{stamp} stdout F starting OpenSandbox Execd daemon"),
            (pod(ns, "os-render-1-0", "execd-installer", init="true", bex_co_sandbox_id=sbx), f"{stamp} stdout F \x1eoan init container"),
            (pod(ns, "os-render-1-0", "egress", bex_co_sandbox_id=sbx), f"{stamp} stdout F \x1eoa sidecar"),
            (pod(ns, "sbx-d4b2c0j5lhkc73a1b2d0-0", "sandbox", bex_co_agent_session="ags-d4b2c0j5lhkc73a1b2c0"),
             f"{stamp} stdout F \x1eoan agent session's line"),
            (pod("tea-d98210cbbpdc73dcrkvg", "web-1", "sandbox", bex_co_sandbox_id=sbx), f"{stamp} stdout F \x1eonot a sandbox namespace"),
        ]
        actual, output = run_pipeline(self, "render_sandbox_logs", [line for _, line in pods], "sandbox",
                                      relabel=("render_sandbox_pods", [meta for meta, _ in pods]), expect=1)
        self.assertEqual(set(actual), {"hello from a command"}, f"unexpected sandbox lines:\n{output}")
        got = actual["hello from a command"]
        self.assertEqual({k: v for k, v in got.items()}, {"namespace": ns, "sandbox": sbx, "type": "sandbox", "level": "info"},
                         "a Render sandbox line carries its namespace, sandbox, type and level, and no pod, container or app")

    def test_marked_lines_are_unmarked_leveled_and_never_labelled_by_their_text(self):
        stamp = "2026-12-03T12:00:00.%09dZ"
        lines = [
            f"{stamp % 1} stdout F \x1eoplain output",
            f"{stamp % 2} stderr F \x1eeerror: on stderr, still no level of its own",
            f"{stamp % 3} stdout F \x1eo" + '{"level":"error","msg":"structured"}',
            f"{stamp % 4} stdout F \x1eolevel=warn msg=logfmt",
            f"{stamp % 5} stdout F \x1eo" + '{namespace="tea-other-sandbox", sandbox="sbx-d4b2c0j5lhkc73a1b2f0"} injected',
            f"{stamp % 6} stdout F \x1eopassword = hunter2hunter2",
            f"{stamp % 7} stdout F an unmarked line OpenSandbox wrote",
            f"{stamp % 8} stdout F \x1exa line with a foreign mark",
            f"{stamp % 9} stdout F \x1e",
            f"{stamp % 10} stdout F \x1eo" + '{"level":"","msg":"an empty level"}',
            f"{stamp % 11} stdout F \x1eolevel=custom-value msg=unrecognized",
            f"{stamp % 12} stdout F \x1eo" + '{"msg":"json without a severity"}',
        ]
        actual, output = run_pipeline(self, "render_sandbox_logs", lines, "sandbox", RENDER_SANDBOX_TARGET, cri=True)
        # w4/842: a line with no severity, an empty one or one not recognized
        # reads Render's `info`, as a service line's does since w4/838.
        want = {
            "plain output": "info",
            "error: on stderr, still no level of its own": "info",
            '{"level":"error","msg":"structured"}': "error",
            "level=warn msg=logfmt": "warning",
            '{namespace="tea-other-sandbox", sandbox="sbx-d4b2c0j5lhkc73a1b2f0"} injected': "info",
            "password = hunter2hunter2": "info",
            '{"level":"","msg":"an empty level"}': "info",
            "level=custom-value msg=unrecognized": "info",
            '{"msg":"json without a severity"}': "info",
        }
        self.assertEqual(set(actual), set(want), f"render_sandbox_logs kept or lost the wrong lines:\n{output}")
        for line, level in want.items():
            labels = actual[line]
            self.assertEqual((labels.get("namespace"), labels.get("sandbox"), labels.get("level")),
                             ("tea-d98210cbbpdc73dcrkvg-sandbox", "sbx-d4b2c0j5lhkc73a1b2e0", level), line)
        with tempfile.TemporaryDirectory(prefix="bex-log-shipper-") as tmp:
            config, _ = render_alloy(Path(tmp))
        pipeline = re.search(r'^loki\.process "render_sandbox_logs" \{\n.*?^\}', config, re.M | re.S).group()
        for required in ('by_label_name       = "sandbox"', 'entry_window        = "60s"', 'entry_window_reseed = "5m"',
                         "rate                = 100", "burst               = 6000"):
            self.assertIn(required, pipeline)
        self.assertLess(pipeline.index("stage.drop {"), pipeline.index("stage.limit {"),
                        "a line that is not a command's must not spend the sandbox's cap")
        # The agent-session pipeline is untouched: still its own sandbox_logs.
        agent = re.search(r'^discovery\.relabel "sandbox_pods" \{\n.*?^\}', config, re.M | re.S).group()
        self.assertIn('regex         = ".+-sandbox;ags-.+"', agent)

    def test_each_sandbox_keeps_its_own_rolling_window_after_a_quiet_spell(self):
        """w1/226: a sandbox keeps w3/m758's rolling window, as app_logs keeps
        an instance's. AppLogLineCapTest's flood after a quiet spell, written
        as the exec wrapper copies a command's lines (all on stdout, RS then
        o, or e for a stderr line), keeps exactly the lines the rule keeps:
        6,000 in the minute after the quiet spell, where the token bucket this
        replaced kept up to twice that. OpenSandbox's own unmarked lines
        through the flood spend none of the cap, and a neighbor sandbox that
        writes in the flood's capped first minute keeps every line."""
        sbx, neighbor = "sbx-d4b2c0j5lhkc73a1b2e0", "sbx-d4b2c0j5lhkc73a1b2f0"
        framed, records, start = quiet_then_flood(sbx)
        copies, noise, partial = [], 0, False
        for i, line in enumerate(framed):
            stamp, stream, tag, text = line.split(" ", 3)
            if i % 100 == 99 and not partial:
                copies.append(f"{stamp} stdout F starting OpenSandbox Execd daemon")
                noise += 1
            # A split line's rest carries no mark of its own.
            mark = "" if partial else "\x1ee" if stream == "stderr" else "\x1eo"
            copies.append(f"{stamp} stdout {tag} {mark}{text}")
            partial = tag == "P"
        # The neighbor writes after the flood has spent its first minute.
        neighbor_from = start + 40 * 10**9
        quiet = [f"neighbor line {i}" for i in range(60)]
        quiet_framed = [f"{cri_stamp(neighbor_from + i * 250_000_000)} stdout F \x1eo{text}"
                        for i, text in enumerate(quiet)]
        cap = AppLogLineCapTest
        window = duration_ns(cap.WINDOW)
        want = line_cap(records, cap.LIMIT, window, duration_ns(cap.RESEED))
        stamps = {text: stamp_ns(stamp) for _, stamp, text in records}
        self.assertEqual(sum(start <= stamps[text] < start + window for text in want), cap.LIMIT)
        self.assertLess(max(stamps[text] for text in want if stamps[text] < start + window), neighbor_from)
        ns = 'namespace = "tea-d98210cbbpdc73dcrkvg-sandbox"'
        kept, metrics, output = replay_cap(self, "render_sandbox_logs", "sandbox", "sandbox", {
            sbx: (ns, copies), neighbor: (ns, quiet_framed),
        }, len(records) + len(quiet))
        dropped, by_sandbox = cap_drops(metrics, "render_sandbox_logs", "sandbox")
        self.assertEqual(len(kept[sbx]) + dropped, len(records), f"the flood was not fully read:\n{output[-4000:]}")
        self.assertEqual(kept[sbx], want, f"render_sandbox_logs kept {len(kept[sbx])} flood lines, "
                         f"{len(set(kept[sbx]) - set(want))} of them not the {len(want)} the rule keeps")
        self.assertEqual(by_sandbox, {sbx: dropped}, "drops must be counted under the flooding sandbox alone")
        self.assertEqual(kept[neighbor], quiet, "the neighbor sandbox lost lines")
        not_output = sum(value for labels, value in metric_samples(metrics, "loki_process_dropped_lines_total").items()
                         if ("reason", "not_command_output") in labels)
        self.assertEqual(not_output, noise, "OpenSandbox's own lines must be dropped before the cap")


def metric_samples(response, name):
    """{frozenset(labels): value} of one metric in a Prometheus text scrape."""
    return {frozenset(re.findall(r'(\w+)="([^"\\]*)"', labels)): float(value)
            for labels, value in re.findall(r'^%s\{([^}]*)\} (\S+)$' % re.escape(name), response, re.M)}


# w3/m758: one instance's line cap, shared with the patched stage.limit's own
# test in the image build and with bex-api's tail (lego/backend/internal/logs,
# linecap_test.go): stamped lines in file order and whether each is kept.
LINECAP_TABLE = json.loads((ROOT / "lego/backend/internal/logs/testdata/linewindow-shared.json").read_text())


def stamp_ns(stamp):
    """Nanoseconds since the epoch of an RFC 3339 UTC stamp, exactly."""
    whole, _, fraction = stamp.rstrip("Z").partition(".")
    seconds = int(datetime.strptime(whole, "%Y-%m-%dT%H:%M:%S").replace(tzinfo=timezone.utc).timestamp())
    return seconds * 10**9 + int(fraction.ljust(9, "0")[:9])


def duration_ns(text):
    """Nanoseconds of a whole-second or whole-minute duration such as "60s"."""
    return int(text[:-1]) * {"s": 1, "m": 60}[text[-1]] * 10**9


def line_cap(lines, limit, window, reseed):
    """The lines one window per pod keeps, by the rule linecap.go and the
    carried limit-entry-timestamp.patch run. A line is kept while fewer than
    limit of its pod's lines were kept in the window before it, by the lines'
    own stamps. At every reseed boundary on a grid fixed to the Unix epoch the
    window is replaced by the stamps of the last limit lines the pod wrote in
    the window before the boundary, kept or not. A line stamped behind the one
    before it is counted at that line's stamp. lines are (pod, stamp, text) in
    file order; window and reseed are nanoseconds."""
    windows, kept = {}, []
    for pod, stamp, text in lines:
        at = stamp_ns(stamp)
        w = windows.get(pod)
        if w is None:
            w = windows[pod] = {"kept": deque(), "seed": deque(maxlen=limit), "last": at, "next": at - at % reseed + reseed}
        at = w["last"] = max(at, w["last"])
        if at >= w["next"]:
            w["kept"], w["seed"], w["next"] = deque(w["seed"]), deque(maxlen=limit), at - at % reseed + reseed
        if at >= w["next"] - window:
            w["seed"].append(at)
        while w["kept"] and w["kept"][0] <= at - window:
            w["kept"].popleft()
        if len(w["kept"]) < limit:
            w["kept"].append(at)
            kept.append(text)
    return kept


def cri_stamp(ns):
    seconds, fraction = divmod(ns, 10**9)
    return datetime.fromtimestamp(seconds, timezone.utc).strftime("%Y-%m-%dT%H:%M:%S") + f".{fraction:09d}Z"


def quiet_then_flood(key):
    """A flood that follows a quiet spell and crosses a re-seed boundary,
    framed as the kubelet's CRI file: one line, then three and a half
    minutes of the w8/341 replay's flood from 04:33:30.7 (20-line bursts
    every 105.3 ms, about 190 lines a second), so the boundary at
    04:35:00 falls 90 seconds into it. A stderr line is written after
    every 50th burst but stamped 3 ms before it, and one line is split
    into two chunks 10 ms apart, stamped with its first. Returns the
    file's lines, the (key, stamp, text) records Alloy reassembles from
    them, and the flood's first stamp."""
    start = stamp_ns("2026-11-20T04:33:30.703700000Z")
    at = cri_stamp(start - 150 * 10**9)
    framed, records = [f"{at} stdout F booted"], [(key, at, "booted")]
    for k in range(1995):
        base = start + k * 105_300_000
        for j in range(20):
            at = cri_stamp(base + j * 23_700)
            text = f"flood seq={k * 20 + j}"
            if k == 600 and j == 5:
                rest = cri_stamp(base + j * 23_700 + 10_000_000)
                framed += [f"{at} stdout P {text} split-", f"{rest} stdout F rest"]
                text += " split-rest"
            else:
                framed.append(f"{at} stdout F {text}")
            records.append((key, at, text))
        if k % 50 == 49:
            at = cri_stamp(base - 3_000_000)
            framed.append(f"{at} stderr F flood stderr {k}")
            records.append((key, at, f"flood stderr {k}"))
    return framed, records, start


def cap_drops(metrics, pipeline_name, label_name):
    """The lines one pipeline's stage.limit dropped, in all and per value of
    the label it counts by, from a metrics scrape."""
    dropped = sum(value for labels, value in metric_samples(metrics, "loki_process_dropped_lines_total").items()
                  if ("reason", "ratelimit_drop_stage") in labels
                  and ("component_id", f"loki.process.{pipeline_name}") in labels)
    by_value = {dict(labels)["label_value"]: value for labels, value in
                metric_samples(metrics, "loki_process_dropped_lines_by_label_total").items()
                if ("label_name", label_name) in labels}
    return dropped, by_value


def replay_cap(test, pipeline_name, label_name, receiver_type, files, total):
    """Replay CRI files through one production pipeline, every stage of it
    between the files and an echo sink, in the chart's Alloy image. files
    maps each target's label_name value to (its other target labels, its
    framed lines). Returns once the pipeline has kept or rate-limited `total`
    lines: the lines kept per value, the last metrics scrape and Alloy's
    output."""
    with tempfile.TemporaryDirectory(prefix="bex-log-cap-") as directory:
        tmp = Path(directory)
        config, image = render_alloy(tmp)
        pipeline = re.search(r'^loki\.process "%s" \{\n.*?^\}' % pipeline_name, config, re.M | re.S).group()
        pipeline = pipeline.replace("loki.write.default.receiver", "loki.echo.test.receiver")
        targets = "".join(f'    {{__path__ = "/tmp/{value}.log", {label_name} = "{value}", {labels}}},\n'
                          for value, (labels, _) in files.items())
        (tmp / "config.alloy").write_text('''logging { format = "json" }
loki.echo "test" {}
loki.source.file "test" {
  targets = [
%s  ]
  forward_to = [loki.process.%s.receiver]
}
''' % (targets, pipeline_name) + pipeline)
        for value, (_, lines) in files.items():
            (tmp / f"{value}.log").write_text("\n".join(lines) + "\n")
        name = "bex-log-cap-" + uuid.uuid4().hex[:12]
        run("docker", "create", "--name", name, "--network", "none", image,
            "run", "--storage.path=/tmp/alloy", "/tmp/config.alloy")
        try:
            for filename in ["config.alloy", *(f"{value}.log" for value in files)]:
                run("docker", "cp", str(tmp / filename), f"{name}:/tmp/{filename}")
            run("docker", "start", name)
            started = time.monotonic()
            kept, metrics, output = {}, "", ""
            while time.monotonic() < started + 120:
                output = run("docker", "logs", name, stderr=subprocess.STDOUT)
                kept = {value: [] for value in files}
                for line in output.splitlines():
                    try:
                        entry = json.loads(line)
                    except json.JSONDecodeError:
                        continue
                    if (entry.get("receiver") or entry.get("component_id")) == "loki.echo.test":
                        labels = dict(re.findall(r'(\w+)="([^"\\]*)"', entry["labels"]))
                        test.assertEqual(labels.get("type"), receiver_type)
                        kept[labels[label_name]].append(entry["entry"])
                try:
                    metrics = scrape_metrics(test, name)
                except subprocess.CalledProcessError:
                    time.sleep(1)  # the HTTP server is not listening yet
                    continue
                if sum(map(len, kept.values())) + cap_drops(metrics, pipeline_name, label_name)[0] >= total:
                    break
                test.assertEqual(run("docker", "inspect", "-f", "{{.State.Running}}", name), "true", output)
                time.sleep(1)
        finally:
            run("docker", "rm", "-f", name)
    return kept, metrics, output


class AppLogLineCapTest(unittest.TestCase):
    """w3/m506, w3/m758: Render keeps at most 6,000 application lines in any
    rolling 60-second window for each running instance and drops the rest
    (render.com/docs/logging). app_logs keeps that window per pod and counts
    each line at its own CRI timestamp (w8/m525), so it keeps the lines
    bex-api's live tail keeps however late Alloy reads them: its excess is
    counted under its own pod, and a neighbor on the node loses nothing."""

    LIMIT, WINDOW, RESEED, QUIET = 6000, "60s", "5m", 60

    def test_the_rule_keeps_the_shared_tables_lines(self):
        lines = [(row["pod"], row["ts"], f'{row["pod"]} {i}') for i, row in enumerate(LINECAP_TABLE["lines"])]
        want = [text for (_, _, text), row in zip(lines, LINECAP_TABLE["lines"]) if row["admit"]]
        kept = line_cap(lines, LINECAP_TABLE["limit"], duration_ns(LINECAP_TABLE["window"]), duration_ns(LINECAP_TABLE["reseed"]))
        self.assertEqual(kept, want)

    def test_a_flooding_pod_keeps_the_lines_the_tail_keeps_and_its_neighbor_every_line(self):
        framed, records, start = quiet_then_flood("web-flood")
        window = duration_ns(self.WINDOW)
        want = line_cap(records, self.LIMIT, window, duration_ns(self.RESEED))
        # The file is written before Alloy starts, so it hands the whole flood
        # over in a few batches: a limiter that counts by the wall clock keeps
        # one burst of it and little more, the window of the lines' own stamps
        # keeps the cap in each of the flood's minutes. The first minute after
        # the quiet spell keeps exactly the cap, where the token bucket this
        # replaced kept twice that, and no rolling 60 seconds holds more.
        stamps = {text: stamp_ns(stamp) for _, stamp, text in records}
        self.assertGreater(len(want), 3 * self.LIMIT)
        self.assertEqual(sum(start <= stamps[text] < start + window for text in want), self.LIMIT)
        kept_at, oldest, most = [stamps[text] for text in want], 0, 0
        for newest, at in enumerate(kept_at):
            # A late stderr line is kept at its neighbors' time, 3 ms after
            # its own stamp, so the stamps are in order to within that.
            while kept_at[oldest] <= at - window:
                oldest += 1
            most = max(most, newest - oldest + 1)
        self.assertEqual(most, self.LIMIT)
        # The window is not a plain sliding one: the boundary 90 seconds into
        # the flood re-seeds it, and a window that is never re-seeded keeps
        # other lines from there on.
        self.assertNotEqual(want, line_cap(records, self.LIMIT, window, 10**30))
        quiet = [f"quiet line {i}" for i in range(self.QUIET)]
        kept, metrics, output = replay_cap(self, "app_logs", "pod", "app", {
            "web-flood": ('namespace = "tenant", app = "web", container = "app"', framed),
            "api-quiet": ('namespace = "tenant", app = "api", container = "app"', cri_frame(quiet)),
        }, len(records) + self.QUIET)
        dropped, by_pod = cap_drops(metrics, "app_logs", "pod")
        self.assertEqual(len(kept["web-flood"]) + dropped, len(records), f"the flood was not fully read:\n{output[-4000:]}")
        missing, extra = set(want) - set(kept["web-flood"]), set(kept["web-flood"]) - set(want)
        self.assertEqual(kept["web-flood"], want,
                         f"app_logs kept {len(kept['web-flood'])} flood lines, {len(extra)} of them not the "
                         f"{len(want)} the tail keeps ({len(missing)} of those missing)")
        self.assertEqual(by_pod, {"web-flood": dropped}, "drops must be counted under the flooding pod alone")
        self.assertEqual(kept["api-quiet"], quiet, "the neighbor lost lines")

    def test_the_cap_precedes_the_severity_parse(self):
        with tempfile.TemporaryDirectory(prefix="bex-log-cap-") as tmp:
            config, _ = render_alloy(Path(tmp))
        pipeline = re.search(r'^loki\.process "app_logs" \{\n.*?^\}', config, re.M | re.S).group()
        limit = re.search(r'stage\.limit \{\n(.*?)\n\s*\}', pipeline, re.S)
        self.assertIsNotNone(limit, "app_logs lost Render's per-instance cap")
        self.assertEqual(dict(re.findall(r'(\w+)\s*=\s*(\S+)', limit.group(1))),
                         {"rate": str(self.LIMIT * 10**9 // duration_ns(self.WINDOW)), "burst": str(self.LIMIT),
                          "by_label_name": '"pod"', "max_distinct_labels": "10000", "drop": "true",
                          "entry_window": f'"{self.WINDOW}"', "entry_window_reseed": f'"{self.RESEED}"'})
        self.assertLess(pipeline.index("stage.limit {"), pipeline.index("stage.json {"))
        # Request lines and datastore logs are platform-generated: uncapped.
        for uncapped in ("request_logs", "database_logs", "keyvalue_logs", "build_logs"):
            block = re.search(r'^loki\.process "%s" \{\n.*?^\}' % uncapped, config, re.M | re.S).group()
            self.assertNotIn("stage.limit", block, uncapped)
        # Agent sandboxes keep upstream's wall-clock limiter: the window is
        # opt-in, for the cap the tail shares.
        sandbox = re.search(r'^loki\.process "sandbox_logs" \{\n.*?^\}', config, re.M | re.S).group()
        self.assertIn("stage.limit {", sandbox)
        self.assertNotIn("entry_window", sandbox)


class ShipperCPUTest(unittest.TestCase):
    """w6/508: how soon a burst can be read back is the CPU the shipper may
    use over what a line costs it. At 200m, with a Go thread for every core of
    the node, 6,000 lines took over 10 s on production."""

    def test_alloy_runs_one_thread_with_half_a_core(self):
        with tempfile.TemporaryDirectory(prefix="bex-log-shipper-") as tmp:
            rendered = render_chart(Path(tmp), "alloy", "log-shipper.yaml", "log-shipper")
            alloy = json.loads(run("yq", "-o=json", 'select(.kind == "DaemonSet") | .spec.template.spec.containers[] | select(.name == "alloy")',
                                   str(rendered)))
        env = {e["name"]: e.get("value") for e in alloy["env"]}
        self.assertEqual(env.get("GOMAXPROCS"), "1", "without it a line costs twice the CPU (log-shipper.yaml, CPU)")
        self.assertEqual(alloy["resources"], {"requests": {"cpu": "25m", "memory": "128Mi"},
                                              "limits": {"cpu": "500m", "memory": "256Mi"}})


class ZotGCMetricsTest(unittest.TestCase):
    def test_fresh_failure_replay_reload_and_idle_expiry(self):
        heartbeat = "bex_zot_log_last_observed_timestamp_seconds"
        failure = "bex_zot_gc_failure_last_observed_timestamp_seconds"
        completed = "bex_zot_gc_completed_last_observed_timestamp_seconds"
        # The line Zot logs for each repository a sweep has finished.
        finished = {"level": "info", "module": "gc",
                    "message": "gc successfully completed for /var/lib/registry/fixture/repository"}
        signature = {"level": "error", "module": "gc", "message": "failed to get repoMeta",
                     "error": "repo metadata not found for given repo name",
                     "repository": "fixture/repository"}
        with tempfile.TemporaryDirectory(prefix="bex-zot-metrics-") as directory:
            tmp = Path(directory)
            config, image = render_alloy(tmp)
            platform = re.search(r'^loki\.process "platform_logs" \{\n.*?^\}', config, re.M | re.S).group()
            metrics = re.search(r'^loki\.process "zot_gc_metrics" \{\n.*?^\}', config, re.M | re.S).group()
            fanout = fan_out(config, "platform_pods", "platform_logs", "zot_gc_metrics")
            self.assertEqual(metrics.count('max_idle_duration = "5m"'), 3)
            # Shorten only idle expiry in the isolated fixture. The same locked
            # binary's expiry/reload behavior runs without a five-minute CI wait.
            metrics = metrics.replace('max_idle_duration = "5m"', 'max_idle_duration = "5s"')
            # Echo sinks expose completion of each branch, so negative assertions
            # don't race queued entries; production metrics forward to no sink.
            metrics = metrics.replace('forward_to = []', 'forward_to = [loki.echo.metrics_done.receiver]')
            platform = platform.replace('loki.write.default.receiver', 'loki.echo.test.receiver')
            fixture = '''logging { format = "json" }
loki.echo "test" {}
loki.echo "metrics_done" {}
loki.source.file "test" {
  targets = [
    {__path__ = "/tmp/zot.log", service = "zot", namespace = "bex-registry", pod = "zot-0", container = "zot", repository = "fixture/repository"},
    {__path__ = "/tmp/other.log", service = "bex-api", namespace = "bex-system", pod = "api-0", container = "api"},
  ]
  forward_to = [loki.process.fixture_clock.receiver]
}
''' + FIXTURE_CLOCK % fanout
            fixture += platform + "\n" + metrics + "\n"
            (tmp / "config.alloy").write_text(fixture)
            # The test appends to these inside the container. docker cp keeps the
            # host owner and mode, and under a rootless daemon that owner is not
            # mapped, so container root gets only the "other" bits: a 0644 fixture
            # failed "cannot create /tmp/zot.log: Permission denied" on those
            # runners (w1/m174). World-writable works under either daemon.
            for filename in ["zot.log", "other.log"]:
                (tmp / filename).write_text("")
                (tmp / filename).chmod(0o666)
            name = "bex-zot-metrics-" + uuid.uuid4().hex[:12]
            run("docker", "create", "--name", name, "--network", "none", image,
                "run", "--storage.path=/tmp/alloy", "/tmp/config.alloy")
            try:
                for filename in ["config.alloy", "zot.log", "other.log"]:
                    run("docker", "cp", str(tmp / filename), f"{name}:/tmp/{filename}")
                run("docker", "start", name)
                # docker cp can keep the host file owner. In the sticky /tmp, Linux
                # fs.protected_regular (on by default on Ubuntu hosts, GitHub-hosted
                # runners included) then refuses the O_CREAT open of `cat >>` even
                # for root, whatever the mode. Owned by /tmp's owner, it is allowed.
                run("docker", "exec", "-u", "0", name, "chown", "0:0", "/tmp/zot.log", "/tmp/other.log")

                def scrape():
                    response = scrape_metrics(self, name)
                    samples = {}
                    for metric_name, labels, value in re.findall(r'^(bex_zot_\w+)\{([^}]+)\} ([^\s]+)$', response, re.M):
                        label_set = dict(re.findall(r'(\w+)="([^"\\]*)"', labels))
                        self.assertLessEqual(set(label_set), {"service", "component_id", "component_path"})
                        self.assertEqual(label_set.get("service"), "zot")
                        self.assertNotIn(metric_name, samples, "unbounded labels split a metric")
                        samples[metric_name] = float(value)
                    return samples

                def emit(fields, age=0, other=False):
                    stamp = datetime.fromtimestamp(time.time() - age, timezone.utc).isoformat()
                    entry = json.dumps(dict(fields, fixture_time=stamp, fixture_id=uuid.uuid4().hex))
                    filename = "other.log" if other else "zot.log"
                    run("docker", "exec", "-i", name, "sh", "-c", f"cat >> /tmp/{filename}", input=entry + "\n")
                    wanted = {"loki.echo.test"}
                    if not other and age < 300:
                        wanted.add("loki.echo.metrics_done")
                    deadline = time.monotonic() + 20
                    while time.monotonic() < deadline:
                        output = run("docker", "logs", name, stderr=subprocess.STDOUT)
                        for line in output.splitlines():
                            try:
                                record = json.loads(line)
                            except json.JSONDecodeError:
                                continue
                            receiver = record.get("receiver") or record.get("component_id")
                            if receiver in wanted and record.get("entry") == entry:
                                if receiver == "loki.echo.test":
                                    labels = dict(re.findall(r'(\w+)="([^"\\]*)"', record["labels"]))
                                    self.assertEqual(labels["type"], "platform")
                                    self.assertEqual(labels["service"], "bex-api" if other else "zot")
                                    self.assertEqual(labels["pod"], "api-0" if other else "zot-0")
                                    self.assertEqual(labels["namespace"], "bex-system" if other else "bex-registry")
                                    self.assertEqual(labels["container"], "api" if other else "zot")
                                    self.assertEqual(labels["level"], fields.get("level", "unknown"))
                                wanted.discard(receiver)
                        if not wanted:
                            return
                        self.assertEqual(run("docker", "inspect", "-f", "{{.State.Running}}", name), "true", output)
                        time.sleep(0.1)
                    self.fail(f"Alloy did not finish branches {wanted}:\n{output}")

                healthy = {"level": "info", "module": "gc", "message": "garbage collected blobs", "count": 0}
                emit(signature, age=3600)  # Retained by Loki, excluded from metrics.
                emit(signature, other=True)
                emit(healthy)  # Queue barrier also proves the heartbeat pipeline works.
                self.assertEqual(set(scrape()), {heartbeat})
                # Quoted error text, another module, another level, and a
                # different failure are all outside this one known GC defect.
                for control in [dict(healthy, request=json.dumps(signature)),
                                dict(signature, level="info"), dict(signature, module="http"),
                                dict(signature, message="some other failure"),
                                dict(signature, error="permission denied")]:
                    emit(control)
                    self.assertNotIn(failure, scrape())

                before = int(time.time())
                emit(signature)
                observed = scrape()
                self.assertEqual(set(observed), {heartbeat, failure})
                self.assertGreaterEqual(observed[failure], before)
                self.assertLessEqual(observed[failure], time.time())
                emit(signature, age=3600)
                emit(healthy)
                self.assertEqual(scrape()[failure], observed[failure], "old replay refreshed the failure")
                emit(signature, age=120)
                self.assertGreaterEqual(scrape()[failure], observed[failure])

                # A finished GC is its own gauge. A GC that failed, one only
                # begun, another service's line and a replay are not one.
                begun = dict(finished, message="executing gc of orphaned blobs for /var/lib/registry/fixture/repository")
                failed = dict(finished, message="gc unsuccessfully completed for /var/lib/registry/fixture/repository")
                for control in [begun, failed, dict(finished, module="http"), {"level": "info", "module": "gc"}]:
                    emit(control)
                emit(finished, other=True)
                emit(finished, age=3600)
                emit(healthy)
                self.assertNotIn(completed, scrape())
                before = int(time.time())
                emit(finished)
                observed = scrape()
                self.assertEqual(set(observed), {heartbeat, failure, completed})
                self.assertGreaterEqual(observed[completed], before)

                # A real component update resets custom gauges. Fresh entries
                # recreate the first sample; no synthetic initial zero exists.
                changed = fixture.replace('Last fresh Zot log observed by this collector.',
                                          'Last fresh Zot log observed by this collector after reload.')
                (tmp / "config.alloy").write_text(changed)
                run("docker", "cp", str(tmp / "config.alloy"), f"{name}:/tmp/config.alloy")
                run("docker", "kill", "--signal=HUP", name)
                deadline = time.monotonic() + 10
                while time.monotonic() < deadline and scrape():
                    time.sleep(0.1)
                self.assertEqual(scrape(), {}, "component reload retained its custom metrics")
                emit(healthy)
                self.assertEqual(set(scrape()), {heartbeat})
                emit(signature)
                last = scrape()[failure]

                # The pinned collector exports once before pruning idle metrics.
                # A resumed scrape therefore sees the OLD timestamp, never now.
                expiry = time.monotonic() + 7
                while time.monotonic() < expiry:
                    time.sleep(min(0.2, expiry - time.monotonic()))
                self.assertEqual(scrape()[failure], last)
                self.assertEqual(scrape(), {})
            finally:
                run("docker", "rm", "-f", name)


def fan_out(config, source, *receivers):
    """The source's own forward_to, less the branches the fixture leaves out."""
    block = re.search(r'^loki\.source\.kubernetes "%s" \{\n.*?^\}' % source, config, re.M | re.S).group()
    own = re.findall(r"loki\.process\.(\w+)\.receiver", re.search(r"forward_to\s*=\s*\[(.*?)\]", block, re.S).group(1))
    missing = set(receivers) - set(own)
    assert not missing, f"{source} does not feed {missing}"
    return "forward_to = [%s]" % ", ".join(f"loki.process.{name}.receiver" for name in own if name in receivers)


def replay_branch(test, source, pipeline_name, branch_name, files, barrier, ships=0):
    """Feed files, each a (target labels, lines) pair, through the source's own
    fan-out until both branches have passed the barrier line and at least
    `ships` lines have shipped; return the collector's metrics and the entries
    the shipping pipeline sent."""
    with tempfile.TemporaryDirectory(prefix="bex-log-branch-") as directory:
        tmp = Path(directory)
        config, image = render_alloy(tmp)

        def process(name):
            return re.search(r'^loki\.process "%s" \{\n.*?^\}' % name, config, re.M | re.S).group()

        shipping = process(pipeline_name).replace("loki.write.default.receiver", "loki.echo.test.receiver")
        branch = process(branch_name).replace("forward_to = []", "forward_to = [loki.echo.metrics_done.receiver]")
        targets = ", ".join('{__path__ = "/tmp/lines%d.log", %s}' % (i, labels) for i, (labels, _) in enumerate(files))
        (tmp / "config.alloy").write_text('''logging { format = "json" }
loki.echo "test" {}
loki.echo "metrics_done" {}
loki.source.file "test" {
  targets = [''' + targets + ''']
  forward_to = [loki.process.fixture_clock.receiver]
}
''' + FIXTURE_CLOCK % fan_out(config, source, pipeline_name, branch_name) + shipping + "\n" + branch + "\n")
        for i, (_, lines) in enumerate(files):
            (tmp / f"lines{i}.log").write_text("\n".join(lines) + "\n")
        name = "bex-log-branch-" + uuid.uuid4().hex[:12]
        run("docker", "create", "--name", name, "--network", "none", image,
            "run", "--storage.path=/tmp/alloy", "/tmp/config.alloy")
        try:
            for path in tmp.glob("lines*.log"):
                run("docker", "cp", str(path), f"{name}:/tmp/{path.name}")
            run("docker", "cp", str(tmp / "config.alloy"), f"{name}:/tmp/config.alloy")
            run("docker", "start", name)
            deadline = time.monotonic() + 90
            output = ""
            while time.monotonic() < deadline:
                output = run("docker", "logs", name, stderr=subprocess.STDOUT)
                entries = {"loki.echo.test": [], "loki.echo.metrics_done": []}
                for line in output.splitlines():
                    try:
                        record = json.loads(line)
                    except json.JSONDecodeError:
                        continue
                    receiver = record.get("receiver") or record.get("component_id")
                    if receiver in entries and "entry" in record:
                        entries[receiver].append(record["entry"])
                shipped = entries["loki.echo.test"]
                if all(barrier in seen for seen in entries.values()) and len(shipped) >= ships:
                    return scrape_metrics(test, name), shipped
                test.assertEqual(run("docker", "inspect", "-f", "{{.State.Running}}", name), "true", output)
                time.sleep(0.25)
            test.fail(f"Alloy did not finish both branches:\n{output}")
        finally:
            run("docker", "rm", "-f", name)


class DashboardAssetMetricsTest(unittest.TestCase):
    def test_counts_only_fresh_script_and_stylesheet_misses(self):
        def request(path, status=404, host="dashboard.bex.co", age=0, **fields):
            stamp = datetime.fromtimestamp(time.time() - age, timezone.utc).isoformat()
            return json.dumps(dict({"RequestMethod": "GET", "RequestHost": host, "RequestPath": path,
                                    "DownstreamStatus": status, "fixture_time": stamp}, **fields))

        ignored = [
            request("/_assets/index-Ab12.js.map"),
            request("/_assets/style-Ab12.css.map"),
            request("/_assets/index-Ab12.js", status=200),
            request("/_assets/index-Ab12.js", status=503),
            request("/_assets/font-Ab12.woff2"),
            request("/_assets/index-Ab12.jsx"),
            request("/favicon.js"),
            request("/login?next=/_assets/index-Ab12.js"),
            request("/_assets/index-Ab12.js", host="docs.bex.co"),
            request("/_assets/index-Ab12.js", host="web.onbex.co", **{"request_User-Agent": "dashboard.bex.co"}),
            request("/_assets/index-Ab12.js", host="dashboard-bex.co"),
        ]
        replayed = request("/_assets/replayed.js", age=3600)
        paths = ["/_assets/index-Ab12.js", "/_assets/style-Ab12.css", "/_assets/chunks/route-Ab12.js",
                 "/_assets/late.css", "/_assets/style-Ab12.css", "/_assets/style-Ab12.css?v=2"]
        counted = [request(path, age=120 if "late" in path else 0) for path in paths]
        by_file = Counter(hashlib.sha256(path.split("?")[0].encode()).hexdigest()[:2] for path in paths)
        self.assertEqual(sorted(by_file.values()), [1, 1, 1, 3], "the fixture's files must not share a hash")
        barrier = request("/" + uuid.uuid4().hex, status=200)
        # Two runs: the first proves the series exists, at 0, before any miss.
        for lines, want in [([*ignored, replayed], 0), ([*ignored, replayed, *counted], len(counted))]:
            with self.subTest(want=want):
                metrics, shipped = replay_branch(self, "traefik", "request_logs", "dashboard_asset_metrics",
                                                 [('job = "traefik"', [*lines, barrier])], barrier)
                samples = re.findall(r'^bex_dashboard_asset_misses_total\{([^}]*)\} (\S+)$', metrics, re.M)
                self.assertEqual(len(samples), 1, f"one series, whatever the paths:\n{samples}")
                labels = dict(re.findall(r'(\w+)="([^"\\]*)"', samples[0][0]))
                self.assertEqual(labels, {"service": "dashboard", "component_path": "/",
                                          "component_id": "loki.process.dashboard_asset_metrics"})
                self.assertEqual(float(samples[0][1]), want)
                # By file, only a miss makes a series, so a request that is
                # served cannot add one, and the asset's query is not part of it.
                files = {}
                for series, value in re.findall(r'^bex_dashboard_asset_file_misses_total\{([^}]*)\} (\S+)$', metrics, re.M):
                    labels = dict(re.findall(r'(\w+)="([^"\\]*)"', series))
                    files[labels.pop("file_hash")] = float(value)
                    self.assertEqual(labels, {"service": "dashboard", "component_path": "/",
                                              "component_id": "loki.process.dashboard_asset_metrics"})
                self.assertEqual(files, by_file if want else {})
                self.assertIn(replayed, shipped, "the metrics branch must not take a line from Loki")


def pod_line(msg, age=0, **fields):
    """A line of the dashboard's pod: no space after a separator."""
    stamp = datetime.fromtimestamp(time.time() - age, timezone.utc).isoformat()
    return json.dumps(dict({"level": "warn", "msg": msg, "fixture_time": stamp}, **fields), separators=(",", ":"))


class DashboardReportMetricsTest(unittest.TestCase):
    def counted(self, branch, metric, ours, ignored, barrier):
        """What the branch counts, by its own labels, of the dashboard's lines;
        the barrier is a line it counts, or the branch would drop it."""
        mine = [*ignored, *ours, barrier]
        metrics, shipped = replay_branch(
            self, "platform_pods", "platform_logs", branch,
            [('service = "dashboard", namespace = "dashboard"', mine),
             ('service = "bex-api", namespace = "bex-system"', ours)], barrier, ships=len(mine) + len(ours))
        self.assertEqual(Counter(shipped), Counter([*mine, *ours]), "the branch must not take a line from Loki")
        counts = {}
        for series, value in re.findall(r'^%s\{([^}]*)\} (\S+)$' % metric, metrics, re.M):
            labels = dict(re.findall(r'(\w+)="([^"\\]*)"', series))
            fixed = {name: labels.pop(name, None) for name in ("service", "component_path", "component_id")}
            self.assertEqual(fixed, {"service": "dashboard", "component_path": "/", "component_id": f"loki.process.{branch}"})
            counts[tuple(sorted(labels.items()))] = float(value)
        return counts

    def test_policy_refusals_of_the_dashboards_own(self):
        ours = [
            pod_line("csp_refused connect-src https://api.test in index-1a2b3c4d.js:1:234", path="/services/$serviceId"),
            pod_line("csp_refused connect-src https://api.test in https://js.stripe.com"),
            pod_line("csp_refused script-src-elem https://dashboard.bex.co in document", age=120),
        ]
        ignored = [
            pod_line("csp_refused script-src-elem inline"),
            pod_line("csp_refused connect-src https://px.wpk.quark.cn", path="/"),
            pod_line("csp_refused reports over the limit dropped: 4"),
            pod_line("client_error route TypeError in openDeploy at main.jsbundle:1:2 on ios 0.3.1"),
            pod_line("apollo_ssr Services: csp_refused connect-src https://api.test in document"),
            pod_line("csp_refused connect-src https://api.test in replayed.js:1:1", age=3600),
        ]
        barrier = pod_line(f"csp_refused connect-src https://{uuid.uuid4().hex}.test in document")
        self.assertEqual(self.counted("dashboard_policy_metrics", "bex_dashboard_policy_refusals_total",
                                      ours, ignored, barrier), {(): 4})

    def test_client_errors_by_kind_and_platform(self):
        ours = [
            pod_line("client_error route TypeError at logs-1a2b3c4d.js:1:234", path="/services/$serviceId/logs"),
            pod_line("client_error script React418text at vendor-react-1a2b3c4d.js:8:1", path="/"),
            pod_line("client_error script NonError", path="/", age=120),
            pod_line("client_error chunk TypeError", path="/auth/login"),
            pod_line("client_error route TypeError in openDeploy at main.jsbundle:1:2 on ios 0.3.1", path="/activity"),
            pod_line("client_error script RangeError in on at index.android.bundle:1:2 on android", path="/activity"),
        ]
        ignored = [
            pod_line("client_error reports over the limit dropped: 4"),
            pod_line("csp_refused script-src-elem inline"),
            pod_line("apollo_ssr Services: client_error route TypeError"),
            pod_line("client_error route TypeError at replayed.js:1:1", age=3600),
        ]
        barrier = pod_line(f"client_error script E{uuid.uuid4().hex}", path="/")
        self.assertEqual(self.counted("dashboard_client_error_metrics", "bex_dashboard_client_errors_total",
                                      ours, ignored, barrier),
                         {(("kind", kind), ("platform", platform)): count for kind, platform, count in [
                             ("route", "dashboard", 1), ("script", "dashboard", 3), ("chunk", "dashboard", 1),
                             ("route", "ios", 1), ("script", "android", 1)]})


DEV_VALUES = "scripts/dev-env/values/log-shipper.values.yaml"


def river_code(config, header):
    """The top-level River block named header, its comment and blank lines left out."""
    block = re.search(r'^%s \{\n.*?^\}' % re.escape(header), config, re.M | re.S)
    if block is None:
        return None
    return "\n".join(line for line in block.group().splitlines() if line.strip() and not line.lstrip().startswith("//"))


class DevShipperTest(unittest.TestCase):
    """w22/146: the shipper every dev-N shares runs production's request
    pipeline and app severity stages, so scripts/logs-verify.sh on a dev-N
    proves what production runs. Compared as written, before Helm's tpl pass,
    so the escaping is compared too; the tests above exercise production's."""

    @classmethod
    def setUpClass(cls):
        cls.prod = run("yq", "-r", ".spec.source.helm.values | from_yaml | .alloy.configMap.content",
                       "deploy/gitops/base/log-shipper.yaml")
        cls.dev = run("yq", "-r", ".alloy.configMap.content", DEV_VALUES)

    def test_the_request_pipeline_is_productions(self):
        for header in ('discovery.relabel "traefik"', 'loki.process "request_logs"'):
            prod = river_code(self.prod, header)
            self.assertIsNotNone(prod, f"production's shipper has no {header}")
            self.assertEqual(river_code(self.dev, header), prod,
                             f"{DEV_VALUES} must run production's {header}: copy it over")
        self.assertRegex(river_code(self.dev, 'loki.source.kubernetes "traefik"'),
                         r"forward_to\s*=\s*\[loki\.process\.request_logs\.receiver\]")

    def test_app_lines_get_productions_severity_stages(self):
        def severity_stages(config):
            code = river_code(config, 'loki.process "app_logs"') or ""
            start = code.find("  stage.json {")
            return code[start:code.index("  forward_to")] if start >= 0 else None

        prod = severity_stages(self.prod)
        self.assertIsNotNone(prod, "production's app_logs has no stage.json")
        self.assertEqual(severity_stages(self.dev), prod,
                         f"{DEV_VALUES}'s app_logs must level lines as production's does: copy its stages from stage.json on")


class AdmissionRefusalMetricsTest(unittest.TestCase):
    def test_counts_only_a_controllers_own_fresh_refusals(self):
        def line(error, age=0):
            stamp = datetime.fromtimestamp(time.time() - age, timezone.utc).isoformat()
            return json.dumps({"level": "error", "msg": "disk snapshot schedule not converged", "error": error,
                               "fixture_time": stamp}, separators=(",", ":"))

        def refusal(policy, resource="cronjobs.batch", name="dskbak-web"):
            return (f"{resource} \"{name}\" is forbidden: ValidatingAdmissionPolicy '{policy}' with binding '{policy}' "
                    "denied request: operator-authored containers outside the execution boundary must be restricted")

        workloads, jobs = "bex-operator-workloads", "bex-sandbox-snapshot-jobs"
        operator = [line(refusal(workloads)), line(refusal(workloads), age=120), line(refusal("bex-build-job-shape", "jobs.batch", "b"))]
        # The operator's console format, and opensandbox-server's: the API server's whole answer.
        operator.append("2026-12-28T09:00:00Z\tERROR\tReconciler error\t" + line(refusal(workloads)))
        opensandbox = [line(refusal(jobs, "jobs.batch", "snap")),
                       "HTTP response body: " + json.dumps({"kind": "Status", "code": 403, "message": refusal(jobs, "jobs.batch", "thaw")})]
        ignored = [
            line('admission webhook "validate.kpack.io" denied the request: no'),
            line('secrets "s3" is forbidden: User "system:serviceaccount:bex-system:bex-controller-manager" cannot get resource "secrets"'),
            line(refusal("another-policy")),
            line(refusal("bex-unlisted")),  # a label takes only a deployed policy's name
            line(refusal(workloads).replace("is forbidden: ", "")),
            line(refusal(workloads).replace("denied request", "warned")),
            line("the ValidatingAdmissionPolicy 'bex-operator-workloads' is not there yet"),
        ]
        replayed = line(refusal(workloads), age=3600)
        barrier = line(refusal(workloads, name=uuid.uuid4().hex))
        files = [
            ("operator", "bex-system", [*ignored, replayed, *operator, barrier]),
            ("opensandbox", "opensandbox-system", opensandbox),
            ("bex-api", "bex-system", [line(refusal("bex-api-app-namespaces"))]),
            ("node-fence", "bex-capi", [line(refusal("bex-node-fence-writes"))]),
            ("drain-guard", "bex-system", [line(refusal("bex-drain-guard-writes"))]),
            # No controller of ours: a line there can hold a visitor's text.
            ("dashboard", "dashboard", [line(refusal(workloads))]),
        ]
        everything = [entry for _, _, lines in files for entry in lines]
        metrics, shipped = replay_branch(
            self, "platform_pods", "platform_logs", "admission_refusal_metrics",
            [(f'service = "{service}", namespace = "{namespace}"', lines) for service, namespace, lines in files],
            barrier, ships=len(everything))
        counted = {}
        for series, value in re.findall(r'^bex_admission_refusals_total\{([^}]*)\} (\S+)$', metrics, re.M):
            labels = dict(re.findall(r'(\w+)="([^"\\]*)"', series))
            counted[labels.pop("service"), labels.pop("policy")] = float(value)
            self.assertEqual(labels, {"component_path": "/", "component_id": "loki.process.admission_refusal_metrics"})
        self.assertEqual(counted, {
            ("operator", workloads): 4, ("operator", "bex-build-job-shape"): 1, ("opensandbox", jobs): 2,
            ("bex-api", "bex-api-app-namespaces"): 1, ("node-fence", "bex-node-fence-writes"): 1,
            ("drain-guard", "bex-drain-guard-writes"): 1})
        self.assertEqual(Counter(shipped), Counter(everything), "the branch must not take a line from Loki")


if __name__ == "__main__":
    unittest.main()
