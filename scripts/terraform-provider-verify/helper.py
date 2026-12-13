"""Helpers for scripts/terraform-provider-verify.sh (w9/m474, w22/m1042).

Subcommands, all stdlib-only and run with `python3 -I`:

  snapshot OUT          list every resource the provider's tests can create in
                        RENDER_OWNER_ID and write their ids to OUT (JSON)
  sweep BEFORE          delete every resource listed now that BEFORE did not
                        hold, then confirm none of them is still listed
  tests SRC PKG         print `<dir> TAB <test> TAB <bex|offline> TAB
                        <service creates> TAB <cassettes>` for every
                        top-level test of provider package PKG, whose sources
                        live under SRC/internal/provider/PKG: the creates in
                        Render's recordings, and the cassette names
                        (comma-separated, - for none)
  pace LEDGER N         print the seconds to wait before N service creates
                        keep at most 20 in any rolling hour of LEDGER's
  attempt DIR TEST CREATES CASSETTES LOG MARKER
                        print `<creates> TAB <stop> TAB <wait>` for one run
                        of TEST in DIR: the service creates its recordings
                        written since MARKER spent (CREATES without one), and
                        when its `go test -json` LOG failed on a rate limit,
                        that refusal and the seconds to wait before a rerun
                        (stop - and wait 0 otherwise)
  summarize SRC PKG LOG [LIMITED]
                        print one table row per top-level test in a
                        `go test -json` LOG of package PKG, noting each rerun
                        LIMITED records
  example-config EXAMPLE OUT VARIANT VERSION
                        write the registry example directory EXAMPLE
                        (resource.tf) to OUT as Terraform would run it:
                        placeholders substituted, and for VARIANT `stripped`
                        the recorded omissions removed; print each change
  examples ROOT WORK TERRAFORM VERSION NAME...
                        run each registry example ROOT/NAME (resource.tf,
                        import.sh) twice (as written, stripped): apply, a
                        second plan that must be empty, a read of each data
                        source against its resource, import.sh into a fresh
                        state, destroy, then the sweep; print one table row
                        per example and variant
  supplementary ROOT WORK TERRAFORM VERSION NAME...
                        the same for bex's own configurations ROOT/NAME, once

snapshot, sweep and examples read BEX_API_URL (the bex-api origin, with or
without /v1) and RENDER_API_KEY / RENDER_OWNER_ID from the environment. The
key is sent as a bearer header and never printed.
"""

import contextlib
import io
import json
import math
import os
import re
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

# Every owner-scoped collection a provider test can leave a resource in, in
# deletion order: services before the datastores and env groups they may link,
# projects last because their environments hold the rest. Dedicated IPs, log
# streams and metrics streams are recorded omissions on bex (ADR018), so there
# is nothing of theirs to sweep; notification settings are per-owner settings,
# not created resources.
COLLECTIONS = [
    "services",
    "postgres",
    "key-value",
    "redis",
    "env-groups",
    "webhooks",
    "registrycredentials",
    "projects",
]
PAGE = 100


def api_base():
    url = os.environ["BEX_API_URL"].rstrip("/")
    if url.endswith("/v1"):
        url = url[: -len("/v1")]
    return url + "/v1"


def request(method, path, query=None):
    url = api_base() + path
    if query:
        url += "?" + urllib.parse.urlencode(query)
    req = urllib.request.Request(url, method=method)
    req.add_header("Authorization", "Bearer " + os.environ["RENDER_API_KEY"])
    req.add_header("Accept", "application/json")
    # Production's edge refuses urllib's default User-Agent with 403
    # (Cloudflare error 1010), which would hide every resource from the sweep.
    req.add_header("User-Agent", "bex-terraform-provider-verify")
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            body = resp.read()
            return resp.status, json.loads(body) if body else None
    except urllib.error.HTTPError as err:
        body = err.read()
        try:
            return err.code, json.loads(body) if body else None
        except ValueError:
            return err.code, None


def unwrap(item):
    """A Render list item is {cursor, <kind>: {...}}; a few lists are flat."""
    if isinstance(item, dict) and "id" in item:
        return item
    if isinstance(item, dict):
        for key, value in item.items():
            if key != "cursor" and isinstance(value, dict) and "id" in value:
                return value
    return None


def list_collection(collection):
    """Every {id, name} in the collection, following Render's cursor paging.

    A collection the target does not serve (404) or cannot serve right now
    (an unconfigured secret store answers 503 for env groups on a bare dev
    stack) reads as empty, with a note on stderr: nothing can have been
    created there either. Any other refusal stops the run, since a sweep
    that cannot list cannot find what a test left behind.
    """
    owner = os.environ["RENDER_OWNER_ID"]
    found, cursor = {}, None
    while True:
        query = {"ownerId": owner, "limit": PAGE}
        if cursor:
            query["cursor"] = cursor
        status, body = request("GET", "/" + collection, query)
        if status in (404, 503):
            print(f"  note: GET /{collection} answered {status}; treated as empty", file=sys.stderr)
            return found
        if status != 200 or not isinstance(body, list):
            raise SystemExit(f"error: GET /{collection} answered {status}; the sweep cannot see what was created")
        for item in body:
            resource = unwrap(item)
            if resource:
                found[resource["id"]] = resource.get("name", "")
        if len(body) < PAGE:
            return found
        cursor = body[-1].get("cursor") if isinstance(body[-1], dict) else None
        if not cursor:
            return found


def cmd_snapshot(out):
    with open(out, "w") as fh:
        json.dump({c: list_collection(c) for c in COLLECTIONS}, fh)
    return 0


def cmd_sweep(before_path, wait_seconds=120):
    with open(before_path) as fh:
        before = json.load(fh)
    created = {}
    for collection in COLLECTIONS:
        new = {
            rid: name
            for rid, name in list_collection(collection).items()
            if rid not in before.get(collection, {})
        }
        for rid, name in new.items():
            status, _ = request("DELETE", f"/{collection}/{urllib.parse.quote(rid)}")
            print(f"  swept {collection}/{rid} ({name}): DELETE {status}")
        created[collection] = new
    deadline = time.time() + wait_seconds
    while True:
        left = [
            f"{c}/{rid}"
            for c, ids in created.items()
            if ids
            for rid in set(ids) & set(list_collection(c))
        ]
        if not left:
            return 0
        if time.time() > deadline:
            print("  error: still listed after the sweep: " + ", ".join(sorted(left)), file=sys.stderr)
            return 1
        time.sleep(5)


TEST_FUNC = re.compile(r"^func (Test\w+)\(t \*testing\.T\)", re.M)
CASSETTE = re.compile(r'SetupRecordingProvider(?:ConfigureWait)?\(t, "([^"]+)"')


def test_targets(pkg_dir):
    """Map each test function to (`bex` or `offline`, its cassette names).

    A test whose body sets up the recording provider talks to RENDER_HOST
    when UPDATE_RECORDINGS=true and writes what it heard to
    testdata/<cassette>.yaml beside it; every other test drives an httptest
    fake or no server at all, so its result says nothing about bex.
    """
    targets = {}
    for root, _, files in os.walk(pkg_dir):
        for name in files:
            if not name.endswith("_test.go"):
                continue
            with open(os.path.join(root, name)) as fh:
                src = fh.read()
            rel = os.path.relpath(root, pkg_dir)
            matches = list(TEST_FUNC.finditer(src))
            for i, match in enumerate(matches):
                end = matches[i + 1].start() if i + 1 < len(matches) else len(src)
                body = src[match.start() : end]
                target = "bex" if "SetupRecordingProvider" in body else "offline"
                targets[(rel, match.group(1))] = (target, CASSETTE.findall(body))
    return targets


# --- rate limits (w22/077) ----------------------------------------------------

# Render's per-user limit on service creates: 20 an hour
# (api-docs.render.com/reference/rate-limiting; bex enforces the same row
# since w8-routine/410). The harness keeps at most 20 of its own creates in
# any rolling hour, which stays inside the limit however it is metered: a
# fixed hour, a sliding one, or bex's bucket of 20 refilling one every three
# minutes. A rerun waits for a refusal's Retry-After, or this hour when it
# names none; GitHub's anonymous limit on a dev stack is hourly too. A 429's
# RateLimit-Reset, the seconds until the refusing row is full again, waits
# longer when it is later (w22/082): Retry-After says when one more write
# fits, and a test makes a burst of them.
CREATES_PER_HOUR = 20
HOUR = 3600
INTERACTION = re.compile(r"^    - id: \d+[ \t]*$", re.M)


def header_seconds(response, name):
    """A response header's whole seconds in go-vcr's layout, or None. Go
    writes header names canonical (`Ratelimit-Reset`), so the name is matched
    without regard to case."""
    value = re.search(rf"^            (?i:{re.escape(name)}):\n                - \"?(\d+)\"?$", response, re.M)
    return int(value.group(1)) if value else None


def cassette_interactions(path):
    """The interactions of a go-vcr cassette, in order.

    Each is a dict: the request's `method`, `path` and `uri` (path and
    query), and the response's `code`, `retry_after` and `reset` (its
    Retry-After and RateLimit-Reset seconds, each None when absent) and raw
    `response` text. A line reader of go-vcr's own layout (requests and
    responses at eight spaces, header values at sixteen), so the harness needs
    no YAML library. A missing file has none.
    """
    try:
        with open(path) as fh:
            text = fh.read()
    except OSError:
        return []
    starts = [m.start() for m in INTERACTION.finditer(text)]
    interactions = []
    for i, start in enumerate(starts):
        block = text[start : starts[i + 1] if i + 1 < len(starts) else len(text)]
        request_text, _, response = block.partition("\n      response:\n")
        method = re.search(r"^        method: (\S+)", request_text, re.M)
        url = re.search(r"^        url: (\S+)", request_text, re.M)
        code = re.search(r"^        code: (\d+)", response, re.M)
        parts = urllib.parse.urlsplit(url.group(1).strip("'\"") if url else "")
        interactions.append(
            {
                "method": method.group(1) if method else "",
                "path": parts.path,
                "uri": parts.path + ("?" + parts.query if parts.query else ""),
                "code": int(code.group(1)) if code else 0,
                "retry_after": header_seconds(response, "Retry-After"),
                "reset": header_seconds(response, "RateLimit-Reset"),
                "response": response,
            }
        )
    return interactions


def service_creates(interactions):
    """How many `POST /v1/services` the API counted: all but a 429."""
    return sum(1 for it in interactions if it["method"] == "POST" and it["path"] == "/v1/services" and it["code"] != 429)


def rate_limit_stop(interactions):
    """The rate-limit refusal a failed test stopped on, or None.

    Returns (what refused it, seconds to wait or None). The first refusal
    in the recording decides: a 429, or a 503 naming GITHUB_RATE_LIMITED (a
    dev stack checks public repositories anonymously). Its wait is its
    Retry-After or, for a 429, its RateLimit-Reset when that is later; a
    GITHUB_RATE_LIMITED 503's RateLimit-Reset is bex's own row, not GitHub's
    limit. Any other refusal first means the test failed for another reason.
    A 404 is no refusal here: the provider reads optional settings and checks
    each destroy with reads that answer 404. A 429 followed by the same
    request is one the provider's own retry got past (it retries a GET; a
    create's retry fails on its own empty body and never reaches the API).
    """
    for i, it in enumerate(interactions):
        if it["code"] < 400 or it["code"] == 404:
            continue
        following = interactions[i + 1] if i + 1 < len(interactions) else None
        if it["code"] == 429:
            if following and (following["method"], following["uri"]) == (it["method"], it["uri"]):
                continue
            waits = [w for w in (it["retry_after"], it["reset"]) if w is not None]
            return f"429 on {it['method']} {it['path']}", max(waits, default=None)
        if it["code"] == 503 and "GITHUB_RATE_LIMITED" in it["response"]:
            return f"GITHUB_RATE_LIMITED on {it['method']} {it['path']}", it["retry_after"]
        return None
    return None


def pace_wait(entries, creates, now, limit=CREATES_PER_HOUR, window=HOUR):
    """Seconds to wait before `creates` more service creates keep at most
    `limit` in every rolling `window`, given the ledger's (time, creates)
    entries. 0 when they fit now."""
    if creates <= 0:
        return 0
    recent = sorted((t, n) for t, n in entries if t > now - window and n > 0)
    excess = sum(n for _, n in recent) + min(creates, limit) - limit
    for t, n in recent:
        if excess <= 0:
            break
        excess -= n
        if excess <= 0:
            return max(0, math.ceil(t + window - now))
    return 0


def read_ledger(path):
    """The ledger's (time, creates) entries: one `<epoch> TAB <creates> TAB
    <test>` line per test that ran against the API."""
    entries = []
    try:
        with open(path) as fh:
            lines = fh.read().splitlines()
    except OSError:
        return entries
    for line in lines:
        fields = line.split("\t")
        try:
            entries.append((float(fields[0]), int(fields[1])))
        except (IndexError, ValueError):
            continue
    return entries


def cmd_pace(ledger, creates):
    print(pace_wait(read_ledger(ledger), int(creates), time.time()))
    return 0


def test_result(log_path, test):
    """The last pass, fail or skip `go test -json` reported for a top-level test."""
    result = None
    try:
        with open(log_path) as fh:
            lines = fh.readlines()
    except OSError:
        return None
    for raw in lines:
        try:
            event = json.loads(raw)
        except ValueError:
            continue
        if event.get("Test") == test and event.get("Action") in ("pass", "fail", "skip"):
            result = event["Action"]
    return result


def cmd_attempt(test_dir, test, expected, cassettes, log_path, marker):
    """Print `<creates spent> TAB <rate-limit stop, or -> TAB <seconds before a rerun>`.

    Only a cassette written since MARKER was touched is this attempt's: two
    tests may share one, and a test killed before its cleanup writes none.
    Without one, the test is taken to have spent what Render's recording did.
    """
    since = os.stat(marker).st_mtime_ns
    fresh = []
    for name in cassettes.split(","):
        path = os.path.join(test_dir, "testdata", name + ".yaml")
        with contextlib.suppress(OSError):
            written = os.stat(path).st_mtime_ns
            if written >= since:
                fresh.append((written, path))
    interactions = [it for _, path in sorted(fresh) for it in cassette_interactions(path)]
    spent = service_creates(interactions) if fresh else int(expected)
    stop, wait = "-", 0
    if test_result(log_path, test) == "fail":
        found = rate_limit_stop(interactions)
        if found:
            stop = found[0]
            wait = min(found[1], HOUR) if found[1] else HOUR
    print(f"{spent}\t{stop}\t{wait}")
    return 0


STEP_ERROR = re.compile(r"Step \d+/\d+ error: .*")
DETAIL_SKIP = re.compile(r"^(with |on |\d+: |Error: |│|\s*$)")


def first_error(lines):
    """One line naming why a test failed: the step and the first detail line."""
    text = [line.strip() for line in "".join(lines).splitlines()]
    step, detail = None, []
    for i, line in enumerate(text):
        if step is None:
            match = STEP_ERROR.search(line)
            if match:
                step = match.group(0)
            continue
        if line.startswith("Error: "):
            detail.append(line[len("Error: ") :])
            for follow in text[i + 1 :]:
                if follow.startswith("--- FAIL") or follow.startswith("Error: "):
                    break
                if not DETAIL_SKIP.match(follow):
                    detail.append(follow)
                if len(detail) >= 3:
                    break
            break
        # A non-empty plan after apply: name the attributes Terraform would
        # change (its diff lines carry "->" or "forces replacement").
        if " -> " in line or "forces replacement" in line:
            detail.append(line)
            if len(detail) >= 2:
                break
    if step is None:
        for line in text:
            if line and not line.startswith(("=== ", "--- ", "provider.go:")):
                step = line
                break
    out = " — ".join(x for x in [step, " ".join(detail)] if x)
    out = out.replace("|", "\\|")
    return out[:300] if out else "-"


def cmd_tests(src, pkg):
    pkg_dir = os.path.join(src, "internal", "provider", pkg)
    for (rel, test), (target, cassettes) in sorted(test_targets(pkg_dir).items()):
        paths = [os.path.join(pkg_dir, rel, "testdata", name + ".yaml") for name in cassettes]
        creates = sum(service_creates(cassette_interactions(path)) for path in paths)
        print(f"{rel}\t{test}\t{target}\t{creates}\t{','.join(cassettes) or '-'}")
    return 0


def read_limited(path):
    """(dir, test) -> the rate-limit stops of its attempts, in order: one
    `<dir> TAB <test> TAB <attempt> TAB <stop> TAB <wait>` line each."""
    stops = {}
    if not path:
        return stops
    with contextlib.suppress(OSError), open(path) as fh:
        for line in fh.read().splitlines():
            fields = line.split("\t")
            if len(fields) >= 4:
                stops.setdefault((fields[0], fields[1]), []).append(fields[3])
    return stops


def cmd_summarize(src, pkg, log_path, limited_path=None):
    pkg_dir = os.path.join(src, "internal", "provider", pkg)
    targets = test_targets(pkg_dir)
    limited = read_limited(limited_path)
    prefix = "terraform-provider-render/internal/provider/" + pkg
    results, outputs, build_failures = {}, {}, []
    with open(log_path) as fh:
        for raw in fh:
            try:
                event = json.loads(raw)
            except ValueError:
                continue
            package = event.get("Package", "")
            rel = (package[len(prefix) :].lstrip("/") or ".") if package.startswith(prefix) else package
            test = event.get("Test")
            action = event.get("Action")
            if not test:
                if event.get("FailedBuild") or "[build failed]" in event.get("Output", ""):
                    build_failures.append(rel)
                continue
            if "/" in test:
                continue
            key = (rel, test)
            if action == "run":
                # A rerun: its output, not the stopped attempt's, says why.
                outputs[key] = []
            elif action == "output":
                outputs.setdefault(key, []).append(event.get("Output", ""))
            elif action in ("pass", "fail", "skip"):
                results[key] = (action, event.get("Elapsed", 0))
    failed = 0
    for key in sorted(results):
        rel, test = key
        action, elapsed = results[key]
        target = targets.get(key, ("bex", []))[0]
        reason = first_error(outputs.get(key, [])) if action == "fail" else "-"
        if action == "fail" and target == "bex":
            failed += 1
        where = pkg if rel == "." else f"{pkg}/{rel}"
        result = action.upper()
        stops = limited.get(key, [])
        if stops:
            again = f"; stopped again on {stops[1]}" if len(stops) > 1 else ""
            result += f" (rerun after {stops[0]}{again})"
        print(f"| {where} | {test} | {target} | {result} | {elapsed:.0f} | {reason} |")
    for rel in sorted(set(build_failures)):
        failed += 1
        print(f"| {pkg}/{rel} | (build) | - | FAIL | 0 | the package did not compile |")
    if not results and not build_failures:
        print(f"| {pkg} | (none) | - | - | 0 | no test ran: none at the pinned commit, or none matched TF_VERIFY_RUN |")
    return 1 if failed else 0


# --- registry examples (w22/m1042) ------------------------------------------

# Values in the pinned examples that cannot work anywhere, each with the
# working value the run uses instead. Every substitution is printed.
PLACEHOLDERS = [
    (
        '"https://github.com/example/git-repo"',
        '"https://github.com/render-examples/express-hello-world"',
        "a repository that does not exist; Render's own Node example instead",
    ),
]

PROVIDERS_TF = """terraform {
  required_providers {
    render = {
      source  = "render-oss/render"
      version = "%s"
    }
  }
}

# RENDER_HOST, RENDER_API_KEY and RENDER_OWNER_ID come from the environment.
provider "render" {}
"""


def block_end(text, open_brace):
    """The index just past the `}` closing the `{` at open_brace."""
    depth, i, quoted = 0, open_brace, False
    while i < len(text):
        c = text[i]
        if quoted:
            if c == "\\":
                i += 1
            elif c == '"':
                quoted = False
        elif c == '"':
            quoted = True
        elif c == "{":
            depth += 1
        elif c == "}":
            depth -= 1
            if depth == 0:
                return i + 1
        i += 1
    raise ValueError("unbalanced braces")


def remove_blocks(text, name, keep=lambda body: False):
    """Remove every `name = { ... }` attribute (with its line) unless keep(body)."""
    pattern = re.compile(r"^[ \t]*" + re.escape(name) + r"[ \t]*=[ \t]*\{", re.M)
    removed, pos = 0, 0
    while True:
        match = pattern.search(text, pos)
        if not match:
            return text, removed
        end = block_end(text, match.end() - 1)
        body = text[match.end() - 1 : end]
        if keep(body):
            pos = end
            continue
        if end < len(text) and text[end] == "\n":
            end += 1
        text = text[: match.start()] + text[end:]
        removed += 1
        pos = match.start()


def previews_off(body):
    return re.search(r'generation\s*=\s*"off"', body) is not None


def strip_omissions(text):
    """Remove the attributes bex refuses by a recorded omission or non-goal
    (the Terraform checklist's list); return the text and changes."""
    changes = []
    text, n = remove_blocks(text, "previews", keep=previews_off)
    if n:
        changes.append(f"removed previews with generation other than off ×{n} (PR previews non-goal)")
    text, n = remove_blocks(text, "parameter_overrides")
    if n:
        changes.append(f"removed parameter_overrides ×{n} (Render retired it, w2/066)")
    text, n = re.subn(r'^[ \t]*preview_notifications_enabled[ \t]*=[ \t]*"true"[ \t]*\n', "", text, flags=re.M)
    if n:
        changes.append(f'removed preview_notifications_enabled = "true" ×{n} (recorded divergence)')
    return text, changes


def example_config(example_dir, out_dir, variant, version):
    """Write the example as run and return the list of changes made to it."""
    with open(os.path.join(example_dir, "resource.tf")) as fh:
        text = fh.read()
    changes = []
    for old, new, why in PLACEHOLDERS:
        if old in text:
            text = text.replace(old, new)
            changes.append(f"{old} -> {new} ({why})")
    if variant == "stripped":
        text, stripped = strip_omissions(text)
        changes += stripped
    os.makedirs(out_dir, exist_ok=True)
    with open(os.path.join(out_dir, "main.tf"), "w") as fh:
        fh.write(text)
    with open(os.path.join(out_dir, "providers.tf"), "w") as fh:
        fh.write(PROVIDERS_TF % version)
    return changes


def cmd_example_config(example_dir, out_dir, variant, version):
    for change in example_config(example_dir, out_dir, variant, version):
        print(change)
    return 0


IMPORT_LINE = re.compile(r"^\s*terraform import\s+(\S+)\s+(\S+)", re.M)


def import_targets(import_sh):
    """[(address, placeholder id)] from an example's import.sh."""
    with open(import_sh) as fh:
        return IMPORT_LINE.findall(fh.read())


def state_resources(state):
    """{address: values} for every resource in `terraform show -json` output."""
    found = {}

    def walk(module):
        for res in module.get("resources", []):
            found[res["address"]] = res.get("values", {})
        for child in module.get("child_modules", []):
            walk(child)

    walk((state.get("values") or {}).get("root_module", {}))
    return found


def import_id(values, placeholder):
    """The real id to import: the attribute whose value has the placeholder's
    prefix (`srv-`, `evg-` …), `id` first; render_env_group_link imports by
    its env_group_id."""
    prefix = placeholder.split("-", 1)[0] + "-"
    for value in [values.get("id")] + [values[k] for k in sorted(values)]:
        if isinstance(value, str) and value.startswith(prefix):
            return value
    return values.get("id")


def differing(applied, imported, prefix=""):
    """The attribute paths whose imported value differs from the applied one,
    descending into objects (`env_vars.INSTANCE_ID.generate_value`). Values
    are never printed: they include secrets."""
    out = []
    for k in sorted(set(applied) | set(imported)):
        a, b = applied.get(k), imported.get(k)
        if a == b:
            continue
        if isinstance(a, dict) and isinstance(b, dict):
            out += differing(a, b, prefix + k + ".")
        else:
            out.append(prefix + k)
    return out


def terraform(tf, cwd, args, log, timeout):
    """Run Terraform, appending its output to log; return (exit code, output)."""
    env = dict(os.environ, TF_IN_AUTOMATION="1", TF_INPUT="0", CHECKPOINT_DISABLE="1")
    env["RENDER_HOST"] = api_base()
    with open(log, "a") as fh:
        fh.write(f"\n$ terraform {' '.join(args)}\n")
    try:
        proc = subprocess.run([tf] + args, cwd=cwd, env=env, capture_output=True, text=True, timeout=timeout)
        code, out = proc.returncode, proc.stdout + proc.stderr
    except subprocess.TimeoutExpired as err:
        # TimeoutExpired carries bytes whatever text= says.
        code = 124
        out = b"".join(x for x in (err.stdout, err.stderr) if x).decode(errors="replace")
        out += f"\nError: timed out after {timeout} s\n"
    with open(log, "a") as fh:
        fh.write(out)
    return code, out


ANSI = re.compile(r"\x1b\[[0-9;]*m")


def tf_error(out):
    """The first `Error:` of a Terraform run and the detail line after it."""
    lines = [ANSI.sub("", line).strip(" │╷╵") for line in out.splitlines()]
    for i, line in enumerate(lines):
        if line.startswith("Error: "):
            detail = [line[len("Error: ") :]]
            for follow in lines[i + 1 :]:
                if follow and not DETAIL_SKIP.match(follow):
                    detail.append(follow)
                    break
            return " ".join(detail)
    return "-"


def plan_changes(out):
    """The resource and attribute lines a non-empty plan would change."""
    picked = []
    for line in out.splitlines():
        line = ANSI.sub("", line).strip()
        if (line.startswith("# ") and (" will be " in line or " must be " in line)) or " -> " in line:
            picked.append(line)
        if len(picked) >= 3:
            break
    return " ".join(picked) or "the plan was not empty"


def data_source_reads(resources):
    """Each data source in the state against the resource it reads: "ok", or
    the attributes both carry that it reads back differently."""
    managed = {a: v for a, v in resources.items() if not a.startswith("data.")}
    notes = []
    for address, values in sorted(resources.items()):
        if not address.startswith("data."):
            continue
        rtype = address.split(".")[1]
        same_type = [v for a, v in managed.items() if a.split(".")[0] == rtype]
        match = [v for v in same_type if v.get("id") == values.get("id")] or same_type[:1]
        if not match:
            notes.append(f"{address}: no {rtype} in the configuration")
            continue
        shared = set(values) & set(match[0])
        diff = differing({k: values[k] for k in shared}, {k: match[0][k] for k in shared})
        notes.append(f"{address}: " + ("ok" if not diff else "differs: " + ", ".join(diff)))
    return notes


def run_example(example_dir, base, tf, version, variant, timeout):
    """Grade one configuration in one variant: a dict of step results and notes."""
    shutil.rmtree(base, ignore_errors=True)
    apply_dir, import_dir = os.path.join(base, "apply"), os.path.join(base, "import")
    log = os.path.join(base, "terraform.log")
    changes = example_config(example_dir, apply_dir, variant, version)
    row = {"apply": "-", "plan": "-", "import": "-", "destroy": "-", "error": "-", "changes": changes, "swept": 0, "reads": []}

    def fail(step, why):
        row[step] = "FAIL"
        if row["error"] == "-":
            row["error"] = f"{step}: {why}"

    def run(cwd, command, *args):
        # Flags before the positional arguments, which end Terraform's flag
        # parsing. TF_INPUT=0 in terraform() stands for -input=false.
        return terraform(tf, cwd, [command, "-no-color", *args], log, timeout)

    before = os.path.join(base, "before.json")
    cmd_snapshot(before)
    code, out = run(apply_dir, "init")
    if code != 0:
        fail("apply", "init: " + tf_error(out))
        return row
    code, out = run(apply_dir, "apply", "-auto-approve")
    if code == 0:
        row["apply"] = "ok"
        code, out = run(apply_dir, "plan", "-detailed-exitcode")
        if code == 0:
            row["plan"] = "ok"
        elif code == 2:
            fail("plan", plan_changes(out))
        else:
            fail("plan", tf_error(out))
        code, out = run(apply_dir, "show", "-json")
        resources = state_resources(json.loads(out)) if code == 0 else {}
        row["reads"] = data_source_reads(resources)
        row["import"] = grade_import(run, example_dir, apply_dir, import_dir, resources, fail, row["changes"])
    else:
        fail("apply", tf_error(out))
    code, out = run(apply_dir, "destroy", "-auto-approve")
    if code == 0:
        row["destroy"] = "ok"
    else:
        fail("destroy", tf_error(out))
    sweep_log = io.StringIO()
    with contextlib.redirect_stdout(sweep_log):
        swept_ok = cmd_sweep(before, int(os.environ.get("TF_VERIFY_SWEEP_WAIT", "120"))) == 0
    with open(os.path.join(base, "sweep.log"), "w") as fh:
        fh.write(sweep_log.getvalue())
    row["swept"] = sum(1 for line in sweep_log.getvalue().splitlines() if line.startswith("  swept "))
    if not swept_ok:
        fail("destroy", "the sweep could not delete what the example left (see sweep.log)")
    return row


def import_address(address, resources):
    """The applied resource an import.sh line means: its own address, or, for
    the registry examples' generic `<type>.resource_name`, the configuration's
    one resource of that type."""
    if address in resources:
        return address
    same = [a for a in resources if a.split(".")[0] == address.split(".")[0]]
    return same[0] if len(same) == 1 else None


def grade_import(run, example_dir, apply_dir, import_dir, resources, fail, notes):
    """Run the example's import.sh against the applied ids in a fresh state."""
    targets = import_targets(os.path.join(example_dir, "import.sh"))
    if not targets:
        fail("import", "import.sh names no `terraform import`")
        return "FAIL"
    os.makedirs(import_dir, exist_ok=True)
    for f in ("main.tf", "providers.tf", ".terraform.lock.hcl"):
        if os.path.exists(os.path.join(apply_dir, f)):
            shutil.copy(os.path.join(apply_dir, f), import_dir)
    code, out = run(import_dir, "init")
    if code != 0:
        fail("import", "init: " + tf_error(out))
        return "FAIL"
    differs = []
    for written, placeholder in targets:
        address = import_address(written, resources)
        if address is None:
            fail("import", f"{written} is not in the applied state")
            return "FAIL"
        if address != written:
            notes.append(f"import.sh's {written} -> {address} (the address the example declares)")
        real = import_id(resources[address], placeholder)
        code, out = run(import_dir, "import", address, real)
        if code != 0:
            fail("import", tf_error(out))
            return "FAIL"
        code, out = run(import_dir, "show", "-json")
        imported = state_resources(json.loads(out)).get(address, {}) if code == 0 else {}
        differs += differing(resources[address], imported)
    # The imported state is discarded: the applied state destroys everything.
    shutil.rmtree(import_dir, ignore_errors=True)
    return "ok, differs: " + ", ".join(differs) if differs else "ok"


# The registry examples run as written and stripped; bex's own supplementary
# configurations (scripts/terraform-provider-verify/supplementary) as written.
VARIANTS = {"examples": ("written", "stripped"), "supplementary": ("written",)}


def cmd_examples(mode, root, work, tf, version, names):
    timeout = int(os.environ.get("TF_VERIFY_EXAMPLE_TIMEOUT", "1800"))
    print("| configuration | variant | apply | second plan | import | destroy | swept | first error |")
    print("| --- | --- | --- | --- | --- | --- | --- | --- |")
    failed, notes = 0, []
    for name in names:
        for variant in VARIANTS[mode]:
            base = os.path.join(work, mode, variant, name)
            row = run_example(os.path.join(root, name), base, tf, version, variant, timeout)
            steps = [row[k] for k in ("apply", "plan", "import", "destroy")]
            if any(s != "ok" and not s.startswith("ok,") for s in steps):
                failed += 1
            cells = [name, variant] + steps + [str(row["swept"]), row["error"][:300]]
            print("| " + " | ".join(c.replace("|", "\\|") for c in cells) + " |", flush=True)
            notes += [f"{name} ({variant}): {c}" for c in row["changes"]]
            notes += [f"{name} ({variant}) reads {r}" for r in row["reads"]]
    if notes:
        print("\nchanges made to the configurations, and what each data source read back:")
        for note in notes:
            print("  " + note)
    return 1 if failed else 0


def main(argv):
    if len(argv) >= 2 and argv[0] == "snapshot":
        return cmd_snapshot(argv[1])
    if len(argv) >= 2 and argv[0] == "sweep":
        return cmd_sweep(argv[1], int(os.environ.get("TF_VERIFY_SWEEP_WAIT", "120")))
    if len(argv) >= 3 and argv[0] == "tests":
        return cmd_tests(argv[1], argv[2])
    if len(argv) >= 3 and argv[0] == "pace":
        return cmd_pace(argv[1], argv[2])
    if len(argv) >= 7 and argv[0] == "attempt":
        return cmd_attempt(*argv[1:7])
    if len(argv) >= 4 and argv[0] == "summarize":
        return cmd_summarize(argv[1], argv[2], argv[3], argv[4] if len(argv) >= 5 else None)
    if len(argv) >= 5 and argv[0] == "example-config":
        return cmd_example_config(argv[1], argv[2], argv[3], argv[4])
    if len(argv) >= 6 and argv[0] in VARIANTS:
        return cmd_examples(argv[0], argv[1], argv[2], argv[3], argv[4], argv[5:])
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
