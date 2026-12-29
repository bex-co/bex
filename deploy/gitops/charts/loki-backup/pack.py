#!/usr/bin/env python3
"""Choose and pack one run of the log store's backup.

Loki keeps what customers read in two kinds of file, under chunks/ on its
volume:

    chunks/<tenant>/<stream>/<base64 of "from:through:checksum">
        the lines of one stream between two times, written once
    chunks/index/index_<day>/...
        which chunks a stream has, for one UTC day. Loki writes a new file
        about every 15 minutes, and every 10 minutes merges a day's files into
        a new one and deletes those it merged.

A file never changes under its name, so a run copies the files written since
the last run that finished. It leaves out the last minute, whose files may
still be being written, but not that minute's index files: the older ones they
replace are gone, and without an index the newest chunks cannot be read. The
next run takes those index files again.

The writer credential can list the bucket but not read it
(scripts/backup-s3-credentials.sh), so all that a later run needs is in an
object's key:

    <to>_<n>-<count>_<hour>_<cluster>.tar.gz.age

    to       the run holds every file written before this second and since the
             <to> of the run before it
    n-count  the upload step uploads a run's objects in this order, so a run
             whose last object is in the bucket is whole. The next one starts
             at its <to>; what follows a run that was cut off starts where that
             one did
    hour     the hour of the newest line in each of the object's chunks. An
             index file goes with the last hour of its day
    cluster  the cluster that wrote it, so that an old cluster still running
             beside its successor cannot move the successor's starting point

An object is deleted when its hour began 30 days ago, whichever cluster wrote
it, and for no other reason. Loki removes a chunk two hours after its newest
line is 30 days old, and the job runs every two hours, so no line stays in the
bucket longer than in Loki.

Restored together, the files make a log store. Loki writes a chunk before the
index that names it, so a chunk that an index file names is in the same run or
an earlier one, or else, if it was written in that last minute, in the next. A
search passes over a chunk that is missing.

Usage: pack.py --data /data --cluster-ca ca.crt --remote remote.txt --out /work
Writes <out>/packs/<key without .age> and <out>/deletes.txt, one key a line.
It prints counts and sizes, never a label or a line.
"""

from __future__ import annotations

import argparse
import base64
import binascii
import datetime
import gzip
import hashlib
import io
import os
import re
import sys
import tarfile
import time
import zlib
from collections import defaultdict
from dataclasses import dataclass

RETENTION_S = 30 * 86400
# A chunk younger than this may still be being written: Loki writes in place.
SETTLE_S = 60
# What one run stages on the node's disk before it is uploaded. The store grows
# by about 80 MB a day, so only a first run comes near it; the next one goes on
# from there.
DEFAULT_BUDGET_BYTES = 4 * 1024**3

SECOND = "%Y%m%dT%H%M%SZ"
HOUR = "%Y%m%dT%HZ"
KEY_RE = re.compile(r"^(?P<to>\d{8}T\d{6}Z)_(?P<n>\d+)-(?P<count>\d+)_(?P<hour>\d{8}T\d{2}Z)_(?P<cluster>[0-9a-f]{12})\.tar\.gz\.age$")
CHUNK_RE = re.compile(rb"^[0-9a-f]+:([0-9a-f]+):[0-9a-f]+$")
TABLE_RE = re.compile(r"^index_(\d+)$")


@dataclass(frozen=True)
class Stored:
    """A file of the log store. mtime_ns and size are what the listing saw."""

    path: str  # below the data directory
    mtime_ns: int
    size: int
    hour: int  # hours since 1970

    @property
    def second(self) -> int:
        return self.mtime_ns // 10**9

    @property
    def is_index(self) -> bool:
        return self.path.startswith("chunks/index/")


@dataclass(frozen=True)
class Remote:
    key: str
    to: int
    last: bool
    hour: int
    cluster: str


def stamp(at: int, fmt: str) -> str:
    return datetime.datetime.fromtimestamp(at, datetime.timezone.utc).strftime(fmt)


def seconds(text: str, fmt: str) -> int:
    return int(datetime.datetime.strptime(text, fmt).replace(tzinfo=datetime.timezone.utc).timestamp())


def parse_key(name: str) -> Remote | None:
    """Parse an object name. Anything that is not a pack is None."""
    m = KEY_RE.match(name)
    if not m:
        return None
    return Remote(name, seconds(m["to"], SECOND), m["n"] == m["count"],
                  seconds(m["hour"], HOUR) // 3600, m["cluster"])


def expired(hour: int, now: int) -> bool:
    return hour * 3600 + RETENTION_S <= now


def hour_of(parts: list[str]) -> int | None:
    """The hour a file below chunks/ belongs to, or None for Loki's own notes.

    Any other name means that Loki changed its layout. The run then fails, and
    BackupCronJobStale with it, instead of leaving logs out in silence.
    """
    if parts == ["loki_cluster_seed.json"] or parts[:2] == ["index", "delete_requests"]:
        return None
    if parts[0] == "index" and len(parts) > 2 and (m := TABLE_RE.match(parts[1])):
        return int(m[1]) * 24 + 23
    if parts[0] != "index" and len(parts) == 3:
        try:
            m = CHUNK_RE.match(base64.b64decode(parts[2], validate=True))
        except binascii.Error:
            m = None
        if m:
            return int(m[1], 16) // 3_600_000
    raise ValueError(f"chunks/{'/'.join(parts)} is not a file this backup knows: has Loki's layout changed?")


def stored_files(data: str) -> list[Stored]:
    top = os.path.join(data, "chunks")
    if not os.path.isdir(top):
        sys.exit(f"{top} does not exist: is this Loki's volume?")
    found = []
    for folder, _, names in os.walk(top, onerror=_raise_unless_gone):
        for name in names:
            path = os.path.join(folder, name)
            hour = hour_of(os.path.relpath(path, top).split(os.sep))
            if hour is None:
                continue
            try:
                st = os.stat(path)
            except FileNotFoundError:
                continue  # merged or expired since the listing
            found.append(Stored(os.path.relpath(path, data), st.st_mtime_ns, st.st_size, hour))
    return found


def _raise_unless_gone(err: OSError) -> None:
    if not isinstance(err, FileNotFoundError):
        raise err


def end_of_run(files: list[Stored], to: int, budget: int) -> int:
    """The second this run ends at: to, or earlier when the budget is spent.

    A second is taken whole or not at all, and the first one always is, so a
    run always gets somewhere.
    """
    used = 0
    ordered = sorted(files, key=lambda f: f.mtime_ns)
    for f in ordered:
        if used + f.size > budget and f.second > ordered[0].second:
            return f.second
        used += f.size
    return to


def read_whole(data: str, f: Stored) -> bytes | None:
    """The file's bytes, or None if it is gone, or not whole yet.

    A file written to since the listing carries a time after this run's end, so
    the next run takes it. An index file may be of any age, so its own checksum
    says whether it is whole: one that is cut short would make its day
    unreadable.
    """
    try:
        with open(os.path.join(data, f.path), "rb") as fh:
            body = fh.read()
            st = os.fstat(fh.fileno())
    except FileNotFoundError:
        return None
    if (st.st_mtime_ns, st.st_size, len(body)) != (f.mtime_ns, f.size, f.size):
        return None
    if f.is_index:
        try:
            gzip.decompress(body)
        except (EOFError, OSError, zlib.error):
            return None
    return body


def pack(data: str, files: list[Stored], path: str) -> int:
    """Write files into the archive at path. Returns how many went in."""
    packed = 0
    # Chunks are already compressed, so a fast level loses little.
    with tarfile.open(path, "w:gz", compresslevel=1, format=tarfile.GNU_FORMAT) as tar:
        for f in files:
            body = read_whole(data, f)
            if body is None:
                continue
            info = tarfile.TarInfo(f.path)
            info.size, info.mtime = len(body), f.second
            tar.addfile(info, io.BytesIO(body))
            packed += 1
    return packed


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--data", required=True)
    ap.add_argument("--cluster-ca", required=True, help="the cluster's CA certificate, which tells clusters apart")
    ap.add_argument("--remote", required=True, help="one object key per line")
    ap.add_argument("--out", required=True)
    ap.add_argument("--now", type=int, default=None)
    ap.add_argument("--budget-bytes", type=int, default=DEFAULT_BUDGET_BYTES)
    args = ap.parse_args(argv)

    now = args.now if args.now is not None else int(time.time())
    with open(args.cluster_ca, "rb") as f:
        cluster = hashlib.sha256(f.read()).hexdigest()[:12]
    with open(args.remote, encoding="utf-8") as f:
        remote = [r for r in (parse_key(line.strip().rsplit("/", 1)[-1]) for line in f) if r]

    start = max((r.to for r in remote if r.last and r.cluster == cluster), default=0)
    to = now - SETTLE_S
    if start > to:
        sys.exit(f"the bucket's last run ended at {stamp(start, SECOND)}, which is ahead of this clock")

    everything = stored_files(args.data)
    new = [f for f in everything if f.second >= start and not expired(f.hour, now)]
    to = end_of_run([f for f in new if f.second < to], to, args.budget_bytes)
    by_hour: dict[int, list[Stored]] = defaultdict(list)
    for f in new:
        if f.second < to or f.is_index:
            by_hour[f.hour].append(f)

    packs = os.path.join(args.out, "packs")
    os.makedirs(packs, exist_ok=True)
    chosen = packed = 0
    for n, hour in enumerate(sorted(by_hour), start=1):
        name = f"{stamp(to, SECOND)}_{n:04d}-{len(by_hour):04d}_{stamp(hour * 3600, HOUR)}_{cluster}.tar.gz"
        chosen += len(by_hour[hour])
        packed += pack(args.data, by_hour[hour], os.path.join(packs, name))

    gone = [r.key for r in remote if expired(r.hour, now)]
    with open(os.path.join(args.out, "deletes.txt"), "w", encoding="utf-8") as f:
        f.writelines(f"{key}\n" for key in gone)
    print(f"{len(everything)} files in the store, {len(remote)} objects in the bucket: "
          f"{packed} files written from {stamp(start, SECOND)} to {stamp(to, SECOND)} in {len(by_hour)} objects, "
          f"{chosen - packed} left out because Loki removed or was writing them, {len(gone)} objects past 30 days")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
