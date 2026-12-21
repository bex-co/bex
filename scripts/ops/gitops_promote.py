#!/usr/bin/env python3
"""Advance the `production` branch to the newest main commit with validated manifests.

Argo CD syncs production from the manifests in this repository. Today it follows
`main`, so a manifest change reaches the cluster before gitops.yml's render job
has checked it. ADR132 moves Argo CD to `production`, which only this script
advances. Stage 1 runs it without moving Argo CD yet, so the branch can be
observed first.

    python3 scripts/ops/gitops_promote.py [--validated SHA]

`--validated` names a commit whose render just passed (gitops.yml). Without it
(deploy.yml, after its image pin write-back), production itself is the
validated reference.

origin/main's tip is promoted when its production manifests (WATCHED) equal a
validated commit's, apart from the image digests deploy.yml writes back: a digest
changes which image runs, never whether the manifests render. Otherwise the
validated commit itself is promoted when it is on main and ahead of production.
The push only fast-forwards; one that loses a race is retried from a fresh fetch.

Before a push, every path that an Argo CD application at the target reads from
this repository must lie under WATCHED; otherwise the script fails, so a new
application cannot bypass the render check unseen.

Exit 0 when promoted or nothing is to be done, 1 on an error.
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys

BRANCH = "production"
REPO_URL = "git@github.com:bex-co/bex.git"
# Every path an Argo CD application reads from this repository at production
# (checked at each promotion; kustomize and charts under them read nothing outside).
WATCHED = ("deploy/", "lego/operator/config/", "dashboard/deploy/", "infra/clusterapi/autoscaler-values.yaml")
# The image digests deploy.yml writes back, as scripts/ops/deploy-superseded.sh
# matches them (test_gitops_promote.py fails if the two drift). Each prefix is
# captured; the digest after it is masked when the pattern matches exactly once.
PINS = {
    "deploy/gitops/base/bex.yaml": (
        r"(?m)^(\s+- controller=[^@\n]+@sha256:)[0-9a-f]{64}$",
        r"(?m)^(\s+- kv-sni-proxy=[^@\n]+@sha256:)[0-9a-f]{64}$",
        r"(?m)^(\s+- pg-sni-proxy=[^@\n]+@sha256:)[0-9a-f]{64}$",
    ),
    "deploy/gitops/base/dashboard.yaml": (
        r"(?m)^(\s+- dashboard=[^@\n]+@sha256:)[0-9a-f]{64}$",
    ),
    "deploy/opensandbox/kustomization.yaml": (
        r"(?m)(^  - name: opensandbox-server\n    newName: [^\n]+\n    digest: sha256:)[0-9a-f]{64}$",
    ),
    "deploy/gitops/base/values/opensandbox-controller.values.yaml": (
        r"(?m)^(\s+tag: [^@\s]+@sha256:)[0-9a-f]{64}$",
        r'(?m)^(\s+imageCommitterImage: "[^"@\s]+@sha256:)[0-9a-f]{64}"$',
    ),
    "lego/operator/config/api/deployment.yaml": (
        r"(?m)^(\s+value: ghcr.io/bex-co/bex-agent-sandbox)(?::[^@\s]+|@sha256:[0-9a-f]{64})$",
    ),
}


def git(*args: str, check: bool = True) -> subprocess.CompletedProcess:
    return subprocess.run(["git", *args], check=check, capture_output=True, text=True)


def resolve(ref: str) -> str | None:
    result = git("rev-parse", "-q", "--verify", f"{ref}^{{commit}}", check=False)
    return result.stdout.strip() if result.returncode == 0 else None


def is_ancestor(older: str, newer: str) -> bool:
    return git("merge-base", "--is-ancestor", older, newer, check=False).returncode == 0


def show(rev: str, path: str) -> str | None:
    result = git("show", f"{rev}:{path}", check=False)
    return result.stdout if result.returncode == 0 else None


def masked(text: str, patterns: tuple[str, ...]) -> str:
    for pattern in patterns:
        if len(re.findall(pattern, text)) == 1:
            text = re.sub(pattern, r"\g<1><digest>", text)
    return text


def same_manifests(a: str, b: str) -> bool:
    """Whether a and b hold the same production manifests, apart from pinned digests."""
    changed = git("diff", "--name-only", a, b, "--", *WATCHED).stdout.split()
    for path in changed:
        if path not in PINS:
            return False
        old, new = show(a, path), show(b, path)
        if old is None or new is None or masked(old, PINS[path]) != masked(new, PINS[path]):
            return False
    return True


def choose(main: str, production: str | None, validated: str | None) -> str | None:
    """The commit to move production to, or None when it already holds the newest it may."""
    references = [ref for ref in (validated, production) if ref]
    if any(same_manifests(ref, main) for ref in references):
        target = main
    elif validated and is_ancestor(validated, main):
        target = validated
    else:
        return None
    if production and is_ancestor(target, production):
        return None
    return target


def _unquote(value: str) -> str:
    return value[1:-1] if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'" else value


def source_paths(text: str) -> list[str]:
    """The paths an Argo CD manifest reads from this repository: each source's
    `path` and every `$values/` file a Helm source takes from it. A source's
    keys may come in any order — `path` before `repoURL`, quoted scalars — so
    each repoURL's whole mapping (its list item, or the enclosing block) is
    searched, bounded by the neighbouring items and keys."""
    paths = re.findall(r"\$values/([^\s\"']+)", text)
    lines = text.splitlines()

    def depth_of(line: str) -> int:
        return len(line) - len(line.lstrip())

    def is_dash(line: str) -> bool:
        return line.lstrip().startswith("- ")

    for i, line in enumerate(lines):
        match = re.match(r"^(\s*(?:-\s+)?)repoURL:\s*(\S+)\s*$", line)
        if not match or _unquote(match.group(2)) != REPO_URL:
            continue
        key_indent = len(match.group(1))
        # The item starts at its own dash line when it is a list item, else at
        # the first line inside the enclosing block (a shallower key ends it);
        # a dash line above a non-first repoURL is that item's first key line.
        item_indent = depth_of(line) if is_dash(line) else None
        start = i if is_dash(line) else 0
        if not is_dash(line):
            for j in range(i - 1, -1, -1):
                previous = lines[j]
                if not previous.strip() or previous.lstrip().startswith("#"):
                    continue
                if is_dash(previous) and depth_of(previous) < key_indent:
                    start, item_indent = j, depth_of(previous)
                    break
                if depth_of(previous) < key_indent:
                    start = j + 1
                    break
        # The item ends at the next key shallower than this source's keys, or
        # at the next list item at this item's own dash indent.
        end = len(lines)
        for j in range(i + 1, len(lines)):
            following = lines[j]
            if not following.strip() or following.lstrip().startswith("#"):
                continue
            if depth_of(following) < key_indent or (
                    item_indent is not None and depth_of(following) == item_indent and is_dash(following)):
                end = j
                break
        for j in range(start, end):
            stripped = lines[j].lstrip()
            if stripped.startswith("- "):
                if item_indent is None or depth_of(lines[j]) != item_indent:
                    continue
                stripped = stripped[2:]
            elif depth_of(lines[j]) != key_indent:
                continue
            key = re.match(r"path:\s*(\S+)\s*$", stripped)
            if key:
                paths.append(_unquote(key.group(1)))
    return paths


def unwatched_sources(rev: str) -> list[str]:
    found = []
    for path in git("grep", "-l", "-E", r"repoURL:[[:space:]]+\"?git@github\.com:bex-co/bex\.git", rev, "--", *WATCHED, check=False).stdout.split():
        path = path.split(":", 1)[1]
        for source in source_paths(show(rev, path) or ""):
            if not (source.rstrip("/") + "/").startswith(WATCHED) and source not in WATCHED:
                found.append(f"{path}: {source}")
    return found


def fetch() -> tuple[str, str | None]:
    # deploy.yml's checkout is shallow: reach back far enough for production.
    if git("rev-parse", "--is-shallow-repository").stdout.strip() == "true":
        git("fetch", "--no-tags", "--deepen=500", "origin", "main")
    git("fetch", "--no-tags", "origin", "+refs/heads/main:refs/remotes/origin/main")
    has_branch = git("ls-remote", "--exit-code", "--heads", "origin", BRANCH, check=False).returncode == 0
    if has_branch:
        git("fetch", "--no-tags", "origin", f"+refs/heads/{BRANCH}:refs/remotes/origin/{BRANCH}")
    return resolve("origin/main"), resolve(f"origin/{BRANCH}") if has_branch else None


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--validated", help="a commit whose manifests gitops.yml's render just passed")
    args = parser.parse_args(argv)
    validated = resolve(args.validated) if args.validated else None
    if args.validated and not validated:
        print(f"gitops-promote: {args.validated} is not a commit in this clone", file=sys.stderr)
        return 1
    for _ in range(3):
        main_tip, production = fetch()
        target = choose(main_tip, production, validated)
        if target is None:
            print(f"gitops-promote: nothing to promote; {BRANCH} is at {production or '(none)'}")
            return 0
        unwatched = unwatched_sources(target)
        if unwatched:
            print("gitops-promote: Argo CD reads paths outside WATCHED, which this script would not check:", file=sys.stderr)
            print("\n".join(f"  {line}" for line in unwatched), file=sys.stderr)
            return 1
        push = git("push", "origin", f"{target}:refs/heads/{BRANCH}", check=False)
        if push.returncode == 0:
            print(f"gitops-promote: {BRANCH} {production or '(new)'} -> {target}")
            return 0
        print(f"gitops-promote: push refused, fetching again: {push.stderr.strip()}", file=sys.stderr)
    print("gitops-promote: three pushes refused; giving up", file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
