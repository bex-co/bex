#!/usr/bin/env python3
"""The log store's backup copies each file once, leaves nothing out in silence,
and keeps no line past 30 days.

The CronJob in deploy/gitops/charts/loki-backup runs pack.py (choose and pack)
and s3.sh (list, delete, upload) as they are in git. These tests run the same
files against a file-backed stand-in for the aws CLI, as scheduled runs would.
The encrypt step between them is played by a rename to .age.

Run: python3 -B -m unittest scripts/test_loki_backup.py -v
"""

from __future__ import annotations

import base64
import contextlib
import gzip
import importlib.util
import io
import os
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "deploy/gitops/charts/loki-backup"



def load(name: str, path: Path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module  # dataclasses resolve annotations through it
    spec.loader.exec_module(module)
    return module


pack = load("pack", CHART / "pack.py")
place_loki_files = load("place_loki_files", ROOT / "scripts/ops/lib/place_loki_files.py")

NOW = 1_798_515_600  # 2026-12-29T03:40Z
HOUR = 3600
DAY = 24 * HOUR
RUN = 2 * HOUR  # between two runs

FAKE_AWS = """#!/usr/bin/env bash
# The aws CLI against $FAKE_S3/<bucket>/<key>. FAKE_S3_FAIL names a key part
# whose upload fails, and FAKE_S3_DENIED refuses every call.
set -euo pipefail
[ "$1 $2" != "configure set" ] || exit 0
[ -z "${FAKE_S3_DENIED:-}" ] || { echo "An error occurred (AccessDenied)" >&2; exit 254; }
case " $* " in
  *" list-objects-v2 "*)
    keys="$(cd "$FAKE_S3/bex-tfstate" && find loki-logs -type f 2>/dev/null | sort | tr '\\n' '\\t')" || true
    printf '%s\\n' "${keys:-None}" ;;
  *" s3 cp "*)
    [ -z "${FAKE_S3_FAIL:-}" ] || [[ "${!#}" != *"$FAKE_S3_FAIL"* ]] || { echo "upload failed" >&2; exit 1; }
    to="$FAKE_S3/${!#}"; to="${to/s3:\\/\\//}"
    mkdir -p "$(dirname "$to")"; cp "${*: -2:1}" "$to" ;;
  *" s3 rm "*) at="${!#}"; rm "$FAKE_S3/${at#s3://}" ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
"""


def chunk_name(newest_line: float) -> str:
    return base64.b64encode(b"%x:%x:%x" % (int((newest_line - HOUR) * 1000), int(newest_line * 1000), 0xABC)).decode()


class BackupTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.store = self.tmp / "store"
        (self.store / "chunks").mkdir(parents=True)
        self.bucket_dir = self.tmp / "s3/bex-tfstate/loki-logs"
        self.bucket_dir.mkdir(parents=True)
        (self.tmp / "ca.crt").write_text("this cluster")
        bindir = self.tmp / "bin"
        bindir.mkdir()
        (bindir / "aws").write_text(FAKE_AWS)
        (bindir / "aws").chmod(0o755)
        self.env = {**os.environ, "PATH": f"{bindir}:{os.environ['PATH']}", "FAKE_S3": str(self.tmp / "s3"),
                    "S3_ENDPOINT": "https://s3.example", "S3_BUCKET": "bex-tfstate", "HOME": str(self.tmp)}

    def put(self, path: str, written: float, body: bytes = b"lines") -> str:
        at = self.store / path
        at.parent.mkdir(parents=True, exist_ok=True)
        at.write_bytes(body)
        os.utime(at, (written, written))
        return path

    def chunk(self, written: float, newest_line: float | None = None, stream="ab12", body: bytes = b"lines") -> str:
        """A chunk written at one time whose newest line may be older."""
        return self.put(f"chunks/fake/{stream}/{chunk_name(newest_line or written)}", written, body)

    def index(self, written: float, name="a.tsdb.gz", body: bytes | None = None) -> str:
        return self.put(f"chunks/index/index_{int(written // DAY)}/fake/{name}", written,
                        gzip.compress(b"index") if body is None else body)

    def bucket(self) -> list[str]:
        return sorted(os.listdir(self.bucket_dir))

    def backed_up(self, keys: list[str] | None = None) -> list[str]:
        """The files in the bucket's objects, one entry for each copy."""
        found = []
        for key in self.bucket() if keys is None else keys:
            with tarfile.open(self.bucket_dir / key) as tar:
                found += tar.getnames()
        return sorted(found)

    def step(self, *cmd: str, **env: str) -> subprocess.CompletedProcess:
        return subprocess.run(cmd, env={**self.env, **env}, capture_output=True, text=True)

    def prepare(self, now: float, *args: str) -> tuple[Path, subprocess.CompletedProcess]:
        """The list and pack steps."""
        work = Path(tempfile.mkdtemp(dir=self.tmp))
        listed = self.step("bash", str(CHART / "s3.sh"), "list", str(work))
        self.assertEqual(listed.returncode, 0, listed.stderr)
        return work, self.step("python3", "-I", str(CHART / "pack.py"), "--data", str(self.store),
                               "--cluster-ca", str(self.tmp / "ca.crt"), "--remote", str(work / "remote.txt"),
                               "--out", str(work), "--now", str(int(now)), *args)

    def run_backup(self, now: float = NOW, *args: str, **env: str) -> subprocess.CompletedProcess:
        work, packed = self.prepare(now, *args)
        self.assertEqual(packed.returncode, 0, packed.stderr)
        for f in (work / "packs").iterdir():
            f.rename(f"{f}.age")
        return self.step("bash", str(CHART / "s3.sh"), "upload", str(work), **env)

    def assertRuns(self, now: float = NOW, *args: str) -> None:
        run = self.run_backup(now, *args)
        self.assertEqual(run.returncode, 0, run.stderr)

    def test_the_first_run_copies_the_whole_store_and_the_next_only_what_is_new(self):
        old = [self.chunk(NOW - 9 * DAY), self.chunk(NOW - 5 * HOUR), self.index(NOW - 5 * HOUR)]
        self.assertRuns()
        first = self.bucket()
        self.assertEqual(self.backed_up(), sorted(old))
        self.assertRuns(NOW + RUN)
        self.assertEqual(self.bucket(), first)
        new = [self.chunk(NOW + 3 * HOUR), self.index(NOW + 3 * HOUR, "b.tsdb.gz")]
        self.assertRuns(NOW + 2 * RUN)
        self.assertEqual(self.backed_up([k for k in self.bucket() if k not in first]), sorted(new))

    def test_a_restored_file_keeps_its_time_and_so_is_not_copied_again(self):
        self.chunk(NOW - DAY)
        self.assertRuns()
        with tarfile.open(self.bucket_dir / self.bucket()[0]) as tar:
            self.assertEqual([m.mtime for m in tar], [NOW - DAY])

    def test_a_chunk_of_the_last_minute_waits_but_an_index_file_does_not(self):
        waits, index = self.chunk(NOW - 5), self.index(NOW - 5)
        self.assertRuns()
        self.assertEqual(self.backed_up(), [index])
        self.assertRuns(NOW + RUN)
        self.assertEqual(self.backed_up(), sorted([waits, index, index]))

    def test_an_index_file_that_is_not_whole_is_left_out(self):
        whole = gzip.compress(os.urandom(5000))
        self.index(NOW - 5, "cut.tsdb.gz", body=whole[:3000])
        kept = self.index(NOW - 5, "whole.tsdb.gz", body=whole)
        self.assertRuns()
        self.assertEqual(self.backed_up(), [kept])

    def test_a_file_written_to_or_removed_while_it_is_read_is_left_out(self):
        for name, change in {
            "rewritten": lambda p: (p.write_bytes(b"other"), os.utime(p, (NOW, NOW))),
            "grown": lambda p: (p.write_bytes(b"lines and more"), os.utime(p, (NOW - DAY, NOW - DAY))),
            "removed": lambda p: p.unlink(),
        }.items():
            with self.subTest(name):
                path = self.chunk(NOW - DAY)
                [seen] = pack.stored_files(str(self.store))
                self.assertEqual(pack.read_whole(str(self.store), seen), b"lines")
                change(self.store / path)
                self.assertIsNone(pack.read_whole(str(self.store), seen))

    def test_a_run_cut_off_half_way_is_done_again_by_the_next(self):
        files = [self.chunk(NOW - n * HOUR) for n in (30, 20, 10)]
        run = self.run_backup(FAKE_S3_FAIL="_0002-0003_")
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(self.backed_up(), files[:1])
        self.assertRuns(NOW + RUN)
        self.assertEqual(self.backed_up(), sorted([files[0], *files]))
        done = self.bucket()
        self.assertRuns(NOW + 2 * RUN)
        self.assertEqual(self.bucket(), done)

    def test_another_clusters_runs_do_not_move_this_ones_start(self):
        self.assertRuns()
        mine = self.chunk(NOW - HOUR)
        (self.tmp / "ca.crt").write_text("the old cluster")
        self.assertRuns(NOW + RUN)
        (self.tmp / "ca.crt").write_text("this cluster")
        before = self.bucket()
        self.assertRuns(NOW + RUN + 60)
        self.assertEqual(self.backed_up([k for k in self.bucket() if k not in before]), [mine])

    def test_an_hour_goes_when_it_began_30_days_ago_whichever_cluster_wrote_it(self):
        self.chunk(NOW - DAY)
        self.assertRuns()
        (self.tmp / "ca.crt").write_text("a new cluster, with an empty store")
        shutil.rmtree(self.store / "chunks/fake")
        (self.bucket_dir / "notes.txt").write_text("not a backup")
        began = (NOW - DAY) // HOUR * HOUR
        self.assertRuns(began + 30 * DAY - 1)
        self.assertEqual(len(self.bucket()), 2)
        self.assertRuns(began + 30 * DAY)
        self.assertEqual(self.bucket(), ["notes.txt"])

    def test_what_is_past_30_days_goes_even_when_the_upload_fails(self):
        self.chunk(NOW - DAY)
        self.assertRuns()
        self.chunk(NOW + 29 * DAY, stream="cd34")
        run = self.run_backup(NOW + 30 * DAY, FAKE_S3_FAIL="loki-logs")
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(self.bucket(), [])

    def test_the_hour_is_the_newest_lines_and_nothing_past_30_days_is_copied(self):
        self.chunk(NOW - DAY, newest_line=NOW - 31 * DAY)
        late = self.chunk(NOW - DAY, newest_line=NOW - 6 * DAY)
        self.assertRuns()
        self.assertEqual(self.backed_up(), [late])
        hour = pack.stamp((NOW - 6 * DAY) // HOUR * HOUR, pack.HOUR)
        self.assertIn(f"_{hour}_", self.bucket()[0])

    def test_a_run_over_its_budget_ends_early_and_the_next_goes_on(self):
        files = [self.chunk(NOW - n * HOUR, body=bytes(100)) for n in (40, 30, 20)]
        self.assertRuns(NOW, "--budget-bytes", "250")
        self.assertEqual(self.backed_up(), sorted(files[:2]))
        self.assertRuns(NOW + RUN, "--budget-bytes", "250")
        self.assertEqual(self.backed_up(), sorted(files))
        # A file larger than the budget still goes.
        big = self.chunk(NOW + 3 * HOUR, body=bytes(1000))
        self.assertRuns(NOW + 2 * RUN, "--budget-bytes", "250")
        self.assertIn(big, self.backed_up())

    def test_a_run_fails_on_a_layout_it_does_not_know(self):
        self.put("chunks/loki_cluster_seed.json", NOW - DAY)
        self.put("chunks/index/delete_requests/delete_requests.gz", NOW - DAY)
        self.assertRuns()
        self.assertEqual(self.bucket(), [])
        for path in ("chunks/fake/ab12/not-a-chunk", "chunks/fake/v14/ab12/x", "chunks/index/tables/x.gz"):
            with self.subTest(path):
                self.put(path, NOW - DAY)
                _, packed = self.prepare(NOW)
                self.assertNotEqual(packed.returncode, 0)
                self.assertIn(path, packed.stderr)
                (self.store / path).unlink()

    def test_a_run_fails_without_loki_s_volume_or_behind_the_bucket(self):
        self.chunk(NOW - DAY)
        self.assertRuns()
        _, packed = self.prepare(NOW - HOUR)
        self.assertIn("ahead of this clock", packed.stderr)
        self.assertNotEqual(packed.returncode, 0)
        shutil.rmtree(self.store / "chunks")
        _, packed = self.prepare(NOW + RUN)
        self.assertIn("is this Loki's volume?", packed.stderr)
        self.assertNotEqual(packed.returncode, 0)

    def test_a_refused_credential_is_not_an_empty_bucket(self):
        listed = self.step("bash", str(CHART / "s3.sh"), "list", str(self.tmp), FAKE_S3_DENIED="1")
        self.assertNotEqual(listed.returncode, 0)

    def test_nothing_unencrypted_is_uploaded(self):
        self.chunk(NOW - DAY)
        work, _ = self.prepare(NOW)
        run = self.step("bash", str(CHART / "s3.sh"), "upload", str(work))
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(self.bucket(), [])

    def test_the_output_names_no_stream_and_no_line(self):
        self.chunk(NOW - DAY, stream="cafe", body=b"a customer's line")
        _, packed = self.prepare(NOW)
        self.assertNotIn("cafe", packed.stdout + packed.stderr)
        self.assertNotIn("customer", packed.stdout + packed.stderr)


class PlaceTest(unittest.TestCase):
    """scripts/ops/restore-loki.test.sh covers the rest of the restore."""

    def test_a_restore_stops_while_loki_still_has_room_to_write(self):
        archive = io.BytesIO()
        with tarfile.open(fileobj=archive, mode="w") as tar:
            info = tarfile.TarInfo(f"chunks/fake/ab12/{chunk_name(NOW)}")
            info.size = 5
            tar.addfile(info, io.BytesIO(b"lines"))
        for free, placed in ((2**30 + 4, False), (2**30 + 5, True)):
            with self.subTest(free=free), tempfile.TemporaryDirectory() as store:
                archive.seek(0)
                with mock.patch.object(shutil, "disk_usage", return_value=mock.Mock(free=free)), \
                        mock.patch.object(sys, "stdin", mock.Mock(buffer=archive)), \
                        contextlib.redirect_stdout(io.StringIO()):
                    if placed:
                        place_loki_files.main(store)
                    else:
                        self.assertRaises(SystemExit, place_loki_files.main, store)
                self.assertEqual([p.read_bytes() for p in Path(store).rglob("*") if p.is_file()],
                                 [b"lines"] if placed else [])


if __name__ == "__main__":
    unittest.main()
