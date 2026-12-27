#!/usr/bin/env python3
"""Decide and pack one run of the Prometheus block backup (w7/m1096).

Prometheus cuts a block every two hours and compacts blocks into larger ones
under new ULIDs. A closed block never changes. So the backup uploads each
block once and deletes a remote block only when the bucket already holds
everything in it.

The writer credential can list, put and delete, but it cannot read an object
(scripts/backup-s3-credentials.sh). So everything a later run needs to decide
about a remote block is in its key:

    <ulid>_<minTime>_<maxTime>_<lineage>.tar.gz[.age]

minTime and maxTime are the block's own, in milliseconds. lineage is the
smallest ULID in the block's compaction.sources. Sources are the level-1 blocks
a block was compacted from, and compaction forms a tree. So when a block on the
server lists a remote block's lineage among its own sources, the server's block
descends from the remote one and holds every sample in it.

A remote block is deleted in only two cases:

  - its maxTime is older than the retention, or
  - it is not on the server, and a block on the server descends from it. That
    block must already be in the bucket, or be uploaded in the same run. The
    upload step checks that it was, before it deletes anything.

A remote block is never deleted only because the server no longer has it. The
first run after a rebuild, against an empty server, then deletes nothing.

Usage: blocks.py --data /data --remote remote.txt --out /work
Writes <out>/blocks/<key>.tar.gz for each block to upload, <out>/present.txt
(the ULIDs already in the bucket) and <out>/deletes.txt (one "<key> <ulid,...>"
line per deletion, naming the blocks that must be in the bucket first, or "-"
for a retention deletion).
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import tarfile
import time
from dataclasses import dataclass, field

ULID = r"[0-9A-HJKMNP-TV-Z]{26}"
ULID_RE = re.compile(rf"^{ULID}$")
KEY_RE = re.compile(rf"^(?P<ulid>{ULID})_(?P<min>-?\d+)_(?P<max>-?\d+)_(?P<lineage>{ULID})\.tar\.gz(?:\.age)?$")

DAY_MS = 24 * 3600 * 1000
# Scale reads 30 days, so a day past that is kept.
DEFAULT_RETENTION_MS = 31 * DAY_MS
# What one run stages in its EmptyDir before encrypting and uploading it. A
# block is at most a few GiB (54 hours at production's rate), so the first run
# after an empty bucket takes a few runs to catch up.
DEFAULT_BUDGET_BYTES = 4 * 1024**3


@dataclass(frozen=True)
class Block:
    """A closed block in the server's data directory."""

    ulid: str
    min_time: int
    max_time: int
    sources: frozenset[str]
    size: int
    path: str = field(compare=False, default="")

    @property
    def lineage(self) -> str:
        return min(self.sources) if self.sources else self.ulid

    def key(self) -> str:
        return f"{self.ulid}_{self.min_time}_{self.max_time}_{self.lineage}.tar.gz"


@dataclass(frozen=True)
class Remote:
    """A block object in the bucket, parsed from its key."""

    key: str
    ulid: str
    min_time: int
    max_time: int
    lineage: str


def parse_key(name: str) -> Remote | None:
    """Parse an object name. Anything that is not a block object is None."""
    m = KEY_RE.match(name)
    if not m:
        return None
    return Remote(name, m["ulid"], int(m["min"]), int(m["max"]), m["lineage"])


def dir_size(path: str) -> int:
    total = 0
    for root, _, files in os.walk(path):
        for name in files:
            try:
                total += os.path.getsize(os.path.join(root, name))
            except FileNotFoundError:
                pass
    return total


def local_blocks(data_dir: str) -> list[Block]:
    """Every closed block in data_dir.

    Only a directory named by a bare ULID is a block: Prometheus writes a new
    block under <ulid>.tmp-for-creation and renames it once whole, and renames
    a block to <ulid>.tmp-for-deletion before it removes it. wal/ and
    chunks_head/ are the head, which is not closed.
    """
    blocks = []
    for name in sorted(os.listdir(data_dir)):
        if not ULID_RE.match(name):
            continue
        path = os.path.join(data_dir, name)
        try:
            with open(os.path.join(path, "meta.json"), encoding="utf-8") as f:
                meta = json.load(f)
        except FileNotFoundError:
            continue  # compacted away since the listing
        sources = frozenset((meta.get("compaction") or {}).get("sources") or [name])
        blocks.append(Block(name, int(meta["minTime"]), int(meta["maxTime"]), sources, dir_size(path), path))
    return blocks


@dataclass
class Plan:
    uploads: list[Block]
    present: set[str]
    # (key, holders): holders is None for a retention deletion.
    deletes: list[tuple[str, list[str] | None]]


def plan(local: list[Block], remote: list[Remote], now_ms: int,
         retention_ms: int = DEFAULT_RETENTION_MS,
         budget_bytes: int = DEFAULT_BUDGET_BYTES) -> Plan:
    cutoff = now_ms - retention_ms
    present = {r.ulid for r in remote}
    on_server = {b.ulid for b in local}

    # Newest first: a run that cannot upload everything protects the history
    # that stays in the window longest. At least one block goes, whatever its
    # size, so a block larger than the budget is never stuck.
    candidates = sorted((b for b in local if b.ulid not in present and b.max_time >= cutoff),
                        key=lambda b: (b.max_time, b.ulid), reverse=True)
    uploads: list[Block] = []
    used = 0
    for b in candidates:
        if uploads and used + b.size > budget_bytes:
            break
        uploads.append(b)
        used += b.size

    uploading = {b.ulid for b in uploads}
    deletes: list[tuple[str, list[str] | None]] = []
    for r in remote:
        if r.max_time < cutoff:
            deletes.append((r.key, None))
            continue
        if r.ulid in on_server:
            continue
        holders = sorted(b.ulid for b in local
                         if b.ulid != r.ulid and r.lineage in b.sources
                         and (b.ulid in present or b.ulid in uploading))
        if holders:
            deletes.append((r.key, holders))
    return Plan(uploads, present, deletes)


def pack(block: Block, out_dir: str) -> str | None:
    """Write block as <out_dir>/<key>, or return None if it vanished.

    Compaction may delete a block while it is read. Its successor carries the
    same samples, so the block is skipped. The archive is written under a
    temporary name and renamed only once whole, so the encrypt and upload
    steps never see a partial one.
    """
    final = os.path.join(out_dir, block.key())
    partial = final + ".partial"
    try:
        # Chunks are already compressed, so a fast level loses little.
        with tarfile.open(partial, "w:gz", compresslevel=1) as tar:
            tar.add(block.path, arcname=block.ulid)
    except FileNotFoundError:
        if os.path.exists(partial):
            os.unlink(partial)
        return None
    os.rename(partial, final)
    return final


def read_remote(path: str) -> list[Remote]:
    with open(path, encoding="utf-8") as f:
        names = [line.strip().rsplit("/", 1)[-1] for line in f]
    return [r for r in map(parse_key, names) if r is not None]


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--data", required=True)
    ap.add_argument("--remote", required=True, help="one object key per line")
    ap.add_argument("--out", required=True)
    ap.add_argument("--now-ms", type=int, default=None)
    ap.add_argument("--retention-ms", type=int, default=DEFAULT_RETENTION_MS)
    ap.add_argument("--budget-bytes", type=int, default=DEFAULT_BUDGET_BYTES)
    args = ap.parse_args(argv)

    now_ms = args.now_ms if args.now_ms is not None else int(time.time() * 1000)
    local = local_blocks(args.data)
    remote = read_remote(args.remote)
    p = plan(local, remote, now_ms, args.retention_ms, args.budget_bytes)

    blocks_dir = os.path.join(args.out, "blocks")
    os.makedirs(blocks_dir, exist_ok=True)
    packed = 0
    for b in p.uploads:
        if pack(b, blocks_dir) is None:
            print(f"skip {b.ulid}: compacted away while it was read")
        else:
            packed += 1
            print(f"pack {b.key()} ({b.size} bytes)")
    with open(os.path.join(args.out, "present.txt"), "w", encoding="utf-8") as f:
        f.writelines(f"{u}\n" for u in sorted(p.present))
    with open(os.path.join(args.out, "deletes.txt"), "w", encoding="utf-8") as f:
        for key, holders in p.deletes:
            f.write(f"{key} {','.join(holders) if holders else '-'}\n")
    print(f"{len(local)} blocks on the server, {len(remote)} in the bucket: "
          f"{packed} to upload, {len(p.deletes)} to delete once their blocks are up")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
