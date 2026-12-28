"""A web service's answer through the tenant edge ends with its request.

The operator chains a web service's route as the HTTPS redirect, the compress
middleware, the WebSocket egress meter and the origin-server instance last
(lego/operator's reconcileIngressWithMiddlewares). Both plugins flush the
proxy's answer themselves, from a timer for a body of known length and for
the head of a stream with no type, because Yaegi hides Flush from the
compiled proxy behind them. However an answer ends, the proxy's abort of one
the app ended before its last byte included, each plugin's flush ends with
its request, so the edge serves the next one. This runs the image
base/values/traefik.values.yaml pins with both plugins loaded as a web
service's route runs them, interpreted.

Run: python3 -m unittest scripts/test_edge_web_service.py -v
Requires Docker and yq v4; no cluster or credentials. BEX_TRAEFIK_IMAGE tries a
candidate image before its pin.
"""

from pathlib import Path
import shutil
import socket
import ssl
import struct
import subprocess
import sys
import tempfile
import threading
import time
import unittest
import urllib.error
import urllib.request
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parent))
from docker_isolated import isolate_docker  # noqa: E402
from test_edge_upload import tls  # noqa: E402
from test_edge_websocket import pinned_image  # noqa: E402

isolate_docker()

ROOT = Path(__file__).resolve().parents[1]
PLUGINS = ROOT / "deploy/gitops/charts/traefik-plugins"
# Each plugin's module, directory and the files its ConfigMap carries
# (charts/traefik-plugins), by the name base/values/traefik.values.yaml loads it under.
MODULES = {
    "bexClientIPHeaders": ("github.com/bex-co/bex-client-ip-headers", "clientipheaders",
                           (".traefik.yml", "go.mod", "clientipheaders.go", "country.go", "hold.go")),
    "bexWebsocketEgress": ("github.com/bex-co/bex-websocket-egress", "websocketegress",
                           (".traefik.yml", "go.mod", "websocketegress.go")),
}
WORKSPACE = "tea-edge-web-service-test"
APP_ID = "srv-edge-web-service-test"
# The app's answers by path. Each /end/ one stops before its last byte: a
# length it never reaches, a chunked body with no last chunk, and a stream
# with no type or length that ends in a reset.
ANSWERS = {
    "/ok": b"HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok",
    "/end/length": b"HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 4096\r\n\r\n" + b"x" * 1024,
    "/end/chunked": b"HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n",
    "/end/untyped": b"HTTP/1.1 431 Request Header Fields Too Large\r\nConnection: close\r\n\r\n",
}
RESET = {"/end/untyped"}
# Longer than both flush delays, the proxy's 100 ms and a stream head's 10 ms.
SETTLE = 1


def dynamic_config(port):
    """The file provider's route: websecure, through a web service's chain, to the app."""
    return f"""
http:
  middlewares:
    client-ip:
      plugin:
        bexClientIPHeaders:
          colo: FRA
    https:
      plugin:
        bexClientIPHeaders:
          httpsRedirect: true
          workspace: {WORKSPACE}
    compress:
      compress:
        encodings: [gzip]
        includedContentTypes: [text/html, text/plain, application/json]
        minResponseBodyBytes: 48
    meter:
      plugin:
        bexWebsocketEgress:
          appId: {APP_ID}
          metricsAddr: ":9101"
    origin-server:
      plugin:
        bexClientIPHeaders:
          originServer: true
          noDeploy: true
  routers:
    websecure:
      rule: PathPrefix(`/`)
      entryPoints: [websecure]
      middlewares: [https, compress, meter, origin-server]
      service: backend
      tls: {{}}
  services:
    backend:
      loadBalancer:
        servers:
          - url: http://host.docker.internal:{port}
"""


class App:
    """A raw app: each connection gets the answer its path names, then the app closes it."""

    def __init__(self):
        self.sock = socket.socket()
        self.sock.bind(("0.0.0.0", 0))
        self.sock.listen(16)
        self.port = self.sock.getsockname()[1]
        threading.Thread(target=self.serve, daemon=True).start()

    def serve(self):
        while True:
            try:
                conn, _ = self.sock.accept()
            except OSError:
                return
            threading.Thread(target=self.answer, args=(conn,), daemon=True).start()

    def answer(self, conn):
        with conn:
            data = b""
            while b"\r\n\r\n" not in data:
                chunk = conn.recv(65536)
                if not chunk:
                    return
                data += chunk
            path = data.split(b" ", 2)[1].decode()
            conn.sendall(ANSWERS.get(path, ANSWERS["/ok"]))
            if path in RESET:
                conn.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("ii", 1, 0))

    def close(self):
        self.sock.close()


def get(port, path, headers=""):
    """One HTTP/1.1 request over TLS: what the edge sent before it closed."""
    sock = tls(port, ["http/1.1"])
    data = b""
    try:
        sock.sendall(f"GET {path} HTTP/1.1\r\nHost: edge.test\r\n{headers}Connection: close\r\n\r\n".encode())
        while True:
            chunk = sock.recv(65536)
            if not chunk:
                break
            data += chunk
    except OSError:  # ssl.SSLError among them
        pass
    finally:
        sock.close()
    return data


class EdgeWebServiceTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.app = App()
        cls.tmp = Path(tempfile.mkdtemp(prefix="bex-edge-web-service-"))
        cls.container = "bex-edge-web-service-" + uuid.uuid4().hex[:8]
        try:
            cls.start_edge()
        except BaseException:
            cls.tearDownClass()
            raise

    @classmethod
    def start_edge(cls):
        image = pinned_image()
        if subprocess.run(["docker", "image", "inspect", image], capture_output=True).returncode:
            for attempt in range(1, 6):
                if subprocess.run(["docker", "pull", "-q", image]).returncode == 0:
                    break
                if attempt == 5:
                    raise RuntimeError(f"docker pull {image} failed 5 times")
                time.sleep(attempt * 10)
        mounts, flags = [], []
        for name, (module, directory, files) in MODULES.items():
            plugin = cls.tmp / directory
            plugin.mkdir()
            for file in files:
                shutil.copy(PLUGINS / directory / file, plugin / file)
            mounts += ["-v", f"{plugin}:/plugins-local/src/{module}:ro"]
            flags.append(f"--experimental.localPlugins.{name}.moduleName={module}")
        (cls.tmp / "hold").mkdir()
        (cls.tmp / "hold").chmod(0o777)  # an emptyDir's mode, for production's user
        dynamic = cls.tmp / "dynamic.yml"
        dynamic.write_text(dynamic_config(cls.app.port))
        subprocess.check_call([
            "docker", "run", "-d", "--rm", "--name", cls.container,
            "--add-host", "host.docker.internal:host-gateway",
            "--user", "65532:65532", "--read-only", "--tmpfs", "/plugins-storage:uid=65532",
            "-p", "127.0.0.1::8443",
            *mounts,
            "-v", f"{cls.tmp / 'hold'}:/var/lib/bex-hold",
            "-v", f"{dynamic}:/etc/traefik/dynamic.yml:ro",
            image,
            "--entryPoints.websecure.address=:8443/tcp",
            "--entryPoints.websecure.http.tls=true",
            "--entryPoints.websecure.http.middlewares=client-ip@file",
            "--experimental.abortOnPluginFailure=true",
            *flags,
            "--providers.file.filename=/etc/traefik/dynamic.yml",
            # Read once: a watcher needs an inotify instance, which a busy
            # host can run out of.
            "--providers.file.watch=false",
        ], stdout=subprocess.DEVNULL)
        mapped = subprocess.check_output(["docker", "port", cls.container, "8443/tcp"], text=True)
        cls.port = int(mapped.splitlines()[0].rsplit(":", 1)[1])
        deadline = time.monotonic() + 90
        context = ssl.create_default_context()
        context.check_hostname, context.verify_mode = False, ssl.CERT_NONE
        while True:
            try:
                ready = urllib.request.Request(f"https://127.0.0.1:{cls.port}/ok", headers={"Host": "edge.test"})
                with urllib.request.urlopen(ready, timeout=5, context=context) as response:
                    if response.read() == b"ok":
                        return
            except urllib.error.HTTPError as error:
                error.close()  # 404 until the file provider's routers load
            except OSError:
                pass
            if time.monotonic() > deadline:
                raise RuntimeError(f"the edge never routed to the app:\n{cls.logs()}")
            time.sleep(1)

    @classmethod
    def logs(cls):
        logs = subprocess.run(["docker", "logs", cls.container], capture_output=True, text=True)
        return logs.stdout + logs.stderr

    @classmethod
    def tearDownClass(cls):
        subprocess.run(["docker", "rm", "-f", cls.container], capture_output=True)
        cls.app.close()
        shutil.rmtree(cls.tmp, ignore_errors=True)

    def assert_serving(self, what):
        running = subprocess.run(["docker", "inspect", "-f", "{{.State.Running}}", self.container],
                                 capture_output=True, text=True).stdout.strip()
        self.assertEqual(running, "true", f"after {what} the edge process is gone")
        answer = get(self.port, "/ok")
        status, _, body = answer.partition(b"\r\n\r\n")
        self.assertTrue(status.startswith(b"HTTP/1.1 200 "), f"after {what} the next request got {answer[:80]!r}")
        # Chunked, as the edge passes on an answer of a type it compresses.
        self.assertEqual(body, b"2\r\nok\r\n0\r\n\r\n", answer)

    def test_the_edge_serves_on_after_an_answer_that_ends_before_its_last_byte(self):
        # A request that names an upgrade also passes the meter's writer.
        for path in ("/end/length", "/end/chunked", "/end/untyped"):
            for headers in ("", "Upgrade: websocket\r\n"):
                with self.subTest(path=path, upgrade=bool(headers)):
                    get(self.port, path, headers)
                    time.sleep(SETTLE)
                    self.assert_serving(f"GET {path}")


if __name__ == "__main__":
    unittest.main()
