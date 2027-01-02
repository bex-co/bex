"""The edge counts and refuses Kratos's self-service submits as its chart says.

Argo CD gives Traefik the routes and budgets of
deploy/gitops/charts/kratos-submit-limits (ADR012 §8h), which the chart's
validator reads as text. This runs them: the chart's own rules and middlewares,
on the image base/values/traefik.values.yaml pins, with the client-identity
plugin loaded as the entrypoints run it, in front of a stand-in for Kratos
that answers with what it was sent.

Run: python3 -m unittest scripts/test_edge_sign_in_submits.py -v
Requires Docker and yq v4; no cluster or credentials. BEX_TRAEFIK_IMAGE tries a
candidate image before its pin.
"""

import http.client
import http.server
import json
from pathlib import Path
import shutil
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import unittest
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parent))
from docker_isolated import isolate_docker  # noqa: E402
from test_edge_upload import PLUGIN, PLUGIN_FILES  # noqa: E402
from test_edge_websocket import pinned_image  # noqa: E402

isolate_docker()

ROOT = Path(__file__).resolve().parents[1]
CHART = ROOT / "deploy/gitops/charts/kratos-submit-limits"
AUTH, DASHBOARD, TENANT = "auth.bex.co", "dashboard.bex.co", "web.onbex.co"
FLOWS = ("login", "registration", "recovery", "verification")
PLUGIN_MODULE = "github.com/bex-co/bex-client-ip-headers"
SUBMIT_KEY = "X-Bex-Submit-Rate-Limit-Key"  # the plugin's submitKeyHeader


def chart():
    """The chart's objects, as kustomize hands them to Argo CD but for the namespace."""
    lines = subprocess.check_output(
        ["yq", "-N", "-o=json", "-I=0", ".", CHART / "middleware.yaml", CHART / "ingressroute.yaml"], text=True)
    return [json.loads(line) for line in lines.splitlines()]


def dynamic_config(kratos):
    """The chart for Traefik's file provider, beside Kratos's own Ingress and a tenant's route."""
    middlewares = {"client-ip": {"plugin": {"bexClientIPHeaders": {"colo": "FRA"}}}}
    routers = {
        "kratos-ingress": {"rule": f"Host(`{AUTH}`) && PathPrefix(`/`)", "entryPoints": ["websecure"],
                           "service": "kratos-public", "tls": {}},
        "kratos-ingress-http": {"rule": f"Host(`{AUTH}`) && PathPrefix(`/`)", "entryPoints": ["web"],
                                "service": "kratos-public"},
        "tenant": {"rule": f"Host(`{TENANT}`)", "entryPoints": ["websecure"], "service": "kratos-public", "tls": {}},
    }
    for item in chart():
        name, spec = item["metadata"]["name"], item["spec"]
        if item["kind"] == "Middleware":
            middlewares[name] = spec
            continue
        for i, route in enumerate(spec["routes"]):
            router = {"rule": route["match"], "entryPoints": spec["entryPoints"],
                      "middlewares": [m["name"] for m in route.get("middlewares", [])],
                      "service": route["services"][0]["name"]}
            if "tls" in spec:
                router["tls"] = {}
            routers[f"{name}-{i}"] = router
    return {"http": {"middlewares": middlewares, "routers": routers,
                     "services": {"kratos-public": {"loadBalancer": {"servers": [{"url": kratos}]}}}}}


class Kratos(http.server.BaseHTTPRequestHandler):
    """Answers every request with its path and header fields."""

    def log_message(self, *args):
        pass

    def answer(self):
        self.rfile.read(int(self.headers.get("Content-Length") or 0))
        body = json.dumps({"path": self.path, "headers": self.headers.items()}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_GET = do_POST = answer


class Edge:
    """The pinned Traefik with the chart, in front of the Kratos at a URL."""

    def __init__(self, kratos):
        self.container = "bex-edge-sign-in-" + uuid.uuid4().hex[:8]
        self.tmp = Path(tempfile.mkdtemp(prefix="bex-edge-sign-in-"))
        try:
            self.start(kratos)
        except BaseException:
            self.close()
            raise

    def start(self, kratos):
        plugin = self.tmp / "plugin"
        plugin.mkdir()
        for file in PLUGIN_FILES:
            shutil.copy(PLUGIN / file, plugin / file)
        dynamic = self.tmp / "dynamic.yml"  # JSON is YAML
        dynamic.write_text(json.dumps(dynamic_config(kratos)))
        flags = []
        for name, port in (("web", 8080), ("websecure", 8443)):
            flags += [f"--entryPoints.{name}.address=:{port}/tcp",
                      f"--entryPoints.{name}.http.middlewares=client-ip@file",
                      # The client's address comes as the load balancer sends it.
                      f"--entryPoints.{name}.proxyProtocol.insecure=true"]
        subprocess.check_call([
            "docker", "run", "-d", "--rm", "--name", self.container,
            "--add-host", "host.docker.internal:host-gateway",
            "--user", "65532:65532", "--read-only", "--tmpfs", "/plugins-storage:uid=65532",
            "-p", "127.0.0.1::8080", "-p", "127.0.0.1::8443",
            "-v", f"{plugin}:/plugins-local/src/{PLUGIN_MODULE}:ro",
            "-v", f"{dynamic}:/etc/traefik/dynamic.yml:ro",
            pinned_image(),  # edge-tests.sh has pulled it, with retries
            *flags,
            "--experimental.abortOnPluginFailure=true",
            f"--experimental.localPlugins.bexClientIPHeaders.moduleName={PLUGIN_MODULE}",
            "--providers.file.filename=/etc/traefik/dynamic.yml",
            # Read once: a watcher needs an inotify instance, which a busy
            # host can run out of.
            "--providers.file.watch=false",
        ], stdout=subprocess.DEVNULL)
        self.ports = {
            name: int(subprocess.check_output(["docker", "port", self.container, f"{port}/tcp"], text=True)
                      .splitlines()[0].rsplit(":", 1)[1])
            for name, port in (("http", 8080), ("https", 8443))}
        deadline = time.monotonic() + 90
        while True:
            try:
                if self.send("GET", f"https://{TENANT}/")[0] == 200:
                    return
            except (OSError, http.client.HTTPException):
                pass
            if time.monotonic() > deadline:
                logs = subprocess.run(["docker", "logs", self.container], capture_output=True, text=True)
                raise RuntimeError(f"the edge never routed to Kratos:\n{logs.stdout}{logs.stderr}")
            time.sleep(0.5)

    def send(self, method, url, client="198.51.100.250", headers=()):
        """One request from client's address: the status, and the JSON answered (None for the edge's own answer).

        The answer's Location, if any, is left in self.location."""
        scheme, _, rest = url.partition("://")
        host, _, path = rest.partition("/")
        sock = socket.create_connection(("127.0.0.1", self.ports[scheme]), timeout=30)
        try:
            family, edge = ("TCP6", "2001:db8:ffff::1") if ":" in client else ("TCP4", "203.0.113.1")
            sock.sendall(f"PROXY {family} {client} {edge} 51234 443\r\n".encode())
            if scheme == "https":
                context = ssl.create_default_context()
                context.check_hostname, context.verify_mode = False, ssl.CERT_NONE
                sock = context.wrap_socket(sock, server_hostname=host)
            lines = [f"{method} /{path} HTTP/1.1", f"Host: {host}", "Connection: close",
                     *(["Content-Length: 0"] if method == "POST" else []),
                     *(f"{name}: {value}" for name, value in headers)]
            sock.sendall("\r\n".join([*lines, "", ""]).encode())
            response = http.client.HTTPResponse(sock, method=method)
            response.begin()
            body = response.read()
            self.location = response.getheader("Location")
        finally:
            sock.close()
        try:
            return response.status, json.loads(body)
        except ValueError:
            return response.status, None

    def close(self):
        subprocess.run(["docker", "rm", "-f", self.container], capture_output=True)
        shutil.rmtree(self.tmp, ignore_errors=True)


class EdgeSignInSubmitsTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.kratos = http.server.ThreadingHTTPServer(("0.0.0.0", 0), Kratos)
        threading.Thread(target=cls.kratos.serve_forever, daemon=True).start()
        cls.addClassCleanup(cls.kratos.server_close)
        cls.addClassCleanup(cls.kratos.shutdown)
        cls.edge = Edge(f"http://host.docker.internal:{cls.kratos.server_port}")
        cls.addClassCleanup(cls.edge.close)

    def test_a_verification_by_get_reaches_kratos_only_without_an_email(self):
        places = (f"https://{AUTH}", f"http://{AUTH}", f"https://{DASHBOARD}/kratos")
        for place in places:
            url = place + "/self-service/verification?flow=f1"
            for query in ("&method=code&email=a%40example.com", "&email=", "&email=&email=a%40example.com",
                          "&code=&code=1&email=a%40example.com", "&%65mail=a%40example.com",
                          ";method=code;email=a%40example.com"):
                with self.subTest(place=place, query=query):
                    self.assertEqual(self.edge.send("GET", url + query), (403, None))
            # The link Kratos mails, and a field that only ends in the name.
            for query in ("&code=123456", "&code=123456&not_email=1"):
                with self.subTest(place=place, query=query):
                    status, sent = self.edge.send("GET", url + query)
                    self.assertEqual((status, sent and sent["path"]),
                                     (200, "/self-service/verification?flow=f1" + query))

    def submit(self, flow, client, host=f"https://{AUTH}", headers=()):
        status, sent = self.edge.send("POST", f"{host}/self-service/{flow}?flow=f1", client, headers)
        if sent:  # Kratos reads the client's whole address
            self.assertEqual(dict(sent["headers"])["True-Client-Ip"], client)
        return status

    def test_a_budget_counts_an_ipv4_address_or_an_ipv6_64(self):
        bursts = {item["metadata"]["name"]: item["spec"]["rateLimit"]["burst"]
                  for item in chart() if "rateLimit" in item["spec"]}
        for n, flow in enumerate(FLOWS):
            burst = bursts[f"kratos-{flow}-submits"]
            network = f"2001:db8:{n + 1}:2:"
            hosts = (f"https://{AUTH}", f"https://{DASHBOARD}/kratos")
            with self.subTest(flow=flow, client="an IPv6 /64"):
                taken = [self.submit(flow, f"{network}:{i + 1:x}", hosts[i % 2]) for i in range(burst)]
                self.assertEqual(taken, [200] * burst)
                for headers in ((), [(SUBMIT_KEY, "198.51.100.99")]):
                    self.assertEqual(self.submit(flow, f"{network}ffff:ffff:ffff:ffff", headers=headers), 429)
                self.assertEqual(self.submit(flow, f"2001:db8:{n + 1}:3::1"), 200)
            with self.subTest(flow=flow, client="an IPv4 address"):
                taken = [self.submit(flow, f"198.51.100.{n + 1}", hosts[i % 2]) for i in range(burst + 1)]
                self.assertEqual(taken, [200] * burst + [429])
                self.assertEqual(self.submit(flow, f"198.51.100.{n + 101}"), 200)

    def test_a_providers_callback_on_the_auth_host_goes_on_to_the_dashboards(self):
        # The flow's cookies are on the dashboard's host, under Kratos's base URL.
        callback = "/self-service/methods/oidc/callback/"
        for scheme in ("https", "http"):
            for method, status in (("GET", 302), ("POST", 307)):
                for rest in ("github?code=c1&state=s1", "bitbucket?state=s1&code=c%2F1", "google"):
                    with self.subTest(scheme=scheme, method=method, rest=rest):
                        self.assertEqual(self.edge.send(method, f"{scheme}://{AUTH}{callback}{rest}"), (status, None))
                        self.assertEqual(self.edge.location, f"https://{DASHBOARD}/kratos{callback}{rest}")
        # There it reaches Kratos, as does every other path on Kratos's host.
        for url, path in ((f"https://{DASHBOARD}/kratos{callback}github?code=c1", f"{callback}github?code=c1"),
                          (f"https://{AUTH}/self-service/login/browser", "/self-service/login/browser"),
                          (f"https://{AUTH}/self-service/methods/oidc/callback", "/self-service/methods/oidc/callback")):
            with self.subTest(url=url):
                status, sent = self.edge.send("GET", url)
                self.assertEqual((status, sent and sent["path"]), (200, path))

    def test_a_tenant_app_reads_no_rate_limit_key(self):
        client = "2001:db8:1:2::1"
        forged = [(name, "198.51.100.99") for name in
                  (SUBMIT_KEY, SUBMIT_KEY.replace("-", "_"), SUBMIT_KEY.replace("-", "."))]
        for headers in ((), forged):
            status, sent = self.edge.send("GET", f"https://{TENANT}/", client, headers)
            self.assertEqual(status, 200)
            read = dict(sent["headers"])
            self.assertEqual(read["True-Client-Ip"], client)
            self.assertEqual([name for name in read if "submit" in name.lower()], [])


if __name__ == "__main__":
    unittest.main()
