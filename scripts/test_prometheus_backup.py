#!/usr/bin/env python3
"""The Prometheus block backup uploads each block once and deletes only what the
bucket holds elsewhere (w7/m1096).

The CronJob in deploy/gitops/charts/prometheus-backup runs blocks.py (decide and
pack) and s3.sh (list, upload, delete) as they are in git. These tests run the
same files: blocks.py's rules on their own, and the whole run against a
file-backed stand-in for the aws CLI, twice, as two scheduled runs would.

Run: python3 -B -m unittest scripts/test_prometheus_backup.py -v
"""

from __future__ import annotations

import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tarfile
import tempfile
import textwrap
import unittest
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "deploy/gitops/charts/prometheus-backup"

_spec = importlib.util.spec_from_file_location("blocks", CHART / "blocks.py")
blocks = importlib.util.module_from_spec(_spec)
sys.modules["blocks"] = blocks  # dataclasses resolve annotations through it
_spec.loader.exec_module(blocks)

HOUR = 3600 * 1000
DAY = 24 * HOUR
NOW = 1_798_380_000_000  # 2026-12-27T13:20Z


def ulid(n: int) -> str:
    """A valid, sortable ULID: n orders them."""
    return f"01MA{n:022d}"


def block(n: int, min_h: int, max_h: int, sources=None, size=100) -> "blocks.Block":
    """A block whose times are hours before NOW."""
    srcs = frozenset(ulid(s) for s in (sources or [n]))
    return blocks.Block(ulid(n), NOW - min_h * HOUR, NOW - max_h * HOUR, srcs, size)


def remote(b: "blocks.Block", suffix=".age") -> "blocks.Remote":
    r = blocks.parse_key(b.key() + suffix)
    assert r is not None
    return r


class KeyTest(unittest.TestCase):
    def test_key_round_trips_with_and_without_age(self):
        b = block(5, 6, 4, sources=[3, 4, 5])
        for suffix in ("", ".age"):
            r = blocks.parse_key(b.key() + suffix)
            self.assertEqual((r.ulid, r.min_time, r.max_time, r.lineage),
                             (b.ulid, b.min_time, b.max_time, ulid(3)))

    def test_other_objects_are_not_blocks(self):
        for name in (".bex-security-probe/x", "README", ulid(1) + ".tar.gz",
                     f"{ulid(1)}_1_2_{ulid(1)}.tar", f"{ulid(1)}_1_2_{ulid(1)}.tar.gz.bak"):
            self.assertIsNone(blocks.parse_key(name), name)


class PlanTest(unittest.TestCase):
    def test_first_run_uploads_every_block_and_deletes_nothing(self):
        local = [block(1, 6, 4), block(2, 4, 2), block(3, 2, 0)]
        p = blocks.plan(local, [], NOW)
        self.assertEqual([b.ulid for b in p.uploads], [ulid(3), ulid(2), ulid(1)])
        self.assertEqual(p.deletes, [])

    def test_a_block_already_in_the_bucket_is_not_uploaded_again(self):
        local = [block(1, 6, 4), block(2, 4, 2)]
        p = blocks.plan(local, [remote(local[0]), remote(local[1], suffix="")], NOW)
        self.assertEqual(p.uploads, [])
        self.assertEqual(p.deletes, [])

    def test_compaction_deletes_its_sources_only_with_the_result(self):
        a, b, c = block(1, 6, 4), block(2, 4, 2), block(3, 2, 0)
        merged = block(4, 6, 0, sources=[1, 2, 3])
        p = blocks.plan([merged], [remote(a), remote(b)], NOW)
        self.assertEqual([u.ulid for u in p.uploads], [merged.ulid])
        self.assertEqual(sorted(p.deletes), sorted([(remote(a).key, [merged.ulid]), (remote(b).key, [merged.ulid])]))

    def test_a_replacement_that_does_not_fit_this_run_keeps_its_sources(self):
        a = block(1, 60, 58)
        merged = block(4, 60, 54, sources=[1, 2, 3], size=10)
        newer = block(5, 2, 0, size=10)
        p = blocks.plan([merged, newer], [remote(a)], NOW, budget_bytes=10)
        self.assertEqual([u.ulid for u in p.uploads], [newer.ulid])
        self.assertEqual(p.deletes, [])

    def test_a_replacement_already_in_the_bucket_deletes_what_it_replaced(self):
        # An earlier run uploaded the merged block but failed before deleting.
        a = block(1, 6, 4)
        merged = block(4, 6, 0, sources=[1, 2, 3])
        p = blocks.plan([merged], [remote(a), remote(merged)], NOW)
        self.assertEqual(p.uploads, [])
        self.assertEqual(p.deletes, [(remote(a).key, [merged.ulid])])

    def test_an_intermediate_block_compacted_before_any_run_still_goes(self):
        # A 6h block was uploaded; it was compacted into an 18h block and that
        # into a 54h block in one pass, so the 54h block's parents do not name
        # it. Its level-1 sources still do.
        six = block(30, 54, 48, sources=[1, 2, 3])
        big = block(40, 54, 0, sources=list(range(1, 28)))
        p = blocks.plan([big], [remote(six)], NOW)
        self.assertEqual(p.deletes, [(remote(six).key, [big.ulid])])

    def test_an_empty_server_against_a_full_bucket_deletes_nothing(self):
        bucket = [remote(block(n, 10 * n, 10 * n - 2)) for n in range(1, 10)]
        p = blocks.plan([], bucket, NOW)
        self.assertEqual(p.uploads, [])
        self.assertEqual(p.deletes, [])

    def test_a_block_the_server_no_longer_has_is_kept(self):
        gone = block(1, 30, 28)
        p = blocks.plan([block(2, 2, 0)], [remote(gone)], NOW)
        self.assertEqual(p.deletes, [])

    def test_another_servers_overlapping_block_is_kept(self):
        # Two clusters backing up at once: same hours, different lineage.
        theirs = block(1, 6, 0)
        ours = block(50, 6, 0, sources=[40, 41, 42])
        p = blocks.plan([ours], [remote(theirs)], NOW)
        self.assertEqual(p.deletes, [])

    def test_blocks_past_retention_are_deleted_and_never_uploaded(self):
        old = block(1, 33 * 24, 32 * 24)
        edge = block(2, 31 * 24, 31 * 24 - 1)
        p = blocks.plan([old, edge], [remote(old)], NOW)
        self.assertEqual(p.deletes, [(remote(old).key, None)])
        self.assertEqual([u.ulid for u in p.uploads], [edge.ulid])
        p = blocks.plan([block(3, 33 * 24, 32 * 24)], [], NOW)
        self.assertEqual(p.uploads, [])

    def test_the_budget_takes_the_newest_blocks_first_and_at_least_one(self):
        local = [block(1, 60, 54, size=6), block(2, 54, 48, size=6), block(3, 2, 0, size=6)]
        p = blocks.plan(local, [], NOW, budget_bytes=13)
        self.assertEqual([u.ulid for u in p.uploads], [ulid(3), ulid(2)])
        p = blocks.plan(local, [], NOW, budget_bytes=1)
        self.assertEqual([u.ulid for u in p.uploads], [ulid(3)])


def write_block(data: Path, n: int, min_h: int, max_h: int, sources=None) -> Path:
    d = data / ulid(n)
    (d / "chunks").mkdir(parents=True)
    meta = {"ulid": ulid(n), "minTime": NOW - min_h * HOUR, "maxTime": NOW - max_h * HOUR,
            "stats": {"numSamples": 1}, "compaction": {"level": 1, "sources": [ulid(s) for s in (sources or [n])]},
            "version": 1}
    (d / "meta.json").write_text(json.dumps(meta, indent="\t"))
    (d / "index").write_bytes(os.urandom(512))
    (d / "chunks" / "000001").write_bytes(os.urandom(2048))
    return d


class LocalBlocksTest(unittest.TestCase):
    def test_only_closed_blocks_are_read(self):
        with tempfile.TemporaryDirectory() as tmp:
            data = Path(tmp)
            write_block(data, 1, 6, 4)
            write_block(data, 2, 4, 2, sources=[2]).rename(data / f"{ulid(2)}.tmp-for-creation")
            write_block(data, 3, 4, 2).rename(data / f"{ulid(3)}.tmp-for-deletion")
            (data / "wal").mkdir()
            (data / "chunks_head").mkdir()
            (data / ulid(4)).mkdir()  # no meta.json yet
            got = blocks.local_blocks(str(data))
            self.assertEqual([b.ulid for b in got], [ulid(1)])
            self.assertEqual(got[0].size, 512 + 2048 + len((data / ulid(1) / "meta.json").read_bytes()))


class PackTest(unittest.TestCase):
    def test_pack_writes_the_whole_block_under_its_key(self):
        with tempfile.TemporaryDirectory() as tmp:
            data, out = Path(tmp, "data"), Path(tmp, "out")
            out.mkdir()
            write_block(data, 1, 6, 4)
            (b,) = blocks.local_blocks(str(data))
            path = blocks.pack(b, str(out))
            self.assertEqual(Path(path).name, b.key())
            with tarfile.open(path) as tar:
                self.assertEqual(sorted(tar.getnames()),
                                 sorted([b.ulid, f"{b.ulid}/chunks", f"{b.ulid}/chunks/000001",
                                         f"{b.ulid}/index", f"{b.ulid}/meta.json"]))

    def test_a_block_compacted_away_while_read_is_skipped_whole(self):
        with tempfile.TemporaryDirectory() as tmp:
            data, out = Path(tmp, "data"), Path(tmp, "out")
            out.mkdir()
            d = write_block(data, 1, 6, 4)
            (b,) = blocks.local_blocks(str(data))
            real = tarfile.TarFile.gettarinfo
            calls = []

            def vanish_midway(self, name=None, *a, **kw):
                calls.append(name)
                if len(calls) == 3:
                    shutil.rmtree(d)  # Prometheus deletes the block mid-read
                return real(self, name, *a, **kw)

            with mock.patch.object(tarfile.TarFile, "gettarinfo", vanish_midway):
                self.assertIsNone(blocks.pack(b, str(out)))
            self.assertEqual(os.listdir(out), [])


FAKE_AWS = textwrap.dedent("""\
    #!/usr/bin/env python3
    # A file-backed stand-in for the aws CLI: s3://<bucket>/<key> is $FAKE_S3/<bucket>/<key>.
    import os, shutil, sys
    args = sys.argv[1:]
    if args[:2] == ["configure", "set"]:
        sys.exit(0)
    if args[0] == "--endpoint-url":
        args = args[2:]
    root = os.environ["FAKE_S3"]
    with open(os.path.join(root, "calls.log"), "a") as log:
        log.write(" ".join(args) + "\\n")
    def path(url):
        assert url.startswith("s3://"), url
        return os.path.join(root, url[5:])
    flags = [a for a in args if not a.startswith("--only")]
    if flags[:2] == ["s3api", "list-objects-v2"]:
        bucket = flags[flags.index("--bucket") + 1]
        prefix = flags[flags.index("--prefix") + 1]
        keys = []
        for dirpath, _, files in os.walk(os.path.join(root, bucket)):
            for f in files:
                key = os.path.relpath(os.path.join(dirpath, f), os.path.join(root, bucket))
                if key.startswith(prefix):
                    keys.append(key)
        print("\\t".join(sorted(keys)) if keys else "None")
    elif flags[:2] == ["s3", "cp"]:
        if os.environ.get("FAKE_S3_FAIL") and os.environ["FAKE_S3_FAIL"] in flags[3]:
            sys.exit("upload failed")
        os.makedirs(os.path.dirname(path(flags[3])), exist_ok=True)
        shutil.copyfile(flags[2], path(flags[3]))
    elif flags[:2] == ["s3", "rm"]:
        os.unlink(path(flags[2]))
    else:
        sys.exit("fake aws: unsupported " + " ".join(args))
""")


class RunTest(unittest.TestCase):
    """The CronJob's three steps in order, against a file-backed bucket."""

    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.data = self.tmp / "data"
        self.data.mkdir()
        self.s3 = self.tmp / "s3"
        (self.s3 / "bex-tfstate").mkdir(parents=True)
        bindir = self.tmp / "bin"
        bindir.mkdir()
        (bindir / "aws").write_text(FAKE_AWS)
        (bindir / "aws").chmod(0o755)
        self.env = {**os.environ, "PATH": f"{bindir}:{os.environ['PATH']}", "FAKE_S3": str(self.s3),
                    "S3_ENDPOINT": "https://s3.example", "S3_BUCKET": "bex-tfstate", "HOME": str(self.tmp)}

    def bucket(self) -> list[str]:
        d = self.s3 / "bex-tfstate" / "prometheus-blocks"
        return sorted(os.listdir(d)) if d.exists() else []

    def run_backup(self, now=NOW, fail=None) -> subprocess.CompletedProcess:
        work = Path(tempfile.mkdtemp(dir=self.tmp))
        env = dict(self.env, **({"FAKE_S3_FAIL": fail} if fail else {}))
        sh = lambda *a: subprocess.run(["bash", str(CHART / "s3.sh"), *a, str(work)], env=env,
                                       capture_output=True, text=True)
        listed = sh("list")
        self.assertEqual(listed.returncode, 0, listed.stderr)
        packed = subprocess.run(["python3", "-I", str(CHART / "blocks.py"), "--data", str(self.data),
                                 "--remote", str(work / "remote.txt"), "--out", str(work), "--now-ms", str(now)],
                                env=env, capture_output=True, text=True)
        self.assertEqual(packed.returncode, 0, packed.stderr)
        return sh("upload")

    def test_two_runs_upload_every_block_once(self):
        for n, (lo, hi) in enumerate([(6, 4), (4, 2), (2, 0)], start=1):
            write_block(self.data, n, lo, hi)
        first = self.run_backup()
        self.assertEqual(first.returncode, 0, first.stderr)
        self.assertEqual([k.split("_")[0] for k in self.bucket()], [ulid(1), ulid(2), ulid(3)])
        uploaded = self.bucket()
        second = self.run_backup()
        self.assertEqual(second.returncode, 0, second.stderr)
        self.assertIn("uploaded 0, deleted 0", second.stdout)
        self.assertEqual(self.bucket(), uploaded)

    def test_compaction_replaces_its_sources_in_the_bucket(self):
        for n, (lo, hi) in enumerate([(6, 4), (4, 2)], start=1):
            write_block(self.data, n, lo, hi)
        self.assertEqual(self.run_backup().returncode, 0)
        shutil.rmtree(self.data / ulid(1))
        shutil.rmtree(self.data / ulid(2))
        # Block 3 was cut and compacted with 1 and 2 before this run saw it.
        write_block(self.data, 4, 6, 0, sources=[1, 2, 3])
        run = self.run_backup()
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual([k.split("_")[0] for k in self.bucket()], [ulid(4)])

    def test_an_empty_server_deletes_nothing_from_a_full_bucket(self):
        for n, (lo, hi) in enumerate([(6, 4), (4, 2)], start=1):
            write_block(self.data, n, lo, hi)
        self.run_backup()
        full = self.bucket()
        for d in list(self.data.iterdir()):
            shutil.rmtree(d)
        run = self.run_backup()
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(self.bucket(), full)

    def test_a_failed_upload_deletes_nothing(self):
        for n, (lo, hi) in enumerate([(6, 4), (4, 2)], start=1):
            write_block(self.data, n, lo, hi)
        self.run_backup()
        shutil.rmtree(self.data / ulid(1))
        shutil.rmtree(self.data / ulid(2))
        write_block(self.data, 4, 6, 0, sources=[1, 2, 3])
        run = self.run_backup(fail=ulid(4))
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual([k.split("_")[0] for k in self.bucket()], [ulid(1), ulid(2)])

    def test_past_retention_goes_and_an_unknown_object_stays(self):
        write_block(self.data, 1, 6, 4)
        self.run_backup()
        stray = self.s3 / "bex-tfstate" / "prometheus-blocks" / "notes.txt"
        stray.write_text("not a block")
        run = self.run_backup(now=NOW + 32 * DAY)
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(self.bucket(), ["notes.txt"])


class DeleteGateTest(unittest.TestCase):
    """s3.sh deletes a replaced block only once a block that holds it is up."""

    def gate(self, present: str, deletes: str, uploads=()) -> tuple[str, list[str]]:
        with tempfile.TemporaryDirectory() as tmp:
            work, s3 = Path(tmp, "work"), Path(tmp, "s3")
            (work / "blocks").mkdir(parents=True)
            bucket = s3 / "bex-tfstate" / "prometheus-blocks"
            bucket.mkdir(parents=True)
            for line in deletes.splitlines():
                (bucket / line.split()[0]).write_text("x")
            for name in uploads:
                (work / "blocks" / name).write_text("x")
            (work / "present.txt").write_text(present)
            (work / "deletes.txt").write_text(deletes)
            (Path(tmp) / "aws").write_text(FAKE_AWS)
            (Path(tmp) / "aws").chmod(0o755)
            env = {**os.environ, "PATH": f"{tmp}:{os.environ['PATH']}", "FAKE_S3": str(s3),
                   "S3_ENDPOINT": "x", "S3_BUCKET": "bex-tfstate", "HOME": tmp}
            run = subprocess.run(["bash", str(CHART / "s3.sh"), "upload", str(work)], env=env,
                                 capture_output=True, text=True)
            self.assertEqual(run.returncode, 0, run.stderr)
            return run.stdout, sorted(os.listdir(bucket))

    def test_a_holder_that_was_never_packed_keeps_the_block(self):
        # blocks.py planned to upload U, but compaction removed it mid-read.
        _, left = self.gate("", f"R1.tar.gz {ulid(9)}\n")
        self.assertEqual(left, ["R1.tar.gz"])

    def test_a_holder_uploaded_now_or_before_lets_it_go(self):
        _, left = self.gate("", f"R1.tar.gz {ulid(8)},{ulid(9)}\n", uploads=[f"{ulid(9)}_1_2_{ulid(1)}.tar.gz"])
        self.assertEqual(left, [f"{ulid(9)}_1_2_{ulid(1)}.tar.gz"])
        _, left = self.gate(f"{ulid(9)}\n", f"R1.tar.gz {ulid(9)}\n")
        self.assertEqual(left, [])

    def test_retention_deletions_need_no_holder(self):
        _, left = self.gate("", "R1.tar.gz -\n")
        self.assertEqual(left, [])


if __name__ == "__main__":
    unittest.main()
