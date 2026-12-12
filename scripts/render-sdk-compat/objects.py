"""Walk object storage with the unmodified Render Python SDK (w22/074).

The client is render.experimental.storage.objects, the one render-sdk's README
documents for object storage, over Contract A's four routes (ADR112 D2). In
each region of REGIONS it puts a 0 B, a 1 B and a 5 MiB object under
sdk-compat/py-<run>/, the 5 MiB one as a stream with its size (the README's
second form). It lists them two to a page, so the cursor is followed. It gets
each one back and compares its sha256, its size and the content type it was put
with. It checks that the ETag is the MD5 of the bytes, deletes the objects, and
gets a deleted key, which must raise ClientError 404. Whatever failed, every key
the run put is then deleted, and a last list checks that no key of the run is
left.

Prints `PASS <step>` or `FAIL <step>: <error>`; the exit status is the number
of failed steps. Reads RENDER_API_KEY (a bex bearer token), RENDER_WORKSPACE_ID
and BEX_API_URL (the bare origin; the SDK appends /v1 itself).
"""

import hashlib
import io
import os
import secrets
import sys
import traceback

from render.client.errors import ClientError

REGIONS = ("frankfurt", "oregon")
MiB = 1024 * 1024
# (label, size, the content type it is put with, put as a stream)
OBJECTS = (
    ("0 B", 0, None, False),
    ("1 B", 1, "text/plain", False),
    ("5 MiB", 5 * MiB, "application/octet-stream", True),
)
# Two to a page, so the run's three keys take at least two pages.
PAGE = 2
# The fixture workspace holds few objects; a listing longer than this is a
# cursor that does not advance.
MAX_PAGES = 500


def sha256(data):
    return hashlib.sha256(data).hexdigest()


class Walk:
    def __init__(self, objects, owner, run):
        self.objects = objects
        self.owner = owner
        self.prefix = f"sdk-compat/py-{run}/"
        self.failures = 0
        self.attempted = set()  # (region, key) of every put tried, for cleanup
        self.stored = {}  # (region, key) -> the bytes of each put that returned

    def step(self, name, fn):
        try:
            detail = fn()
            print(f"PASS {name}" + (f" ({detail})" if detail else ""), flush=True)
        except Exception as exc:  # noqa: BLE001 - every failure is a grade
            self.failures += 1
            print(f"FAIL {name}: {type(exc).__name__}: {exc}", flush=True)
            if os.environ.get("SDK_COMPAT_TRACE"):
                traceback.print_exc()

    def key(self, region, label):
        return f"{self.prefix}{region}/{label.replace(' ', '')}.bin"

    def listing(self, region, limit):
        """Every object of the region, page by page: {key: size}, and the pages read."""
        found, cursor, pages = {}, None, 0
        while True:
            page = self.objects.list(owner_id=self.owner, region=region, cursor=cursor, limit=limit)
            pages += 1
            assert len(page.objects) <= limit, f"{len(page.objects)} objects on a page of {limit}"
            for obj in page.objects:
                found[obj.key] = obj.size
            if not page.has_next:
                return found, pages
            assert page.next_cursor, "hasNext without a nextCursor"
            assert pages < MAX_PAGES, f"still hasNext after {pages} pages"
            cursor = page.next_cursor

    def run(self):
        for region in REGIONS:
            try:
                self.region(region)
            finally:
                self.cleanup(region)
        return self.failures

    def region(self, region):
        for label, size, content_type, stream in OBJECTS:
            self.step(f"put {region} {label}" + (" (stream)" if stream else ""), lambda: self.put_one(region, label, size, content_type, stream))

        def listed():
            found, pages = self.listing(region, PAGE)
            mine = {k: v for k, v in found.items() if k.startswith(self.prefix)}
            want = {k: len(v) for (r, k), v in self.stored.items() if r == region}
            assert mine == want, f"listed {mine}, want {want}"
            assert pages >= 2 or len(found) <= PAGE, f"{len(found)} objects on {pages} page(s) of {PAGE}"
            return f"{len(want)} keys of the run with their sizes, {pages} pages of {PAGE}"

        self.step(f"list {region}", listed)
        for label, size, content_type, _ in OBJECTS:
            self.step(f"get {region} {label}", lambda: self.get_one(region, label, content_type))
        for label, *_ in OBJECTS:
            self.step(f"delete {region} {label}", lambda: self.delete_one(region, label))

        def deleted():
            try:
                self.objects.get(owner_id=self.owner, region=region, key=self.key(region, "1 B"))
            except ClientError as exc:
                assert exc.status_code == 404, f"ClientError {exc.status_code}: {exc}"
                return f"ClientError 404: {exc}"
            raise AssertionError("a get of a deleted key returned an object")

        self.step(f"get {region} a deleted key", deleted)

    def put_one(self, region, label, size, content_type, stream):
        data = secrets.token_bytes(size)
        key = self.key(region, label)
        body = io.BytesIO(data) if stream else data
        # Cleanup deletes the key whatever the call did.
        self.attempted.add((region, key))
        result = self.objects.put(owner_id=self.owner, region=region, key=key, data=body, size=size, content_type=content_type)
        self.stored[(region, key)] = data
        etag = (result.etag or "").strip('"')
        assert etag == hashlib.md5(data).hexdigest(), f"ETag {result.etag!r} is not the MD5 of the bytes"
        return f"sha256 {sha256(data)[:12]}, ETag the MD5"

    def get_one(self, region, label, content_type):
        key = self.key(region, label)
        want = self.stored.get((region, key))
        assert want is not None, "its put failed"
        got = self.objects.get(owner_id=self.owner, region=region, key=key)
        assert got.size == len(want), f"size {got.size}, want {len(want)}"
        have, need = sha256(got.data), sha256(want)
        assert have == need, f"sha256 {have[:12]}, want {need[:12]}"
        if content_type:
            assert got.content_type == content_type, f"content type {got.content_type!r}, want {content_type!r}"
        return f"{got.size} bytes, sha256 matches" + (f", {got.content_type}" if content_type else "")

    def delete_one(self, region, label):
        key = self.key(region, label)
        self.objects.delete(owner_id=self.owner, region=region, key=key)
        self.stored.pop((region, key), None)
        self.attempted.discard((region, key))

    def cleanup(self, region):
        for r, key in sorted(k for k in self.attempted if k[0] == region):
            try:
                self.objects.delete(owner_id=self.owner, region=r, key=key)
            except ClientError as exc:
                if exc.status_code != 404:  # a 404 is a put that stored nothing
                    print(f"cleanup: {r} {key}: ClientError {exc.status_code}: {exc}", file=sys.stderr, flush=True)
            except Exception as exc:  # noqa: BLE001 - reported, and the last list grades it
                print(f"cleanup: {r} {key}: {type(exc).__name__}: {exc}", file=sys.stderr, flush=True)
            self.stored.pop((r, key), None)
            self.attempted.discard((r, key))

        def left():
            found, pages = self.listing(region, 100)
            mine = sorted(k for k in found if k.startswith(self.prefix))
            assert not mine, f"left {mine}"
            return f"{len(found)} objects in the region, none of the run's"

        self.step(f"list {region}: no key of the run is left", left)


def main():
    from render import Render

    render = Render(base_url=os.environ["BEX_API_URL"])
    walk = Walk(render.experimental.storage.objects, os.environ["RENDER_WORKSPACE_ID"], secrets.token_hex(3))
    return walk.run()


if __name__ == "__main__":
    sys.exit(main())
