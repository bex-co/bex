"""An edge roll lets a request in flight finish, ends a WebSocket early and meters the drain (w37/m1149).

A tenant edge pod told to stop takes no new connection and drains its HTTP
entrypoints for transport.lifeCycle.graceTimeOut, so an upload or an answer in
flight at an edge roll finishes, as it does across Render's edge releases. Past
that bound Traefik closes the connections still open. bex's Traefik build ends
an upgraded connection, a WebSocket, upgradedGraceTimeOut into the drain
instead (traefik-patches/0009), as Cloudflare's code releases end WebSockets,
and keeps the metrics entrypoint serving until the HTTP entrypoints have
drained and a scrape has read bex_edge_drained at 1 (traefik-patches/0010), so
what a draining pod served is billed. It also ends the drain once as many newer
pods drain on its node as BEX_EDGE_MAX_DRAINING says (traefik-patches/0033), so
that edge rolls close to one another leave the next pod room.

This runs the image base/values/traefik.values.yaml pins, with the egress meter
plugin loaded as a tenant route runs it, and bounds scaled down to seconds, and
sends SIGTERM (docker kill -s TERM) to one container for each case (ADR022
§ An edge roll's drain).

Run: python3 -m unittest scripts/test_edge_drain.py -v
Requires Docker, openssl and yq v4; no cluster or credentials.
BEX_TRAEFIK_IMAGE tries a candidate image before its pin.
"""

import concurrent.futures
import http.server
import json
from pathlib import Path
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
from test_edge_upload import send  # noqa: E402
from test_edge_websocket import EdgeContainer, WebSocket, connect  # noqa: E402  (isolates docker on import)

# The HTTP drain and an upgraded connection's bound in it, scaled down from
# production's. The drain is past Traefik's default 10 s, which an upload
# inside it outlives.
DRAIN = 20
UPGRADED = 2
DEFAULT_DRAIN = 10
# How often a draining pod counts the others (traefik-patches/0033).
LIMIT_POLL = 15
# A trickle sends CHUNK bytes every STEP seconds.
CHUNK, STEP = 100, 0.5


class EdgeDrain(EdgeContainer):
    """The pinned edge with production's drain, its bounds in seconds."""

    READ_TIMEOUT = 60
    PORTS = ("8000", "8443", "9100", "9101")
    ENV = {"BEX_EDGE_DRAINED_FILE": "/tmp/bex-edge-drained"}
    ARGS = (
        *(f"--entryPoints.{entrypoint}.transport.lifeCycle.{bound}"
          for entrypoint in ("web", "websecure")
          for bound in (f"graceTimeOut={DRAIN}s", f"upgradedGraceTimeOut={UPGRADED}s")),
        "--entryPoints.metrics.address=:9100/tcp",
        "--metrics.prometheus.entryPoint=metrics",
    )

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        # An upload the drain cuts leaves the app nobody to answer.
        cls.backend.handle_error = lambda *_: None

    def setUp(self):
        self.stopped = None

    def stop(self):
        self.stopped = time.monotonic()
        subprocess.check_call(["docker", "kill", "-s", "TERM", self.container], stdout=subprocess.DEVNULL)

    def since_stop(self):
        return time.monotonic() - self.stopped

    def trickle(self, seconds):
        """Upload over TLS for `seconds`; return (size, the answer's status line
        or "", seconds after SIGTERM it came or the edge closed)."""
        size = CHUNK * int(seconds / STEP)
        head = b"POST /upload HTTP/1.1\r\nHost: edge.test\r\nContent-Length: %d\r\n\r\n" % size
        answer, *_ = send(self.ports["8443"], [head] + [b"x" * CHUNK] * (size // CHUNK), STEP)
        return size, answer.split(b"\r\n", 1)[0].decode(), self.since_stop()

    def websocket(self):
        """Ping a WebSocket until it ends; return seconds after SIGTERM."""
        ws = WebSocket(self.ports["8000"], tls=False)
        assert " 101 " in ws.status, ws.status
        try:
            while True:
                op, _ = ws.call(9, b"ping")
                assert op == 10, op
                time.sleep(0.2)
        except (EOFError, OSError):
            return self.since_stop()
        finally:
            ws.sock.close()

    def drained(self):
        """Scrape the edge and its WebSocket meter; return bex_edge_drained, or
        None when nothing answered."""
        try:
            reading = self.scrape("9100").get("bex_edge_drained")
            self.scrape("9101")
            return reading
        except OSError:
            return None

    def exited(self):
        """Wait for the process to exit; return seconds after SIGTERM."""
        subprocess.run(["docker", "wait", self.container], capture_output=True, timeout=120)
        return self.since_stop()

    def scrape_to_exit(self):
        """Scrape every second, as Prometheus scrapes every 15 s, until the
        process exits; return ([(seconds, bex_edge_drained)], seconds it exited)."""
        readings = []
        with concurrent.futures.ThreadPoolExecutor() as pool:
            exited = pool.submit(self.exited)
            while not exited.done():
                readings.append((self.since_stop(), self.drained()))
                time.sleep(1)
            return readings, exited.result()

    def assertScrapedDrained(self, readings, ended, exited):
        """A scrape read the drain once its last request had ended, and the
        process then exited."""
        drained = [at for at, value in readings if value == 1]
        self.assertTrue(drained, f"a scrape read bex_edge_drained at 1: {readings}")
        self.assertGreaterEqual(drained[0], ended - 0.5, "bex_edge_drained reads 1 only once the last request ended")
        self.assertLess(exited, drained[0] + 3, "the process exits after the scrape that read the drain")


class EdgeDrainTest(EdgeDrain, unittest.TestCase):
    def test_a_request_in_flight_finishes_and_a_websocket_ends_early(self):
        with concurrent.futures.ThreadPoolExecutor() as pool:
            # 13 s of it after SIGTERM: past Traefik's default drain, inside this one.
            upload = pool.submit(self.trickle, 2 + 13)
            ws_end = pool.submit(self.websocket)
            time.sleep(2)
            self.assertEqual(self.drained(), 0, "bex_edge_drained reads 0 while the edge serves")
            self.stop()
            time.sleep(1)
            with self.assertRaises(OSError, msg="a draining edge takes no new connection"):
                connect(self.ports["8443"], tls=True).close()
            self.assertEqual(self.drained(), 0, "the metrics entrypoint serves through the drain")
            readings, exited = self.scrape_to_exit()
            size, status, answered = upload.result()
            ws_ended = ws_end.result()
        print(f"\nafter SIGTERM: the upload answered at {answered:.2f}s, the WebSocket ended at {ws_ended:.2f}s, "
              f"the process exited at {exited:.2f}s", file=sys.stderr)
        self.assertEqual(status, "HTTP/1.1 200 OK", "the upload in flight at SIGTERM gets its answer")
        self.assertIn((size, size), self.backend.bodies, "the app got every byte")
        self.assertGreater(answered, DEFAULT_DRAIN, "the upload ran on past Traefik's default drain")
        self.assertAlmostEqual(ws_ended, UPGRADED, delta=1, msg="the WebSocket ends at its bound in the drain")
        self.assertScrapedDrained(readings, answered, exited)
        self.assertLess(exited, DRAIN, "the process exits once its last request ended, before the bound")


class EdgeDrainBoundTest(EdgeDrain, unittest.TestCase):
    def test_a_request_past_the_drain_is_cut(self):
        with concurrent.futures.ThreadPoolExecutor() as pool:
            upload = pool.submit(self.trickle, 2 + 2 * DRAIN)
            time.sleep(2)
            self.stop()
            readings, exited = self.scrape_to_exit()
            size, status, ended = upload.result()
        print(f"\nafter SIGTERM: the upload was cut at {ended:.2f}s, the process exited at {exited:.2f}s", file=sys.stderr)
        self.assertEqual(status, "", "an upload past the drain gets no answer")
        self.assertAlmostEqual(ended, DRAIN, delta=1.5, msg="it is cut at the drain's bound")
        self.assertNotIn((size, size), self.backend.bodies)
        self.assertScrapedDrained(readings, ended, exited)


class Cluster(http.server.BaseHTTPRequestHandler):
    """The API server, as far as Traefik's own role reads it: the edge's
    EndpointSlices, and a pod by name."""

    protocol_version = "HTTP/1.1"
    NAMESPACE = "traefik"
    # The pods on one node, oldest first, each of its own release.
    PODS = ("edge-under-test", "edge-second", "edge-third", "edge-serving")

    def log_message(self, *args):
        pass

    def do_GET(self):
        path = self.path.split("?", 1)[0]
        pod = path.removeprefix(f"/api/v1/namespaces/{self.NAMESPACE}/pods/")
        if path == f"/apis/discovery.k8s.io/v1/namespaces/{self.NAMESPACE}/endpointslices":
            self.reply("list endpointslices", {"kind": "EndpointSliceList", "apiVersion": "discovery.k8s.io/v1", "items": [{
                "metadata": {"name": "traefik-abcde", "labels": {"kubernetes.io/service-name": "traefik"}},
                "addressType": "IPv4",
                "endpoints": [{
                    "addresses": [f"10.0.0.{i + 1}"],
                    "nodeName": "node-a",
                    "conditions": {"ready": False, "serving": True, "terminating": name in self.server.draining},
                    "targetRef": {"kind": "Pod", "namespace": self.NAMESPACE, "name": name},
                } for i, name in enumerate(self.PODS)],
            }]})
        elif pod in self.PODS:
            self.reply("get pods", {"kind": "Pod", "apiVersion": "v1", "metadata": {
                "name": pod, "namespace": self.NAMESPACE, "creationTimestamp": f"2027-01-01T0{self.PODS.index(pod)}:00:00Z"}})
        else:
            self.reply(f"GET {path}", {"kind": "Status", "apiVersion": "v1", "status": "Failure", "code": 403}, 403)

    def reply(self, request, answer, status=200):
        self.server.requests.add(request)
        body = json.dumps(answer).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class EdgeDrainLimitTest(EdgeDrain, unittest.TestCase):
    """Two newer pods may drain beside this one on its node."""

    @classmethod
    def setUpClass(cls):
        cls.account = tempfile.TemporaryDirectory(prefix="bex-edge-drain-")
        cls.addClassCleanup(cls.account.cleanup)
        account = Path(cls.account.name)
        subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                        "-subj", "/CN=host.docker.internal", "-addext", "subjectAltName=DNS:host.docker.internal",
                        "-keyout", account / "key.pem", "-out", account / "ca.crt"], check=True, capture_output=True)
        (account / "token").write_text("edge-drain-test")
        cls.cluster = http.server.ThreadingHTTPServer(("0.0.0.0", 0), Cluster)
        cls.cluster.daemon_threads = True
        cls.cluster.draining, cls.cluster.requests = {"edge-under-test", "edge-second"}, set()
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(account / "ca.crt", account / "key.pem")
        cls.cluster.socket = context.wrap_socket(cls.cluster.socket, server_side=True)
        threading.Thread(target=cls.cluster.serve_forever, daemon=True).start()
        cls.addClassCleanup(cls.cluster.server_close)
        cls.addClassCleanup(cls.cluster.shutdown)
        cls.ENV = EdgeDrain.ENV | {
            "BEX_EDGE_MAX_DRAINING": "2", "POD_NAMESPACE": Cluster.NAMESPACE, "POD_NAME": "edge-under-test",
            "KUBERNETES_SERVICE_HOST": "host.docker.internal", "KUBERNETES_SERVICE_PORT": str(cls.cluster.server_address[1]),
        }
        # The key stays out of the container.
        cls.DOCKER_ARGS = tuple(arg for name in ("token", "ca.crt") for arg in (
            "-v", f"{account / name}:/var/run/secrets/kubernetes.io/serviceaccount/{name}:ro"))
        super().setUpClass()

    def test_a_drain_ends_once_as_many_newer_pods_drain_on_its_node(self):
        with concurrent.futures.ThreadPoolExecutor() as pool:
            upload = pool.submit(self.trickle, 2 + 2 * DRAIN)
            time.sleep(2)
            self.stop()
            time.sleep(3)
            self.assertFalse(upload.done(), "one newer draining pod is under the limit")
            self.cluster.draining = {"edge-under-test", "edge-second", "edge-third"}
            readings, exited = self.scrape_to_exit()
            _, status, ended = upload.result()
        print(f"\nafter SIGTERM: the upload was cut at {ended:.2f}s, the process exited at {exited:.2f}s", file=sys.stderr)
        self.assertEqual(status, "")
        self.assertAlmostEqual(ended, LIMIT_POLL, delta=1.5, msg="the drain ends at the next look, before its bound")
        self.assertScrapedDrained(readings, ended, exited)
        self.assertEqual(self.cluster.requests, {"list endpointslices", "get pods"}, "the drain reads what Traefik's role grants")


if __name__ == "__main__":
    unittest.main()
