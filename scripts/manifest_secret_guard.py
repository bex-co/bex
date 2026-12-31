#!/usr/bin/env python3
"""Refuse a push whose manifests need a Secret the production pin's deploy has not installed.

Argo CD applies lego/operator/config and deploy/gitops from main as soon as a
push lands, but a platform Secret that Git does not hold is installed only by a
deploy.yml step (scripts/ops/*), and deploy.yml deploys at most every 6 hours.
A push that adds a reference together with its installer therefore runs without
the Secret until the next deploy: a64ac7af7d's Issuer needed the onbex.run
DNS-01 token's Secret in traefik, which a script the same commit added
installs. The same commit moved the sandbox URLs to onbex.run, which had no DNS
record yet either, and they were down for over an hour (w22/059).

For every manifest under those paths that the push changes, each Secret it newly
references (the .name of secretKeyRef, secretRef and any *SecretRef but
privateKeySecretRef, the ACME key cert-manager creates; a volume's or projected
source's secret; imagePullSecrets; secretName; Helm's existingSecret), unless
marked optional: true, must not be named as a whole word by scripts/ops or
deploy.yml at the push but not at the commit production is pinned to. A Secret
Git produces (a Certificate's spec.secretName, a Secret or SealedSecret under
those paths) passes, as does one no deploy step names. Ship the installer
first, dispatch deploy.yml, and push the reference once that run succeeds. The
pin is not enough: deploy.yml pushes it before it installs the Secrets, so this
check passes even if the run then fails. Nor does it see a route, a setting or
a DNS record, so whatever relies on the Secret waits with the reference.

    python3 -B scripts/manifest_secret_guard.py <base> [<head>]

Exits as scripts/manifest_flag_guard.py does: 0 when nothing is refused, 1
naming each refused reference, 0 with a warning when no pin commit is found,
and without PyYAML 1 when the push changes a manifest under those paths whose
text says "secret" (any case): every key above does, so one without it
references none, and the gate's own container tests edit values files.
"""

from __future__ import annotations

import re
import subprocess
import sys

from manifest_flag_guard import changed_manifests, pinned_commit, show

try:
    import yaml
except ImportError:
    yaml = None

ROOTS = ("lego/operator/config/", "deploy/gitops/")
# Their tests name a Secret too, but install none.
INSTALLERS = ("scripts/ops", ".github/workflows/deploy.yml", ":(exclude,glob)**/*.test.sh", ":(exclude,glob)**/test_*.py")


def references(node: object, kind: object = None, path: tuple[str, ...] = ()) -> set[str]:
    """The Secret names under <node> that are not marked optional: true."""
    found: list[object] = []
    if isinstance(node, list):
        for item in node:
            found += references(item, kind, path)
    elif isinstance(node, dict):
        for key, value in node.items():
            k = str(key).lower()
            if k == "secretname":
                # A Certificate's spec.secretName is the Secret it writes, not one it reads.
                if not (kind == "Certificate" and path == ("spec",)) and node.get("optional") is not True:
                    found.append(value)
            elif k == "existingsecret":
                found.append(value)
            elif k == "imagepullsecrets" and isinstance(value, list):
                found += [item.get("name") if isinstance(item, dict) else item for item in value]
            elif (k in ("secretkeyref", "secret") or (k.endswith("secretref") and k != "privatekeysecretref")) and (
                isinstance(value, dict) and value.get("optional") is not True
            ):
                found.append(value.get("name"))
            found += references(value, kind, path + (k,))
    return {name for name in found if isinstance(name, str) and name}


def documents(text: str | None) -> list[dict]:
    if not text:
        return []
    try:
        return [document for document in yaml.safe_load_all(text) if isinstance(document, dict)]
    except yaml.YAMLError:
        return []


def manifest_references(text: str | None) -> set[str]:
    names: set[str] = set()
    for document in documents(text):
        names |= references(document, document.get("kind"))
    return names


def installers(rev: str, name: str) -> list[str]:
    """The files of scripts/ops and deploy.yml at <rev> that name <name> as a whole word."""
    result = subprocess.run(
        ["git", "grep", "-I", "-F", "-e", name, rev, "--", *INSTALLERS], capture_output=True, text=True
    )
    # git grep -w would take foo-token inside foo-token-v2; a hyphen is part of a Secret's name.
    word = re.compile(rf"(?<![\w-]){re.escape(name)}(?![\w-])")
    paths = set()
    for line in result.stdout.splitlines():
        _, path, text = line.split(":", 2)
        if word.search(text):
            paths.add(path)
    return sorted(paths)


def produced_by_git(rev: str, name: str) -> bool:
    """Whether a manifest under ROOTS at <rev> creates Secret <name>."""
    result = subprocess.run(["git", "grep", "-l", "-F", "-e", name, rev, "--", *ROOTS], capture_output=True, text=True)
    for line in result.stdout.splitlines():
        path = line.split(":", 1)[1]
        if not path.endswith((".yaml", ".yml")):
            continue
        for document in documents(show(rev, path)):
            kind = document.get("kind")
            metadata, spec = document.get("metadata"), document.get("spec")
            if kind in ("Secret", "SealedSecret") and isinstance(metadata, dict) and metadata.get("name") == name:
                return True
            if kind == "Certificate" and isinstance(spec, dict) and spec.get("secretName") == name:
                return True
    return False


def check(base: str, head: str = "HEAD") -> tuple[str | None, list[tuple[str, str, list[str]]]]:
    """The pinned commit and each (manifest, Secret, installers) the push adds that the pin has not installed."""
    fork, changed = changed_manifests(base, head, ROOTS)
    added = {
        (path, name) for path in changed for name in manifest_references(show(head, path)) - manifest_references(show(fork, path))
    }
    if not added:
        return None, []
    pin = pinned_commit(head)
    if pin is None:
        print("manifest-secret-guard: warning: no pin commit found; skipped", file=sys.stderr)
        return None, []
    refused = []
    for path, name in sorted(added):
        steps = installers(head, name)
        if steps and not installers(pin, name) and not produced_by_git(head, name):
            refused.append((path, name, steps))
    return pin, refused


def main(argv: list[str]) -> int:
    if len(argv) not in (2, 3):
        print(f"usage: {argv[0]} <base> [<head>]", file=sys.stderr)
        return 2
    if yaml is None:
        head = argv[2] if len(argv) == 3 else "HEAD"
        # Every key references() reads spells "secret", so a manifest without the word names no Secret.
        unchecked = [path for path in changed_manifests(argv[1], head, ROOTS)[1] if "secret" in (show(head, path) or "").lower()]
        if not unchecked:
            return 0
        print(
            f"manifest-secret-guard: the push changes {len(unchecked)} manifest(s) under {' and '.join(ROOTS)} that "
            "mention a Secret, and checking them needs PyYAML, which this python3 lacks. Install it "
            "(`python3 -m pip install --user PyYAML`) and run the gate again.",
            file=sys.stderr,
        )
        return 1
    pin, refused = check(*argv[1:])
    for path, name, steps in refused:
        print(
            f"manifest-secret-guard: {path} now needs Secret {name}, which {', '.join(steps)} installs and the "
            f"production pin ({pin}) does not carry. Argo applies {path} as soon as it is pushed; ship "
            f"{', '.join(steps)} first, then dispatch deploy.yml (`gh workflow run deploy.yml`: a dispatch deploys "
            "main unconditionally), then push the reference once that run succeeds: its pin lands before it installs "
            "Secrets. Hold back every route and setting that relies on the Secret too, and create the DNS records they "
            "need first (w22/059).",
            file=sys.stderr,
        )
    return 1 if refused else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
