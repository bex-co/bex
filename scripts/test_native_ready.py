#!/usr/bin/env python3
"""Tests for scripts/lib/native_ready.py, which makes the native builds' ready copy."""

import hashlib
import io
import json
import os
import re
import stat
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts/lib"))
import native_ready  # noqa: E402

WHITEOUT = "SCHILY.xattr.user.overlay.whiteout"
OPAQUE = "SCHILY.xattr.user.overlay.opaque"


def write(path, body=b"x", mtime=1_700_000_000):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(body)
    os.utime(path, (mtime, mtime))


TOOLCHAINS = b"1" * 64 + b"\n" + b"2" * 64 + b"\n"


class Pack(unittest.TestCase):
    """Whiteouts are character devices, which only root makes: the tests name
    the files that stand for one, and native_ready sees those as devices."""

    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)
        self.state = Path(self.dir.name) / "state"
        for name in native_ready.STATE:
            if name not in (native_ready.BLOBS, native_ready.SNAPSHOTS):
                write(self.state / name, name.encode())
        write(self.state / native_ready.BLOBS / ("a" * 64))
        self.snapshots = self.state / native_ready.SNAPSHOTS
        self.whiteouts = set()
        self.xattrs = {}
        real = os.lstat

        def lstat(path):
            st = real(path)
            if str(path) in self.whiteouts:
                return mock.Mock(st_mode=stat.S_IFCHR, st_rdev=0, st_uid=0, st_gid=0, st_mtime=st.st_mtime,
                                 st_dev=st.st_dev, st_ino=st.st_ino, st_nlink=1, st_size=0)
            return st

        for target, fake in (
            ("os.lstat", lstat),
            ("os.listxattr", lambda path, follow_symlinks=True: list(self.xattrs.get(str(path), {}))),
            ("os.getxattr", lambda path, name, follow_symlinks=True: self.xattrs[str(path)][name]),
        ):
            patcher = mock.patch(target, fake)
            patcher.start()
            self.addCleanup(patcher.stop)

    def whiteout(self, path):
        write(path, b"")
        self.whiteouts.add(str(path))

    def pack(self, toolchains=TOOLCHAINS):
        out = io.BytesIO()
        with tarfile.open(fileobj=out, mode="w|", format=tarfile.PAX_FORMAT) as tar:
            native_ready.Packer(self.state, tar).pack("moby/buildkit:v1@sha256:1", toolchains)
        out.seek(0)
        with tarfile.open(fileobj=out) as tar:
            members = tar.getmembers()
            self.bodies = {m.name: tar.extractfile(m).read() for m in members if m.isreg()}
        self.order = [m.name for m in members]
        return {m.name: m for m in members}

    def test_a_whiteout_crosses_the_outer_overlay(self):
        """A file taken out of a lower layer stays out: a plain file with the
        mark a nested overlay reads, in a directory and a layer that say so."""
        layer = self.snapshots / "7/fs"
        self.whiteout(layer / "opt/bex/gone")
        write(layer / "opt/kept/file")
        members = self.pack()
        base = native_ready.SNAPSHOTS + "/7/fs"
        gone = members[base + "/opt/bex/gone"]
        self.assertTrue(gone.isreg())
        self.assertEqual((gone.size, gone.pax_headers.get(WHITEOUT)), (0, "y"))
        for name, mark in ((base, "x"), (base + "/opt/bex", "x"), (base + "/opt", None), (base + "/opt/kept", None)):
            self.assertEqual(members[name].pax_headers.get(OPAQUE), mark, name)

    def test_an_opaque_directory_keeps_its_mark_under_the_name_a_build_reads(self):
        layer = self.snapshots / "7/fs"
        write(layer / "new/file")
        self.xattrs[str(layer / "new")] = {"trusted.overlay.opaque": b"y"}
        self.assertEqual(self.pack()[native_ready.SNAPSHOTS + "/7/fs/new"].pax_headers.get(OPAQUE), "y")
        self.whiteout(layer / "new/gone")
        with self.assertRaises(SystemExit):
            self.pack()

    def test_the_same_file_is_stored_once(self):
        """Several toolchains hold the same ffmpeg. Its twins are links, and a
        file that differs in anything a build can see is not one."""
        body = os.urandom(native_ready.TWIN_BYTES + 1)
        for snapshot, mtime in (("1", 1_700_000_000), ("2", 1_700_000_000), ("3", 1_600_000_000)):
            write(self.snapshots / snapshot / "fs/ffmpeg", body, mtime)
        write(self.snapshots / "4/fs/ffmpeg", body)
        (self.snapshots / "4/fs/ffmpeg").chmod(0o755)
        members = self.pack()
        at = lambda n: members[f"{native_ready.SNAPSHOTS}/{n}/fs/ffmpeg"]  # noqa: E731
        self.assertTrue(at(2).islnk())
        self.assertEqual(at(2).linkname, at(1).name)
        self.assertEqual([at(n).isreg() for n in (1, 3, 4)], [True] * 3)

    def test_the_marker_comes_last_and_counts_what_the_seed_checks(self):
        for snapshot in "12":
            write(self.snapshots / snapshot / "fs/file")
        write(self.state / "buildkitd.lock")
        write(self.state / "history.db")
        members = self.pack()
        self.assertEqual(self.order[-2:], ["bex-toolchains", "bex-ready"])
        self.assertEqual(self.bodies["bex-toolchains"], TOOLCHAINS)
        self.assertEqual(self.bodies["bex-ready"], b"1 moby/buildkit:v1@sha256:1 2 1\n")
        self.assertNotIn("history.db", members)
        for name in native_ready.STATE:
            self.assertIn(name, members)

    def test_a_list_that_names_no_toolchain_is_refused(self):
        """A build on a toolchain it is listed for keeps no cache of its own."""
        write(self.snapshots / "1/fs/file")
        for bad in (b"", b"\n", TOOLCHAINS[:-1], b"node\n"):
            with self.assertRaises(SystemExit):
                self.pack(bad)

    def test_a_state_with_nothing_in_it_is_refused(self):
        self.snapshots.mkdir(parents=True)
        with self.assertRaises(SystemExit):
            self.pack()


class Dates(unittest.TestCase):
    def test_every_step_is_dated_and_the_digests_still_name_the_blobs(self):
        with tempfile.TemporaryDirectory() as d:
            os.makedirs(f"{d}/blobs/sha256")
            manifests = []
            for tag in ("node", "python"):
                config = native_ready.write_blob(d, {"layers": [{"blob": "sha256:1"}], "records": [
                    {"digest": tag, "layers": [{"layer": 0, "createdAt": "2026-12-28T00:00:00Z"}]},
                    {"digest": "input"},
                    {"digest": "chain", "chains": [{"layers": [0], "createdAt": "2026-12-28T00:00:00Z"}]},
                ]})
                manifest = native_ready.write_blob(d, {"config": {"mediaType": "cacheconfig", **config}, "layers": []})
                manifests.append({**manifest, "annotations": {"org.opencontainers.image.ref.name": tag}})
            Path(d, "index.json").write_text(json.dumps({"manifests": manifests}))
            self.assertEqual(native_ready.date_cache(d, "2126-12-28T00:00:00Z"), 4)
            for descriptor in json.loads(Path(d, "index.json").read_text())["manifests"]:
                self.assertIn("annotations", descriptor)
                manifest = self.blob(d, descriptor)
                config = self.blob(d, manifest["config"])
                dates = re.findall(r'"createdAt": "([^"]+)"', json.dumps(config))
                self.assertEqual(dates, ["2126-12-28T00:00:00Z"] * 2)

    def blob(self, d, descriptor):
        body = native_ready.read_blob(d, descriptor["digest"])
        self.assertEqual("sha256:" + hashlib.sha256(body).hexdigest(), descriptor["digest"])
        self.assertEqual(len(body), descriptor["size"])
        return json.loads(body)


class Pin(unittest.TestCase):
    IMAGE = "ghcr.io/bex-co/bex-cnb-run"
    MANIFEST = ROOT / "deploy/gitops/base/native-ready.yaml"

    def test_the_daemonset_takes_the_digest_and_the_key_and_nothing_else(self):
        with tempfile.TemporaryDirectory() as d:
            path = Path(d, "native-ready.yaml")
            before = self.MANIFEST.read_text()
            path.write_text(before)
            native_ready.pin(path, self.IMAGE, "sha256:" + "a" * 64, "b" * 64)
            changed = [line.strip() for line in path.read_text().splitlines() if line not in before.splitlines()]
            self.assertEqual(changed, [f'bex.co/native-ready-key: "{"b" * 64}"', f"reference: {self.IMAGE}@sha256:{'a' * 64}"])
            for bad in (("latest", "b" * 64), ("sha256:" + "a" * 64, "")):
                with self.assertRaises(SystemExit):
                    native_ready.pin(path, self.IMAGE, *bad)
            path.write_text(before.replace("reference:", "image:"))
            with self.assertRaises(SystemExit):
                native_ready.pin(path, self.IMAGE, "sha256:" + "a" * 64, "b" * 64)


class Lockstep(unittest.TestCase):
    """What the publisher, the operator and the manifests each say of the copy."""

    def source(self, path):
        return (ROOT / path).read_text()

    def constant(self, name):
        return re.search(rf'\b{name}\s+= "([^"]+)"', self.source("lego/operator/internal/build/nativeready.go"))[1]

    def test_the_layout_and_the_marker_are_the_seeds(self):
        self.assertEqual(self.constant("nativeReadyFormat"), native_ready.FORMAT)
        for name in (native_ready.MARKER, native_ready.TOOLCHAINS):
            self.assertIn(f'nativeReadyMount + "/{name}"', self.source("lego/operator/internal/build/nativeready.go"))

    def test_the_daemonset_mounts_what_builds_mount(self):
        manifest = self.source("deploy/gitops/base/native-ready.yaml")
        self.assertIn(f"\n  name: {self.constant('NativeReadyDaemonSet')}\n", manifest)
        self.assertIn(f"\n        - name: {self.constant('NativeReadyVolume')}\n          image:\n", manifest)
        self.assertIn(f"cat {self.constant('nativeReadyMount')}/{native_ready.MARKER};", manifest)

    def test_the_policy_admits_the_operators_image_and_volume(self):
        policy = self.source("deploy/gitops/base/operator-workload-admission.yaml")
        pattern = re.search(r"nativeReadyImage = regexp.MustCompile\(`([^`]+)`\)", self.source("lego/operator/internal/build/nativeready.go"))[1]
        admitted = re.search(r"v\.image\.\?reference\.orValue\(''\)\.matches\('([^']+)'\)", policy)[1]
        self.assertEqual(admitted.replace("[.]", r"\."), pattern)
        self.assertIn(f"v.name == '{self.constant('NativeReadyVolume')}'", policy)


if __name__ == "__main__":
    unittest.main()
