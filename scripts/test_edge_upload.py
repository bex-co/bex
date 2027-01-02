"""The tenant edge reads an upload as Render's edge does (w37/m1148).

Render's edge, Cloudflare, gives a request's headers 15 s in all, ends a
request whose body goes 15 s without a byte with no answer (an HTTP/1.1
connection closed with no TLS close, a refusal's as an upload's, and a
connection that sent nothing with one; an HTTP/2 stream reset with
PROTOCOL_ERROR), and holds the body until it is whole before the app gets
the request, answering a body past 5000 MiB with its 413 page
(w37/001 and w37/m1148/t001's Render captures, w8-routine/543's). On bex the
first two come from bex's Traefik build (deploy/traefik: patches/0015 and
0026 and traefik-patches/0004, the entrypoints' readHeaderTimeout and
readGapTimeout) and the hold from the
edge plugin's tenant-route redirect instance (hold.go), so this runs the
image base/values/traefik.values.yaml pins with the plugin loaded as a
tenant route runs it, with a 2 s gap and small limits in place of
production's.

Run: python3 -m unittest scripts/test_edge_upload.py -v
Requires Docker and yq v4; no cluster or credentials. BEX_TRAEFIK_IMAGE tries a
candidate image before its pin.
"""

import base64
import hashlib
import http.server
import os
from pathlib import Path
import select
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
from test_edge_websocket import pinned_image  # noqa: E402

isolate_docker()

ROOT = Path(__file__).resolve().parents[1]
PLUGIN = ROOT / "deploy/gitops/charts/traefik-plugins/clientipheaders"
# The ConfigMap the edge mounts carries exactly these (charts/traefik-plugins).
PLUGIN_FILES = (".traefik.yml", "go.mod", "clientipheaders.go", "country.go", "hold.go")
GAP = 2  # readHeaderTimeout and readGapTimeout, production's 15 s scaled down
MIB = 1 << 20
# The hold's limits for this run (hold.go's BEX_EDGE_HOLD_*): bodies past 8 MiB
# spill to disk, a workspace holds at most half of the 32 MiB there, and the
# largest body passed on is 40 MiB.
MAX_BODY = 40 * MIB
POD_DISK = 32 * MIB
SHARE = 2
WORKSPACE = "tea-edge-upload-test"
GUID = b"258EAFA5-E914-47DA-95CA-C5AB0DC11B85"


def dynamic_config(port):
    """The file provider's route: through the middlewares a web service's route has, in their order, to the app."""
    return f"""
http:
  middlewares:
    client-ip:
      plugin:
        bexClientIPHeaders:
          colo: FRA
    tenant:
      plugin:
        bexClientIPHeaders:
          httpsRedirect: true
          workspace: {WORKSPACE}
    compress:
      compress:
        encodings: [gzip]
        includedContentTypes: [text/html, text/plain]
        minResponseBodyBytes: 48
    origin-server:
      plugin:
        bexClientIPHeaders:
          originServer: true
          noDeploy: true
  routers:
    websecure:
      rule: PathPrefix(`/`)
      entryPoints: [websecure]
      middlewares: [tenant, compress, origin-server]
      service: backend
      tls: {{}}
  services:
    backend:
      loadBalancer:
        servers:
          - url: http://host.docker.internal:{port}
"""


class App(http.server.BaseHTTPRequestHandler):
    """The app: records each upload's arrival, framing and body length; /slow answers late; /ws echoes a WebSocket."""

    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.headers.get("Upgrade", "").lower() == "websocket":
            return self.websocket()
        self.reply(b"ok")

    def do_POST(self):
        seen = {"at": time.monotonic(), "path": self.path, "length": self.headers.get("Content-Length"),
                "coding": self.headers.get("Transfer-Encoding"), "expect": self.headers.get("Expect")}
        chunked = seen["coding"] == "chunked"
        got, whole = self.read_chunked() if chunked else self.read_exactly(int(seen["length"] or 0))
        seen["bytes"], seen["whole"] = got, whole
        self.server.seen.append(seen)
        if chunked and not whole:
            self.close_connection = True
            return
        if self.path == "/slow":
            time.sleep(2 * GAP)
        self.reply(b"got=%d" % got)

    def read_exactly(self, want):
        """Read want bytes of the body: (bytes read, whether all came)."""
        got = 0
        while got < want:
            chunk = self.rfile.read1(min(want - got, MIB))
            if not chunk:
                break
            got += len(chunk)
        return got, got == want

    def read_chunked(self):
        """Read a chunked body: (bytes read, whether its last chunk came)."""
        total = 0
        try:
            while True:
                line = self.rfile.readline()
                if not line.endswith(b"\r\n"):
                    return total, False
                size = int(line.split(b";")[0], 16)
                got, whole = self.read_exactly(size)
                total += got
                if not whole or self.rfile.read(2) != b"\r\n":
                    return total, False
                if not size:
                    return total, True
        except OSError:
            return total, False

    def reply(self, body):
        self.send_response(200)
        # A type the edge does not compress, so the answer keeps its length.
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def websocket(self):
        accept = base64.b64encode(hashlib.sha1(self.headers["Sec-WebSocket-Key"].encode() + GUID).digest())
        self.send_response(101)
        self.send_header("Upgrade", "websocket")
        self.send_header("Connection", "Upgrade")
        self.send_header("Sec-WebSocket-Accept", accept.decode())
        self.end_headers()
        self.close_connection = True
        try:
            while True:
                head = self.rfile.read(2)
                if len(head) < 2:
                    return
                n = head[1] & 0x7F
                key = self.rfile.read(4)
                data = bytes(b ^ key[i % 4] for i, b in enumerate(self.rfile.read(n)))
                if head[0] & 0x0F == 8:
                    return
                self.wfile.write(bytes([0x8A, len(data)]) + data)  # pong
        except OSError:
            return


def tls(port, alpn):
    sock = socket.create_connection(("127.0.0.1", port), timeout=30)
    context = ssl.create_default_context()
    # Traefik's own default certificate: the TLS layer is under test, not trust.
    context.check_hostname, context.verify_mode = False, ssl.CERT_NONE
    context.set_alpn_protocols(alpn)
    # An end with no TLS close raises, where by default it reads as an
    # orderly one (w8-routine/543).
    return context.wrap_socket(sock, server_hostname="edge.test", suppress_ragged_eofs=False)


def answered(data):
    """Whether data holds a whole answer: an interim's head alone, or a final head and its Content-Length of body."""
    if data.startswith(b"HTTP/1.1 1") and b"\r\n\r\n" in data:
        interim, rest = data.split(b"\r\n\r\n", 1)
        return not rest or answered(rest)
    head, sep, body = data.partition(b"\r\n\r\n")
    if not sep:
        return False
    for line in head.split(b"\r\n")[1:]:
        name, _, value = line.partition(b":")
        if name.strip().lower() == b"content-length":
            return len(body) >= int(value)
    return True


def wait(sock, seconds, raw=False):
    """Read for up to seconds, or until an answer is whole (raw: any bytes): (data, how the edge closed:
    'close_notify', 'eof', 'reset' or None, when)."""
    end, data = time.monotonic() + seconds, b""
    sock.setblocking(False)
    try:
        while time.monotonic() < end:
            if not sock.pending():
                select.select([sock], [], [], max(0, end - time.monotonic()))
            try:
                chunk = sock.recv(65536)
            except ssl.SSLWantReadError:
                continue
            except ssl.SSLEOFError:
                return data, "eof", time.monotonic()
            except (ConnectionResetError, BrokenPipeError):
                return data, "reset", time.monotonic()
            if not chunk:
                return data, "close_notify", time.monotonic()
            data += chunk
            if raw or answered(data):
                return data, None, time.monotonic()
    finally:
        sock.setblocking(True)
    return data, None, None


def send(port, pieces, pause, answer_wait=10):
    """Send pieces over HTTP/1.1 with pause between them: (answer, close kind, seconds from the last piece to the close)."""
    sock = tls(port, ["http/1.1"])
    try:
        last = time.monotonic()
        for i, piece in enumerate(pieces):
            if i:
                # The edge may answer or close meanwhile: then stop sending.
                data, kind, at = wait(sock, pause, raw=True)
                if data or kind:
                    return data, kind, (at - last) if at else None, last
            last = time.monotonic()
            try:
                sock.sendall(piece)
            except (BrokenPipeError, ConnectionResetError, ssl.SSLError):
                break
        data, kind, at = wait(sock, answer_wait)
        return data, kind, (at - last) if at else None, last
    finally:
        sock.close()


def head(path, framing):
    return f"POST {path} HTTP/1.1\r\nHost: edge.test\r\nConnection: close\r\n{framing}\r\n\r\n".encode()


def h2_frame(kind, flags, stream, payload=b""):
    return struct.pack(">I", len(payload))[1:] + bytes([kind, flags]) + struct.pack(">I", stream) + payload


def h2_field(name, value):
    return b"\x00" + bytes([len(name)]) + name.encode() + bytes([len(value)]) + value.encode()


class H2:
    """A client that reads every frame while it waits."""

    def __init__(self, port):
        self.sock = tls(port, ["h2"])
        assert self.sock.selected_alpn_protocol() == "h2"
        self.buf = b""
        self.sock.sendall(b"PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n" + h2_frame(4, 0, 0))

    def post(self, stream, path, length=None, method="POST", header=()):
        fields = h2_field(":method", method) + h2_field(":scheme", "https") + h2_field(":authority", "edge.test") + h2_field(":path", path)
        if length is not None:
            fields += h2_field("content-length", str(length))
        fields += b"".join(h2_field(name, value) for name, value in header)
        self.sock.sendall(h2_frame(1, 0x4, stream, fields))

    def data(self, stream, payload, end=False):
        self.sock.sendall(h2_frame(0, 1 if end else 0, stream, payload))

    def frames(self, seconds, stream):
        """Frames for stream until it ends or seconds pass: [(seconds, type, payload)]."""
        start, out = time.monotonic(), []
        end = start + seconds
        while time.monotonic() < end:
            got, kind, _ = wait(self.sock, min(0.2, end - time.monotonic()), raw=True)
            self.buf += got
            while len(self.buf) >= 9 and len(self.buf) >= 9 + int.from_bytes(self.buf[:3], "big"):
                n = int.from_bytes(self.buf[:3], "big")
                ftype, flags, sid = self.buf[3], self.buf[4], struct.unpack(">I", self.buf[5:9])[0] & 0x7FFFFFFF
                payload, self.buf = self.buf[9:9 + n], self.buf[9 + n:]
                if ftype == 4 and not flags & 1:
                    self.sock.sendall(h2_frame(4, 1, 0))
                if ftype == 6 and not flags & 1:
                    self.sock.sendall(h2_frame(6, 1, 0, payload))
                if sid == stream or ftype == 7:
                    out.append((time.monotonic() - start, ftype, flags, payload))
                    if ftype in (3, 7) or flags & 1:
                        return out
            if kind:
                return out
        return out


class EdgeUploadTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.app = http.server.ThreadingHTTPServer(("0.0.0.0", 0), App)
        cls.app.daemon_threads = True
        cls.app.seen = []
        threading.Thread(target=cls.app.serve_forever, daemon=True).start()
        cls.tmp = Path(tempfile.mkdtemp(prefix="bex-edge-upload-"))
        cls.container = "bex-edge-upload-" + uuid.uuid4().hex[:8]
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
        plugin = cls.tmp / "plugin"
        plugin.mkdir()
        for name in PLUGIN_FILES:
            shutil.copy(PLUGIN / name, plugin / name)
        (cls.tmp / "hold").mkdir()
        (cls.tmp / "hold").chmod(0o777)  # an emptyDir's mode, for production's user
        dynamic = cls.tmp / "dynamic.yml"
        dynamic.write_text(dynamic_config(cls.app.server_address[1]))
        module = "github.com/bex-co/bex-client-ip-headers"
        subprocess.check_call([
            "docker", "run", "-d", "--rm", "--name", cls.container,
            "--add-host", "host.docker.internal:host-gateway",
            # Production's pod: a non-root user and a read-only root, the
            # hold's scratch volume the one place it writes.
            "--user", "65532:65532", "--read-only", "--tmpfs", "/plugins-storage:uid=65532",
            "-p", "127.0.0.1::8443", "-p", "127.0.0.1::9102",
            "-e", f"BEX_EDGE_HOLD_MAX_BODY={MAX_BODY}", "-e", f"BEX_EDGE_HOLD_POD_DISK={POD_DISK}",
            "-e", f"BEX_EDGE_HOLD_SHARE={SHARE}",
            "-v", f"{plugin}:/plugins-local/src/{module}:ro",
            "-v", f"{cls.tmp / 'hold'}:/var/lib/bex-hold",
            "-v", f"{dynamic}:/etc/traefik/dynamic.yml:ro",
            image,
            # The tenant entrypoint's shape (base/values/traefik.values.yaml),
            # with a gap short enough to wait out.
            "--entryPoints.websecure.address=:8443/tcp",
            "--entryPoints.websecure.http.tls=true",
            "--entryPoints.websecure.http.middlewares=client-ip@file",
            "--entryPoints.websecure.transport.respondingTimeouts.readTimeout=60s",
            f"--entryPoints.websecure.transport.respondingTimeouts.readHeaderTimeout={GAP}s",
            f"--entryPoints.websecure.transport.respondingTimeouts.readGapTimeout={GAP}s",
            "--experimental.abortOnPluginFailure=true",
            f"--experimental.localPlugins.bexClientIPHeaders.moduleName={module}",
            "--providers.file.filename=/etc/traefik/dynamic.yml",
            # Read once: a watcher needs an inotify instance, which a busy
            # host can run out of.
            "--providers.file.watch=false",
        ], stdout=subprocess.DEVNULL)
        cls.ports = {}
        for port in ("8443", "9102"):
            mapped = subprocess.check_output(["docker", "port", cls.container, port + "/tcp"], text=True)
            cls.ports[port] = int(mapped.splitlines()[0].rsplit(":", 1)[1])
        deadline = time.monotonic() + 90
        context = ssl.create_default_context()
        context.check_hostname, context.verify_mode = False, ssl.CERT_NONE
        while True:
            try:
                # Host edge.test, port 443 as the redirect instance sees it, or it redirects.
                ready = urllib.request.Request(f"https://127.0.0.1:{cls.ports['8443']}/", headers={"Host": "edge.test"})
                with urllib.request.urlopen(ready, timeout=5, context=context) as response:
                    if response.read() == b"ok":
                        return
            except urllib.error.HTTPError as error:
                error.close()  # 404 until the file provider's routers load
            except OSError:
                pass
            if time.monotonic() > deadline:
                logs = subprocess.run(["docker", "logs", cls.container], capture_output=True, text=True)
                raise RuntimeError(f"the edge never routed to the app:\n{logs.stdout}{logs.stderr}")
            time.sleep(1)

    @classmethod
    def tearDownClass(cls):
        subprocess.run(["docker", "rm", "-f", cls.container], capture_output=True)
        cls.app.shutdown()
        cls.app.server_close()
        shutil.rmtree(cls.tmp, ignore_errors=True)

    def uploads(self, path):
        return [s for s in self.app.seen if s["path"] == path]

    def assert_cut(self, answer, kind, after, what):
        self.assertEqual(answer, b"", f"{what}: the edge answered {answer[:80]!r}; want no answer")
        self.assertEqual(kind, "eof", f"{what}: the edge ended the connection by {kind}; want no TLS close")
        self.assertGreater(after, GAP - 0.5, what)
        self.assertLess(after, GAP + 2, what)

    def test_a_silent_body_is_cut_with_no_answer(self):
        port = self.ports["8443"]
        for path, pieces in {
            "/mid-body": [head("/mid-body", "Content-Length: 2048") + b"x" * 1024],
            "/headers-only": [head("/headers-only", "Content-Length: 1024")],
            "/chunked": [head("/chunked", "Transfer-Encoding: chunked") + b"400\r\n" + b"x" * 1024 + b"\r\n"],
        }.items():
            with self.subTest(path=path):
                answer, kind, after, _ = send(port, pieces, 0)
                self.assert_cut(answer, kind, after, path)
                self.assertEqual(self.uploads(path), [], f"{path} reached the app")

    def test_pauses_under_the_gap_pass_and_the_app_gets_the_body_whole(self):
        # Five pauses of 0.6 gap each: longer than the gap in all, never in one.
        pieces = [head("/trickle", "Content-Length: 6144") + b"x" * 1024] + [b"x" * 1024] * 5
        answer, kind, _, last = send(self.ports["8443"], pieces, GAP * 0.6)
        self.assertIn(b" 200 ", answer.split(b"\r\n", 1)[0], answer)
        self.assertIn(b"got=6144", answer)
        (seen,) = self.uploads("/trickle")
        self.assertGreaterEqual(seen["at"], last, "the app got the request before its last byte")

    def test_the_headers_get_the_gap_in_all(self):
        start = head("/header-trickle", "Content-Length: 0")
        pieces = [start[:30]] + [bytes([b]) for b in start[30:40]]  # a byte every half gap
        answer, kind, after, _ = send(self.ports["8443"], pieces, GAP / 2)
        self.assertEqual(answer, b"")
        self.assertEqual(kind, "eof", "want no TLS close")
        self.assertEqual(self.uploads("/header-trickle"), [])

    def test_a_refusal_whose_body_never_comes_is_cut_as_an_upload_is(self):
        # Error 1000 and a method Cloudflare does not pass, the plugin's, and
        # error 1000 beside a cut-short escape, the server's, each read the
        # body first (w8-routine/533) and end as a silent upload does.
        port = self.ports["8443"]
        for target, method, framing in [
            ("/loop", "POST", "CDN-Loop: cloudflare; loops=16\r\nContent-Length: 3"),
            ("/foo", "FOO", "Content-Length: 3"),
            ("/%e", "POST", "CDN-Loop: cloudflare; loops=16\r\nContent-Length: 3"),
        ]:
            with self.subTest(method=method, target=target):
                request = head(target, framing).replace(b"POST ", method.encode() + b" ", 1)
                answer, kind, after, _ = send(port, [request + b"a"], 0)
                self.assert_cut(answer, kind, after, f"{method} {target}")
        self.assertEqual(self.uploads("/loop") + self.uploads("/foo"), [])

    def test_a_connection_that_sends_nothing_keeps_its_tls_close(self):
        sock = tls(self.ports["8443"], ["http/1.1"])
        try:
            start = time.monotonic()
            data, kind, at = wait(sock, GAP + 3)
        finally:
            sock.close()
        self.assertEqual((data, kind), (b"", "close_notify"))
        self.assertGreater(at - start, GAP - 0.5)

    def test_a_chunked_body_with_expect_reaches_the_app_with_its_length(self):
        sock = tls(self.ports["8443"], ["http/1.1"])
        try:
            sock.sendall(head("/expect", "Transfer-Encoding: chunked\r\nExpect: 100-continue"))
            data, _, _ = wait(sock, 5, raw=True)
            self.assertTrue(data.startswith(b"HTTP/1.1 100 Continue\r\n"), data)
            sock.sendall(b"3\r\nabc\r\n0\r\n\r\n")
            data, _, _ = wait(sock, 10)
        finally:
            sock.close()
        self.assertIn(b"got=3", data)
        (seen,) = self.uploads("/expect")
        self.assertEqual((seen["length"], seen["coding"], seen["expect"]), ("3", None, None))

    def test_a_body_past_memory_waits_on_disk(self):
        # Memory's 8 MiB fill inside the first piece, so only the disk holds
        # the body until the second.
        size = 12 * MIB
        pieces = [head("/disk", f"Content-Length: {size}") + b"d" * (10 * MIB), b"d" * (2 * MIB)]
        answer, _, _, last = send(self.ports["8443"], pieces, GAP / 2, answer_wait=30)
        self.assertIn(b"got=%d" % size, answer)
        (seen,) = self.uploads("/disk")
        self.assertGreaterEqual(seen["at"], last)

    def test_a_body_past_its_workspaces_share_passes_on_as_it_arrives(self):
        # 8 MiB in memory and the workspace's 16 MiB of disk, then the rest a
        # piece a second: on a busy machine the first piece can still be on
        # its way through Docker's port forward seconds after it was sent.
        size = 28 * MIB
        rest = [b"o" * (MIB // 4)] * 8
        pieces = [head("/overflow", f"Content-Length: {size}") + b"o" * (26 * MIB)] + rest
        answer, _, _, last = send(self.ports["8443"], pieces, GAP / 2, answer_wait=30)
        self.assertIn(b"got=%d" % size, answer)
        (seen,) = self.uploads("/overflow")
        self.assertLess(seen["at"], last, "the app got the body only once it was whole; want it passed on")

    def test_a_body_past_the_largest_gets_cloudflares_413(self):
        size = MAX_BODY + 1
        answer, kind, _, _ = send(self.ports["8443"], [head("/too-large", f"Content-Length: {size}"), b"t" * size], 0, answer_wait=30)
        status, _, body = answer.partition(b"\r\n\r\n")
        self.assertTrue(status.startswith(b"HTTP/1.1 413 Payload Too Large\r\n"), status)
        self.assertIn(b"\r\nConnection: close\r\n", status)
        self.assertIn(b"<center><h1>413 Payload Too Large</h1></center>", body)
        self.assertEqual(self.uploads("/too-large"), [])

    def test_an_unsized_body_past_the_largest_gets_the_same_413(self):
        # Past the workspace's share it goes on as it arrives, so the app has
        # part of it by the time it proves too large, and never the whole.
        def chunks(size):
            return b"".join(b"%x\r\n" % n + b"u" * n + b"\r\n" for n in [MIB] * (size // MIB) + [size % MIB] if n) + b"0\r\n\r\n"

        port = self.ports["8443"]
        answer, _, _, _ = send(port, [head("/unsized-largest", "Transfer-Encoding: chunked"), chunks(MAX_BODY)], 0, answer_wait=30)
        self.assertIn(b"got=%d" % MAX_BODY, answer)
        (seen,) = self.uploads("/unsized-largest")
        self.assertEqual((seen["coding"], seen["whole"]), ("chunked", True), "want it passed on as it arrives")

        declared, _, _, _ = send(port, [head("/declared", f"Content-Length: {MAX_BODY + 1}"), b"t" * (MAX_BODY + 1)], 0, answer_wait=30)
        answer, _, _, _ = send(port, [head("/unsized", "Transfer-Encoding: chunked"), chunks(MAX_BODY + 1)], 0, answer_wait=30)

        def shape(answer):
            """The answer but for its date and its ray."""
            return [line for line in answer.split(b"\r\n") if not line.lower().startswith((b"date:", b"cf-ray:"))]

        self.assertTrue(answer.startswith(b"HTTP/1.1 413 Payload Too Large\r\n"), answer[:200])
        self.assertEqual(shape(answer), shape(declared))
        deadline = time.monotonic() + 10
        while not self.uploads("/unsized") and time.monotonic() < deadline:
            time.sleep(0.05)
        (seen,) = self.uploads("/unsized")
        self.assertFalse(seen["whole"], "the app read a body past the largest as whole")

    def metrics(self):
        with urllib.request.urlopen(f"http://127.0.0.1:{self.ports['9102']}/metrics", timeout=5) as response:
            return response.read().decode()

    def held(self):
        """The bytes of bodies the edge holds now, in memory and on disk."""
        return sum(int(line.split()[-1]) for line in self.metrics().splitlines() if line.startswith("bex_edge_hold_bytes{"))

    def test_a_held_bodys_room_is_free_once_the_app_has_it(self):
        size = 12 * MIB  # past memory, so both rooms
        sock = tls(self.ports["8443"], ["http/1.1"])
        try:
            sock.sendall(head("/slow", f"Content-Length: {size}") + b"r" * size)
            deadline = time.monotonic() + 10
            while not any(s["bytes"] == size for s in self.uploads("/slow")) and time.monotonic() < deadline:
                time.sleep(0.05)
            # The app has read it and answers only two gaps later.
            deadline = time.monotonic() + GAP
            while (held := self.held()) and time.monotonic() < deadline:
                time.sleep(0.05)
            answer, _, _ = wait(sock, 4 * GAP)
        finally:
            sock.close()
        self.assertEqual(held, 0, "the edge held room for a body the app has read")
        self.assertIn(b"got=%d" % size, answer)

    def test_a_started_body_takes_room_as_it_arrives(self):
        bodies, room = 20, 4096  # hold.go's holdFirstStep
        socks = []
        try:
            for _ in range(bodies):
                socks.append(tls(self.ports["8443"], ["http/1.1"]))
                socks[-1].sendall(head("/started", f"Content-Length: {12 * MIB}") + b"s")
            deadline = time.monotonic() + GAP / 2
            while (held := self.held()) != bodies * room and time.monotonic() < deadline:
                time.sleep(0.02)
        finally:
            for sock in socks:
                sock.close()
        self.assertEqual(held, bodies * room, "a body's first byte takes the first step of the edge's room")
        self.assertEqual(self.uploads("/started"), [])

    def test_the_wait_for_the_answer_and_a_websocket_keep_no_gap(self):
        answer, _, _, _ = send(self.ports["8443"], [head("/slow", "Content-Length: 2") + b"ok"], 0, answer_wait=4 * GAP)
        self.assertIn(b"got=2", answer)
        sock = tls(self.ports["8443"], ["http/1.1"])
        try:
            key = base64.b64encode(os.urandom(16)).decode()
            sock.sendall(f"GET /ws HTTP/1.1\r\nHost: edge.test\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
                         f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n".encode())
            data, _, _ = wait(sock, 5)
            self.assertIn(b" 101 ", data.split(b"\r\n", 1)[0])
            time.sleep(2 * GAP)  # silent past the gap
            mask = os.urandom(4)
            sock.sendall(bytes([0x89, 0x80 | 4]) + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(b"ping")))
            sock.setblocking(True)
            sock.settimeout(5)
            self.assertEqual(sock.recv(6), b"\x8a\x04ping")
        finally:
            sock.close()

    def test_a_silent_http2_stream_is_reset_and_the_connection_serves_on(self):
        h2 = H2(self.ports["8443"])
        try:
            h2.post(1, "/h2-silent", 2048)
            h2.data(1, b"x" * 1024)
            frames = h2.frames(GAP + 3, 1)
            kinds = [(f[1], f[3]) for f in frames]
            self.assertTrue(frames and frames[-1][1] == 3, kinds)
            self.assertEqual(struct.unpack(">I", frames[-1][3])[0], 1, "want RST_STREAM PROTOCOL_ERROR")
            self.assertNotIn(1, [f[1] for f in frames], "the client got a status")
            self.assertGreater(frames[-1][0], GAP - 0.5)
            h2.post(3, "/h2-next", 2)
            h2.data(3, b"ok", end=True)
            frames = h2.frames(10, 3)
            self.assertIn(1, [f[1] for f in frames], "the connection's next stream got no answer")
        finally:
            h2.sock.close()
        self.assertEqual(self.uploads("/h2-silent"), [])
        self.assertEqual(len(self.uploads("/h2-next")), 1)

    def test_a_refusal_whose_http2_body_never_comes_is_reset_as_an_upload_is(self):
        # The plugin's refusals and the server's read the body over HTTP/2 too,
        # and a client that asks for 100 Continue reads none (w8-routine/553).
        loop = ("cdn-loop", "cloudflare; loops=16")
        h2 = H2(self.ports["8443"])
        try:
            for i, (method, path, header) in enumerate([
                ("POST", "/h2-loop", [loop]),
                ("FOO", "/h2-foo", [("expect", "100-continue")]),
                ("POST", "/%e", [loop, ("expect", "100-continue")]),
            ]):
                with self.subTest(method=method, path=path):
                    stream = 4 * i + 1
                    h2.post(stream, path, 3, method, header)
                    h2.data(stream, b"a")
                    frames = h2.frames(GAP + 3, stream)
                    self.assertEqual([f[1] for f in frames if f[1] != 8], [3], "want RST_STREAM alone")
                    self.assertEqual(struct.unpack(">I", frames[-1][3])[0], 1, "want PROTOCOL_ERROR")
                    self.assertGreater(frames[-1][0], GAP - 0.5)
                    h2.post(stream + 2, "/h2-after-refusal", 2)
                    h2.data(stream + 2, b"ok", end=True)
                    self.assertIn(1, [f[1] for f in h2.frames(10, stream + 2)], "the connection's next stream got no answer")
        finally:
            h2.sock.close()
        self.assertEqual(self.uploads("/h2-loop") + self.uploads("/h2-foo"), [])

    def test_the_hold_reports_its_room(self):
        metrics = self.metrics()
        self.assertIn(f'bex_edge_hold_limit_bytes{{store="disk"}} {POD_DISK}', metrics)
        self.assertIn('bex_edge_hold_bytes{store="memory"} ', metrics)
        self.assertIn("bex_edge_hold_overflows_total ", metrics)


if __name__ == "__main__":
    unittest.main()
