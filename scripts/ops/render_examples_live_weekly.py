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
"""Run the weekly render-examples live set and reconcile one GitHub issue per template (w6/m663).

Reads the fixed set and changed-template rule from scripts/ops/render-examples-live-weekly.txt,
discovers recently changed templates from github.com/render-examples (capped per run), and runs
scripts/ops/render-examples-live.sh for each template, with --values
scripts/ops/render-examples-live-values/<template>.txt whenever that file exists (w22/m964).

A changed template that asks for values (service-level `sync: false`) runs only when its file
has a line for every key it asks for. Otherwise it is not run: it counts as a skip, and one
issue per template (`render-examples-live: <template> needs values`) names the keys with no
line, never a value, until a run admits the template or it passes.

One-free-Postgres and GitHub rate-limit refusals are skips too. Each failing template gets one
GitHub issue (`render-examples-live: <template> fails`), commented on while it keeps failing
and closed on the next passing run.
"""

from __future__ import annotations

import argparse
import base64
import contextlib
import dataclasses
import datetime as dt
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import time
from typing import Any, Callable, Iterator

import yaml

SCRIPTS_DIR = pathlib.Path(__file__).resolve().parent
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

from deploy_latency import PIN_SUBJECT  # noqa: E402

REPO_ROOT = SCRIPTS_DIR.parents[1]
DEFAULT_LIST_FILE = SCRIPTS_DIR / "render-examples-live-weekly.txt"
LIVE_SCRIPT = SCRIPTS_DIR / "render-examples-live.sh"
CANARY_API_LIB = SCRIPTS_DIR / "lib" / "canary-api.sh"
# One `<service>:<KEY>=<value>` line per value a template asks for (w22/m962 t001).
VALUES_DIR = SCRIPTS_DIR / "render-examples-live-values"

ISSUE_LABEL = "render-examples-live"
ISSUE_COLOR = "B60205"
ISSUE_DESCRIPTION = "A render-examples template failed or needs values in the weekly live run (w6/m663)"

REPO_NAME_RE = re.compile(r"^[A-Za-z0-9._-]+$")
# A values line's key, and its blank or comment lines, as scripts/ops/render-examples-live.sh reads them.
VALUE_KEY_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_.-]*$")
VALUE_SKIP_LINE_RE = re.compile(r"^[ \t\n\r\f\v]*(#|$)")
MAX_CREATES_PER_RUN = 11
# The longest name or reason from a template's manifest, and the longest line of a live run, that
# is printed or put in an issue. A clean-up line lists every id left to delete by hand.
NAME_LIMIT = 120
LINE_LIMIT = 2000

# Skip patterns against the redacted result detail from scripts/ops/render-examples-live.sh.
FREE_POSTGRES_SKIP_PATTERNS = (
    "already has a free postgres",
    "free postgres database",
    "free_instance_limit",
)
GITHUB_RATE_LIMIT_SKIP_PATTERNS = (
    "github is rate-limiting bex",
    "github_rate_limited",
    "secondary rate limit",
)
ASKED_VALUES_SKIP_PATTERN = "the plan asks for values (sync: false) that were not given"


@dataclasses.dataclass(frozen=True)
class WeeklyConfig:
    fixed: list[str]
    changed_window_days: int
    changed_cap: int


@dataclasses.dataclass(frozen=True)
class TemplateSpec:
    name: str
    source: str  # "fixed" | "changed" | "dispatch"


@dataclasses.dataclass(frozen=True)
class RunResult:
    template: str
    source: str
    returncode: int
    outcome: str  # "live" | "failed" | "timeout" | "error" | "not run"
    stage: str
    detail: str
    result_line: str
    cleanup_line: str


def plain_text(text: str, limit: int = NAME_LIMIT) -> str:
    """`text` as one line that holds inside a Markdown code span and is no workflow command."""
    line = " ".join(text.split()).replace("`", "'").replace("##[", "## [")
    return line if len(line) <= limit else line[: limit - 1] + "…"


def issue_title(template: str) -> str:
    return f"render-examples-live: {template} fails"


def values_issue_title(template: str) -> str:
    return f"render-examples-live: {template} needs values"


def values_path(template: str, values_dir: pathlib.Path = VALUES_DIR) -> pathlib.Path:
    return values_dir / f"{template}.txt"


def values_file(template: str, values_dir: pathlib.Path = VALUES_DIR) -> pathlib.Path | None:
    """The template's committed values file, or None when it has none."""
    path = values_path(template, values_dir)
    return path if path.is_file() else None


def display_path(path: pathlib.Path) -> str:
    try:
        return str(path.relative_to(REPO_ROOT))
    except ValueError:
        return str(path)


def read_value_keys(path: pathlib.Path) -> tuple[set[tuple[str, str]], list[int]]:
    """Return the (service, KEY) pairs a values file has a line for, and its malformed line numbers.

    Reads lines as scripts/ops/render-examples-live.sh's --values does (blank and # lines skipped),
    so a line it would refuse is malformed here too. The values themselves are never kept.
    """
    given: set[tuple[str, str]] = set()
    malformed: list[int] = []
    for lineno, spec in enumerate(path.read_text(encoding="utf-8", errors="replace").split("\n"), 1):
        spec = spec.removesuffix("\r")
        if VALUE_SKIP_LINE_RE.match(spec):
            continue
        left, eq, _ = spec.partition("=")
        service, colon, key = left.rpartition(":")
        if eq and colon and service and VALUE_KEY_RE.match(key):
            given.add((service, key))
        else:
            malformed.append(lineno)
    return given, malformed


def load_weekly_config(path: pathlib.Path) -> WeeklyConfig:
    """Parse the list file: key=value settings plus one template name per line."""
    fixed: list[str] = []
    seen: set[str] = set()
    window_days = 7
    cap = 3
    for lineno, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = raw.split("#", 1)[0].strip()
        if not line:
            continue
        if "=" in line:
            key, val = (part.strip() for part in line.split("=", 1))
            if key == "changed_window_days":
                window_days = int(val)
                if window_days <= 0:
                    raise ValueError(f"{path}:{lineno}: changed_window_days must be positive")
            elif key == "changed_cap":
                cap = int(val)
                if cap < 0:
                    raise ValueError(f"{path}:{lineno}: changed_cap must be non-negative")
            else:
                raise ValueError(f"{path}:{lineno}: unknown setting {key!r}")
            continue
        if not REPO_NAME_RE.match(line):
            raise ValueError(f"{path}:{lineno}: invalid template name {line!r}")
        if line not in seen:
            seen.add(line)
            fixed.append(line)
    if not fixed:
        raise ValueError(f"{path}: fixed template list is empty")
    if len(fixed) + cap > MAX_CREATES_PER_RUN:
        raise ValueError(
            f"{path}: {len(fixed)} fixed + {cap} changed exceeds max {MAX_CREATES_PER_RUN} creates per run"
        )
    return WeeklyConfig(fixed=fixed, changed_window_days=window_days, changed_cap=cap)


def _previews_enabled_in_obj(obj: dict[str, Any]) -> bool:
    if obj.get("previewsEnabled") is True or obj.get("pullRequestPreviewsEnabled") is True:
        return True
    previews = obj.get("previews")
    if isinstance(previews, dict):
        gen = previews.get("generation")
        # YAML 1.1 parses unquoted `off` as False; treat both "off" and False as disabled.
        if gen is not None and gen is not False and str(gen).lower() != "off":
            return True
    return False


def _iter_services(doc: dict[str, Any]) -> Iterator[dict[str, Any]]:
    scopes: list[Any] = [doc, doc.get("ungrouped")]
    for project in doc.get("projects") or []:
        if isinstance(project, dict):
            scopes.extend(project.get("environments") or [])
    for scope in scopes:
        if not isinstance(scope, dict):
            continue
        for svc in scope.get("services") or []:
            if isinstance(svc, dict):
                yield svc


def is_eligible_changed_manifest(
    yaml_text: str, values: pathlib.Path | None = None
) -> tuple[bool, str, list[str]]:
    """Return (eligible, reason, missing) for a changed render-examples render.yaml.

    Matches docs/render-artifacts/render-examples-live.md: no `type: workflow`
    service and no enabled previews. A service-level `sync: false` variable
    (envVarGroups `sync: false` is ignored by Render and bex per w8/293) needs
    a `<service>:<KEY>=` line in the template's values file. `missing` names
    each `<service>:<KEY>` with no line, and each malformed line of the file,
    which scripts/ops/render-examples-live.sh would refuse; it is empty when the
    template is admitted or excluded for another reason. The reason and each entry
    are plain_text.
    """
    try:
        doc = yaml.safe_load(yaml_text)
    except yaml.YAMLError as exc:
        return False, plain_text(f"unparseable YAML ({exc})"), []
    if not isinstance(doc, dict):
        return False, "manifest root is not a mapping", []
    if _previews_enabled_in_obj(doc):
        return False, "enables previews (DO_NOT_DO non-goal)", []
    asked: list[tuple[str, str]] = []
    for svc in _iter_services(doc):
        if str(svc.get("type", "")).lower() == "workflow":
            return False, "declares type: workflow (DO_NOT_DO non-goal)", []
        if _previews_enabled_in_obj(svc):
            return False, "enables previews on service (DO_NOT_DO non-goal)", []
        for env_var in svc.get("envVars") or []:
            if isinstance(env_var, dict) and env_var.get("sync") is False:
                pair = (str(svc.get("name", "")), str(env_var.get("key", "")))
                if pair not in asked:
                    asked.append(pair)
    given, malformed = read_value_keys(values) if values is not None else (set(), [])
    missing = [plain_text(f"{service}:{key}") for service, key in asked if (service, key) not in given]
    missing.extend(f"line {n} (not <service>:<KEY>=<value>)" for n in malformed)
    if missing:
        return False, "asks for values (sync: false) its values file has no line for", missing
    return True, "", []


def _parse_iso8601(ts: str) -> dt.datetime:
    return dt.datetime.fromisoformat(ts.replace("Z", "+00:00"))


def discover_changed_templates(
    fixed: list[str],
    window_days: int,
    cap: int,
    now: dt.datetime,
    gh_api: Callable[[str], tuple[int, str, str]],
    values_dir: pathlib.Path = VALUES_DIR,
) -> tuple[list[str], list[tuple[str, str]], list[tuple[str, list[str]]]]:
    """Find up to `cap` unarchived render-examples repos whose render.yaml changed in `window_days`.

    Returns (selected, excluded, needs_values): a template that asks for a value its
    values file has no line for is not selected, does not count toward the cap, and
    is returned with its missing entries instead.
    """
    if cap <= 0:
        return [], [], []
    since_dt = now - dt.timedelta(days=window_days)
    since_iso = since_dt.strftime("%Y-%m-%dT%H:%M:%SZ")
    fixed_set = set(fixed)

    rc, out, err = gh_api("orgs/render-examples/repos?per_page=100")
    if rc != 0:
        raise RuntimeError(f"failed to list render-examples repos: {err.strip() or out.strip()}")
    repos_raw = json.loads(out)

    candidates: list[tuple[dt.datetime, str]] = []
    for repo in repos_raw:
        if not isinstance(repo, dict) or repo.get("archived"):
            continue
        name = repo.get("name") or ""
        pushed = repo.get("pushed_at") or ""
        if not name or not pushed or name in fixed_set:
            continue
        if not REPO_NAME_RE.match(name):
            continue
        pushed_dt = _parse_iso8601(pushed)
        if pushed_dt >= since_dt:
            candidates.append((pushed_dt, name))

    # Newest push first, deterministic repo-name tie-break.
    candidates.sort(key=lambda item: (-item[0].timestamp(), item[1]))

    selected: list[str] = []
    excluded: list[tuple[str, str]] = []
    needs_values: list[tuple[str, list[str]]] = []
    for _, name in candidates:
        if len(selected) >= cap:
            excluded.append((name, f"cap ({cap}) reached"))
            continue
        touched_path = ""
        for path in ("render.yaml", "render.yml"):
            c_rc, c_out, c_err = gh_api(
                f"repos/render-examples/{name}/commits?path={path}&since={since_iso}&per_page=1"
            )
            if c_rc != 0:
                raise RuntimeError(f"failed to read commits for render-examples/{name}/{path}: {c_err.strip()}")
            commits = json.loads(c_out)
            if isinstance(commits, list) and len(commits) > 0:
                touched_path = path
                break
        if not touched_path:
            continue
        f_rc, f_out, f_err = gh_api(f"repos/render-examples/{name}/contents/{touched_path}")
        if f_rc != 0:
            if "404" in f_err or "Not Found" in f_out:
                excluded.append((name, f"{touched_path} removed"))
                continue
            raise RuntimeError(f"failed to fetch render-examples/{name}/{touched_path}: {f_err.strip()}")
        file_obj = json.loads(f_out)
        content_b64 = file_obj.get("content") or ""
        yaml_text = base64.b64decode(content_b64).decode("utf-8", errors="replace")
        eligible, reason, missing = is_eligible_changed_manifest(yaml_text, values_file(name, values_dir))
        if eligible:
            selected.append(name)
        elif missing:
            needs_values.append((name, missing))
        else:
            excluded.append((name, reason))
    return selected, excluded, needs_values


def parse_run_output(template: str, source: str, returncode: int, stdout: str) -> RunResult:
    """Parse `<repo> <outcome> <stage> <detail>` and `cleanup:` from render-examples-live.sh, as plain_text."""
    result_line = ""
    cleanup_line = ""
    outcome = "error"
    stage = "run"
    detail = f"no result line printed (exit {returncode})"

    prefix = f"{template} "
    for raw in stdout.splitlines():
        line = plain_text(raw, LINE_LIMIT)
        if not line:
            continue
        if not result_line and line.startswith(prefix):
            parts = line.split(" ", 3)
            if len(parts) >= 3 and parts[1] in ("live", "failed", "timeout"):
                result_line = line
                outcome = parts[1]
                stage = parts[2]
                detail = parts[3] if len(parts) == 4 else "-"
        elif line.startswith("cleanup:"):
            cleanup_line = line

    if returncode == 3:
        outcome = "failed"
        stage = "cleanup"
        if cleanup_line:
            detail = cleanup_line
    if not result_line:
        result_line = f"{template} {outcome} {stage} {detail}"
    return RunResult(
        template=template,
        source=source,
        returncode=returncode,
        outcome=outcome,
        stage=stage,
        detail=detail,
        result_line=result_line,
        cleanup_line=cleanup_line,
    )


def classify_result(res: RunResult) -> tuple[str, str]:
    """Return (status, skip_reason) where status is 'pass', 'skip', or 'fail'."""
    # Cleanup residue is never a skip.
    if res.returncode == 3 or res.stage == "cleanup":
        return "fail", ""
    if res.returncode == 0 and res.outcome == "live":
        return "pass", ""

    lower = res.detail.lower()
    if any(pat in lower for pat in FREE_POSTGRES_SKIP_PATTERNS):
        return "skip", "one-free-Postgres limit in workspace"
    if any(pat in lower for pat in GITHUB_RATE_LIMIT_SKIP_PATTERNS):
        return "skip", "GitHub rate limit (w6/185)"
    # A key Render added between discovery and the plan: still a skip for a changed template.
    if res.source == "changed" and ASKED_VALUES_SKIP_PATTERN in lower:
        return "skip", "changed template asks for values (sync: false) its values file has no line for"
    return "fail", ""


def resolve_production_pin(repository: str, gh_api: Callable[[str], tuple[int, str, str]]) -> str:
    """Find the newest `chore(deploy): pin platform images to <sha>` on main."""
    for page in range(1, 4):
        rc, out, _ = gh_api(f"repos/{repository}/commits?sha=main&per_page=100&page={page}")
        if rc != 0:
            break
        try:
            commits = json.loads(out)
        except ValueError:
            break
        if not isinstance(commits, list) or not commits:
            break
        for entry in commits:
            msg = ((entry.get("commit") or {}).get("message") or "").splitlines()[0]
            match = PIN_SUBJECT.match(msg)
            if match:
                return match.group(1)
    return "unknown"


@contextlib.contextmanager
def _temp_markdown_file(content: str) -> Iterator[str]:
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", suffix=".md", delete=False) as tf:
        tf.write(content)
        path = tf.name
    try:
        yield path
    finally:
        os.unlink(path)


def _gh_run_with_retry(
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    args: list[str],
    retry_delay: float,
    attempts: int = 3,
) -> tuple[int, str, str]:
    rc, out, err = 1, "", ""
    for attempt in range(1, attempts + 1):
        rc, out, err = gh_exec(args)
        if rc == 0:
            return rc, out, err
        if attempt < attempts and retry_delay > 0:
            time.sleep(attempt * retry_delay)
    return rc, out, err


def _list_open_issues(
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    retry_delay: float,
) -> dict[str, int]:
    rc, out, err = _gh_run_with_retry(
        gh_exec,
        [
            "issue",
            "list",
            "--repo",
            repository,
            "--label",
            ISSUE_LABEL,
            "--state",
            "open",
            "--limit",
            "200",
            "--json",
            "number,title",
        ],
        retry_delay=retry_delay,
    )
    if rc != 0:
        raise RuntimeError(f"gh issue list failed: {err.strip() or out.strip()}")
    issues = json.loads(out) if out.strip() else []
    by_title: dict[str, int] = {}
    for item in issues:
        title = item.get("title")
        if title and title not in by_title:
            by_title[title] = int(item["number"])
    return by_title


def _find_open_issue(
    repository: str,
    title: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    retry_delay: float,
) -> int | None:
    return _list_open_issues(repository, gh_exec, retry_delay).get(title)


def _ensure_label(
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    retry_delay: float,
) -> None:
    rc, out, err = _gh_run_with_retry(
        gh_exec,
        [
            "label",
            "create",
            ISSUE_LABEL,
            "--repo",
            repository,
            "--color",
            ISSUE_COLOR,
            "--description",
            ISSUE_DESCRIPTION,
            "--force",
        ],
        retry_delay=retry_delay,
    )
    if rc != 0:
        raise RuntimeError(f"gh label create failed: {err.strip() or out.strip()}")


def _format_failure_body(res: RunResult, pin: str, run_url: str, *, is_comment: bool) -> str:
    heading = (
        f"Still failing in the weekly live run (`{res.source}` set)."
        if is_comment
        else f"The weekly live run failed for `render-examples/{res.template}` (`{res.source}` set)."
    )
    lines = [
        heading,
        "",
        f"- **Result:** `{res.result_line}`",
        f"- **Stage:** `{res.stage}` (exit `{res.returncode}`)",
        f"- **Production pin:** `{pin}`",
    ]
    if res.cleanup_line:
        lines.append(f"- **Cleanup:** `{res.cleanup_line}`")
    if run_url:
        lines.append(f"- **Workflow run:** {run_url}")
    lines.extend(
        [
            "",
            "Reproduce against `bex-canary`:",
            "```bash",
            f"BEX_API_URL=https://api.bex.co BEX_API_TOKEN=<key> bash scripts/ops/render-examples-live.sh {res.template}",
            "```",
            "",
            "This issue is updated on subsequent failing runs and closed automatically on the next passing run.",
        ]
    )
    return "\n".join(lines) + "\n"


def _format_close_comment(res: RunResult, pin: str, run_url: str) -> str:
    lines = [
        f"Recovered: `render-examples/{res.template}` passed in the live run.",
        "",
        f"- **Result:** `{res.result_line}`",
        f"- **Production pin:** `{pin}`",
    ]
    if run_url:
        lines.append(f"- **Workflow run:** {run_url}")
    return "\n".join(lines) + "\n"


def _format_values_body(
    template: str, missing: list[str], pin: str, run_url: str, values_dir: pathlib.Path, *, is_comment: bool
) -> str:
    path = display_path(values_path(template, values_dir))
    heading = (
        f"`render-examples/{template}` changed again and still asks for values with no line."
        if is_comment
        else f"`render-examples/{template}` changed in the last week and asks for values (`sync: false`) "
        "the weekly live run has no line for, so it was not run."
    )
    lines = [heading, "", f"Add a `<service>:<KEY>=<value>` line to `{path}` for each of:", ""]
    lines.extend(f"- `{entry}`" for entry in missing)
    lines.extend(["", f"- **Production pin:** `{pin}`"])
    if run_url:
        lines.append(f"- **Workflow run:** {run_url}")
    lines.extend(
        [
            "",
            "Placeholders and harmless configuration only, never a real credential "
            "(docs/render-artifacts/render-examples-live.md, \"How the 20 templates were chosen and how values are assigned\").",
            "",
            "This issue is closed automatically on the first run that admits the template "
            f"(a dispatch with `templates={template}` that passes closes it too).",
        ]
    )
    return "\n".join(lines) + "\n"


def _existing_issue(
    title: str,
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    retry_delay: float,
    open_issues: dict[str, int] | None,
) -> int | None:
    if open_issues is not None:
        return open_issues.get(title)
    return _find_open_issue(repository, title, gh_exec, retry_delay)


def _close_issue(
    title: str,
    comment: str,
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    *,
    retry_delay: float,
    open_issues: dict[str, int] | None,
) -> str:
    """Close the open issue titled `title`; returns 'ok' when there is none, else 'closed #N'."""
    existing = _existing_issue(title, repository, gh_exec, retry_delay, open_issues)
    if existing is None:
        return "ok"
    rc, out, err = _gh_run_with_retry(
        gh_exec,
        ["issue", "close", str(existing), "--repo", repository, "--comment", comment],
        retry_delay=retry_delay,
    )
    if rc != 0:
        raise RuntimeError(f"gh issue close #{existing} failed: {err.strip() or out.strip()}")
    if open_issues is not None:
        open_issues.pop(title, None)
    return f"closed #{existing}"


def _open_or_comment_issue(
    title: str,
    open_body: str,
    comment_body: str,
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    *,
    retry_delay: float,
    label_ensured: list[bool] | None,
    open_issues: dict[str, int] | None,
) -> str:
    """Comment on the open issue titled `title`, or open it; returns 'commented #N', 'opened' or 'opened #N'."""
    existing = _existing_issue(title, repository, gh_exec, retry_delay, open_issues)
    if existing is not None:
        with _temp_markdown_file(comment_body) as body_path:
            rc, out, err = _gh_run_with_retry(
                gh_exec,
                ["issue", "comment", str(existing), "--repo", repository, "--body-file", body_path],
                retry_delay=retry_delay,
            )
            if rc != 0:
                raise RuntimeError(f"gh issue comment #{existing} failed: {err.strip() or out.strip()}")
        return f"commented #{existing}"

    if label_ensured is None or not label_ensured[0]:
        _ensure_label(repository, gh_exec, retry_delay)
        if label_ensured is not None:
            label_ensured[0] = True

    with _temp_markdown_file(open_body) as body_path:
        # Retry create only after re-listing, so a lost response never opens a second issue.
        for attempt in range(1, 4):
            rc, out, err = gh_exec(
                [
                    "issue",
                    "create",
                    "--repo",
                    repository,
                    "--title",
                    title,
                    "--label",
                    ISSUE_LABEL,
                    "--body-file",
                    body_path,
                ]
            )
            if rc == 0:
                m = re.search(r"/issues/(\d+)\b", out)
                if m and open_issues is not None:
                    open_issues[title] = int(m.group(1))
                return "opened"
            if attempt < 3 and retry_delay > 0:
                time.sleep(attempt * retry_delay)
            existing = _find_open_issue(repository, title, gh_exec, retry_delay)
            if existing is not None:
                if open_issues is not None:
                    open_issues[title] = existing
                return f"opened #{existing}"
        existing = _find_open_issue(repository, title, gh_exec, retry_delay)
        if existing is not None:
            if open_issues is not None:
                open_issues[title] = existing
            return f"opened #{existing}"
        raise RuntimeError(f"gh issue create {title!r} failed: {err.strip() or out.strip()}")


def reconcile_issue(
    res: RunResult,
    status: str,
    pin: str,
    run_url: str,
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    *,
    retry_delay: float = 10.0,
    label_ensured: list[bool] | None = None,
    open_issues: dict[str, int] | None = None,
) -> str:
    """Open, comment on, or close the template's single tracking issue.

    Returns one of: 'skipped', 'ok', 'opened', 'commented #N', 'closed #N'.
    """
    if status == "skip":
        return "skipped"
    title = issue_title(res.template)
    if status == "pass":
        return _close_issue(
            title,
            _format_close_comment(res, pin, run_url),
            repository,
            gh_exec,
            retry_delay=retry_delay,
            open_issues=open_issues,
        )
    return _open_or_comment_issue(
        title,
        _format_failure_body(res, pin, run_url, is_comment=False),
        _format_failure_body(res, pin, run_url, is_comment=True),
        repository,
        gh_exec,
        retry_delay=retry_delay,
        label_ensured=label_ensured,
        open_issues=open_issues,
    )


def reconcile_values_issue(
    template: str,
    missing: list[str],
    pin: str,
    run_url: str,
    repository: str,
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    *,
    values_dir: pathlib.Path = VALUES_DIR,
    retry_delay: float = 10.0,
    label_ensured: list[bool] | None = None,
    open_issues: dict[str, int] | None = None,
) -> str:
    """Open or comment on the template's "needs values" issue while `missing` is non-empty, else close it.

    The issue names `<service>:<KEY>` pairs and line numbers only, never a value.
    """
    title = values_issue_title(template)
    if not missing:
        lines = [f"Admitted: `render-examples/{template}` ran with a line for every value it asks for.", ""]
        lines.append(f"- **Production pin:** `{pin}`")
        if run_url:
            lines.append(f"- **Workflow run:** {run_url}")
        return _close_issue(
            title, "\n".join(lines) + "\n", repository, gh_exec, retry_delay=retry_delay, open_issues=open_issues
        )
    return _open_or_comment_issue(
        title,
        _format_values_body(template, missing, pin, run_url, values_dir, is_comment=False),
        _format_values_body(template, missing, pin, run_url, values_dir, is_comment=True),
        repository,
        gh_exec,
        retry_delay=retry_delay,
        label_ensured=label_ensured,
        open_issues=open_issues,
    )


def parse_dispatch_templates(raw: str) -> list[str]:
    items = [tok.strip() for tok in re.split(r"[\s,]+", raw.strip()) if tok.strip()]
    out: list[str] = []
    seen: set[str] = set()
    for item in items:
        if not REPO_NAME_RE.match(item):
            raise ValueError(f"invalid template name in dispatch input: {item!r}")
        if item not in seen:
            seen.add(item)
            out.append(item)
    return out


def render_summary(
    rows: list[tuple[RunResult, str, str, str]],
    excluded: list[tuple[str, str]],
    pin: str,
) -> str:
    """Render a Markdown table for $GITHUB_STEP_SUMMARY."""
    passed = sum(1 for _, st, _, _ in rows if st == "pass")
    skipped = sum(1 for _, st, _, _ in rows if st == "skip")
    failed = sum(1 for _, st, _, _ in rows if st == "fail")
    lines = [
        "## Render examples live (weekly)",
        "",
        f"- **Production pin:** `{pin}`",
        f"- **Totals:** {passed} passed, {skipped} skipped, {failed} failed ({len(rows)} templates)",
        "",
        "| Template | Source | Status | Stage | Detail | Issue |",
        "| --- | --- | --- | --- | --- | --- |",
    ]
    for res, status, skip_reason, issue_action in rows:
        detail = skip_reason if status == "skip" else res.detail
        safe_detail = detail.replace("|", "\\|")
        lines.append(
            f"| `{res.template}` | {res.source} | **{status}** | `{res.stage}` | {safe_detail} | {issue_action} |"
        )
    if excluded:
        lines.extend(["", "### Changed templates excluded", ""])
        for name, reason in excluded:
            lines.append(f"- `{name}`: {reason}")
    return "\n".join(lines) + "\n"


def _real_gh_exec(args: list[str]) -> tuple[int, str, str]:
    proc = subprocess.run(["gh", *args], capture_output=True, text=True)
    return proc.returncode, proc.stdout, proc.stderr


def _real_gh_api(endpoint: str) -> tuple[int, str, str]:
    # Use --paginate --slurp for repo listing so >100 repos flatten into one JSON array.
    if endpoint.startswith("orgs/render-examples/repos"):
        proc = subprocess.run(
            ["gh", "api", "--paginate", "--slurp", endpoint],
            capture_output=True,
            text=True,
        )
        if proc.returncode != 0:
            return proc.returncode, proc.stdout, proc.stderr
        pages = json.loads(proc.stdout)
        flat = [item for page in pages for item in page]
        return 0, json.dumps(flat), proc.stderr
    proc = subprocess.run(["gh", "api", endpoint], capture_output=True, text=True)
    return proc.returncode, proc.stdout, proc.stderr


def _exchange_canary_token(verify_workspace: bool = False) -> str:
    """Exchange BEX_CANARY_API_KEY via scripts/ops/lib/canary-api.sh for a fresh bearer token.

    A bex API key is a Hydra client_credentials pair (<key-id>:<key-secret>),
    so calling scripts/ops/render-examples-live.sh directly with it fails 401.
    Exchanging before each template also keeps a long weekly run from outliving
    the token's TTL.
    """
    if os.environ.get("BEX_API_TOKEN"):
        return os.environ["BEX_API_TOKEN"]
    if not os.environ.get("BEX_CANARY_API_KEY"):
        raise RuntimeError("set BEX_CANARY_API_KEY or BEX_API_TOKEN")
    snippet = (
        'set -euo pipefail\n'
        '. "$1"\n'
        'd="$(mktemp -d)"\n'
        'trap \'rm -rf -- "$d"\' EXIT\n'
        'canary_login "$d"\n'
        + ('canary_assert_workspace >&2\n' if verify_workspace else "")
        + 'canary_bearer\n'
    )
    proc = subprocess.run(
        ["bash", "-c", snippet, "_", str(CANARY_API_LIB)],
        capture_output=True,
        text=True,
    )
    if proc.returncode != 0:
        raise RuntimeError(f"canary auth failed: {proc.stderr.strip()}")
    if verify_workspace and proc.stderr.strip():
        print(proc.stderr.strip(), flush=True)
    token = proc.stdout.strip()
    if not token:
        raise RuntimeError("canary auth returned an empty bearer token")
    return token


def live_command(template: str, timeout_minutes: int, values: pathlib.Path | None) -> list[str]:
    """The scripts/ops/render-examples-live.sh command line for one template."""
    cmd = ["bash", str(LIVE_SCRIPT), "--timeout", str(timeout_minutes)]
    if values is not None:
        cmd += ["--values", str(values)]
    return [*cmd, template]


def _real_run_template(
    template: str,
    timeout_minutes: int,
    checks_override: str,
    values: pathlib.Path | None,
) -> tuple[int, str]:
    env = os.environ.copy()
    env["BEX_API_TOKEN"] = _exchange_canary_token(verify_workspace=False)
    if not env.get("BEX_OWNER_ID") and env.get("BEX_CANARY_WORKSPACE_ID"):
        env["BEX_OWNER_ID"] = env["BEX_CANARY_WORKSPACE_ID"]
    if checks_override:
        env["RENDER_EXAMPLES_LIVE_CHECKS"] = checks_override
    else:
        env.pop("RENDER_EXAMPLES_LIVE_CHECKS", None)
    cmd = live_command(template, timeout_minutes, values)
    proc = subprocess.run(cmd, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    return proc.returncode, proc.stdout


def execute_weekly_run(
    *,
    list_file: pathlib.Path,
    dispatch_templates: str,
    include_changed: bool,
    checks_override: str,
    timeout_minutes: int,
    dry_run: bool,
    manage_issues: bool,
    repository: str,
    run_url: str,
    summary_path: pathlib.Path | None,
    now: dt.datetime,
    gh_api: Callable[[str], tuple[int, str, str]],
    gh_exec: Callable[[list[str]], tuple[int, str, str]],
    run_template: Callable[[str, int, str, pathlib.Path | None], tuple[int, str]],
    retry_delay: float = 10.0,
    values_dir: pathlib.Path = VALUES_DIR,
) -> int:
    cfg = load_weekly_config(list_file)
    excluded: list[tuple[str, str]] = []
    needs_values: list[tuple[str, list[str]]] = []
    specs: list[TemplateSpec] = []

    if dispatch_templates.strip():
        for name in parse_dispatch_templates(dispatch_templates):
            specs.append(TemplateSpec(name=name, source="dispatch"))
    else:
        for name in cfg.fixed:
            specs.append(TemplateSpec(name=name, source="fixed"))
        if include_changed:
            changed, excluded, needs_values = discover_changed_templates(
                cfg.fixed, cfg.changed_window_days, cfg.changed_cap, now, gh_api, values_dir
            )
            for name in changed:
                specs.append(TemplateSpec(name=name, source="changed"))

    if checks_override.strip() and len(specs) != 1:
        raise ValueError("checks_override may only be used when dispatching a single template")

    pin = resolve_production_pin(repository, gh_api) if repository else "unknown"
    print(f"production pin: {pin}", flush=True)
    print(f"templates ({len(specs)}): " + ", ".join(f"{s.name} ({s.source})" for s in specs), flush=True)
    for name, reason in excluded:
        print(f"excluded changed template: {name} ({reason})", flush=True)
    for name, missing in needs_values:
        print(f"changed template needs values: {name} ({', '.join(missing)})", flush=True)

    if dry_run:
        return 0

    label_ensured = [False]
    open_issues: dict[str, int] | None = (
        _list_open_issues(repository, gh_exec, retry_delay) if manage_issues and repository else None
    )
    rows: list[tuple[RunResult, str, str, str]] = []
    failures = 0

    def values_issue(template: str, missing: list[str]) -> str:
        if not (manage_issues and repository):
            return "-"
        return reconcile_values_issue(
            template,
            missing,
            pin,
            run_url,
            repository,
            gh_exec,
            values_dir=values_dir,
            retry_delay=retry_delay,
            label_ensured=label_ensured,
            open_issues=open_issues,
        )

    # A changed template with a key its values file has no line for is not run: a skip, never a failure.
    for name, missing in needs_values:
        detail = f"asks for values with no line in {display_path(values_path(name, values_dir))}: " + ", ".join(missing)
        issue_action = values_issue(name, missing)
        print(f"\n=== {name} (changed) ===\nverdict: SKIP (needs values; issue: {issue_action})", flush=True)
        rows.append((RunResult(name, "changed", 0, "not run", "-", detail, "", ""), "skip", detail, issue_action))

    for spec in specs:
        print(f"\n=== {spec.name} ({spec.source}) ===", flush=True)
        rc, out = run_template(spec.name, timeout_minutes, checks_override.strip(), values_file(spec.name, values_dir))
        if out:
            print(out.rstrip("\n"), flush=True)
        res = parse_run_output(spec.name, spec.source, rc, out)
        status, skip_reason = classify_result(res)
        if spec.source == "changed" or status == "pass":
            # Admitted with a line for every key, or passed with every value answered.
            closed = values_issue(spec.name, [])
            if closed.startswith("closed"):
                print(f"needs-values issue: {closed}", flush=True)
        issue_action = "-"
        if manage_issues and repository:
            issue_action = reconcile_issue(
                res,
                status,
                pin,
                run_url,
                repository,
                gh_exec,
                retry_delay=retry_delay,
                label_ensured=label_ensured,
                open_issues=open_issues,
            )
        if status == "skip":
            print(f"verdict: SKIP ({skip_reason})", flush=True)
        elif status == "pass":
            print(f"verdict: PASS (issue: {issue_action})", flush=True)
        else:
            failures += 1
            print(f"verdict: FAIL at {res.stage} (issue: {issue_action})", flush=True)
        rows.append((res, status, skip_reason, issue_action))

    summary = render_summary(rows, excluded, pin)
    if summary_path is not None:
        with summary_path.open("a", encoding="utf-8") as fh:
            fh.write(summary)

    return 1 if failures > 0 else 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--list-file", type=pathlib.Path, default=DEFAULT_LIST_FILE)
    parser.add_argument("--templates", default="", help="comma/space-separated override template list")
    parser.add_argument(
        "--include-changed",
        default="true",
        help="true/false: include render-examples repos whose render.yaml changed in the window",
    )
    parser.add_argument(
        "--checks-override",
        default="",
        help="RENDER_EXAMPLES_LIVE_CHECKS override (single dispatched template only)",
    )
    parser.add_argument("--timeout-minutes", type=int, default=20)
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--no-issues", action="store_true")
    args = parser.parse_args(argv)

    include_changed = args.include_changed.strip().lower() not in ("false", "0", "no")
    repository = os.environ.get("GITHUB_REPOSITORY", "")
    server_url = os.environ.get("GITHUB_SERVER_URL", "https://github.com").rstrip("/")
    run_id = os.environ.get("GITHUB_RUN_ID", "")
    run_url = f"{server_url}/{repository}/actions/runs/{run_id}" if repository and run_id else ""
    summary_env = os.environ.get("GITHUB_STEP_SUMMARY", "")
    summary_path = pathlib.Path(summary_env) if summary_env else None
    retry_delay = float(os.environ.get("GH_RETRY_DELAY", "10"))

    if not args.dry_run and not os.environ.get("BEX_API_TOKEN"):
        _exchange_canary_token(verify_workspace=True)

    return execute_weekly_run(
        list_file=args.list_file,
        dispatch_templates=args.templates,
        include_changed=include_changed,
        checks_override=args.checks_override,
        timeout_minutes=args.timeout_minutes,
        dry_run=args.dry_run,
        manage_issues=not args.no_issues,
        repository=repository,
        run_url=run_url,
        summary_path=summary_path,
        now=dt.datetime.now(dt.timezone.utc),
        gh_api=_real_gh_api,
        gh_exec=_real_gh_exec,
        run_template=_real_run_template,
        retry_delay=retry_delay,
    )


if __name__ == "__main__":
    sys.exit(main())
