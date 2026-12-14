"""Parse every Render-shaped response bex's Go suites produce with the
unmodified Render Python SDK's own parser for its operation (w22/m987).

internal/rendertest checks each such response against the pinned OpenAPI's
JSON Schema, and its Allowlist excuses the divergences ADR018 records. Whether
Render's Python SDK can read a response is a separate question: its generated
models raise on some of those divergences (a bex-named event type) and read
others (a web service with no url). With BEX_RENDERTEST_CORPUS=<dir> set,
rendertest.Wrap writes every response it checks to <dir>/corpus-<pid>.jsonl;
this script hands each one to the `_parse_response` of
`render.public_api.api.<tag>.<operation>` and fails on a failure KNOWN does
not list, and on a listed one that no response reproduces any more.

    python -I scripts/render-sdk-compat/models_check.py <corpus dir> [--known FILE]

Run it in a virtualenv that holds only render-sdk at the python_sdk_version
of scripts/render-sdk-compat.sh, as backend-test.yml does, over the corpus of
a full run (a partial one leaves listed failures unreproduced). A failure is
named by its operation, the SDK model, the exception and the JSON path
(hosting.diagnose), with the test that first got such an answer; no line
carries a body or a field value. An operation the SDK has no module for (a
bex-only route, one Render's generated client omits) is counted and skipped.
A status the operation documents with no body (a 202 or 204) reads as the SDK
reads it, whatever body bex sends with it.

Exit 0 clean, 1 a failure to act on, 2 unusable input.
"""

import argparse
import collections
import glob
import importlib
import json
import os
import pkgutil
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)  # hosting.py; python -I leaves the script's directory off sys.path

import hosting  # noqa: E402
import httpx2  # noqa: E402
from render.public_api import api, errors  # noqa: E402
from render.public_api.client import Client  # noqa: E402

KNOWN = os.path.join(HERE, "models_known.txt")
# An open milestone or inbox note: w22/m984, w10/m373, w6/123.
OWNER = re.compile(r"^w\d+(?:-[a-z0-9]+)*/(?:m\d+|\d{3})$")


def key(operation):
    """An operation's name as both spellings reduce to it: Render's operationId
    (list-custom-domains) and the SDK's module (list_custom_domains)."""
    return re.sub(r"[-_]", "", operation).lower()


def sdk_modules():
    """The SDK's module for each operation, by key."""
    found = {}
    for tag in pkgutil.iter_modules(api.__path__):
        package = importlib.import_module(f"{api.__name__}.{tag.name}")
        for module in pkgutil.iter_modules(package.__path__):
            found.setdefault(key(module.name), f"{package.__name__}.{module.name}")
    return found


def read_corpus(directory):
    """Every distinct (operationId, status, body) under directory, with how many
    times the suites answered it, and the first test that did."""
    records, tests = collections.Counter(), {}
    for path in sorted(glob.glob(os.path.join(directory, "corpus-*.jsonl"))):
        with open(path, encoding="utf-8") as handle:
            for number, line in enumerate(handle, 1):
                try:
                    record = json.loads(line)
                    answer = (record["operationId"], int(record["status"]), record["body"])
                    records[answer] += 1
                    tests.setdefault(answer, record["test"])
                except (ValueError, KeyError, TypeError) as err:
                    raise ValueError(f"{path}:{number}: not a corpus record ({type(err).__name__})") from None
    return records, tests


def read_known(path):
    """{(operation, failure): owner} from the known-failure list."""
    known = {}
    with open(path, encoding="utf-8") as handle:
        for number, line in enumerate(handle, 1):
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            fields = [field.strip() for field in line.split(" | ")]
            if len(fields) != 3 or not all(fields):
                raise ValueError(f"{path}:{number}: want `<operationId> | <failure> | <owner>`")
            operation, failure, owner = fields
            if not OWNER.match(owner):
                raise ValueError(f"{path}:{number}: owner {owner!r} is not a board item id like w22/m984 or w6/123")
            if (operation, failure) in known:
                raise ValueError(f"{path}:{number}: {operation} | {failure} is listed twice")
            known[(operation, failure)] = owner
    return known


def parse(module, client, status, body):
    """None when the SDK reads the answer, otherwise its failure, named without
    a value. client raises on a status the operation does not document."""
    content = body.encode("utf-8")
    try:
        module._parse_response(client=client, response=httpx2.Response(status, content=content))
    except errors.UnexpectedStatus:
        # A success the SDK has no parser for; an undocumented error status is
        # the caller's to handle.
        return f"HTTP {status}, an answer the SDK does not parse" if status < 400 else None
    except Exception as exc:  # noqa: BLE001 - every exception is a finding
        return hosting.diagnose(module, client, status, content, exc)
    return None


def check(records, known, tests):
    """Report the corpus against the known list; returns the exit status."""
    modules = sdk_modules()
    client = Client(base_url="http://corpus.invalid", raise_on_unexpected_status=True)
    failures = collections.Counter()
    first = {}
    parsed, unparsed = collections.Counter(), collections.Counter()
    for (operation, status, body), count in records.items():
        name = modules.get(key(operation))
        if name is None:
            unparsed[operation] += count
            continue
        parsed[operation] += count
        failure = parse(importlib.import_module(name), client, status, body)
        if failure:
            failures[(operation, failure)] += count
            first.setdefault((operation, failure), tests[(operation, status, body)])

    unlisted = sorted(set(failures) - set(known))
    lapsed = sorted(set(known) - set(failures))
    for operation, failure in sorted(set(failures) & set(known)):
        print(f"KNOWN {operation}: {failure} ({failures[(operation, failure)]} responses; {known[(operation, failure)]})")
    for operation, failure in unlisted:
        print(f"FAIL {operation}: {failure} ({failures[(operation, failure)]} responses; first in {first[(operation, failure)]})")
    for operation, failure in lapsed:
        print(f"LAPSED {operation}: {failure} ({known[(operation, failure)]})")
    if unparsed:
        print(f"skipped, no module in the SDK: {', '.join(f'{op} ({n})' for op, n in sorted(unparsed.items()))}")
    print(
        f"models: {sum(parsed.values())} responses of {len(parsed)} operations parsed, "
        f"{len(failures)} distinct failures ({len(failures) - len(unlisted)} known, {len(unlisted)} not), "
        f"{len(lapsed)} lapsed; {sum(unparsed.values())} responses of {len(unparsed)} operations skipped"
    )
    if unlisted:
        print(
            "Render's Python SDK cannot parse each FAIL response: fix the response bex sends. Only a divergence "
            "an open board item owns may wait, listed as `<operationId> | <failure> | <owner>` in "
            "scripts/render-sdk-compat/models_known.txt (docs/ADR018/api-contract.md)."
        )
    if lapsed:
        print(
            "No response fails as a LAPSED line says any more: bex now reads correctly there, so remove the line. "
            "Run this over the corpus of a full suite run, as backend-test.yml does."
        )
    return 1 if unlisted or lapsed else 0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("corpus", help="the directory BEX_RENDERTEST_CORPUS named")
    parser.add_argument("--known", default=KNOWN)
    args = parser.parse_args(argv)
    try:
        records, tests = read_corpus(args.corpus)
        known = read_known(args.known)
    except (OSError, ValueError) as err:
        print(f"models_check: {err}", file=sys.stderr)
        return 2
    if not records:
        print(f"models_check: no corpus records under {args.corpus}: was BEX_RENDERTEST_CORPUS set for the suites?",
              file=sys.stderr)
        return 2
    return check(records, known, tests)


if __name__ == "__main__":
    sys.exit(main())
