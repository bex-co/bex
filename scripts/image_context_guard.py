#!/usr/bin/env python3
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
"""image_context_guard.py — the image build gets every file its Go programs embed (w42-routine/083).

lego/.dockerignore keeps everything out of the build context and names again what the build needs. A file
that a //go:embed names and no line brings back is there in every checkout, so every test passes, and only
the deploy's image build fails ("pattern alert_texts.json: no matching files found", 2026-12-28): nothing
ships until someone reads that log. For each program a Dockerfile here builds, this asks go list which files
of this repository the program and its imports embed, compiled as the image compiles them (no workspace,
linux/amd64, no cgo), and judges each as Docker does: the last .dockerignore line that matches the file, or
a directory above it, decides.

A `go build` or an ignore line it cannot judge stops it, so nothing goes unchecked in silence.

  python3 -B scripts/image_context_guard.py

Exit 0 clean, 1 a file is left out (each with the line to add), 2 unusable.
"""

from __future__ import annotations

import concurrent.futures
import fnmatch
import os
import pathlib
import posixpath
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import backend_gate  # noqa: E402
import ci_test_inputs  # noqa: E402

# The build context, and the images built from it.
CONTEXT = pathlib.Path(__file__).resolve().parent.parent / "lego"
DOCKERFILES = ("Dockerfile", "agent-image/Dockerfile")
_BUILD = re.compile(r"\bcd (\w+)\s+&& [^&]*\bgo build (?:-tags ([\w,]+) )?[^&]*?(\./cmd/[\w-]+)\s*$")


def programs(dockerfile: str) -> dict[tuple[str, str], list[str]]:
    """{(module, build tags): the programs the Dockerfile builds in it with them}."""
    found: dict[tuple[str, str], list[str]] = {}
    text = re.sub(r"(?m)^\s*#.*\n", "", dockerfile).replace("\\\n", " ")
    for line in text.splitlines():
        # `xargs go build` warms a cache with packages that are not this repository's.
        if not re.search(r"(?<!xargs )\bgo build\b", line):
            continue
        build = _BUILD.search(line)
        if not build or line.count("-tags") != bool(build[2]):
            raise ValueError(f"cannot tell what this Dockerfile line builds, so teach this check to read it: {line}")
        found.setdefault((build[1], build[2] or ""), []).append(build[3])
    return found


def ignore_patterns(dockerignore: str) -> list[str]:
    """The .dockerignore as patterns for ci_test_inputs.covered, where a covered path is left out. A line also
    matches what is under a directory it matches, hence the second pattern of each."""
    found = []
    for line in dockerignore.splitlines():
        if line.startswith("#") or not line.strip():
            continue
        negated, pattern = re.fullmatch(r"\s*(!?)\s*(.*?)\s*", line).groups()
        pattern = posixpath.normpath(pattern).lstrip("/")
        # Docker reads these otherwise than a workflow's path filter, which covered() is for.
        if re.search(r"[\\?+]|\*\*[^/]|[^/]\*\*", pattern):
            raise ValueError(f"lego/.dockerignore: cannot judge {line!r}; write it without a backslash, ?, + or a "
                             "** beside other characters")
        found += [negated + pattern, f"{negated}{pattern}/**"]
    return found


def embedding(directory: pathlib.Path, go_files: list[str], file: str) -> tuple[str, str]:
    """Where the package embeds the file, as GO_FILE:LINE, and by which pattern; no place for a quoted pattern."""
    for name in go_files:
        for number, line in enumerate((directory / name).read_text(encoding="utf-8").splitlines(), 1):
            if line.startswith("//go:embed "):
                for pattern in line.split()[1:]:
                    pattern = pattern.removeprefix("all:")
                    # A pattern names the file or a directory above it, one path element for each of its own.
                    if fnmatch.fnmatchcase("/".join(file.split("/")[:pattern.count("/") + 1]), pattern):
                        return f"{name}:{number}", pattern
    return "", file


def left_out(packages: dict[str, dict], dockerignore: str, context: pathlib.Path) -> list[str]:
    """An error for each go:embed pattern with files the .dockerignore leaves out."""
    patterns, missing = ignore_patterns(dockerignore), {}
    for package in packages.values():
        directory = pathlib.Path(package["Dir"]).resolve()
        if not package.get("EmbedFiles") or not directory.is_relative_to(context):
            continue
        here = directory.relative_to(context).as_posix()
        for file in package["EmbedFiles"]:
            if ci_test_inputs.covered(f"{here}/{file}", patterns):
                source, pattern = embedding(directory, package["GoFiles"], file)
                files = missing.setdefault((f"lego/{here}/{source}", f"{here}/{pattern}"), [])
                if f"{here}/{file}" not in files:  # a package may be listed under several tags
                    files.append(f"{here}/{file}")
    return [f"{source} embeds lego/{files[0]}" + (f" and {len(files) - 1} more" if files[1:] else "")
            + ", which lego/.dockerignore leaves out of the image build; add the line "
            + f"!{pattern if files[1:] else files[0]}"
            for (source, pattern), files in sorted(missing.items())]


def list_packages(context: pathlib.Path) -> dict[str, dict]:
    """go list of every program the images build and of all it imports, by import path and build tags."""
    built: dict[tuple[str, str], list[str]] = {}
    for dockerfile in DOCKERFILES:
        for build, names in programs((context / dockerfile).read_text(encoding="utf-8")).items():
            built.setdefault(build, []).extend(names)
    # What go list reports depends on the platform, and backend_gate hands it this environment.
    os.environ.update(GOOS="linux", GOARCH="amd64", CGO_ENABLED="0")
    with concurrent.futures.ThreadPoolExecutor() as pool:
        listed = pool.map(lambda build: backend_gate.list_packages(
            context / build[0], ("-deps", f"-tags={build[1]}", *built[build])), built)
        return {f"{name} {tags}": package for (_, tags), packages in zip(built, listed)
                for name, package in packages.items()}


def main() -> int:
    try:
        errors = left_out(list_packages(CONTEXT), (CONTEXT / ".dockerignore").read_text(encoding="utf-8"), CONTEXT)
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        print(f"image-context-guard: unusable: {exc}", file=sys.stderr)
        return 2
    for error in errors:
        print(error, file=sys.stderr)
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
