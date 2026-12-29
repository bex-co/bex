#!/usr/bin/env python3
"""Put a tar stream of the log store's files into Loki's data directory.

Usage: place_loki_files.py DATA-DIR < archive

restore-loki.sh runs it, on the operator's machine for each backup object and
then in a pod beside Loki for all of them, so the directory may be a running
Loki's:

  - a file appears under its name only when whole;
  - a file that is there already is kept. Loki names a file after what it
    holds, so it is the same one;
  - only chunks and index files are taken. Whoever holds the backup's public
    key and its writer credential can put an archive in the bucket;
  - it stops while Loki still has room to write.

Prints how many files it placed and how many it kept.
"""

import os
import re
import shutil
import sys
import tarfile
import zlib

NAME = re.compile(r"chunks/(index/index_\d+(/[\w-]+)?/[\w-][\w.-]*|(?!index/)[\w-]+/[0-9a-f]+/[\w+=]+)")
ROOM_BYTES = 1024**3


def place(data: str, partial: str) -> tuple[int, int]:
    placed = kept = 0
    with tarfile.open(fileobj=sys.stdin.buffer, mode="r|*") as tar:
        for member in tar:
            if member.isdir():
                continue
            if not member.isfile() or not NAME.fullmatch(member.name):
                sys.exit(f"unexpected member {member.name!r}")
            path = os.path.join(data, member.name)
            if os.path.lexists(path):
                kept += 1
                continue
            if shutil.disk_usage(data).free < ROOM_BYTES + member.size:
                sys.exit(f"less than 1 GiB would be left on the volume; {placed} files placed")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(partial, "wb") as f:
                shutil.copyfileobj(tar.extractfile(member), f)
            os.utime(partial, (member.mtime, member.mtime))
            os.rename(partial, path)
            placed += 1
    return placed, kept


def main(data: str) -> None:
    partial = os.path.join(data, ".restore.partial")
    try:
        print(*place(data, partial))
    except (OSError, EOFError, tarfile.TarError, zlib.error) as e:
        sys.exit(f"{type(e).__name__}: {e}")
    finally:
        if os.path.exists(partial):
            os.remove(partial)


if __name__ == "__main__":
    main(sys.argv[1])
