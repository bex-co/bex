"""Offline tests of the SDK harness's objects walk (w22/074).

Needs the pinned render-sdk (python_sdk_version in scripts/render-sdk-compat.sh)
and runs as the scripts workflow runs it:

    python -m unittest discover -s scripts/render-sdk-compat -p 'test_*.py'

Each test walks a fake of Contract A (ADR112 D2) on a loopback port: the four
routes mint URLs to the same server, which stores the bytes as a presigned
Wasabi URL does, refusing a body whose length is not the one the URL signs.
With SDK_COMPAT_TS_DIR set to a directory holding node_modules/@renderinc/sdk,
objects.mjs walks the same fake.
"""

import base64
import contextlib
import datetime
import hashlib
import io
import json
import os
import pathlib
import shutil
import subprocess
import threading
import unittest
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from render import Render

import objects

OWNER = "tea-d0000000000000000000"
REGIONS = ("frankfurt", "oregon")
HERE = pathlib.Path(__file__).resolve().parent


class FakeStore:
    """Contract A over an in-memory store. The knobs are the faults a test asks for."""

    def __init__(self, corrupt_get=False, keep_on_delete=False, max_size_extra=0, list_size_extra=0):
        self.objects = {}  # (region, key) -> (bytes, content type)
        self.uploads = []  # (key, Content-Length, Transfer-Encoding) of each presigned PUT
        self.api_paths = []
        self.corrupt_get = corrupt_get
        self.keep_on_delete = keep_on_delete
        self.max_size_extra = max_size_extra
        self.list_size_extra = list_size_extra
        store = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                store.route(self, "GET")

            def do_PUT(self):
                store.route(self, "PUT")

            def do_DELETE(self):
                store.route(self, "DELETE")

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()

    @staticmethod
    def answer(handler, status, document=None, headers=None, body=b""):
        if document is not None:
            body = json.dumps(document).encode()
            headers = {"Content-Type": "application/json", **(headers or {})}
        handler.send_response(status)
        for name, value in (headers or {}).items():
            handler.send_header(name, value)
        handler.send_header("Content-Length", str(len(body)))
        handler.end_headers()
        handler.wfile.write(body)

    def expires(self):
        return (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(minutes=15)).isoformat()

    def route(self, handler, method):
        url = urllib.parse.urlsplit(handler.path)
        parts = url.path.split("/")
        if parts[1] == "v1":
            self.api_paths.append(f"{method} {url.path}")
            return self.api(handler, method, parts, urllib.parse.parse_qs(url.query))
        # /store/<region>/<quoted key>
        region, key = parts[2], urllib.parse.unquote(parts[3])
        if method == "PUT":
            return self.upload(handler, region, key, int(urllib.parse.parse_qs(url.query)["size"][0]))
        data, content_type = self.objects[(region, key)]
        if self.corrupt_get and data:
            data = bytes([data[0] ^ 1]) + data[1:]
        self.answer(handler, 200, headers={"Content-Type": content_type or "binary/octet-stream"}, body=data)

    def upload(self, handler, region, key, size):
        length = handler.headers.get("Content-Length")
        chunked = handler.headers.get("Transfer-Encoding")
        self.uploads.append((key, length, chunked))
        if chunked or length is None or int(length) != size:
            handler.rfile.read(int(length or 0))
            return self.answer(handler, 400, body=b"<Error><Code>BadRequest</Code></Error>")
        data = handler.rfile.read(size)
        self.objects[(region, key)] = (data, handler.headers.get("Content-Type"))
        self.answer(handler, 200, headers={"ETag": f'"{hashlib.md5(data).hexdigest()}"'})

    def api(self, handler, method, parts, query):
        # /v1/objects/<owner>/<region>[/<key>]
        region = parts[4]
        if parts[3] != OWNER or region not in REGIONS:
            return self.answer(handler, 404, {"id": "not_found", "message": "not found"})
        if len(parts) == 5:
            return self.list(handler, region, query)
        key = urllib.parse.unquote("/".join(parts[5:]))
        quoted = urllib.parse.quote(key, safe="")
        if method == "PUT":
            size = json.loads(handler.rfile.read(int(handler.headers["Content-Length"])))["sizeBytes"]
            return self.answer(
                handler,
                200,
                {
                    "url": f"{self.url}/store/{region}/{quoted}?size={size}",
                    "expiresAt": self.expires(),
                    "maxSizeBytes": size + self.max_size_extra,
                },
            )
        if (region, key) not in self.objects:
            return self.answer(handler, 404, {"id": "not_found", "message": "object not found"})
        if method == "GET":
            return self.answer(handler, 200, {"url": f"{self.url}/store/{region}/{quoted}", "expiresAt": self.expires()})
        if not self.keep_on_delete:
            del self.objects[(region, key)]
        self.answer(handler, 204)

    def list(self, handler, region, query):
        keys = sorted(k for r, k in self.objects if r == region)
        if "cursor" in query:
            after = base64.b64decode(query["cursor"][0]).decode()
            keys = [k for k in keys if k > after]
        limit = int(query.get("limit", ["20"])[0])
        page, more = keys[:limit], len(keys) > limit
        items = [
            {
                "cursor": base64.b64encode(k.encode()).decode(),
                "object": {"key": k, "sizeBytes": len(self.objects[(region, k)][0]) + self.list_size_extra, "lastModified": self.expires()},
            }
            for k in page
        ]
        document = {"items": items, "hasNext": more}
        if more:
            document["nextCursor"] = items[-1]["cursor"]
        self.answer(handler, 200, document)


def walk(store):
    """Run objects.py's walk against store: (failures, output, the walk's key prefix)."""
    client = Render(token="t", base_url=store.url).experimental.storage.objects
    w = objects.Walk(client, OWNER, "abc123")
    out = io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
        failures = w.run()
    return failures, out.getvalue(), w.prefix


def lines(output, verdict):
    return [line for line in output.splitlines() if line.startswith(verdict)]


class FakeCase(unittest.TestCase):
    def fake(self, **faults):
        store = FakeStore(**faults)
        self.addCleanup(store.close)
        return store


class Store(FakeCase):
    def test_a_faithful_store_passes_every_step_and_holds_nothing_of_the_run_after(self):
        store = self.fake()
        failures, out, prefix = walk(store)
        self.assertEqual(lines(out, "FAIL"), [])
        self.assertEqual(failures, 0)
        # per region: three puts, a list, three gets, three deletes, the deleted get and the last list
        self.assertEqual(len(lines(out, "PASS")), 24, out)
        self.assertIn("PASS get oregon a deleted key (ClientError 404:", out)
        self.assertIn("PASS list frankfurt (3 keys of the run with their sizes, 2 pages of 2)", out)
        self.assertEqual(store.objects, {})
        # The 5 MiB stream went up with its length, never chunked, as a presigned URL needs.
        self.assertIn((f"{prefix}oregon/5MiB.bin", str(5 * objects.MiB), None), store.uploads)
        # The SDK sends the key's slashes escaped, in one path segment.
        self.assertIn(f"PUT /v1/objects/{OWNER}/frankfurt/sdk-compat%2Fpy-abc123%2Ffrankfurt%2F1B.bin", store.api_paths)

    def test_a_corrupted_download_fails_its_get_on_the_sha256(self):
        store = self.fake(corrupt_get=True)
        failures, out, _ = walk(store)
        failed = lines(out, "FAIL")
        self.assertEqual(failures, 4, out)
        self.assertEqual([line.split(":")[0] for line in failed], [f"FAIL get {r} {s}" for r in REGIONS for s in ("1 B", "5 MiB")])
        self.assertTrue(all("sha256" in line for line in failed), failed)
        self.assertEqual(store.objects, {})

    def test_a_delete_that_keeps_the_object_fails_the_deleted_get_and_the_last_list(self):
        failures, out, _ = walk(self.fake(keep_on_delete=True))
        self.assertEqual(
            [line.split(" (")[0].split(":")[0] for line in lines(out, "FAIL")],
            [f"FAIL {what}" for r in REGIONS for what in (f"get {r} a deleted key", f"list {r}")],
        )
        self.assertIn("a get of a deleted key returned an object", out)
        self.assertEqual(failures, 4)

    def test_a_listing_with_wrong_sizes_fails_the_list(self):
        failures, out, _ = walk(self.fake(list_size_extra=1))
        self.assertEqual([line.split(":")[0] for line in lines(out, "FAIL")], [f"FAIL list {r}" for r in REGIONS])
        self.assertIn("/5MiB.bin': 5242881", out)
        self.assertEqual(failures, 2)

    def test_a_url_signed_for_another_size_fails_each_put_and_stores_nothing(self):
        store = self.fake(max_size_extra=1)
        failures, out, _ = walk(store)
        puts = [line for line in lines(out, "FAIL") if line.startswith("FAIL put ")]
        self.assertEqual(len(puts), 6, out)
        self.assertTrue(all("does not match expected size" in line for line in puts), puts)
        self.assertGreater(failures, 6)
        self.assertEqual(store.uploads, [], "the SDK refuses before it uploads")
        self.assertIn("PASS list oregon: no key of the run is left", out)


@unittest.skipUnless(os.environ.get("SDK_COMPAT_TS_DIR"), "SDK_COMPAT_TS_DIR names no @renderinc/sdk install")
class TypeScript(FakeCase):
    def run_mjs(self, store):
        workdir = pathlib.Path(os.environ["SDK_COMPAT_TS_DIR"])
        shutil.copy(HERE / "objects.mjs", workdir / "objects.mjs")
        env = {**os.environ, "BEX_API_URL": store.url, "RENDER_API_KEY": "t", "RENDER_WORKSPACE_ID": OWNER}
        return subprocess.run(["node", "objects.mjs"], cwd=workdir, env=env, capture_output=True, text=True, timeout=120)

    def test_a_faithful_store_passes_every_step_and_holds_nothing_of_the_run_after(self):
        store = self.fake()
        done = self.run_mjs(store)
        self.assertEqual(lines(done.stdout, "FAIL"), [], done.stdout + done.stderr)
        self.assertEqual((done.returncode, len(lines(done.stdout, "PASS"))), (0, 24), done.stdout)
        self.assertIn("PASS list oregon (3 keys of the run with their sizes, 2 pages of 2)", done.stdout)
        self.assertEqual(store.objects, {})
        streamed = [(length, chunked) for key, length, chunked in store.uploads if key.endswith("oregon/5MiB.bin")]
        self.assertEqual(streamed, [(str(5 * objects.MiB), None)])

    def test_each_fault_fails_the_steps_that_see_it(self):
        for faults, failed in (
            ({"corrupt_get": True}, [f"FAIL get {r} {s}" for r in REGIONS for s in ("1 B", "5 MiB")]),
            ({"list_size_extra": 1}, [f"FAIL list {r}" for r in REGIONS]),
            # The second failure in each region is its last list, which finds the kept keys.
            ({"keep_on_delete": True}, [f"FAIL {s}" for r in REGIONS for s in (f"get {r} a deleted key", f"list {r}")]),
        ):
            with self.subTest(**faults):
                done = self.run_mjs(self.fake(**faults))
                self.assertEqual([line.split(":")[0] for line in lines(done.stdout, "FAIL")], failed, done.stdout)
                self.assertEqual(done.returncode, len(failed))


if __name__ == "__main__":
    unittest.main()
