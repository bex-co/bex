#!/usr/bin/env bash
# ship-gates.test.sh — ship-gates.sh's red-main report against a stubbed `gh`
# that prints raw run JSON, so the gate's own selection of the newest
# completed, non-cancelled run is what is tested (no network). A red main is a
# warning, never a stop (user decision 2026-10-21). The base ref is HEAD, so
# the backend-suite gate has no changes to test and does not run.
set -euo pipefail
# The throwaway repos below commit and rebase. A hosted runner has no git
# identity, and rebase_change's rebase (46f3c17265) failed there for want of
# one, so every git call here gets a fixed one, whatever the caller's config.
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

root=$(cd "$(dirname "$0")/.." && pwd)
python3 -B "$root/scripts/test_backend_gate.py"
python3 -B "$root/scripts/test_operator_gate.py"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# Foreground runs record their verdict (w2/134): keep every run here out of the
# real status file, which the pre-push hook reads.
export BEX_SHIP_GATES_STATUS_FILE="$tmp/detach/gates.status"
export BEX_SHIP_GATES_STATUS_DIR="$tmp/detach"
# A lock of its own, so no heavy analysis this machine runs holds up the gates
# here (scripts/heavy_lock.py).
export BEX_HEAVY_LOCK_FILE="$tmp/heavy.lock"
unset BEX_HEAVY_LOCK_HELD
unset GOFLAGS # the gate sets it
unset GOTOOLCHAIN # actions/setup-go exports local, and the stub below logs what the gate itself passes on

fail() {
  echo "FAIL: $*" >&2
  exit 1
}
# What GitHub answers the gate's request for CI: for each workflow it asks
# about, the runs in <dir>/<workflow>.json, or in <dir>/every.json. A file that
# holds null is a workflow GitHub does not know.
cat >"$tmp/answer.py" <<'PY'
import json, pathlib, re, sys

runs, args = pathlib.Path(sys.argv[1]), sys.argv[2:]
fields = dict(arg.split("=", 1) for arg in args if "=" in arg)


def node(run):
    suite = {"status": run["status"].upper(), "conclusion": run["conclusion"].upper() or None}
    suite |= {"branch": {"name": run["headBranch"]}, "commit": {"oid": run["headSha"]}}
    return {"event": run["event"], "createdAt": run["createdAt"], "url": run["url"], "checkSuite": suite}


data = {}
for alias, variable in re.findall(r"(\w+): resource\(url: \$(\w+)\)", fields["query"]):
    own = runs / (fields[variable].rsplit("/", 1)[1] + ".json")
    listed = json.loads((own if own.exists() else runs / "every.json").read_text())
    data[alias] = None if listed is None else {"runs": {"nodes": [node(run) for run in listed]}}
print(json.dumps({"data": data}))
PY
gh_stub() { # a gh that logs each call as a line of $tmp/gh.calls, then runs the shell on stdin
  local body
  body=$(cat)
  cat >"$tmp/gh" <<STUB
#!/bin/sh
printf '%s\n' "\$(echo "\$*" | tr '\n' ' ')" >>"$tmp/gh.calls"
$body
STUB
  chmod +x "$tmp/gh"
}
stub() { # the runs of every workflow, as JSON
  rm -rf "$tmp/ci"
  mkdir "$tmp/ci"
  printf '%s\n' "$1" >"$tmp/ci/every.json"
  gh_stub <<STUB
[ "\$1 \$2" = "api graphql" ] && exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
exit 1
STUB
}
# Every gate here sees a disk with room, whatever this machine has (a CI runner
# has less than gate 29 asks for): df logs what it was asked and prints
# $tmp/df.out, and fails when that file is gone.
df_row() { # <KiB free> [mount point] — GNU's row
  printf '%-20s %12s %12s %12s %3s%% %s\n' /dev/nvme0n1p2 3937374564 3237884056 "$1" 87 "${2:-/}"
}
df_says() { # rows on stdin, under GNU's header
  { echo 'Filesystem     1024-blocks       Used Available Capacity Mounted on'; cat; } >"$tmp/df.out"
  rm -f "$tmp/df.log"
}
printf '#!/bin/sh\necho "$*" >>"%s/df.log"\nexec cat "%s/df.out"\n' "$tmp" "$tmp" >"$tmp/df"
chmod +x "$tmp/df"
df_row 499450612 | df_says
run() { PATH="$tmp:$PATH" bash "$root/scripts/ship-gates.sh" "$@" 2>"$tmp/err"; }
run_ok() { run "$@" || fail "$1: expected the ship to proceed: $(cat "$tmp/err")"; }
# The ship proceeds and the red run is named, so the caller can fix CI first.
run_warned() {
  run "$@" || fail "$1: a red main must never stop the ship: $(cat "$tmp/err")"
  grep -q "warning: main is red" "$tmp/err" || fail "red-main warning missing: $(cat "$tmp/err")"
}
run_quiet() {
  run_ok "$@"
  if grep -q "main is red" "$tmp/err"; then fail "$1: a green main reported red: $(cat "$tmp/err")"; fi
}

# One run: <conclusion> <status> <hour> [branch] [event]. The hour is its
# createdAt, the only thing that orders runs.
r() {
  printf '{"conclusion":"%s","status":"%s","headSha":"%02dabc123def4","headBranch":"%s","event":"%s","url":"https://example.test/runs/%d","createdAt":"2026-10-05T%02d:00:00Z"}' \
    "$1" "$2" "$3" "${4:-main}" "${5:-push}" "$3" "$3"
}

stub "[$(r failure completed 10)]"
run_warned HEAD
stub "[$(r timed_out completed 10)]"
run_warned HEAD
stub "[$(r startup_failure completed 10)]"
run_warned HEAD
stub "[$(r failure completed 10)]"
run_warned HEAD --fixes-red-main
grep -q "marked as the fix" "$tmp/err" || fail "--fixes-red-main not acknowledged: $(cat "$tmp/err")"
run_warned --fixes-red-main HEAD

# Every workflow is read in one request: the hourly limit of REST calls is one
# GitHub user's, shared by every session (w36/051).
: >"$tmp/gh.calls"
run_warned HEAD
[ "$(grep -vc '^api repos/' "$tmp/gh.calls")" = 1 ] || fail "CI must be read in one request: $(cat "$tmp/gh.calls")"
for workflow in deploy.yml $(python3 -B "$root/scripts/ci_test_inputs.py" --suites); do
  grep -q "^api graphql .*/actions/workflows/$workflow " "$tmp/gh.calls" || fail "the request leaves out $workflow: $(cat "$tmp/gh.calls")"
  grep -q "warning: main is red — $workflow run for 10abc123d (created 2026-10-05T10:00:00Z) ended failure: https://example.test/runs/10\$" "$tmp/err" \
    || fail "the red $workflow is not named: $(cat "$tmp/err")"
done

# A workflow GitHub does not answer for is named with gh's own error, if it
# gave one, and the others are still judged.
echo null >"$tmp/ci/deploy.yml.json"
run_warned HEAD
grep -q "could not read main's CI status for deploy.yml: GitHub knows no such workflow" "$tmp/err" \
  || fail "the unknown workflow is not named: $(cat "$tmp/err")"
gh_stub <<STUB
[ "\$1 \$2" = "api graphql" ] && python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
echo "gh: Something went wrong while executing your query" >&2
exit 1
STUB
run_warned HEAD
grep -q "could not read main's CI status for deploy.yml: gh: Something went wrong" "$tmp/err" \
  || fail "the unreadable workflow or gh's error is not named: $(cat "$tmp/err")"

# A refusal is a warning that names every workflow, and the ship proceeds. A gh
# that fails without a word is reported too.
gh_stub <<'STUB'
echo '{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded for user ID 1."}]}'
echo "gh: API rate limit exceeded for user ID 1." >&2
exit 1
STUB
run_quiet HEAD
grep -q "could not read main's CI status for deploy.yml .*backend-test.yml.*: gh: API rate limit exceeded" "$tmp/err" \
  || fail "a refusal gave no warning: $(cat "$tmp/err")"
printf '#!/bin/sh\nexit 1\n' >"$tmp/gh"
run_quiet HEAD
grep -q "could not read main's CI status for deploy.yml .*: gh printed nothing" "$tmp/err" \
  || fail "a gh that fails without a word is not reported: $(cat "$tmp/err")"

# An exported GH_TOKEN that GitHub refuses hides gh's own login: the gate reads
# CI again without it, still sees a red main, and says which login it used.
stub "[$(r failure completed 10)]"
gh_stub <<STUB
if [ -n "\${GH_TOKEN:-}\${GITHUB_TOKEN:-}" ]; then
  echo "HTTP 401: Bad credentials (https://api.github.com/graphql)" >&2
  exit 1
fi
[ "\$1 \$2" = "api graphql" ] && exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
exit 1
STUB
GH_TOKEN=refused run_warned HEAD
grep -q "GitHub refused the exported GH_TOKEN/GITHUB_TOKEN, so this run uses gh's own login" "$tmp/err" \
  || fail "a refused GH_TOKEN was not named: $(cat "$tmp/err")"
if grep -q "could not read main's CI status" "$tmp/err"; then
  fail "a refused GH_TOKEN hid main's CI though gh's own login reads it: $(cat "$tmp/err")"
fi
# With no login behind it, the 401 stays a warning that names the token.
printf '#!/bin/sh\necho "HTTP 401: Bad credentials (https://api.github.com/graphql)" >&2\nexit 1\n' >"$tmp/gh"
GH_TOKEN=refused run_quiet HEAD
grep -q "could not read main's CI status for deploy.yml .*: HTTP 401: Bad credentials .*an invalid GH_TOKEN hides a keyring one" "$tmp/err" \
  || fail "a 401 with no login behind it is not reported: $(cat "$tmp/err")"

# A run still in progress or a cancelled one is not evidence of health: look
# past it to the newest real verdict.
stub "[$(r "" in_progress 12),$(r failure completed 11),$(r success completed 10)]"
run_warned HEAD
stub "[$(r cancelled completed 12),$(r failure completed 11)]"
run_warned HEAD
stub "[$(r skipped completed 13),$(r neutral completed 12),$(r failure completed 11)]"
run_warned HEAD
stub "[$(r "" in_progress 13),$(r cancelled completed 12),$(r success completed 11),$(r failure completed 10)]"
run_quiet HEAD

# Whatever the listing order, the newest run decides.
stub "[$(r failure completed 10),$(r success completed 11)]"
run_quiet HEAD
stub "[$(r success completed 10),$(r failure completed 11)]"
run_warned HEAD

# Only main's runs judge main: a manual dispatch elsewhere does not.
stub "[$(r failure completed 12 feature),$(r success completed 11)]"
run_quiet HEAD
stub "[$(r success completed 12 feature),$(r failure completed 11)]"
run_warned HEAD
grep -q "(created 2026-10-05T11:00:00Z)" "$tmp/err" || fail "the warning names no run date: $(cat "$tmp/err")"

stub "[]"
run_ok HEAD
grep -q "warning: no completed deploy run" "$tmp/err" || fail "no completed run gave no warning: $(cat "$tmp/err")"

# The suites run on every main push in their own workflows: a red suite is a
# red main even while the batched deploy runs conclude success, and a suite's
# pull-request run is not main's verdict.
stub "[$(r success completed 10)]"
echo "[$(r failure completed 11)]" >"$tmp/ci/backend-test.yml.json"
run_warned HEAD
grep -q "backend-test.yml run for 11abc123d" "$tmp/err" || fail "the warning does not name the red suite: $(cat "$tmp/err")"
if grep -q "deploy.yml run" "$tmp/err"; then fail "a green deploy is named red: $(cat "$tmp/err")"; fi
echo "[$(r failure completed 12 main pull_request),$(r success completed 10)]" >"$tmp/ci/backend-test.yml.json"
run_quiet HEAD

# Repository security drift (w3/m365) is a warning, never a stop: a gh that
# answers as an admin, with push protection set by $PP. GITHUB_REPOSITORY is
# pinned because CI always sets it to the real repository.
stub "[$(r success completed 10)]"
gh_stub <<STUB
case "\$*" in
  "api graphql"*) exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@" ;;
  "api repos/o/r") printf '{"security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"%s"}}}\n' "\$PP" ;;
  "api repos/o/r/rules/branches/main") echo '[{"type":"deletion","ruleset_id":7},{"type":"non_fast_forward","ruleset_id":7}]' ;;
  "api repos/o/r/rulesets/7") echo '{"id":7,"bypass_actors":[]}' ;;
  *) exit 1 ;;
esac
STUB
GITHUB_REPOSITORY=o/r PP=disabled run_quiet HEAD
grep -q "secret scanning or main's history protection drifted" "$tmp/err" || fail "push protection off gave no warning: $(cat "$tmp/err")"
grep -q "DRIFT: secret_scanning_push_protection is disabled" "$tmp/err" || fail "the warning does not name the setting: $(cat "$tmp/err")"
GITHUB_REPOSITORY=o/r PP=enabled run_quiet HEAD
if grep -q "drifted" "$tmp/err"; then fail "matching settings warned: $(cat "$tmp/err")"; fi

if bash "$root/scripts/ship-gates.sh" 2>/dev/null; then fail "a missing base ref must be refused"; fi

# The dashboard gate (w6/m159), in a throwaway repo with a stubbed yarn: a
# dashboard change runs lint and test from dashboard/, a failing check blocks,
# and a push without dashboard changes runs nothing.
repo="$tmp/repo"
mkdir -p "$repo/scripts" "$repo/dashboard" "$repo/docs" "$repo/.github/scripts" "$repo/.github/workflows" "$repo/lego/operator"
cp "$root/scripts/ship-gates.sh" "$root/scripts/backend_gate.py" "$root/scripts/operator_gate.py" "$root/scripts/dashboard_test_selection.py" "$root/scripts/repo-artifact-guard.sh" "$root/scripts/ci_test_inputs.py" "$root/scripts/gitleaks.sh" "$root/scripts/manifest_flag_guard.py" "$root/scripts/migration_order_guard.py" "$root/scripts/pm-board-validate.py" "$root/scripts/pm_gates.py" "$root/scripts/pm_numbers.py" "$root/scripts/secret-argv-validate.sh" "$root/scripts/production-secrets.txt" "$root/scripts/workspace_id_guard.py" "$root/scripts/ci_fix_overlap.py" "$root/scripts/board_ref_guard.py" "$root/scripts/env-example-validate.sh" "$root/scripts/agent-context-budget.py" "$repo/scripts/"
cp "$root/scripts/docs-links-validate.sh" "$root/scripts/adr018-owners.py" "$root/scripts/render-ledger-owners.py" "$root/scripts/kind-kubeconfig-validate.sh" "$repo/scripts/"
cp "$root/scripts/go_lint_gate.py" "$root/scripts/heavy_lock.py" "$root/scripts/envtest_procs.py" "$repo/scripts/"
# The gate sources its ~/.local/toolchains lookup, docker isolation and image pulls from scripts/lib/.
mkdir -p "$repo/scripts/lib"
cp "$root/scripts/lib/toolchains-path.sh" "$root/scripts/lib/helm-isolated.sh" "$root/scripts/lib/docker-pull.sh" "$root/scripts/lib/parity_ledger_owners.py" "$repo/scripts/lib/"
# Gate 24 reads the board, the ADR018 sections and the three Render ledgers.
mkdir -p "$repo/.pm/w9/done" "$repo/docs/ADR018" "$repo/docs/render-artifacts"
echo '# Owner' | tee "$repo/.pm/w9/001.md" >"$repo/.pm/w9/002.md"
printf '# Section\n\n**Unsigned divergence:** owned by w9/001.\n' >"$repo/docs/ADR018/section.md"
for ledger in docs-pages render-changelog dashboard-operations; do
  printf '| Page | Disposition | Pointer |\n| --- | --- | --- |\n| %s | gap | w9/002 |\n' "$ledger" >"$repo/docs/render-artifacts/$ledger.md"
done
# manifest_flag_guard.py imports deploy_latency.py from scripts/ops/; gate 20
# reads every workflow through ops_boundary_guard.py.
mkdir -p "$repo/scripts/ops"
cp "$root/scripts/ops/deploy_latency.py" "$repo/scripts/ops/"
cp "$root/scripts/ops_boundary_guard.py" "$root/scripts/script_callers.py" "$root/scripts/scripts_gate.py" "$root/scripts/run_tests.py" "$repo/scripts/"
# Gate 32 runs on scripts.yml's trigger paths, here only those its own cases
# push, so no other case starts its checks, and runs the checks its steps run.
# No step runs run_tests.py: gate 6 would then scan every test it selects here
# against suites this repo does not have.
cat >"$repo/.github/workflows/scripts.yml" <<'YML'
on:
  push:
    paths:
      - "scripts/gate32/**"
      - "scripts/ship-gates.sh"
jobs:
  test:
    steps:
      - run: python3 -B scripts/script_callers.py
      - run: bash scripts/skill-layout-validate.sh
      - run: node scripts/skills-lock-validate.mjs
      - run: bash scripts/platform-deprecations-validate.sh
      - run: bash scripts/github-actions-validate.sh
      - run: bash scripts/ci-schedule-drift.sh validate
      - run: bash scripts/image-pin-validate.sh
      - run: bash scripts/build-toolchain-freshness.sh validate
YML
# A later case adds this script; gate 32 checks every one is run or registered.
echo '2099-01-01 scripts/cli-analytics-bootstrap.sh By hand' >"$repo/scripts/manual-scripts.txt"
# Gate 18 reads every workflow secret against this mirror; gate 16 skips what
# the real .prettierignore skips (.pm/).
cp "$root/.env.example" "$root/.prettierignore" "$repo/"
cp "$root/.github/scripts/native-common-qualify.py" "$repo/.github/scripts/"
# Stands in for the native suites: logs that it ran, fails on demand.
cat >"$repo/.github/scripts/test_native_oci_stub.py" <<PY
import os, unittest
class Native(unittest.TestCase):
    def test_native(self):
        open("$tmp/native.log", "a").write("ran\\n")
        self.assertFalse(os.environ.get("NATIVE_FAIL"))
PY
git -C "$repo" init -q -b main
commit() { git -C "$repo" add -A && git -C "$repo" -c user.name=t -c user.email=t@t -c core.hooksPath=/dev/null -c commit.gpgsign=false commit -qm "$1"; }
echo '{}' >"$repo/dashboard/package.json"
# What the CLI and analytics gates read from the tree they test: cli-test.yml's
# own trigger paths, gitops.yml's Postgres pin, the CLI pin check and the two
# analytics suites, as stubs that log what ran and fail on demand, and the
# backend dependencies' script.
cp "$root/.github/workflows/"{cli,backend,operator,mobile}-test.yml "$repo/.github/workflows/"
mkdir -p "$repo/lego/backend/internal/"{leaf,unit,db}
echo 'package leaf' >"$repo/lego/backend/internal/leaf/leaf.go"
echo 'package db // BEX_TEST_DB_URI' >"$repo/lego/backend/internal/db/db_test.go"
printf 'steps:\n  - run: |\n      image=postgres:17@sha256:%s\n' "$(printf '0123456789abcdef%.0s' 1 2 3 4)" >"$repo/.github/workflows/gitops.yml"
mkdir -p "$repo/lego/types" "$repo/lego/backend"
echo stub >"$repo/lego/types/doc.txt"
echo stub >"$repo/lego/backend/doc.txt"
cat >"$repo/scripts/ops/bex-cli-validate.sh" <<STUB
#!/bin/sh
echo "validate CI=\${CI:-} KUBECONFIG=\${KUBECONFIG:-}" >>"$tmp/cli.log"
[ ! -e "$tmp/validate-fails" ]
STUB
# Gate 30's guard, which needs kubectl and yq and is tested with them on its
# own (scripts/traefik-plugin-configmap-guard.test.sh): logs where it ran and
# refuses, as it does, on demand.
cat >"$repo/scripts/traefik-plugin-configmap-guard.sh" <<STUB
#!/bin/sh
echo "ran \$PWD" >>"$tmp/traefik.log"
[ ! -e "$tmp/traefik-stale" ] || { echo "ship-gates: traefik.values.yaml mounts ConfigMap 'bex-client-ip-headers-plugin-old' for volume bex-client-ip-headers-plugin, but deploy/gitops/charts/traefik-plugins now generates 'bex-client-ip-headers-plugin-new'" >&2; exit 1; }
exit 0
STUB
# Gate 31's check (scripts/obs-coverage-check.sh), on rules and dashboards that
# are plain lists of names here: fails, as it does, naming each alert that no
# dashboard draws.
mkdir -p "$repo/deploy/gitops/base/rules" "$repo/deploy/gitops/base/values"
echo Drawn >"$repo/deploy/gitops/base/rules/alerting_rules.yml"
echo Drawn >"$repo/deploy/gitops/base/values/grafana.values.yaml"
cat >"$repo/scripts/obs-coverage-check.sh" <<STUB
#!/bin/sh
cd "\$(dirname "\$0")/.." && echo ran >>"$tmp/panels.log"
if grep -vxF -f deploy/gitops/base/values/grafana.values.yaml deploy/gitops/base/rules/alerting_rules.yml >"$tmp/undrawn"; then
  sed 's/^/  UNCOVERED /; s/\$/ -> no panel/' "$tmp/undrawn"
  echo "FAIL: alert(s) without a dashboard panel" >&2
  exit 1
fi
STUB
cat >"$repo/scripts/backend-test-deps.sh" <<STUB
#!/bin/sh
echo "deps \$1" >>"$tmp/cli.log"
echo "\$1 root=\$PWD exists=\$([ -d "\$PWD" ] && echo 1 || echo 0) owner=\${BEX_TEST_OWNER_PID:-}" >>"$tmp/deps-detail.log"
if [ "\$1" = env ]; then
  echo "export BEX_TEST_DB_URI=stub"
  [ -e "$tmp/deps-no-exec" ] || echo "export BEX_TEST_DB_EXEC=/stub/testdb"
fi
STUB
for suite in cli product; do
  cat >"$repo/scripts/test_${suite}_analytics.py" <<PY
import os, time, unittest
class Analytics(unittest.TestCase):
    def test_analytics(self):
        open("$tmp/analytics.log", "a").write("$suite %s\\n" % os.environ.get("BEX_CLI_ANALYTICS_TEST_CONTAINER"))
        if os.path.exists("$tmp/analytics-hangs"):
            time.sleep(60)
        self.assertFalse(os.path.exists("$tmp/analytics-fails"))
PY
done
# What the operator gate (gate 22) reads: an operator module whose controller
# links leaf, the real shard split, and stubs on every gate's PATH. In
# lego/operator `go list` answers that module, `go test -c` builds a stand-in
# Ginkgo binary, `go test` stands in for the other packages' tests, and make
# names an envtest directory; any other go call passes on to the next go on
# PATH. Each logs what it ran and fails, or blocks until TERM, on demand. A
# blocked test has a control plane as envtest starts one, in a process group of
# its own, and like a test that dies before its AfterSuite does not stop it.
op="$repo/lego/operator"
mkdir -p "$op/internal/controller" "$op/internal/leaf" "$op/internal/other" "$op/hack" "$tmp/opstub" "$tmp/envtest-assets"
cp "$root/lego/operator/hack/controller_shard.py" "$root/lego/operator/hack/deadcode.sh" "$root/lego/operator/hack/go-install.sh" "$op/hack/"
echo '# no function only tests call is kept here' >"$op/hack/deadcode-test-only.txt"
cat >"$tmp/fake-control-plane" <<STUB
#!/usr/bin/env python3
import os
os.setpgid(0, 0)
with open("$tmp/operator.log", "a") as log:
    log.write(f"control-plane {os.getpid()}\\n")
os.execvp("sleep", ["sleep", "300"])
STUB
# What gate 26 keys its tool cache on, and gate 33 its controller-gen.
printf 'GOLANGCI_LINT_VERSION ?= v2.0.0\nDEADCODE_VERSION ?= v0.1.0\nCONTROLLER_TOOLS_VERSION ?= v0.3.0\n' >"$op/Makefile"
# What gate 33 generates again: the CRDs are one line for each line of
# lego/types/kinds.txt, the authz model.json is model.fga itself with its keys
# in any order, and the stand-ins below play the generators.
mkdir -p "$op/config/crd/bases" "$repo/deploy/gitops/authz" "$repo/deploy/gitops/base/values" "$repo/dashboard/scripts" "$repo/dashboard/src" "$repo/lego/backend/internal/email"
echo App >"$repo/lego/types/kinds.txt"
echo 'crd App' >"$op/config/crd/bases/kinds.yaml"
echo 'example.com/a v1.0.0 h1:a=' >"$repo/lego/go.work.sum"
echo '{"b": 1, "a": 2}' >"$repo/deploy/gitops/authz/model.fga"
echo '{"a":2,"b":1}' >"$repo/deploy/gitops/authz/model.json"
echo '  - run: fetch https://github.com/openfga/cli/releases/download/v0.7.1/fga.tar.gz' >>"$repo/.github/workflows/gitops.yml"
echo 'templates' >"$repo/deploy/gitops/base/values/kratos-email-templates.values.yaml"
echo green >"$repo/dashboard/src/style.css"
printf '// Licensed under the Apache License\npackage email\n\n// green\n' >"$repo/lego/backend/internal/email/brand_gen.go"
cat >"$repo/dashboard/scripts/generate-email-brand.mjs" <<STUB
import { appendFileSync, readFileSync } from "node:fs";
appendFileSync("$tmp/generated.log", "email-brand " + process.argv.slice(2) + "\\n");
const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
const palette = read("../../lego/backend/internal/email/brand_gen.go");
if (!read("../src/style.css").trim().split("\\n").every((color) => palette.includes(color))) {
  console.error("brand_gen.go is out of date (stub)");
  process.exit(1);
}
STUB
echo 'version: v2.0.0' >"$op/.custom-gcl.yml"
echo '{}' >"$op/hack/controller-spec-seconds.json"
for f in leaf/leaf.go other/other.go controller/controller.go; do echo "package ${f%%/*}" >"$op/internal/$f"; done
for f in apps_test.go jobs_test.go broken_test.go suite_test.go; do echo 'package controller' >"$op/internal/controller/$f"; done
cat >"$tmp/opstub/go" <<STUB
#!/bin/sh
# Gate 26's package filter: every pattern is a package with files.
if [ "\$1 \$2 \$3" = "list -e -f" ]; then shift 4; printf '%s\n' "\$@"; exit 0; fi
# Gate 33's: the courier templates' test, the Go that builds a tool, the build,
# and the workspace's packages, whose listing adds the checksum of a dependency
# the committed file lacks.
if [ "\$4" = "^TestKratosCourierTemplatesInSync\\\$" ]; then
  echo "courier \$5" >>"$tmp/generated.log"
  grep "a hand edit" ../../deploy/gitops/base/values/kratos-email-templates.values.yaml >/dev/null || exit 0
  echo "    the courier templates' file is stale (stub)"
  exit 1
fi
case "\$1 \$2" in
  "env GOVERSION") echo "go1.26.7 X:stub"; exit 0 ;;
  "install "*)
    echo "install GOTOOLCHAIN=\${GOTOOLCHAIN:-} \$2" >>"$tmp/generated.log"
    tool=\${2##*/}
    printf '#!/bin/sh\ncat "\$4"\n' >"\$GOBIN/\${tool%@*}" # fga model transform --file MODEL
    chmod +x "\$GOBIN/\${tool%@*}"
    exit 0 ;;
  "list -deps")
    echo "go-list \${PWD#*/tree/}" >>"$tmp/generated.log"
    grep example.com/b operator/go.mod go.work.sum | grep -c . | grep -qx 1 && echo 'example.com/b v1.0.0 h1:b=' >>go.work.sum
    exit 0 ;;
esac
case "\$PWD" in
  */lego/operator)
    case "\$1 \$2" in
      "list "*)
        [ "\$GOWORK" = off ] || exit 1
        m=github.com/bex-co/bex/lego/operator/internal
        cat <<JSON
{"Dir":"\$PWD/internal/controller","ImportPath":"\$m/controller","GoFiles":["controller.go"],"TestGoFiles":["apps_test.go","broken_test.go","jobs_test.go","suite_test.go"],"Imports":["\$m/leaf"]}
{"Dir":"\$PWD/internal/leaf","ImportPath":"\$m/leaf","GoFiles":["leaf.go"]}
{"Dir":"\$PWD/internal/other","ImportPath":"\$m/other","GoFiles":["other.go"]}
JSON
        exit 0 ;;
      "test -c")
        echo "build \$*" >>"$tmp/operator.log"
        cp "$tmp/fake-controller-test" "\$4"
        exit 0 ;;
      "test "*)
        echo "packages GOFLAGS=\$GOFLAGS GOWORK=\$GOWORK KUBECONFIG=\${KUBECONFIG:-} VALKEY=\${BEX_TEST_VALKEY:-} ASSETS=\$KUBEBUILDER_ASSETS \$*" >>"$tmp/operator.log"
        if [ -e "$tmp/operator-blocks" ]; then
          trap 'echo "packages stopped" >>"$tmp/operator.log"; exit 143' TERM
          "$tmp/fake-control-plane" &
          while :; do /bin/sleep 0.1; done
        fi
        if [ -e "$tmp/op-packages-fail" ]; then echo "--- FAIL: TestOnPurpose"; exit 1; fi
        exit 0 ;;
    esac ;;
esac
IFS=:
for dir in \$PATH; do
  [ "\$dir" = "\$(dirname "\$0")" ] || [ ! -x "\$dir/go" ] || exec "\$dir/go" "\$@"
done
exit 127
STUB
cat >"$tmp/opstub/make" <<STUB
#!/bin/sh
case "\$*" in
  *" golangci-lint deadcode")
    # Gate 26's tool build: the stand-ins below, deadcode as a link, as the Makefile leaves it.
    echo "tools \${PWD##*/} \$*" >>"$tmp/golint.log"
    bin=\${2#LOCALBIN=}
    cp "$tmp/stub-golangci-lint" "\$bin/golangci-lint"
    ln -sf "$tmp/stub-deadcode" "\$bin/deadcode"
    exit 0 ;;
  "-s -C lego/operator CONTROLLER_GEN="*" -o controller-gen manifests generate")
    # Gate 33's code generation, which stops at a func type as controller-gen does.
    tool=\${4#CONTROLLER_GEN=}
    [ -x "\$tool" ] || exit 1
    side=base
    [ "\$PWD" != "$tmp/tree" ] || side=head
    echo "codegen \$side \${tool##*/}" >>"$tmp/generated.log"
    if grep func lego/types/kinds.txt >/dev/null; then echo "lego/types:-: invalid type: func()"; exit 2; fi
    sed 's/^/crd /' lego/types/kinds.txt >lego/operator/config/crd/bases/kinds.yaml
    exit 0 ;;
esac
echo "make \${PWD##*/} ENVTEST_ASSETS_DIR=\$ENVTEST_ASSETS_DIR \$*" >>"$tmp/operator.log"
[ ! -e "$tmp/envtest-fails" ] || exit 2
echo "Setting up envtest binaries for Kubernetes version 1.37..."
echo "$tmp/envtest-assets"
STUB
cat >"$tmp/fake-controller-test" <<STUB
#!/bin/sh
echo "shard \${PWD#*/tree/} ASSETS=\$KUBEBUILDER_ASSETS \$*" >>"$tmp/operator.log"
if [ -e "$tmp/operator-blocks" ]; then
  trap 'echo "shard stopped" >>"$tmp/operator.log"; exit 143' TERM
  "$tmp/fake-control-plane" &
  while :; do /bin/sleep 0.1; done
fi
case "\$*" in
  *broken_test*)
    if [ -e "$tmp/op-spec-fails" ]; then
      printf 'Summarizing 1 Failure:\n  [FAIL] apps [It] fails on purpose\n  broken_test.go:1\n\nRan 1 of 4 Specs\n'
      exit 1
    fi ;;
esac
STUB
# Gate 26's analyzers: each logs where it ran and on what (deadcode also which
# analysis: counting tests as callers, or the production build alone);
# golangci-lint finds an issue on demand, and deadcode a dead function in a cli
# file no push here changes.
cat >"$tmp/stub-golangci-lint" <<STUB
#!/bin/sh
for arg; do
  case "\$arg" in --output.json.path=*) report=\${arg#*=} ;; esac
done
case "\$PWD" in
  */tree/*) echo "lint \${PWD#*/tree/} \$(printf '%s\n' "\$@" | grep -v '^--' | xargs)" >>"$tmp/golint.log" ;;
  *) echo "base-lint" >>"$tmp/golint.log"; [ -e "$tmp/base-lint-finds" ] || { echo '{"Issues":[]}' >"\$report"; exit 0; } ;;
esac
[ -e "$tmp/lint-finds" ] || { echo '{"Issues":[]}' >"\$report"; exit 0; }
echo "internal/s3/s3.go:1:1: an issue on purpose (stub)"
echo '{"Issues":[{"FromLinter":"stub","Text":"an issue on purpose","Pos":{"Filename":"internal/s3/s3.go","Line":1}}]}' >"\$report"
exit 1
STUB
cat >"$tmp/stub-deadcode" <<STUB
#!/bin/sh
for last; do :; done
case " \$* " in *" -test "*) pass=test ;; *) pass=production ;; esac
echo "deadcode \${PWD#*/tree/} \$pass \$last" >>"$tmp/golint.log"
[ ! -e "$tmp/dead-finds" ] || [ "\$last" != ./cli/... ] || echo "cli/internal/kept/kept.go:3:6: unreachable func: Kept"
STUB
chmod +x "$tmp/opstub/go" "$tmp/opstub/make" "$tmp/fake-control-plane" "$tmp/fake-controller-test" "$tmp/stub-golangci-lint" "$tmp/stub-deadcode"
commit base
stub "[$(r success completed 10)]"
cat >"$tmp/yarn" <<YARN
#!/bin/sh
echo "\$(basename "\$PWD") \$*" >>"$tmp/yarn.log"
if [ "\$1" = test ] && [ -e "$tmp/check-overlap" ]; then
  [ -z "\${BEX_TEST_DB_URI:-}" ] || exit 1
  "$tmp/overlap" dashboard backend || exit 1
fi
[ "\$1" = "\${YARN_FAIL:-}" ] && exit 1
# The app's codegen, on a schema its committed types are behind.
if [ "\$1" = codegen ] && [ -e "$tmp/mobile-types-stale" ]; then echo '// new' >>src/generated-graphql/index.ts; fi
# A file the tests would trip over: only the committed tree counts.
[ ! -e BROKEN ] || exit 1
exit 0
YARN
chmod +x "$tmp/yarn"
# Stands in for the pinned Gitleaks binary: logs its arguments; a finding or
# a scanner error on demand.
cat >"$tmp/gitleaks" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/gitleaks.log"
[ ! -e "$tmp/leak" ] || exit 3
[ ! -e "$tmp/scanerr" ] || exit 1
exit 0
STUB
chmod +x "$tmp/gitleaks"
gate() { (cd "$repo" && BEX_SHIP_GATES_TREE="$tmp/tree" BEX_GITLEAKS_BIN="$tmp/gitleaks" PATH="$tmp:$tmp/opstub:$PATH" bash scripts/ship-gates.sh "$@") 2>"$tmp/err"; }
echo 'docs' >"$repo/docs/a.md"
commit docs
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a docs-only push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/yarn.log" ] || fail "a push without dashboard changes ran yarn: $(cat "$tmp/yarn.log")"
# Gate 19 checks committed links even when only the target moves. A local
# repair must not hide a broken commit, or a local edit break a good one.
mkdir -p "$repo/.pm/w8/done"
echo '# Note' >"$repo/.pm/w8/001.md"
echo '[Note](001.md)' >"$repo/.pm/w8/README.md"
commit board-link
git -C "$repo" mv .pm/w8/001.md .pm/w8/done/001.md
commit move-board-target
if gate HEAD~1; then fail "a board-only move broke a link but passed"; fi
grep -Fq '.pm/w8/README.md:1 -> 001.md' "$tmp/err" || fail "missing broken link diagnostic: $(cat "$tmp/err")"
echo '[Note](done/001.md)' >"$repo/.pm/w8/README.md"
if gate HEAD~1; then fail "an uncommitted link repair hid a broken HEAD"; fi
grep -Fq '.pm/w8/README.md:1 -> 001.md' "$tmp/err" || fail "missing broken HEAD link: $(cat "$tmp/err")"
commit fix-board-link
# A detached candidate can inherit the scripts workflow's sparse checkout.
# The target exists in HEAD even if that checkout excluded board history.
git -C "$tmp/tree" sparse-checkout set --no-cone '/*' '!/.pm/w8/done/'
[ ! -e "$tmp/tree/.pm/w8/done/001.md" ] || fail "sparse fixture still has the target"
echo '[Note](001.md)' >"$repo/.pm/w8/README.md"
gate HEAD~1 || fail "sparse checkout or local broken link blocked a clean HEAD: $(cat "$tmp/err")"
git -C "$repo" restore .pm/w8/README.md
[ ! -e "$tmp/yarn.log" ] || fail "a board-only push ran yarn"
# Gate 24: a push may not add a row without a live owner or close a row's last
# one, and is refused with the check's own message. An error the merge base has
# too only warns, even when the push moves it to another line, and does not
# hide a new one beside it.
if grep -q "live owner" "$tmp/err"; then fail "owned rows were reported: $(cat "$tmp/err")"; fi
printf '\n**Unsigned divergence:** nobody builds this.\n' >>"$repo/docs/ADR018/section.md"
commit unowned-divergence
if gate HEAD~1; then fail "an unowned divergence row passed"; fi
grep -q "section.md:5: \*\*Unsigned divergence:\*\* names no open or blocked owner" "$tmp/err" || fail "the check's own message is missing: $(cat "$tmp/err")"
sed -i.bak '1a\
\
Intro.
' "$repo/docs/ADR018/section.md" && rm "$repo/docs/ADR018/section.md.bak"
commit move-inherited-error
gate HEAD~1 || fail "an inherited unowned row blocked the push: $(cat "$tmp/err")"
grep -q "warning: rows without a live owner" "$tmp/err" || fail "an inherited unowned row gave no warning: $(cat "$tmp/err")"
grep -q "section.md:7: .*nobody builds this" "$tmp/err" || fail "the warning does not name the row: $(cat "$tmp/err")"
git -C "$repo" mv .pm/w9/002.md .pm/w9/done/002.md
commit close-last-owner
if gate HEAD~1; then fail "closing a ledger row's last owner passed on top of an inherited error"; fi
grep -q "docs-pages.md:3: docs-pages (gap): owners: w9/002 done" "$tmp/err" || fail "the row whose owner closed is not named: $(cat "$tmp/err")"
if grep -q "nobody builds this" "$tmp/err"; then fail "an inherited error was reported as this push's: $(cat "$tmp/err")"; fi
git -C "$repo" reset -q --hard HEAD~3
# Gate 12 also runs for a push that changes only bex-api's startup passes: a
# one-time pass whose board item is closed blocks (w27/m1140).
mkdir -p "$repo/lego/backend/cmd/api"
printf 'package main\n\nvar p = startupPass{deletedBy: "w9/777", doneWhen: "no rows"}\n' >"$repo/lego/backend/cmd/api/startup_passes.go"
commit unowned-startup-pass
if gate HEAD~1; then fail "a one-time startup pass with no open board item passed"; fi
grep -q "startup_passes.go:3: deletedBy names w9/777" "$tmp/err" || fail "the board check did not name the pass: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~1
# Gates 16-18 each block before any suite runs: markdown prettier would
# change, a new Go file without the license header, agent prose over budget.
printf '#  Title\n\n* item\n' >"$repo/docs/b.md"
commit unformatted
if gate HEAD~1; then fail "unformatted markdown must block the push"; fi
grep -q "prettier would change" "$tmp/err" || fail "the prettier gate did not name the file: $(cat "$tmp/err")"
grep -q "docs/b.md" "$tmp/err" || fail "the prettier gate did not name docs/b.md: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~1
# A nested config governs its tree, as in docs.yml's run from the root: under
# the empty mobile/.prettierrc a wrapped paragraph stays, though the root's
# proseWrap "never" would join it.
printf '{\n  "proseWrap": "never"\n}\n' >"$repo/.prettierrc.json"
mkdir -p "$repo/mobile"
: >"$repo/mobile/.prettierrc"
printf '# Mobile\n\nOne line\nwrapped.\n' >"$repo/mobile/README.md"
commit nested-prettier-config
gate HEAD~1 || fail "the prettier gate ignored a nested config: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~1
printf '# Fine\n' >"$repo/docs/c.md"
commit prettier-down
# npx exits 1, as prettier does for a diff, when it cannot fetch prettier.
for npx_rc in 1 2; do
  printf '#!/bin/sh\necho "npm error code ECONNREFUSED" >&2\nexit %s\n' "$npx_rc" >"$tmp/npx"
  chmod +x "$tmp/npx"
  if gate HEAD~1; then fail "a prettier that cannot run (exit $npx_rc) must block, not pass unchecked markdown"; fi
  grep -q "prettier could not check" "$tmp/err" || fail "an unrunnable prettier (exit $npx_rc) was misreported: $(cat "$tmp/err")"
  grep -q "ECONNREFUSED" "$tmp/err" || fail "the npx error was hidden (exit $npx_rc): $(cat "$tmp/err")"
done
rm "$tmp/npx"
git -C "$repo" reset -q --hard HEAD~1
printf 'package types\n' >"$repo/lego/types/zz.go"
commit unlicensed
if gate HEAD~1; then fail "a new Go file without the license header must block the push"; fi
grep -q "lego/types/zz.go" "$tmp/err" || fail "the license gate did not name the file: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~1
printf '%s\n' "$(head -c 4000 /dev/zero | tr '\0' x)" >"$repo/AGENTS.md"
commit prose
if gate HEAD~1; then fail "agent prose over its budget must block the push"; fi
grep -q "agent-context-budget: AGENTS.md is" "$tmp/err" || fail "the budget gate did not name the file: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~1
# Gate 32 (w6/m1171): a push scripts.yml runs on runs its static checks and
# the script tests the push can break, in the tree at HEAD, and only what the
# merge base does not fail blocks (scripts/test_scripts_gate.py tests the
# rest). The checks here are stubs that log their run and print their findings
# file, but script_callers.py, which gate 25 is part of.
pre_gate32=$(git -C "$repo" rev-parse HEAD)
review_by=$(python3 -c 'import datetime; print(datetime.date.today() + datetime.timedelta(days=30))')
for check in skill-layout-validate.sh platform-deprecations-validate.sh ci-schedule-drift.sh \
  build-toolchain-freshness.sh github-actions-validate.sh image-pin-validate.sh; do
  # shellcheck disable=SC2016 # the stub's own expansions
  printf '#!/bin/sh\necho "%s $* $PWD" >>"%s"\nf=scripts/gate32/findings/%s\n[ ! -s "$f" ] || { cat "$f"; exit 1; }\n' \
    "$check" "$tmp/gate32.log" "$check" >"$repo/scripts/$check"
done
printf 'import fs from "fs";\nfs.appendFileSync("%s", "skills-lock-validate.mjs\\n");\n' "$tmp/gate32.log" >"$repo/scripts/skills-lock-validate.mjs"
mkdir -p "$repo/scripts/gate32/findings"
printf 'echo "tool test" >>"%s"\n' "$tmp/gate32.log" >"$repo/scripts/gate32/tool.test.sh"
printf 'exit 1\n' >"$repo/scripts/ship-gates.test.sh"
commit gate32-checks
gate32_base=$(git -C "$repo" rev-parse HEAD)
rm -f "$tmp/gate32.log"
echo docs >>"$repo/docs/a.md"
commit gate32-docs
gate HEAD~1 || fail "a docs push failed gate 32: $(cat "$tmp/err")"
[ ! -e "$tmp/gate32.log" ] || fail "a push scripts.yml does not run on started gate 32: $(cat "$tmp/gate32.log")"
echo 'true' >"$repo/scripts/gate32/zz.sh"
commit uncalled-script
if gate HEAD~1; then fail "a new script nothing runs must block the push"; fi
grep -q "scripts/gate32/zz.sh: nothing runs it" "$tmp/err" || fail "the uncalled-script gate did not name the file: $(cat "$tmp/err")"
grep -qx "skill-layout-validate.sh  $tmp/tree" "$tmp/gate32.log" || fail "gate 32 did not run its checks in the tree at HEAD: $(cat "$tmp/gate32.log")"
grep -q "ship-gates: ok" "$tmp/err" && fail "a refused gate 32 still reported ok"
echo "$review_by scripts/gate32/zz.sh By hand" >>"$repo/scripts/manual-scripts.txt"
commit registered-script
gate HEAD~2 || fail "a registered script was refused: $(cat "$tmp/err")"
echo 'FAIL: a retired path returned: lego/x.go' >"$repo/scripts/gate32/findings/platform-deprecations-validate.sh"
commit retired-path
if gate HEAD~1; then fail "a check the push breaks must block it"; fi
grep -q "Retired platform paths remain absent fails, and passes at the merge base" "$tmp/err" || fail "the broken check was not named: $(cat "$tmp/err")"
grep -q "FAIL: a retired path returned: lego/x.go" "$tmp/err" || fail "the check's finding was not shown: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard "$gate32_base"
# A change to ship-gates.sh names the slowest test it would run, which CI runs.
echo '# gate 32' >>"$repo/scripts/ship-gates.sh"
commit gate32-ship-gates
gate HEAD~1 || fail "a change to ship-gates.sh failed gate 32: $(cat "$tmp/err")"
grep -q "skipped scripts/ship-gates.test.sh, .* run it by hand: bash scripts/ship-gates.test.sh" "$tmp/err" \
  || fail "the skipped slowest test and its command were not named: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard "$gate32_base"
# Its tests are a suite, reused with the others after a clean rebase; its
# checks judge the tree at HEAD and run again.
echo 'echo tool' >"$repo/scripts/gate32/tool.sh"
echo "$review_by scripts/gate32/tool.sh By hand" >>"$repo/scripts/manual-scripts.txt"
commit gate32-tool
rm -f "$tmp/gate32.log"
gate HEAD~1 || fail "a passing script push failed gate 32: $(cat "$tmp/err")"
grep -qx "tool test" "$tmp/gate32.log" || fail "gate 32 did not run the changed script's test: $(cat "$tmp/gate32.log")"
git -C "$repo" branch -q gate32-main "$gate32_base"
git -C "$repo" checkout -q gate32-main
echo newer >>"$repo/docs/a.md"
commit gate32-newer
git -C "$repo" checkout -q main
git -C "$repo" rebase -q gate32-main
rm -f "$tmp/gate32.log"
gate gate32-main || fail "a clean rebase failed gate 32: $(cat "$tmp/err")"
grep -q "tool test" "$tmp/gate32.log" && fail "a clean rebase re-ran gate 32's tests: $(cat "$tmp/gate32.log")"
grep -q "skill-layout-validate.sh" "$tmp/gate32.log" || fail "a clean rebase skipped gate 32's checks: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard "$pre_gate32"
git -C "$repo" branch -q -D gate32-main
# Gate 30 (w8-routine/527): a push that changes an edge plugin, the Traefik
# values that mount its ConfigMap or the guard runs the guard on the tree at
# HEAD, and the guard's refusal blocks with the name to set; a push that
# touches none of them runs no guard.
mkdir -p "$repo/deploy/gitops/charts/traefik-plugins/clientipheaders" "$repo/deploy/gitops/charts/other" "$repo/deploy/gitops/base/values"
for changed in deploy/gitops/charts/traefik-plugins/clientipheaders/.traefik.yml deploy/gitops/base/values/traefik.values.yaml scripts/traefik-plugin-configmap-guard.sh; do
  echo "# $changed" >>"$repo/$changed"
  commit "change $changed"
  rm -f "$tmp/traefik.log"
  gate HEAD~1 || fail "$changed: a push the guard passes failed the gate: $(cat "$tmp/err")"
  [ "$(cat "$tmp/traefik.log" 2>/dev/null)" = "ran $tmp/tree" ] || fail "$changed: the guard did not run once on the tree at HEAD: $(cat "$tmp/traefik.log" 2>/dev/null)"
  touch "$tmp/traefik-stale"
  if gate HEAD~1; then fail "$changed: a push the guard refuses passed the gate"; fi
  rm "$tmp/traefik-stale"
  grep -qF "now generates 'bex-client-ip-headers-plugin-new'" "$tmp/err" || fail "$changed: the guard's refusal was not shown: $(cat "$tmp/err")"
  grep -q "ship-gates: ok" "$tmp/err" && fail "$changed: a refused push still reported ok"
  git -C "$repo" reset -q --hard HEAD~1
done
echo '# not an edge plugin' >"$repo/deploy/gitops/charts/other/kustomization.yaml"
commit "another chart"
rm -f "$tmp/traefik.log"
gate HEAD~1 || fail "a push of another chart failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/traefik.log" ] || fail "a push that touches no edge plugin ran the guard: $(cat "$tmp/traefik.log")"
[ ! -e "$tmp/panels.log" ] || fail "a push that touches no alert rule or dashboard ran the panel check"
git -C "$repo" reset -q --hard HEAD~1
# Gate 32: an alert this push leaves without a panel blocks and is named. One
# the merge base already had without only warns, and does not hide a new one.
rules="$repo/deploy/gitops/base/rules/alerting_rules.yml"
echo '# a comment' >>"$repo/scripts/obs-coverage-check.sh"
commit "the check itself"
gate HEAD~1 || fail "a push that leaves every alert a panel failed the gate: $(cat "$tmp/err")"
[ -e "$tmp/panels.log" ] || fail "a push that changes the panel check did not run it"
echo Undrawn >>"$rules"
commit "an alert without a panel"
if gate HEAD~1; then fail "an alert without a Grafana panel must block the push"; fi
grep -q "without a Grafana panel; draw its series" "$tmp/err" && grep -q "UNCOVERED Undrawn" "$tmp/err" \
  || fail "the panel gate did not name the alert: $(cat "$tmp/err")"
echo Drawn >>"$rules"
commit "another edit of the rules"
gate HEAD~1 || fail "an alert main already had without a panel blocked a push: $(cat "$tmp/err")"
grep -q "warning: alerts without a Grafana panel" "$tmp/err" || fail "an inherited panel error was not reported: $(cat "$tmp/err")"
echo Newer >>"$rules"
commit "a second alert without a panel"
if gate HEAD~1; then fail "an inherited panel error hid a new one"; fi
grep -q "UNCOVERED Newer" "$tmp/err" || fail "the panel gate did not name the new alert: $(cat "$tmp/err")"
if grep -q "UNCOVERED Undrawn" "$tmp/err"; then fail "the panel gate blamed this push for main's alert: $(cat "$tmp/err")"; fi
git -C "$repo" reset -q --hard HEAD~4
echo 'export {}' >"$repo/dashboard/x.ts"
commit dash
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a passing dashboard push failed the gate: $(cat "$tmp/err")"
if ! { grep -qx "dashboard install --immutable" "$tmp/yarn.log" && grep -qx "dashboard lint" "$tmp/yarn.log" && grep -qx "dashboard test" "$tmp/yarn.log"; }; then
  fail "the dashboard gate did not install, lint and test in dashboard/: $(cat "$tmp/yarn.log")"
fi
[ "$(tail -n 2 "$tmp/yarn.log")" = "dashboard build
dashboard test:built-server" ] || fail "the dashboard gate did not build and check the built server last: $(cat "$tmp/yarn.log")"
rm -f "$tmp/yarn.log"
if YARN_FAIL="test" gate HEAD~1; then fail "a failing dashboard test did not block the push"; fi
grep -qx "dashboard test" "$tmp/yarn.log" || fail "the push was blocked before the dashboard tests ran: $(cat "$tmp/err")"
grep -q "ship-gates: ok" "$tmp/err" && fail "a failing dashboard test still reported ok"
rm -f "$tmp/yarn.log"
if YARN_FAIL="install" gate HEAD~1; then fail "a failing dashboard install did not block the push"; fi
grep -qx "dashboard lint" "$tmp/yarn.log" && fail "lint ran after a failed install"

# The gates test HEAD in a worktree, never the working tree: an uncommitted
# file neither breaks a good commit nor rescues a broken one.
grep -q "testing $(git -C "$repo" rev-parse --short HEAD) in $tmp/tree" "$tmp/err" || fail "the gate did not test HEAD in its worktree: $(cat "$tmp/err")"
touch "$repo/dashboard/BROKEN"
gate HEAD~1 || fail "an uncommitted file failed a good commit: $(cat "$tmp/err")"
rm "$repo/dashboard/BROKEN"
echo broken >"$repo/dashboard/BROKEN"
commit broken
if gate HEAD~1; then fail "a broken commit passed the gate"; fi
git -C "$repo" rm -q dashboard/BROKEN
commit unbroken
[ ! -e "$tmp/tree.lock" ] || fail "the gate left its worktree locked"

# A change under dashboard/src runs lint in full but only the tests it can
# reach; dashboard-test.yml runs the whole suite after the push.
mkdir -p "$repo/dashboard/src"
echo 'export const near = 1' >"$repo/dashboard/src/near.ts"
commit "dashboard source"
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a dashboard source push failed the gate: $(cat "$tmp/err")"
grep -qx "dashboard lint" "$tmp/yarn.log" || fail "a dashboard source change skipped lint: $(cat "$tmp/yarn.log")"
grep -qx "dashboard vitest related --run --passWithNoTests src/near.ts" "$tmp/yarn.log" \
  || fail "a dashboard source change did not run vitest related on it: $(cat "$tmp/yarn.log")"
grep -qx "dashboard test" "$tmp/yarn.log" && fail "a dashboard source change ran the full suite"
rm -f "$tmp/yarn.log"
if YARN_FAIL="vitest" gate HEAD~1; then fail "a failing related dashboard test did not block the push"; fi
grep -q "ship-gates: ok" "$tmp/err" && fail "a failing related dashboard test still reported ok"

# A push that can change the built server builds it and runs its check, and
# either failing blocks (w36/014): the image build fails on the same check.
rm -f "$tmp/yarn.log"
if YARN_FAIL="test:built-server" gate HEAD~1; then fail "a failing built-server check did not block the push"; fi
grep -qx "dashboard build" "$tmp/yarn.log" || fail "the built-server check ran without a build: $(cat "$tmp/yarn.log")"
grep -qx "dashboard test:built-server" "$tmp/yarn.log" || fail "the push was blocked before the built-server check: $(cat "$tmp/err")"
grep -q "ship-gates: ok" "$tmp/err" && fail "a failing built-server check still reported ok"
rm -f "$tmp/yarn.log"
if YARN_FAIL="build" gate HEAD~1; then fail "a failing dashboard build did not block the push"; fi
grep -qx "dashboard test:built-server" "$tmp/yarn.log" && fail "the built-server check ran after a failed build"
git -C "$repo" reset -q --hard HEAD~1

# Tests, their fixtures, the shared test setup and markdown never reach the
# built server, so a push of only those is linted and tested but not built. This
# repo has too few files for gate 6's own check of a changed test, so it checks
# no suite here.
sed 's/default=sorted(SUITES)/default=[]/' "$root/scripts/ci_test_inputs.py" >"$repo/scripts/ci_test_inputs.py"
commit "gate 6 checks no suite"
mkdir -p "$repo/dashboard/src/test" "$repo/dashboard/server/__tests__"
for f in src/near.test.tsx src/test/setup.ts server/__tests__/fixtures.ts notes.md; do echo '# x' >"$repo/dashboard/$f"; done
commit "dashboard tests and markdown"
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a dashboard test push failed the gate: $(cat "$tmp/err")"
grep -qx "dashboard test" "$tmp/yarn.log" || fail "a dashboard test change ran no tests: $(cat "$tmp/yarn.log")"
grep -qE "dashboard (build|test:built-server)" "$tmp/yarn.log" && fail "a push of only dashboard tests and markdown built the server: $(cat "$tmp/yarn.log")"
git -C "$repo" reset -q --hard HEAD~2

# The mobile gate (27): a push to the app is checked for stale generated types
# and tested; either failing blocks.
mkdir -p "$repo/mobile/src/generated-graphql"
echo '// types' >"$repo/mobile/src/generated-graphql/index.ts"
commit "mobile source"
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a passing mobile push failed the gate: $(cat "$tmp/err")"
[ "$(cat "$tmp/yarn.log")" = "mobile install --frozen-lockfile
mobile codegen
mobile test" ] || fail "the mobile gate did not install, generate and test in mobile/: $(cat "$tmp/yarn.log")"
if YARN_FAIL="test" gate HEAD~1; then fail "a failing mobile test did not block the push"; fi
touch "$tmp/mobile-types-stale"
rm -f "$tmp/yarn.log"
if gate HEAD~1; then fail "stale mobile types did not block the push"; fi
grep -q "GraphQL types are stale" "$tmp/err" || fail "the mobile gate did not name the stale types: $(cat "$tmp/err")"
grep -qx "mobile test" "$tmp/yarn.log" && fail "the mobile tests ran on stale types"
rm "$tmp/mobile-types-stale"
echo '# note' >"$repo/mobile/NOTES.md"
commit "mobile markdown"
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a mobile markdown push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/yarn.log" ] || fail "a mobile markdown push ran yarn: $(cat "$tmp/yarn.log")"
git -C "$repo" reset -q --hard HEAD~2

# The secret scan (gate 7): the pushed commits are scanned, a finding blocks,
# and a scanner that cannot run fails closed.
grep -q -- "--log-opts=HEAD~1..HEAD" "$tmp/gitleaks.log" || fail "the gate did not scan the pushed commits: $(cat "$tmp/gitleaks.log")"
touch "$tmp/leak"
if gate HEAD~1; then fail "a pushed credential did not block the push"; fi
grep -q "looks like a credential" "$tmp/err" || fail "a finding was not named: $(cat "$tmp/err")"
rm "$tmp/leak"
touch "$tmp/scanerr"
if gate HEAD~1; then fail "a scan that could not run let the push through"; fi
grep -q "secret scan could not run" "$tmp/err" || fail "a scanner error was not named: $(cat "$tmp/err")"
rm "$tmp/scanerr"

# A skip-CI marker anywhere in a pushed commit's message (gate 8) blocks: the
# push would start no workflow at all.
echo more >>"$repo/docs/a.md"
commit "docs: a body that quotes [skip ci] by mistake"
if gate HEAD~1; then fail "a skip-CI marker in a pushed commit message did not block the push"; fi
grep -q "skip-CI marker" "$tmp/err" || fail "the skip-CI marker was not named: $(cat "$tmp/err")"
echo more >>"$repo/docs/a.md"
commit "docs: no marker"
gate HEAD~1 || fail "a message without a marker failed the gate: $(cat "$tmp/err")"

# The native gate (w6/107): a file the qualification source inventory names, a
# native workflow or a native module runs the native suites, a failure blocks,
# and anything else runs nothing.
native_gate() { # <path> <expect: ran|skipped> [NATIVE_FAIL]
  mkdir -p "$(dirname "$repo/$1")"
  echo "$RANDOM" >>"$repo/$1"
  commit "$1"
  rm -f "$tmp/native.log"
  if NATIVE_FAIL="${3:-}" gate HEAD~1; then
    [ -z "${3:-}" ] || fail "$1: a failing native suite did not block the push"
  else
    [ -n "${3:-}" ] || fail "$1: a passing push failed the gate: $(cat "$tmp/err")"
  fi
  case "$2" in
    ran) [ -e "$tmp/native.log" ] || fail "$1: the native suites did not run: $(cat "$tmp/err")" ;;
    skipped) [ ! -e "$tmp/native.log" ] || fail "$1: an unrelated change ran the native suites" ;;
  esac
}
native_gate lego/operator/go.sum ran
native_gate deploy/native-common/Dockerfile ran
native_gate lego/operator/internal/build/toolchain-freshness.json ran
native_gate .github/workflows/native-base-image.yml ran
native_gate .github/workflows/native-backport-acceptance.yml ran
native_gate .github/scripts/native-oci-mirror.py ran
native_gate .github/workflows/native-base-image.yml ran fail
native_gate docs/b.md skipped
native_gate lego/operator/go.mod.orig skipped
native_gate .github/workflows/deploy.yml skipped

# The gofmt check (w7/066) formats with the toolchain CI's go lint uses,
# lego/cli/go.mod's, never the gofmt first on PATH: a PATH gofmt that rejects
# every file stands in for an older Go, and a stubbed go answers GOROOT with a
# gofmt that rejects only files marked UNFORMATTED.
mkdir -p "$tmp/gostub" "$tmp/goroot/bin" "$repo/lego/cli"
printf '#!/bin/sh\nprintf "%%s\\n" "$@"\n' >"$tmp/gofmt"
cat >"$tmp/gostub/go" <<STUB
#!/bin/sh
echo "\$GOTOOLCHAIN \$*" >>"$tmp/go.log"
[ ! -e "$tmp/noroot" ] || exit 1
[ "\$*" != "env GOROOT" ] || echo "$tmp/goroot"
STUB
cat >"$tmp/goroot/bin/gofmt" <<'STUB'
#!/bin/sh
shift
grep -l UNFORMATTED "$@" || true
STUB
chmod +x "$tmp/gofmt" "$tmp/gostub/go" "$tmp/goroot/bin/gofmt"
fmt_gate() { PATH="$tmp/gostub:$PATH" gate "$@"; }
printf 'module example.com/cli\n\ngo 1.27.3\n' >"$repo/lego/cli/go.mod"
printf '// Licensed under the Apache License, Version 2.0.\n\npackage x\n' >"$repo/lego/x.go"
commit "a formatted go file"
rm -f "$tmp/go.log"
fmt_gate HEAD~1 || fail "a file the pinned gofmt accepts was refused: $(cat "$tmp/err")"
grep -qx "go1.27.3 env GOROOT" "$tmp/go.log" || fail "gofmt was not taken from lego/cli/go.mod's toolchain: $(cat "$tmp/go.log" 2>/dev/null)"
touch "$tmp/noroot"
if fmt_gate HEAD~1; then fail "an unresolvable toolchain let a go change through"; fi
grep -q "cannot resolve the pinned toolchain's gofmt" "$tmp/err" || fail "an unresolvable toolchain was not named: $(cat "$tmp/err")"
rm "$tmp/noroot"
echo '// UNFORMATTED' >>"$repo/lego/x.go"
commit "an unformatted go file"
if fmt_gate HEAD~1; then fail "a file the pinned gofmt rejects passed the gate"; fi
grep -q "run $tmp/goroot/bin/gofmt -w on them" "$tmp/err" || fail "the refusal did not name the pinned gofmt: $(cat "$tmp/err")"
grep -qx "lego/x.go" "$tmp/err" || fail "the refusal did not name the file: $(cat "$tmp/err")"

# The CLI gate (gate 14, w21/117): a push that changes a path cli-test.yml runs
# on runs that job's steps as a hosted runner does, with CI=true and no
# cluster of the caller's, and a failing step blocks. The path list is the
# workflow's own. What the backend suite already runs (lego/backend/internal,
# the authz model) never starts it, and when both run, the backend suite alone
# runs the cliauth and api packages. The stubs log their working directory.
# A runner's own CI=true must not reach the stubs' record of what the gate set.
unset CI
mkdir -p "$tmp/clistub"
cat >"$tmp/clistub/go" <<STUB
#!/bin/sh
# The gofmt check's toolchain lookup, for a push that changes a Go file.
if [ "\$*" = "env GOROOT" ]; then echo "$tmp/goroot"; exit 0; fi
# Gate 29's, a cache no build has made yet unless a case makes it.
if [ "\$*" = "env GOCACHE" ]; then echo "$tmp/gocache/go-build"; exit 0; fi
if [ "\$1" = list ]; then
  [ "\$GOWORK" = off ] || exit 1
  [ -z "\$EMPTY_LIST" ] || exit 0
  cat <<PACKAGES
{"Dir":"\$PWD/internal/db","ImportPath":"example/db","TestGoFiles":["db_test.go"]}
{"Dir":"\$PWD/internal/leaf","ImportPath":"example/leaf","GoFiles":["leaf.go"]}
{"Dir":"\$PWD/internal/unit","ImportPath":"example/unit","XTestImports":["example/leaf"]}
PACKAGES
  exit 0
fi
case "\$*" in
  'test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db')
    [ "\$BEX_TEST_REQUIRE_DEPS:\$BEX_TEST_DB_URI:\$GOWORK:\$BEX_TEST_DB_PARTS" = "1:stub:off:agentsessions=4 api=4 store=4" ] || exit 1 ;;
  'test -count=1 -timeout 60m example/'*)
    [ "\$BEX_TEST_REQUIRE_DEPS:\$BEX_TEST_DB_URI:\$GOWORK" = 1::off ] || exit 1 ;;
esac
echo "\${PWD#$tmp/tree/} CI=\${CI:-} KUBECONFIG=\${KUBECONFIG:-} go \$*" >>"$tmp/cli.log"
if [ "\$*" = 'test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' ] && [ -e "$tmp/backend-blocks" ]; then
  touch "$tmp/backend-blocked"
  /bin/sleep 30
  exit 0
fi
if [ "\$*" = 'test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' ] && [ -e "$tmp/check-overlap" ]; then
  [ "\${BEX_TEST_DB_URI:-}" = stub ] || exit 1
  "$tmp/overlap" backend dashboard || exit 1
fi
[ "\$*" != "\${CLI_FAIL:-}" ] || exit 1
exit 0
STUB
# While pull-error exists, the docker stubs below lack every image, and a pull
# fails with its text; pull-recovers makes only the first pull fail (w1/321).
pull_stub=$(
  cat <<STUB
if [ -e "$tmp/pull-error" ]; then
  case "\$1 \$2" in
    "image inspect") exit 1 ;;
    "pull -q")
      cat "$tmp/pull-error" >&2
      [ ! -e "$tmp/pull-recovers" ] || rm "$tmp/pull-error"
      exit 1
      ;;
  esac
fi
STUB
)
bad_gateway='Error response from daemon: received unexpected HTTP status: 502 Bad Gateway'
# pull_cases <run> <log> <image pattern> — <run> pulls the image again after a
# 5xx or a broken connection, three times at most, and once after any other
# error; no container starts from an image that is missing.
pull_cases() {
  local want message pulls
  echo "$bad_gateway" >"$tmp/pull-error"
  touch "$tmp/pull-recovers"
  rm -f "$2"
  "$1" || fail "$1: one 502 failed the run: $(cat "$tmp/err")"
  pulls=$(grep -cE "^pull -q $3\$" "$2" || true)
  [ "$pulls" = 2 ] || fail "$1: one 502 took $pulls pulls, not 2: $(cat "$2")"
  rm -f "$tmp/pull-recovers"
  while IFS='|' read -r want message; do
    echo "$message" >"$tmp/pull-error"
    rm -f "$2"
    "$1" && fail "$1: the run passed without its image: $message"
    pulls=$(grep -cE "^pull -q $3\$" "$2" || true)
    [ "$pulls" = "$want" ] || fail "$1: $pulls pulls, not $want: $message"
    grep -qF "$message" "$tmp/err" || fail "$1: the pull error was not shown: $(cat "$tmp/err")"
    grep -q '^run ' "$2" && fail "$1: a container was started without its image: $(cat "$2")"
  done <<CASES
3|$bad_gateway
3|unexpected status from HEAD request to https://registry-1.docker.io/v2/library/postgres/manifests/17: 503 Service Unavailable
3|Get "https://registry-1.docker.io/v2/": net/http: TLS handshake timeout
3|Get "https://registry-1.docker.io/v2/": context deadline exceeded
3|read tcp 10.0.0.2:50212->10.0.0.3:443: read: connection reset by peer
3|Get "https://registry-1.docker.io/v2/": EOF
1|Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
1|failed to connect to the docker API at tcp://10.0.0.2:2376: dial tcp 10.0.0.2:2376: i/o timeout
1|Error response from daemon: manifest for postgres:17 not found: manifest unknown: manifest unknown
1|Error response from daemon: unauthorized: authentication required
CASES
  rm -f "$tmp/pull-error" "$2"
}
# A run that could ask the caller's credential store fails (w42-routine/026).
cat >"$tmp/clistub/docker" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/docker.log"
$pull_stub
case "\$1" in
  run) grep -q bex-anonymous.invalid "\$DOCKER_CONFIG/config.json" && [ ! -e "$tmp/docker-run-fails" ] || exit 1 ;;
  exec) [ ! -e "$tmp/docker-not-ready" ] || exit 1 ;;
esac
exit 0
STUB
mkdir -p "$tmp/nosleep"
printf '#!/bin/sh\nexit 0\n' >"$tmp/nosleep/sleep"
chmod +x "$tmp/clistub/go" "$tmp/clistub/docker" "$tmp/nosleep/sleep"
cli_gate() { KUBECONFIG=/live/cluster PATH="$tmp/clistub:$PATH" gate "$@"; }
cli_push() { # <path> <content line>
  mkdir -p "$(dirname "$repo/$1")"
  echo "$2" >>"$repo/$1"
  commit "$1"
  rm -f "$tmp/cli.log" "$tmp/docker.log" "$tmp/analytics.log"
}
cli_push docs/cli-compatibility-checklist.md "a checklist line"
cli_gate HEAD~1 || fail "a passing CLI push failed the gate: $(cat "$tmp/err")"
for want in "validate CI=true KUBECONFIG=" "lego/cli CI=true KUBECONFIG= go test ./..." \
  "lego/backend CI=true KUBECONFIG= go test ./internal/cliauth ./internal/api"; do
  grep -qxF "$want" "$tmp/cli.log" || fail "the CLI gate did not run '$want': $(cat "$tmp/cli.log")"
done
[ ! -e "$tmp/docker.log" ] || fail "a CLI push started Docker: $(cat "$tmp/docker.log")"
rm -f "$tmp/cli.log"
CLI_FAIL="test ./..." cli_gate HEAD~1 && fail "a failing CLI suite did not block the push"
grep -q "ship-gates: ok" "$tmp/err" && fail "a failing CLI suite still reported ok"
grep -q "internal/cliauth" "$tmp/cli.log" && fail "the adapter packages ran after the CLI suite failed"
rm -f "$tmp/cli.log"
touch "$tmp/validate-fails"
cli_gate HEAD~1 && fail "a failing upstream pin check did not block the push"
grep -q "go test" "$tmp/cli.log" && fail "the CLI suite ran after the pin check failed"
rm -f "$tmp/validate-fails" "$tmp/cli.log"
CLI_FAIL="test ./internal/cliauth ./internal/api" cli_gate HEAD~1 && fail "failing adapter tests did not block the push"
# A path the workflow does not list starts nothing; one it lists that the
# backend suite does not run (a markdown note under internal/) does.
cli_push docs/c.md "unrelated"
cli_gate HEAD~1 || fail "an unrelated push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/cli.log" ] || fail "an unrelated push ran the CLI gate: $(cat "$tmp/cli.log")"
cli_push lego/backend/internal/api/NOTES.md "a note the backend suite excludes"
cli_gate HEAD~1 || fail "a backend note push failed the gate: $(cat "$tmp/err")"
grep -qxF "lego/cli CI=true KUBECONFIG= go test ./..." "$tmp/cli.log" || fail "a path cli-test.yml lists did not start the CLI gate: $(cat "$tmp/cli.log")"
grep -q "deps " "$tmp/cli.log" && fail "a markdown note started the backend suite"
# The backend suite covers lego/backend/internal alone: no CLI, and with a CLI
# change beside it no second run of the adapter packages.
# The app's types and unit tests (gate 27), and the dashboard's types (gate 3),
# also read the backend's schema.
mkdir -p "$repo/mobile/src/generated-graphql"
echo '// types' >"$repo/mobile/src/generated-graphql/index.ts"
commit "mobile types"
cli_push lego/backend/internal/api/testdata/schema.graphql "type Query"
rm -f "$tmp/yarn.log"
cli_gate HEAD~1 || fail "a schema push failed the gate: $(cat "$tmp/err")"
grep -qx "mobile codegen" "$tmp/yarn.log" || fail "a schema push did not check the app's types: $(cat "$tmp/yarn.log")"
grep -qx "mobile test:unit" "$tmp/yarn.log" || fail "a schema push did not run the app's unit tests: $(cat "$tmp/yarn.log")"
grep -qx "mobile test" "$tmp/yarn.log" && fail "a push outside mobile/ ran the app's lint"
grep -qx "dashboard lint" "$tmp/yarn.log" || fail "a schema push did not check the dashboard's types: $(cat "$tmp/yarn.log")"
grep -qE "dashboard (test|build)" "$tmp/yarn.log" && fail "a schema push ran the dashboard's full suite or build: $(cat "$tmp/yarn.log")"
cli_push lego/backend/internal/api/x.txt "a backend input"
cli_gate HEAD~1 || fail "a backend push failed the gate: $(cat "$tmp/err")"
grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "the backend suite did not run: $(cat "$tmp/cli.log")"
grep -q "lego/cli " "$tmp/cli.log" && fail "a backend-only push ran the CLI suite: $(cat "$tmp/cli.log")"
echo "a CLI doc" >>"$repo/lego/cli/README.md"
echo "more backend" >>"$repo/lego/backend/internal/api/x.txt"
commit "a CLI doc beside a backend input"
rm -f "$tmp/cli.log"
cli_gate HEAD~1 || fail "a CLI plus backend push failed the gate: $(cat "$tmp/err")"
grep -qxF "lego/cli CI=true KUBECONFIG= go test ./..." "$tmp/cli.log" || fail "the CLI suite did not run beside the backend suite: $(cat "$tmp/cli.log")"
grep -q "internal/cliauth" "$tmp/cli.log" && fail "the adapter packages ran twice: $(cat "$tmp/cli.log")"
grep -q "go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "the backend suite did not run beside the CLI suite: $(cat "$tmp/cli.log")"

# The analytics gate (gate 15, w21/117): a push that changes a file the two
# analytics suites read runs them against a Postgres container of its own, from
# the digest gitops.yml pins, and removes it however the gate ends. A new
# migration is no read (the suites apply a fixed list); an edited one is.
pin="postgres:17@sha256:$(printf '0123456789abcdef%.0s' 1 2 3 4)"
analytics_container() { sed -n 's/^run -d --rm --name \([^ ]*\) .*/\1/p' "$tmp/docker.log"; }
cli_push scripts/cli-analytics.sql "SELECT 1;"
cli_gate HEAD~1 || fail "a passing analytics push failed the gate: $(cat "$tmp/err")"
name=$(analytics_container)
case "$name" in bex-ship-gates-analytics-*) ;; *) fail "no analytics container was started: $(cat "$tmp/docker.log")" ;; esac
grep -qxF "run -d --rm --name $name --label bex-ship-gates=analytics -e POSTGRES_PASSWORD=pw $pin" "$tmp/docker.log" || fail "the container is not the pinned image: $(cat "$tmp/docker.log")"
grep -qx "exec $name pg_isready -U postgres -h 127.0.0.1" "$tmp/docker.log" || fail "the gate did not wait for Postgres: $(cat "$tmp/docker.log")"
grep -qx "rm -f -v $name" "$tmp/docker.log" || fail "the container was left running: $(cat "$tmp/docker.log")"
grep -qx "cli $name" "$tmp/analytics.log" && grep -qx "product $name" "$tmp/analytics.log" || fail "both suites did not run against the container: $(cat "$tmp/analytics.log")"
grep -q "go test" "$tmp/cli.log" 2>/dev/null && fail "an analytics push ran the CLI suite"
touch "$tmp/analytics-fails"
rm -f "$tmp/docker.log"
cli_gate HEAD~1 && fail "failing analytics tests did not block the push"
grep -q "ship-gates: ok" "$tmp/err" && fail "failing analytics tests still reported ok"
grep -qx "rm -f -v $(analytics_container)" "$tmp/docker.log" || fail "a failed analytics run left its container: $(cat "$tmp/docker.log")"
rm -f "$tmp/analytics-fails" "$tmp/docker.log" "$tmp/analytics.log"
touch "$tmp/docker-run-fails"
cli_gate HEAD~1 && fail "a Postgres that could not start did not block the push"
grep -q "could not start $pin" "$tmp/err" || fail "the failed start was not named: $(cat "$tmp/err")"
[ ! -e "$tmp/analytics.log" ] || fail "the suites ran without a database"
rm -f "$tmp/docker-run-fails"
touch "$tmp/docker-not-ready"
(PATH="$tmp/nosleep:$PATH" cli_gate HEAD~1) && fail "a Postgres that never became ready did not block the push"
grep -q "the analytics Postgres did not become ready" "$tmp/err" || fail "readiness was not named: $(cat "$tmp/err")"
rm -f "$tmp/docker-not-ready" "$tmp/docker.log" "$tmp/analytics.log"
# A hung suite is killed at the step limit, and the gate still removes the container.
touch "$tmp/analytics-hangs"
(BEX_SHIP_GATES_STEP_TIMEOUT=2 cli_gate HEAD~1) && fail "a hung analytics suite did not block the push"
rm -f "$tmp/analytics-hangs"
grep -q "still running after 2s; killed" "$tmp/err" || fail "the timeout was not named: $(cat "$tmp/err")"
grep -qx "rm -f -v $(analytics_container)" "$tmp/docker.log" || fail "a hung analytics run left its container: $(cat "$tmp/docker.log")"
# Its image is pulled first, and one time limit covers every attempt.
analytics_run() { PATH="$tmp/nosleep:$PATH" cli_gate HEAD~1; }
pull_cases analytics_run "$tmp/docker.log" "$pin"
echo "$bad_gateway" >"$tmp/pull-error"
(BEX_SHIP_GATES_STEP_TIMEOUT=2 cli_gate HEAD~1) && fail "a pull past the step limit did not block the push"
rm -f "$tmp/pull-error"
grep -q "still running after 2s; killed" "$tmp/err" || fail "the pull's time limit was not named: $(cat "$tmp/err")"
[ "$(grep -c '^pull ' "$tmp/docker.log")" = 1 ] || fail "each attempt had a time limit of its own: $(cat "$tmp/docker.log")"
# Which files start it.
for changed in scripts/product-analytics.sql scripts/test_cli_analytics.py scripts/test_product_analytics.py deploy/gitops/base/values/grafana.values.yaml; do
  cli_push "$changed" "# $RANDOM"
  cli_gate HEAD~1 || fail "$changed: a passing push failed the gate: $(cat "$tmp/err")"
  [ -s "$tmp/analytics.log" ] || fail "$changed: the analytics suites did not run"
done
cli_push scripts/cli-analytics-bootstrap.sh "# not a read"
cli_gate HEAD~1 || fail "an unrelated script failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/docker.log" ] || fail "an unrelated script started Docker: $(cat "$tmp/docker.log")"
migrations="$repo/lego/backend/internal/store/migrations"
mkdir -p "$migrations"
echo 'SELECT 1;' >"$migrations/0001_core.up.sql"
commit "a migration the suites apply"
rm -f "$tmp/cli.log" "$tmp/docker.log" "$tmp/analytics.log"
echo 'SELECT 2;' >"$migrations/0002_later.up.sql"
commit "a new migration"
cli_gate HEAD~1 || fail "a new migration failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/docker.log" ] || fail "a new migration, which the suites never apply, started Docker"
echo 'SELECT 3;' >>"$migrations/0001_core.up.sql"
commit "an edited migration"
cli_gate HEAD~1 || fail "an edited migration failed the gate: $(cat "$tmp/err")"
[ -s "$tmp/analytics.log" ] || fail "an edited migration did not run the analytics suites"
rm -f "$tmp/cli.log" "$tmp/docker.log" "$tmp/analytics.log"
git -C "$repo" rm -qr lego/backend/internal/store lego/backend/internal/api
commit "the migration and backend fixtures go"
git -C "$repo" rm -q scripts/cli-analytics-bootstrap.sh
commit "the bootstrap fixture goes"

# The migration order gate (gate 10, w4/701): a migration numbered below the
# base's highest blocks before any suite runs, naming the file and the rule.
# The passing side is scripts/test_migration_order_guard.py's (a passing
# backend change would start the real-DB suite here).
migrations="$repo/lego/backend/internal/store/migrations"
mkdir -p "$migrations"
echo 'SELECT 1;' >"$migrations/0284_cron_minimum.up.sql"
commit "a live migration"
echo 'SELECT 1;' >"$migrations/0283_audit_source_ip_user_agent.up.sql"
commit "a migration rebased below it"
if gate HEAD~1; then fail "a migration numbered below the base's highest passed the gate"; fi
grep -q "0283_audit_source_ip_user_agent.up.sql numbers at or below 0284_cron_minimum.up.sql" "$tmp/err" || fail "the low migration was not named: $(cat "$tmp/err")"
grep -q "renumber above 0284" "$tmp/err" || fail "the refusal did not say how to fix it: $(cat "$tmp/err")"
grep -q "testing " "$tmp/err" && fail "the backend suite was reached before the migration order refused the push"

# The workspace id warning (gate 13): a push that adds an id that is neither
# listed nor marked disposable ships with a warning naming it; a marked one
# ships quietly.
mkdir -p "$repo/.pm/w9"
printf '# 001\n\nRead in workspace `tea-d0tenant000000000002`.\n' >"$repo/.pm/w9/001.md"
commit "w9 names an unlisted workspace"
gate HEAD~1 || fail "an unlisted workspace id stopped the ship: $(cat "$tmp/err")"
grep -q "warning: .pm/w9/001.md:3 adds workspace tea-d0tenant000000000002" "$tmp/err" || fail "the unlisted id was not named: $(cat "$tmp/err")"
grep -q "ship-gates: ok" "$tmp/err" || fail "the warning did not let the ship finish: $(cat "$tmp/err")"
printf -- '- Drill workspace `tea-d0tenant000000000003` (disposable).\n' >>"$repo/.pm/w9/001.md"
commit "w9 names a disposable workspace"
gate HEAD~1 || fail "a disposable workspace id stopped the ship: $(cat "$tmp/err")"
if grep -q "workspace_id_guard" "$tmp/err"; then fail "a marked disposable id warned: $(cat "$tmp/err")"; fi

# The repeated CI fix (gate 28): a fix(ci) for a file main's own fix(ci) just
# changed ships with a warning naming main's.
echo one >"$repo/docs/pins.txt"
commit "fix(ci): the first session's fix"
echo two >>"$repo/docs/pins.txt"
commit "fix(ci): the second session's fix"
gate HEAD~1 || fail "a repeated CI fix stopped the ship: $(cat "$tmp/err")"
grep -q "warning: main already has a CI fix in docs/pins.txt: .* fix(ci): the first session's fix" "$tmp/err" || fail "main's fix was not named: $(cat "$tmp/err")"

# The .pm board gate (gate 12): a commit that adds a milestone number its own
# workstream already uses or leaves a task with a mismatched id blocks before
# push, while another workstream's use of the number does not, nor does an
# uncommitted board edit in the working tree.
mkdir -p "$repo/.pm/w3/m505"
echo '# w3 · m505' >"$repo/.pm/w3/m505/README.md"
printf -- '---\nid: w3/m505/t001\ntitle: t\nstatus: todo\n---\n' >"$repo/.pm/w3/m505/t001.md"
commit "w3 files w3/m505"
mkdir -p "$repo/.pm/w4/m505"
echo '# w4 · m505' >"$repo/.pm/w4/m505/README.md"
printf -- '---\nid: w4/m505/t001\ntitle: t\nstatus: todo\n---\n' >"$repo/.pm/w4/m505/t001.md"
commit "w4 files w4/m505, a number w3 uses too"
gate HEAD~1 || fail "another workstream's milestone number stopped the ship: $(cat "$tmp/err")"
# Uncommitted collision in the working tree must not break a clean HEAD.
mkdir -p "$repo/.pm/w4/blocked/m505"
echo '# uncommitted dup' >"$repo/.pm/w4/blocked/m505/README.md"
gate HEAD~1 || fail "a clean .pm commit failed because of an uncommitted collision: $(cat "$tmp/err")"
commit "w4 commits a second w4/m505"
if gate HEAD~1; then fail "a milestone number added twice in one workstream passed the gate"; fi
grep -q "milestone w4/m505 exists in 2 places at once" "$tmp/err" || fail "the colliding milestone was not named: $(cat "$tmp/err")"
git -C "$repo" rm -qr .pm/w4/blocked/m505
printf -- '---\nid: w4/m999/t001\ntitle: t\nstatus: todo\n---\n' >"$repo/.pm/w4/m505/t001.md"
commit "w4 breaks task id"
if gate HEAD~1; then fail "a mismatched task id passed the gate"; fi
grep -q ".pm/w4/m505/t001.md has id: w4/m999/t001, want w4/m505/t001" "$tmp/err" || fail "the mismatched task id was not named: $(cat "$tmp/err")"
git -C "$repo" rm -qr .pm/w4/m505
commit "clean board fixture"

# The board reference gate (gate 21): a commit message or an added board line
# that names a bare milestone or task blocks; whole references pass.
echo 'Started.' >>"$repo/.pm/w3/m505/README.md"
commit "w3 starts m505"
if gate HEAD~1; then fail "a bare milestone in a commit message passed the gate"; fi
grep -q "message names m505 without its workstream" "$tmp/err" || fail "the bare milestone was not named: $(cat "$tmp/err")"
printf -- '# 001\n\nWhy: t001 of w3/m505 first.\n' >"$repo/.pm/w3/001.md"
commit "w3 files w3/001 for w3/m505/t001"
if gate HEAD~1; then fail "a bare task on an added board line passed the gate"; fi
grep -q ".pm/w3/001.md:3 names t001 without its workstream and milestone" "$tmp/err" || fail "the bare task was not named: $(cat "$tmp/err")"
printf -- '# 001\n\nWhy: w3/m505/t001 first.\n' >"$repo/.pm/w3/001.md"
commit "w3/001 names w3/m505/t001 whole"
gate HEAD~1 || fail "whole references stopped the ship: $(cat "$tmp/err")"

# The operator gate (gate 22, w22/m1207): a push that changes a path
# operator-test.yml runs on runs the operator tests scripts/operator_gate.py
# selects for it, as CI runs them: the controller's Ginkgo suite built once and
# run as four shards at once from its package directory, the other packages'
# tests beside it, no cluster or opt-in Docker test of the caller's, and the
# envtest control plane from the shared cache. A failing spec or test blocks
# and is named; an interrupted gate stops every test it started.
op_gate() { KUBECONFIG=/live/cluster BEX_TEST_VALKEY=1 PATH="$tmp/gostub:$PATH" gate "$@"; }
op_push() { # <path> <line>
  echo "$2" >>"$repo/$1"
  commit "$1"
  rm -f "$tmp/operator.log"
}
op_ran() { grep -c "^$1" "$tmp/operator.log" 2>/dev/null || true; }
op_push docs/operator-note.md "a note"
op_gate HEAD~1 || fail "a docs push failed the operator gate: $(cat "$tmp/err")"
[ ! -e "$tmp/operator.log" ] || fail "a docs push started operator tests: $(cat "$tmp/operator.log")"
op_push lego/operator/README.md "a readme line no test reads"
op_gate HEAD~1 || fail "an operator readme push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/operator.log" ] || fail "a readme push started operator tests: $(cat "$tmp/operator.log")"
grep -q "reach no operator test" "$tmp/err" || fail "an empty operator plan was not reported: $(cat "$tmp/err")"
op_push lego/operator/internal/other/other.go "// other edit"
op_gate HEAD~1 || fail "a passing operator push failed the gate: $(cat "$tmp/err")"
grep -qxF "make operator ENVTEST_ASSETS_DIR=${XDG_CACHE_HOME:-$HOME/.cache}/bex-envtest -s setup-envtest" "$tmp/operator.log" \
  || fail "envtest did not come from the shared cache: $(cat "$tmp/operator.log")"
grep -qxF "packages GOFLAGS=-trimpath GOWORK=off KUBECONFIG= VALKEY= ASSETS=$tmp/envtest-assets test -count=1 -timeout 30m -skip ^TestControllers\$ github.com/bex-co/bex/lego/operator/internal/other" "$tmp/operator.log" \
  || fail "the other package's tests did not run alone, as CI runs them: $(cat "$tmp/operator.log")"
[ "$(op_ran build)$(op_ran shard)" = 00 ] || fail "a push that reaches no controller ran its suite: $(cat "$tmp/operator.log")"
op_push lego/operator/internal/leaf/leaf.go "// leaf edit"
op_gate HEAD~1 || fail "a controller push failed the gate: $(cat "$tmp/err")"
[ "$(op_ran build)" = 1 ] && grep -q "^build test -c -o .*/controller.test ./internal/controller$" "$tmp/operator.log" \
  || fail "the controller suite was not built once: $(cat "$tmp/operator.log")"
[ "$(op_ran "shard lego/operator/internal/controller ASSETS=$tmp/envtest-assets -test.run ^TestControllers\$ -test.timeout 30m -ginkgo.no-color -ginkgo.focus-file=")" = 4 ] \
  || fail "the suite did not run as four shards from its package directory: $(cat "$tmp/operator.log")"
[ "$(grep -o 'focus-file=/[a-z_]*' "$tmp/operator.log" | sort -u | wc -l | tr -d ' ')" = 4 ] \
  || fail "the shards did not split the suite's four files between them: $(cat "$tmp/operator.log")"
grep -q "^packages .* -skip ^TestControllers\$ github.com/bex-co/bex/lego/operator/internal/controller github.com/bex-co/bex/lego/operator/internal/leaf$" "$tmp/operator.log" \
  || fail "the reached packages' other tests did not run: $(cat "$tmp/operator.log")"
touch "$tmp/op-spec-fails"
if op_gate HEAD~1; then fail "a failing controller spec did not block the push"; fi
rm "$tmp/op-spec-fails"
grep -A1 "the operator controller specs that failed:" "$tmp/err" | grep -q "\[FAIL\] apps \[It\] fails on purpose" \
  || fail "the failing spec was not named: $(cat "$tmp/err")"
grep -q "ship-gates: ok" "$tmp/err" && fail "a failing controller spec still reported ok"
touch "$tmp/op-packages-fail"
if op_gate HEAD~1; then fail "a failing operator package test did not block the push"; fi
rm "$tmp/op-packages-fail"
touch "$tmp/envtest-fails"
rm -f "$tmp/operator.log"
if op_gate HEAD~1; then fail "an envtest that could not be set up let the push through"; fi
rm "$tmp/envtest-fails"
[ "$(op_ran packages)$(op_ran shard)" = 00 ] || fail "operator tests ran without envtest: $(cat "$tmp/operator.log")"
# A passing run's verdict holds for the same operator inputs on another commit,
# and a clean rebase over a base commit that changes them reruns nothing.
op_gate HEAD~1 || fail "the operator push failed after its failures: $(cat "$tmp/err")"
op_push docs/operator-note.md "another note"
op_gate HEAD~2 || fail "an operator-identical commit failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/operator.log" ] || fail "identical operator inputs re-ran its tests: $(cat "$tmp/operator.log")"
grep -q "operator inputs unchanged since passing run" "$tmp/err" || fail "operator reuse was not reported: $(cat "$tmp/err")"
git -C "$repo" branch -f op-base HEAD~2
git -C "$repo" checkout -q op-base
op_push lego/operator/internal/other/other.go "// a base commit"
git -C "$repo" checkout -q main
git -C "$repo" rebase -q op-base
rm -f "$tmp/operator.log"
op_gate op-base || fail "a rebased operator push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/operator.log" ] || fail "a clean rebase re-ran the operator tests: $(cat "$tmp/operator.log")"
# However a gate is stopped, its shards, the package tests and the control
# planes they started end, their scratch directory goes and the machine-wide
# lock is free (w34-routine/594). A killed gate runs no trap of its own, so
# only the worktree's lock, which the next gate finds stale, outlives it.
op_control_planes() { # those still running; a zombie has ended
  local pid
  sed -n 's/^control-plane //p' "$tmp/operator.log" | while read -r pid; do
    case "$(ps -o stat= -p "$pid")" in "" | Z*) ;; *) echo "$pid" ;; esac
  done
}
lock_free() {
  python3 -c 'import fcntl, sys; fcntl.flock(open(sys.argv[1]), fcntl.LOCK_EX | fcntl.LOCK_NB)' "$BEX_HEAVY_LOCK_FILE" 2>/dev/null
}
op_started() { [ "$(op_ran "shard lego")$(op_ran "packages GOFLAGS")$(op_ran control-plane)" = 415 ]; }
op_ended() { [ -z "$(op_control_planes)" ] && lock_free && [ -z "$(find "$tmp/op-tmp" -name controller.test)" ]; }
within() { # <seconds> <command>
  local end=$((SECONDS + $1))
  until "$2"; do
    [ "$SECONDS" -lt "$end" ] || return 1
    /bin/sleep 0.05
  done
}
mkdir -p "$tmp/op-tmp"
for sig in TERM HUP KILL; do
  touch "$tmp/operator-blocks"
  op_push lego/operator/internal/leaf/leaf.go "// interrupted by $sig"
  (TMPDIR="$tmp/op-tmp" op_gate HEAD~1) &
  op_wrapper=$!
  within 20 op_started || {
    kill -TERM "$op_wrapper" 2>/dev/null || true
    rm -f "$tmp/operator-blocks"
    fail "the operator tests did not all start: $(cat "$tmp/operator.log" "$tmp/err")"
  }
  if lock_free; then fail "the operator tests ran without the machine-wide lock"; fi
  kill -"$sig" "$(cat "$tmp/tree.lock/pid")"
  op_rc=0
  wait "$op_wrapper" || op_rc=$?
  within 20 op_ended || {
    op_left=$(op_control_planes)
    # shellcheck disable=SC2086 # one pid per word
    [ -z "$op_left" ] || kill -KILL $op_left 2>/dev/null || true
    rm -f "$tmp/operator-blocks"
    fail "a gate stopped by $sig left control planes (${op_left:-none}), the lock or its scratch directory behind: $(cat "$tmp/operator.log")"
  }
  rm "$tmp/operator-blocks"
  [ "$op_rc" != 0 ] || fail "an operator gate stopped by $sig passed"
  [ "$(op_ran "shard stopped")$(op_ran "packages stopped")" = 41 ] || fail "a gate stopped by $sig left operator tests running: $(cat "$tmp/operator.log")"
  [ "$sig" = KILL ] || [ ! -e "$tmp/tree.lock" ] || fail "an operator gate stopped by $sig left the worktree locked"
done

# The generated files gate (gate 33, w34-routine/664): a push that changes what
# a workflow generates again, or the committed copy, generates it at HEAD in the
# gate's worktree before any suite starts. A copy that differs or a generator
# that fails blocks and is named, unless the merge base has it too, which warns.
# A push that touches none of it runs no generator.
gen_push() { # <path> <line> — appended, and committed with what is already changed
  echo "$2" >>"$repo/$1"
  commit "$1: $2"
  rm -f "$tmp/generated.log" "$tmp/operator.log" "$tmp/cli.log"
}
gen_refused() { # <what the refusal says>...
  local want
  if cli_gate HEAD~1; then fail "a push that leaves $1 passed"; fi
  for want; do grep -qF -- "$want" "$tmp/err" || fail "the refusal does not say $want: $(cat "$tmp/err")"; done
  [ ! -e "$tmp/operator.log" ] && [ ! -e "$tmp/cli.log" ] || fail "a suite started beside a stale copy: $(cat "$tmp/operator.log" "$tmp/cli.log")"
}
rm -rf "$tmp/go-lint-tools"
echo 'crd Database' >>"$op/config/crd/bases/kinds.yaml"
gen_push lego/types/kinds.txt Database
cli_gate HEAD~1 || fail "a type pushed with its CRD failed the gate: $(cat "$tmp/err")"
[ "$(cat "$tmp/generated.log")" = "install GOTOOLCHAIN=go1.26.7 sigs.k8s.io/controller-tools/cmd/controller-gen@v0.3.0
codegen head controller-gen-v0.3.0-go1.26.7" ] || fail "code generation did not run once with the pinned tool: $(cat "$tmp/generated.log")"
# The same change on another commit reuses its suites, and is generated again.
git -C "$repo" -c user.name=t -c user.email=t@t -c core.hooksPath=/dev/null commit -q --amend -m "reworded"
rm "$tmp/generated.log"
cli_gate HEAD~1 || fail "a reworded types push failed the gate: $(cat "$tmp/err")"
grep -q "own change passed every suite" "$tmp/err" || fail "a reworded types push reused no suite: $(cat "$tmp/err")"
[ "$(cat "$tmp/generated.log")" = "codegen head controller-gen-v0.3.0-go1.26.7" ] || fail "a reused push was not generated with the tool already built: $(cat "$tmp/generated.log")"
gen_push docs/generated.md "a note"
gen_push lego/operator/internal/other/other.go "// no marker here"
cli_gate HEAD~2 || fail "a push with no generated file failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/generated.log" ] || fail "a push that touches no generator's input ran one: $(cat "$tmp/generated.log")"
gen_push lego/operator/internal/other/other.go "// +kubebuilder:rbac:groups=stub"
cli_gate HEAD~1 || fail "a new marker failed the gate: $(cat "$tmp/err")"
sed '/+kubebuilder/d' "$op/internal/other/other.go" >"$tmp/other.go" && cp "$tmp/other.go" "$op/internal/other/other.go"
gen_push docs/generated.md "a marker removed"
cli_gate HEAD~1 || fail "a removed marker failed the gate: $(cat "$tmp/err")"
grep -q "^codegen head" "$tmp/generated.log" || fail "a removed marker started no code generation"
gen_push lego/types/kinds.txt KeyValue
gen_refused "committed codegen is stale" "run 'make manifests generate' from lego/operator/" "lego/operator/config/crd/bases/kinds.yaml: +crd KeyValue"
gen_push lego/types/README.txt "over a stale CRD"
cli_gate HEAD~1 || fail "a CRD the merge base left stale stopped a push: $(cat "$tmp/err")"
grep -qF "warning: test (operator) is already red at the merge base on a generated file" "$tmp/err" || fail "the merge base's stale CRD was not reported: $(cat "$tmp/err")"
grep -q "^codegen base" "$tmp/generated.log" || fail "the merge base was not generated: $(cat "$tmp/generated.log")"
[ -z "$(git -C "$tmp/tree" status --porcelain)" ] || fail "the suites read a generated CRD the commit lacks: $(git -C "$tmp/tree" status --porcelain)"
gen_push lego/types/kinds.txt AppJob
gen_refused "kinds.yaml: +crd AppJob"
if grep -q "+crd KeyValue" "$tmp/err"; then fail "the refusal names a line the merge base already lacks: $(cat "$tmp/err")"; fi
sed 's/^/crd /' "$repo/lego/types/kinds.txt" >"$op/config/crd/bases/kinds.yaml"
gen_push lego/types/kinds.txt "func()"
gen_refused "lego/types:-: invalid type: func()"
sed '/func/d' "$repo/lego/types/kinds.txt" >"$tmp/kinds" && cp "$tmp/kinds" "$repo/lego/types/kinds.txt"
gen_push lego/operator/go.mod "require example.com/b v1.0.0"
gen_refused "lego/go.work.sum is stale" "lego/go.work.sum: +example.com/b v1.0.0 h1:b="
gen_push lego/go.work.sum "example.com/b v1.0.0 h1:b="
cli_gate HEAD~2 || fail "a complete go.work.sum failed the gate: $(cat "$tmp/err")"
echo '{"a": 3}' >"$repo/deploy/gitops/authz/model.json"
gen_push docs/generated.md "a model.json of its own"
gen_refused "deploy/gitops/authz/model.json is not what"
grep -qxF "install GOTOOLCHAIN= github.com/openfga/cli/cmd/fga@v0.7.1" "$tmp/generated.log" || fail "fga is not the version gitops.yml pins: $(cat "$tmp/generated.log")"
echo '{"a": 2, "b": 1}' >"$repo/deploy/gitops/authz/model.json"
gen_push dashboard/src/style.css "teal"
gen_refused "yarn generate:email-brand" "brand_gen.go is out of date (stub)"
gen_push lego/backend/internal/email/brand_gen.go "// teal"
cli_gate HEAD~2 || fail "current copies of the authz model and the email palette failed the gate: $(cat "$tmp/err")"
grep -qxF "email-brand --check" "$tmp/generated.log" || fail "the email palette was not checked: $(cat "$tmp/generated.log")"
gen_push deploy/gitops/base/values/kratos-email-templates.values.yaml "a hand edit"
gen_refused "the Kratos courier templates are not the ones their Go source writes" "file is stale (stub)"
sed 's/a hand edit/a generated line/' "$repo/deploy/gitops/base/values/kratos-email-templates.values.yaml" >"$tmp/couriers"
cp "$tmp/couriers" "$repo/deploy/gitops/base/values/kratos-email-templates.values.yaml"
gen_push docs/generated.md "generated couriers"
cli_gate HEAD~1 || fail "current courier templates failed the gate: $(cat "$tmp/err")"
[ "$(cat "$tmp/generated.log")" = "courier ./internal/email" ] || fail "the courier templates were not checked alone: $(cat "$tmp/generated.log")"

# The Go lint gate (gate 26, w22/m1221): a push that changes Go code runs the
# pinned golangci-lint on the packages it changes, for issues the merge base
# does not have, from that module's directory, and deadcode on the modules it
# touches; a finding of either blocks, a dead function in a file the push did
# not change included. The tools are built once and reused, a push with no Go
# change runs neither, and a clean rebase of a passing push reruns neither.
mkdir -p "$repo/lego/cli/internal/s3" "$repo/lego/cli/internal/kept"
for f in s3/s3.go kept/kept.go; do
  printf '// Licensed under the Apache License, Version 2.0.\n\npackage %s\n' "${f%%/*}" >"$repo/lego/cli/internal/$f"
done
commit "two cli packages"
rm -rf "$tmp/go-lint-tools" # built by the operator pushes above
golint_push() { # <line> — appended to the cli s3 package
  echo "$1" >>"$repo/lego/cli/internal/s3/s3.go"
  commit "s3: $1"
  rm -f "$tmp/golint.log"
}
golint_ran() { grep -c "^$1" "$tmp/golint.log" 2>/dev/null || true; }
golint_push "// a cli change"
cli_gate HEAD~1 || fail "a clean cli push failed the Go lint gate: $(cat "$tmp/err")"
[ "$(golint_ran tools)" = 1 ] || fail "the pinned tools were not built once: $(cat "$tmp/golint.log")"
grep -qxF "lint lego/cli run ./internal/s3" "$tmp/golint.log" \
  || fail "golangci-lint did not run on the changed cli package alone, from lego/cli: $(cat "$tmp/golint.log")"
grep -qxF "deadcode lego test ./cli/..." "$tmp/golint.log" || fail "deadcode did not analyse cli: $(cat "$tmp/golint.log")"
grep -qxF "deadcode lego production ./cli/..." "$tmp/golint.log" \
  || fail "deadcode did not analyse cli's production build: $(cat "$tmp/golint.log")"
[ "$(golint_ran lint)$(golint_ran deadcode)" = 12 ] || fail "a cli push analysed another module: $(cat "$tmp/golint.log")"
golint_push "// a second cli change"
cli_gate HEAD~1 || fail "a second cli push failed the Go lint gate: $(cat "$tmp/err")"
[ "$(golint_ran tools)$(golint_ran lint)" = 01 ] || fail "the second push rebuilt the tools or skipped lint: $(cat "$tmp/golint.log")"
touch "$tmp/dead-finds"
golint_push "// removes the last call of Kept"
if cli_gate HEAD~1; then fail "a function the push left dead in a file it did not change passed the gate"; fi
grep -q "cli/internal/kept/kept.go:3:6: unreachable func: Kept" "$tmp/err" || fail "the dead function was not named: $(cat "$tmp/err")"
grep -q "deadcode found unreachable code" "$tmp/err" || fail "the deadcode refusal was not explained: $(cat "$tmp/err")"
rm "$tmp/dead-finds"
touch "$tmp/lint-finds"
if cli_gate HEAD~1; then fail "a new golangci-lint finding passed the gate"; fi
grep -q "golangci-lint found issues this push adds to lego/cli" "$tmp/err" || fail "the lint refusal was not explained: $(cat "$tmp/err")"
grep -q "an issue on purpose" "$tmp/err" || fail "the lint finding was not shown: $(cat "$tmp/err")"
touch "$tmp/base-lint-finds"
cli_gate HEAD~1 || fail "an issue the merge base already has stopped a push: $(cat "$tmp/err")"
grep -q "already has the issues above" "$tmp/err" || fail "the merge base's issue was not reported: $(cat "$tmp/err")"
rm "$tmp/lint-finds" "$tmp/base-lint-finds"
cli_gate HEAD~1 || fail "the cli push failed after its findings were gone: $(cat "$tmp/err")"
git -C "$repo" branch -f golint-base HEAD~1
git -C "$repo" checkout -q golint-base
echo "a base note" >>"$repo/docs/golint.md"
commit "a base note"
git -C "$repo" checkout -q main
git -C "$repo" rebase -q golint-base
rm -f "$tmp/golint.log"
cli_gate golint-base || fail "a rebased cli push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/golint.log" ] || fail "a clean rebase re-ran the Go lint: $(cat "$tmp/golint.log")"
echo "another note" >>"$repo/docs/golint.md"
commit "a docs push"
rm -f "$tmp/golint.log"
cli_gate HEAD~1 || fail "a docs push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/golint.log" ] || fail "a push with no Go change ran the Go lint: $(cat "$tmp/golint.log")"

# Heavy-suite caches. After a passing run, a rebase that leaves the push's own
# change as it was reruns no suite, whatever the newer base commits touch,
# while every fast gate still runs. A new local commit changes the own change:
# a suite whose inputs it left identical reuses its verdict, and the backend
# reruns only the packages it reaches. An explicit re-run on the same HEAD,
# BEX_SHIP_GATES_NO_CACHE=1, a failed run or an expired TTL runs the suites again.
cache_base=$(git -C "$repo" rev-parse HEAD)
mkdir -p "$repo/lego/backend/internal/cachetest"
echo "v1" >"$repo/lego/backend/internal/cachetest/a.txt"
commit "backend change"
rm -f "$tmp/cli.log"
BEX_TEST_DB_URI=foreign cli_gate "$cache_base" || fail "initial backend run failed: $(cat "$tmp/err")"
grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "initial backend run did not execute: $(cat "$tmp/cli.log")"

grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m example/leaf example/unit" "$tmp/cli.log" || fail "the unit partition did not run in parallel"
[ "$(grep -c '^lego/backend ' "$tmp/cli.log")" = 2 ] || fail "unexpected backend test commands"
if EMPTY_LIST=1 cli_gate "$cache_base"; then fail "an empty go list passed the gate"; fi
if CLI_FAIL='test -count=1 -timeout 60m example/leaf example/unit' cli_gate "$cache_base"; then fail "failed parallel tests passed the gate"; fi

# Re-running on the exact same HEAD must NOT reuse the cache.
rm -f "$tmp/cli.log"
cli_gate "$cache_base" || fail "same-HEAD re-run failed: $(cat "$tmp/err")"
grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "same-HEAD re-run unexpectedly hit cache: $(cat "$tmp/err")"

# Simulate a rebase onto newer commits on origin/main: HEAD changes, the own
# change does not -> no suite runs, and the fast gates (the secret scan here)
# still do.
git -C "$repo" branch remote-sim "$cache_base"
rebase_change() {
  git -C "$repo" checkout -q remote-sim
  cli_push "$1" "$2"
  git -C "$repo" checkout -q main
  git -C "$repo" rebase -q remote-sim
}
rebase_change docs/unrelated.md "unrelated note"
rm -f "$tmp/gitleaks.log"
cli_gate remote-sim || fail "rebased backend run failed: $(cat "$tmp/err")"
if [ -s "$tmp/cli.log" ]; then fail "a clean rebase re-ran the backend suite: $(cat "$tmp/cli.log")"; fi
grep -q "this push's own change passed every suite at .*no suite re-runs" "$tmp/err" || fail "own-change reuse was not reported: $(cat "$tmp/err")"
[ -s "$tmp/gitleaks.log" ] || fail "own-change reuse skipped the secret scan"
# The same holds when the newer base commits touch the suite's own inputs:
# testing them is CI's job after the push.
rebase_change lego/backend/internal/cachetest/b.txt "remote backend touch"
cli_gate remote-sim || fail "rebase over a backend commit failed: $(cat "$tmp/err")"
if [ -s "$tmp/cli.log" ]; then fail "a base commit touching backend inputs re-ran the suite for an unchanged own change: $(cat "$tmp/cli.log")"; fi

# BEX_SHIP_GATES_NO_CACHE=1 forces fresh execution even on the rebased commit.
rebase_change docs/unrelated.md "another unrelated note"
BEX_SHIP_GATES_NO_CACHE=1 cli_gate remote-sim || fail "NO_CACHE run failed: $(cat "$tmp/err")"
grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "BEX_SHIP_GATES_NO_CACHE=1 did not force fresh run: $(cat "$tmp/err")"

# A failed run records no pass for its own change: rebased, it runs again.
cli_push lego/backend/internal/cachetest/a.txt "local v2"
if CLI_FAIL='test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' cli_gate remote-sim; then fail "a failing DB package passed the gate"; fi
rebase_change docs/unrelated.md "a third unrelated note"
cli_gate remote-sim || fail "the run after a failure failed: $(cat "$tmp/err")"
grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "an own change that only failed was reused after a rebase: $(cat "$tmp/err")"

# Reusing a result does not extend its original full-pass TTL.
cache_file="$tmp/tree.suites/backend-last"
original_time=$(($(date +%s) - 600))
printf '%s\n%s\n' "$(git -C "$repo" rev-parse HEAD)" "$original_time" >"$cache_file"
# A local Go edit re-runs the package and its external test importer,
# without touching types or starting (or tearing down) a database.
cli_push lego/backend/internal/leaf/leaf.go "// leaf edit"
if CLI_FAIL='test -count=1 -timeout 60m example/leaf example/unit' cli_gate remote-sim; then fail "incremental unit failure was ignored"; fi
rm -f "$tmp/cli.log"
cli_gate remote-sim || fail "incremental retry failed: $(cat "$tmp/err")"
[ "$(cat "$tmp/cli.log")" = "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m example/leaf example/unit" ] || fail "wrong incremental test set: $(cat "$tmp/cli.log")"

# A local edit in a package whose tests need services reruns it, alone, against
# fresh ones.
printf '// Licensed under the Apache License, Version 2.0.\n\npackage db\n' >"$repo/lego/backend/internal/db/db.go"
cli_push lego/backend/internal/db/db.go "// db edit"
cli_gate remote-sim || fail "incremental DB check failed: $(cat "$tmp/err")"
[ "$(cat "$tmp/cli.log")" = "deps up
deps env
lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db
deps down" ] || fail "incremental DB run must use fresh services: $(cat "$tmp/cli.log")"

[ "$(sed -n 2p "$cache_file")" = "$original_time" ] || fail "incremental pass renewed reused packages"
# A local docs commit leaves the backend inputs identical, and the backend
# verdict is past its TTL: the gate compares the push with its base instead.
# This push's own backend change is a non-Go file (cachetest/a.txt), which
# runs everything.
cli_push docs/local.md "a local note"
BEX_SHIP_GATES_CACHE_TTL=60 cli_gate remote-sim || fail "expired cache run failed: $(cat "$tmp/err")"
grep -qxF "lego/types CI= KUBECONFIG= go test -count=1 ./..." "$tmp/cli.log" || fail "an expired cache with a non-Go backend change did not run in full"
cli_push docs/local.md "another local note"
cli_gate remote-sim || fail "a backend-identical local commit failed: $(cat "$tmp/err")"
if [ -s "$tmp/cli.log" ]; then fail "identical backend inputs re-ran the suite: $(cat "$tmp/cli.log")"; fi
grep -q "backend inputs unchanged since passing run .* reusing cached result" "$tmp/err" || fail "input-tree reuse was not reported: $(cat "$tmp/err")"
# An own-change pass expires with the same TTL.
for own in "$tmp/tree.suites"/own-*; do
  printf '%s\n%s\n' "$(sed -n 1p "$own")" "$(($(date +%s) - 600))" >"$own"
done
rebase_change docs/unrelated.md "a fourth unrelated note"
BEX_SHIP_GATES_CACHE_TTL=60 cli_gate remote-sim || fail "the run past an own-change TTL failed: $(cat "$tmp/err")"
if grep -q "this push's own change passed" "$tmp/err"; then fail "an expired own-change pass was reused: $(cat "$tmp/err")"; fi

# With no cache at all, a push that edits one Go file runs that package and
# its importers against its base, not the whole suite.
rm -f "$cache_file"
echo "// leaf edit without a cache" >>"$repo/lego/backend/internal/leaf/leaf.go"
commit "leaf edit without a cache"
rm -f "$tmp/cli.log"
cli_gate HEAD~1 || fail "an uncached Go push failed: $(cat "$tmp/err")"
[ "$(cat "$tmp/cli.log")" = "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m example/leaf example/unit" ] \
  || fail "an uncached Go push ran more than its own packages: $(cat "$tmp/cli.log")"

# Every run deletes the verdicts past the TTL, which nothing can reuse, and
# keeps the live ones, files the gate did not write, and a temporary file
# younger than an hour, which may be another gate's write in flight (w37/m1120).
suites="$tmp/tree.suites"
hex=$(printf 'prune' | shasum -a 256 | cut -d' ' -f1)
aged() { # <seconds ago> <name>...
  local ago=$1
  shift
  for name in "$@"; do
    printf '%s\n%s\n' "$cache_base" "$(($(date +%s) - ago))" >"$suites/$name"
    python3 -B -c 'import os, sys, time; t = time.time() - int(sys.argv[1]); os.utime(sys.argv[2], (t, t))' "$ago" "$suites/$name"
  done
}
aged 7200 "dashboard-$hex" "own-$hex" backend-last .tmp.Ab12Cd notes.txt
aged 600 "cli-$hex" .tmp.Ef34Gh
cli_push docs/prune.md "a note"
cli_gate HEAD~1 || fail "the pruning run failed: $(cat "$tmp/err")"
for gone in "dashboard-$hex" "own-$hex" backend-last .tmp.Ab12Cd; do
  [ ! -e "$suites/$gone" ] || fail "the expired $gone was kept"
done
for kept in "cli-$hex" .tmp.Ef34Gh notes.txt; do
  [ -e "$suites/$kept" ] || fail "$kept was pruned under the default TTL"
done
# A shorter TTL prunes sooner, and never an hour-young temporary file.
BEX_SHIP_GATES_CACHE_TTL=60 cli_gate HEAD~1 || fail "the short-TTL pruning run failed: $(cat "$tmp/err")"
[ ! -e "$suites/cli-$hex" ] || fail "a verdict past a 60-second TTL was kept"
[ -e "$suites/.tmp.Ef34Gh" ] || fail "a 10-minute-old temporary file was pruned"
[ -e "$suites/notes.txt" ] || fail "a file the gate did not write was pruned"

# Both suites must reach their test command before either one exits, and a
# failure from either must still block the push after both have finished.
cat >"$tmp/overlap" <<STUB
#!/bin/sh
touch "$tmp/\$1.started"
for i in \$(seq 1 100); do
  [ ! -e "$tmp/\$2.started" ] || exit 0
  /bin/sleep 0.05
done
echo "\$2 suite did not start beside \$1" >&2
exit 1
STUB
chmod +x "$tmp/overlap"
touch "$tmp/check-overlap"
echo 'export const concurrent = true' >"$repo/dashboard/concurrent.ts"
echo parallel >>"$repo/lego/backend/internal/cachetest/a.txt"
commit "backend and dashboard inputs"
cli_gate HEAD~1 || fail "concurrent suites failed: $(cat "$tmp/err")"
rm -f "$tmp/backend.started" "$tmp/dashboard.started"
if YARN_FAIL=test cli_gate HEAD~1; then fail "parallel dashboard failure was ignored"; fi
[ -f "$tmp/backend.started" ] && [ -f "$tmp/dashboard.started" ] || fail "the failing dashboard run did not join both suites"
rm -f "$tmp/backend.started" "$tmp/dashboard.started"
if CLI_FAIL='test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' cli_gate HEAD~1; then fail "parallel backend failure was ignored"; fi
[ -f "$tmp/backend.started" ] && [ -f "$tmp/dashboard.started" ] || fail "the failing backend run did not join both suites"
rm -f "$tmp/check-overlap" "$tmp/backend.started" "$tmp/dashboard.started"

# A checkout behind its base (w7/108): the base is a newer main that changed a
# backend input, reformatted a note and deleted an unlicensed Go file, and the
# push forked before it and changes only markdown. What the push changes is
# diffed from the merge base, so none of main's changes start the backend suite
# or a format or licence check; a push that does touch lego/backend still
# starts the suite.
printf '#  Old\n\n* note\n' >"$repo/docs/behind-old.md"
printf 'package behind\n' >"$repo/lego/behind.go"
commit "debris main cleans up later"
fork=$(git -C "$repo" rev-parse HEAD)
git -C "$repo" checkout -q -b newer-main
printf '# Old\n\n- note\n' >"$repo/docs/behind-old.md"
git -C "$repo" rm -q lego/behind.go
mkdir -p "$repo/lego/backend/internal/behind"
echo "main's own" >"$repo/lego/backend/internal/behind/main.txt"
commit "main moves on"
newer=$(git -C "$repo" rev-parse HEAD)
git -C "$repo" checkout -q -b behind "$fork"
printf '# Mine\n' >"$repo/docs/behind-mine.md"
commit "docs only, behind main"
rm -f "$tmp/cli.log"
cli_gate "$newer" || fail "a docs-only push behind its base was gated on the base's changes: $(cat "$tmp/err")"
[ ! -e "$tmp/cli.log" ] || fail "a docs-only push behind its base ran a suite: $(cat "$tmp/cli.log")"
if grep -qE "backend/types/authz changed|prettier would change|lack the Apache-2.0 header" "$tmp/err"; then
  fail "a docs-only push behind its base checked the base's files: $(cat "$tmp/err")"
fi
mkdir -p "$repo/lego/backend/internal/behind"
echo "the push's own" >"$repo/lego/backend/internal/behind/own.txt"
commit "a backend input, behind main"
cli_gate "$newer" || fail "a backend push behind its base failed the gate: $(cat "$tmp/err")"
grep -qxF "lego/backend CI= KUBECONFIG= go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db" "$tmp/cli.log" || fail "a backend push behind its base did not run the backend suite: $(cat "$tmp/cli.log")"
git -C "$repo" checkout -q main

# Gate 29 (w36/054): on a nearly full disk the aged Go build cache is cleaned
# up, and if that frees too little no suite starts, and the space left and the
# command that frees more are printed. A stub stands in for the cleanup: it
# logs its arguments and swaps in the df answer a case left for it.
cat >"$repo/scripts/local-cache-gc.sh" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/gc-ran"
[ ! -e "$tmp/df.after" ] || mv "$tmp/df.after" "$tmp/df.out"
[ ! -e "$tmp/gc-fails" ]
STUB
echo '2099-01-01 scripts/local-cache-gc.sh By hand' >>"$repo/scripts/manual-scripts.txt"
commit "a cleanup script"
disk_base=$(git -C "$repo" rev-parse HEAD)
printf 'package main\n// Licensed under the Apache License\n' >"$repo/lego/cli/disk.go"
echo 'export const disk = true' >"$repo/dashboard/disk.ts"
echo disk >>"$repo/lego/backend/internal/cachetest/a.txt"
cli_push lego/operator/internal/leaf/leaf.go "// disk"
mkdir -p "$tmp/gocache/go-build/00"
echo cached >"$tmp/gocache/go-build/00/entry"
nothing_started() { # <what the disk was>
  local log
  for log in cli yarn golint operator docker analytics; do
    [ ! -e "$tmp/$log.log" ] || fail "$1: a suite started: $(cat "$tmp/$log.log")"
  done
  [ "$(cat "$tmp/gc-ran" 2>/dev/null)" = "--apply --gocache-only" ] || fail "$1: the gate did not clean up the build cache alone, once: $(cat "$tmp/gc-ran" 2>/dev/null)"
  [ "$(cat "$tmp/gocache/go-build/00/entry")" = cached ] || fail "$1: the gate touched the build cache"
  grep -qxF '  bash scripts/local-cache-gc.sh --apply' "$tmp/err" || fail "$1: the cleanup command was not named: $(cat "$tmp/err")"
}
disk_gate() { # [base]
  rm -f "$tmp/"{cli,yarn,golint,operator,docker,analytics}.log "$tmp/gc-ran"
  cli_gate "${1:-$disk_base}"
}
df_row 13212058 | df_says
rc=0
disk_gate || rc=$?
[ "$rc" = 1 ] || fail "a gate on a nearly full disk exited $rc: $(cat "$tmp/err")"
nothing_started "12.6 GiB free"
[ "$(grep -c 'GiB free on /, which holds' "$tmp/err")" = 1 ] || fail "the space left was not printed once: $(cat "$tmp/err")"
grep -q '12\.6 GiB free on /, ' "$tmp/err" || fail "the space left was misread: $(cat "$tmp/err")"
[ "$(uniq -c "$tmp/df.log" | sed 's/^ *//')" = "2 -Pk $tmp/tree $tmp/gocache/go-build" ] || fail "df was asked about another disk, or not once before and once after the cleanup: $(cat "$tmp/df.log")"
grep -qx 'state=failed' "$BEX_SHIP_GATES_STATUS_FILE" || fail "a stop for space was not recorded as a failed run"
[ ! -e "$tmp/tree.lock" ] || fail "a stop for space kept the worktree's lock"
# The worktree and the build cache may be on two disks: the fuller one counts.
{ df_row 499450612; df_row 1048576 /cache; } | df_says
if disk_gate; then fail "a full build-cache disk passed behind a roomy one"; fi
nothing_started "a full second disk"
grep -q '1\.0 GiB free on /cache, ' "$tmp/err" || fail "the full disk was not the one named: $(cat "$tmp/err")"
# macOS pads its columns and has spaces in a source and a mount point.
cat >"$tmp/df.out" <<'DF'
Filesystem     1024-blocks      Used Available Capacity  Mounted on
/dev/disk3s5     971350180 960864420  10485760    99%    /System/Volumes/Data
map auto_home     97135018  60000000  37135018    62%    /Volumes/My Disk 2
DF
if disk_gate; then fail "macOS's df was misread"; fi
nothing_started "10 GiB free on macOS"
grep -q '10\.0 GiB free on /System/Volumes/Data, ' "$tmp/err" || fail "macOS's df was misread: $(cat "$tmp/err")"
# A push that starts no suite is not asked: one with no suite's input here,
# and below, one whose suites all reuse a pass.
df_row 0 | df_says
git -C "$repo" checkout -q -b disk-docs "$disk_base"
echo "a note" >>"$repo/docs/disk.md"
commit "a note"
disk_gate || fail "a full disk held up a push that runs no suite: $(cat "$tmp/err")"
[ ! -e "$tmp/df.log" ] || fail "a push that runs no suite asked for the free space"
git -C "$repo" checkout -q main
suites_ran() { # <what the disk was>
  local log
  for log in cli yarn golint operator; do
    [ -s "$tmp/$log.log" ] || fail "$1 ran no $log suite: $(cat "$tmp/err")"
  done
}
df_row $((20 * 1024 * 1024 - 1)) | df_says
if disk_gate; then fail "a disk 1 KiB under the limit passed"; fi
# A cleanup that frees enough lets the suites run, also one that ended badly.
for outcome in works fails; do
  [ "$outcome" = works ] || touch "$tmp/gc-fails"
  df_row 499450612 | df_says
  mv "$tmp/df.out" "$tmp/df.after"
  df_row 0 | df_says
  disk_gate || fail "a cleanup that $outcome and made room did not let the suites run: $(cat "$tmp/err")"
  suites_ran "a disk with room again"
done
grep -q 'warning: the Go build cache cleanup failed' "$tmp/err" || fail "a failed cleanup was silent: $(cat "$tmp/err")"
rm "$tmp/gc-fails"
# With room for the suites but under 200 GiB, they run at once and the cleanup
# runs beside them, at most once an hour over every clone.
gc_log="$BEX_SHIP_GATES_STATUS_DIR/gocache-gc.log"
cleaned() { # waits for the background cleanup, which the gate does not
  local _
  for _ in $(seq 100); do
    [ ! -s "$tmp/gc-ran" ] || break
    sleep 0.1
  done
  [ "$(cat "$tmp/gc-ran" 2>/dev/null)" = "--apply --gocache-only" ]
}
rm -f "$gc_log"
df_row $((20 * 1024 * 1024)) | df_says
disk_gate || fail "a disk at the limit failed the gate: $(cat "$tmp/err")"
suites_ran "a disk at the limit"
cleaned || fail "a disk under 200 GiB did not clean up the build cache alone, once"
grep -q '20\.0 GiB free on the Go build cache.s disk; removing' "$tmp/err" || fail "the background cleanup was silent: $(cat "$tmp/err")"
disk_gate || fail "a second gate failed: $(cat "$tmp/err")"
if grep -q removing "$tmp/err"; then fail "a second gate within the hour cleaned up again"; fi
python3 -c 'import os, sys, time; t = time.time() - 3700; os.utime(sys.argv[1], (t, t))' "$gc_log"
df_row $((200 * 1024 * 1024 - 1)) | df_says
disk_gate || fail "a gate an hour later failed: $(cat "$tmp/err")"
cleaned || fail "a gate an hour later did not clean up"
# Another disk's space, a limit of 0 and 200 GiB leave the cache alone.
quiet() { # <what the disk was>
  suites_ran "$1"
  if grep -qiE 'GiB|free space|local-cache-gc|removing' "$tmp/err"; then fail "$1 was mentioned: $(cat "$tmp/err")"; fi
}
rm -f "$gc_log"
{ df_row $((30 * 1024 * 1024)); df_row 499450612 /cache; } | df_says
disk_gate || fail "a small worktree disk failed the gate: $(cat "$tmp/err")"
quiet "a roomy cache disk beside a small one"
df_row $((30 * 1024 * 1024)) | df_says
BEX_SHIP_GATES_GOCACHE_GC_GIB=0 disk_gate || fail "a gate told never to clean up failed: $(cat "$tmp/err")"
quiet "a disk that may not be cleaned"
df_row $((200 * 1024 * 1024)) | df_says
disk_gate || fail "a disk with 200 GiB failed the gate: $(cat "$tmp/err")"
suites_ran "a disk with room"
if grep -qiE 'GiB|free space|local-cache-gc' "$tmp/err"; then fail "a disk with room was mentioned: $(cat "$tmp/err")"; fi
# A build cache not made yet is asked about through its nearest parent.
rm -r "$tmp/gocache"
df_row 499450612 | df_says
disk_gate || fail "a machine without a build cache failed the gate: $(cat "$tmp/err")"
[ "$(cat "$tmp/df.log")" = "-Pk $tmp/tree $tmp" ] || fail "a missing build cache was not looked up by its parent: $(cat "$tmp/df.log")"
# A clean rebase of a push that passed, on a disk that filled up since.
df_row 0 | df_says
git -C "$repo" checkout -q -b disk-rebased disk-docs
git -C "$repo" -c user.name=t -c user.email=t@t -c core.hooksPath=/dev/null cherry-pick "$disk_base..main" >/dev/null
disk_gate disk-docs || fail "a full disk held up a push whose suites had passed: $(cat "$tmp/err")"
[ ! -e "$tmp/df.log" ] || fail "a push that reuses its pass asked for the free space"
git -C "$repo" checkout -q main
# Free space that cannot be read, by a df that fails or prints something else,
# warns and stops nothing.
for unreadable in missing garbled; do
  rm -f "$tmp/df.out"
  [ "$unreadable" = missing ] || echo "tmpfs - - - - /" >"$tmp/df.out"
  disk_gate || fail "a $unreadable df answer failed the gate: $(cat "$tmp/err")"
  grep -q "warning: could not read the free space" "$tmp/err" || fail "a $unreadable df answer was silent: $(cat "$tmp/err")"
  [ -s "$tmp/cli.log" ] || fail "a $unreadable df answer ran no suite"
done
df_row 499450612 | df_says

# The dependency bootstrap must reject low space on Docker's PGDATA mount
# before starting any of the test services, self-heal via safe gc once when
# space is below 6,144 MiB, and print actionable local-cache-gc.sh hints if
# still below the 6,144 MiB floor (w36/m1123).
mkdir "$tmp/diskstub"
cat >"$tmp/diskstub/docker" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/disk.log"
$pull_stub
case "\$1" in
  run)
    case "\$*" in
      *"--entrypoint df"*)
        count=\$(cat "$tmp/df.count" 2>/dev/null || echo 0)
        count=\$((count + 1))
        echo "\$count" >"$tmp/df.count"
        if [ -e "$tmp/disk-heals" ] && [ "\$count" -ge 2 ]; then
          printf '%s\n' 'Filesystem 1024-blocks Used Available Capacity Mounted on' 'data 16777216 4194304 8388608 50% /var/lib/postgresql/data'
        else
          printf '%s\n' 'Filesystem 1024-blocks Used Available Capacity Mounted on' 'data 4096 3072 1024 75% /var/lib/postgresql/data'
        fi
        ;;
      *)
        echo "started"
        ;;
    esac
    ;;
  ps)
    if [ -e "$tmp/disk-heals" ]; then
      printf 'exited-pg\n'
    fi
    ;;
  inspect)
    # running(): every service is up.
    [ "\$2" != -f ] || { echo true; exit 0; }
    printf '[{"Id":"exited-pg","Name":"/bex-test-dead0001-postgres","Created":"2026-12-10T00:00:00Z","State":{"Status":"exited"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"%s","bex.test-owner-pid":"99999999"}}}]\n' "$root"
    ;;
  rm)
    exit 0
    ;;
  exec)
    exit 0
    ;;
  port)
    echo "127.0.0.1:54321"
    ;;
esac
STUB
cat >"$tmp/diskstub/curl" <<'STUB'
#!/bin/sh
case "$*" in
  *"/stores"*) printf '{"id":"store-1"}\n' ;;
  *) printf '{"ok":true}\n' ;;
esac
STUB
cat >"$tmp/diskstub/promtool" <<'STUB'
#!/bin/sh
exit 0
STUB
# go build makes a testdb that logs what it was asked to do.
cat >"$tmp/diskstub/go" <<STUB
#!/bin/sh
echo "go \$* in \$PWD GOWORK=\$GOWORK" >>"$tmp/disk.log"
[ "\$1" = build ] && [ "\$2" = -o ] || exit 1
printf '#!/bin/sh\necho "testdb \$*" "\$BEX_TEST_DB_URI" >>"$tmp/disk.log"\n' >"\$3"
chmod +x "\$3"
STUB
chmod +x "$tmp/diskstub/docker" "$tmp/diskstub/curl" "$tmp/diskstub/promtool" "$tmp/diskstub/go"
if PATH="$tmp/diskstub:$PATH" bash "$root/scripts/backend-test-deps.sh" up --check-space 2>"$tmp/disk.err"; then
  fail "the backend dependencies started without enough Docker storage"
fi
grep -q 'Docker PGDATA has 1 MiB free, needs 6144 MiB' "$tmp/disk.err" || fail "low disk error is missing: $(cat "$tmp/disk.err")"
grep -q 'bash scripts/local-cache-gc.sh' "$tmp/disk.err" || fail "local-cache-gc.sh hint is missing: $(cat "$tmp/disk.err")"
grep -q 'go env GOCACHE' "$tmp/disk.err" || fail "GOCACHE hint is missing: $(cat "$tmp/disk.err")"
grep -q 'docker system df' "$tmp/disk.err" || fail "docker system df hint is missing: $(cat "$tmp/disk.err")"
[ "$(grep -c -- '--entrypoint df' "$tmp/disk.log")" -eq 2 ] || fail "check_postgres_disk must probe df before and once after gc: $(cat "$tmp/disk.log")"
[ "$(grep -c -- '^ps -a --filter label=bex\.test-deps=1' "$tmp/disk.log")" -eq 1 ] || fail "check_postgres_disk did not trigger gc once: $(cat "$tmp/disk.log")"
grep -q '^run -d ' "$tmp/disk.log" && fail "Docker started a test service despite low PGDATA disk: $(cat "$tmp/disk.log")"

# When gc reclaims enough space, the single re-probe succeeds and every
# container started by backend-test-deps.sh carries the required labels.
rm -f "$tmp/disk.log" "$tmp/df.count"
touch "$tmp/disk-heals"
mkdir -p "$tmp/diskhome/tmp"
deps_disk() { HOME="$tmp/diskhome" TMPDIR="$tmp/diskhome/tmp" PATH="$tmp/diskstub:$PATH" bash "$root/scripts/backend-test-deps.sh" "$@"; }
BEX_TEST_OWNER_PID=42424 deps_disk up --check-space 2>"$tmp/disk-heal.err" \
  || fail "check_postgres_disk did not recover after gc freed space: $(cat "$tmp/disk-heal.err")"
grep -q 'rm -f -v bex-test-dead0001-postgres' "$tmp/disk.log" || fail "low-disk gc did not reap the dead container: $(cat "$tmp/disk.log")"
[ "$(grep -c -- '^run -d ' "$tmp/disk.log")" -eq 5 ] || fail "expected 5 service containers started: $(cat "$tmp/disk.log")"
for svc in postgres openbao openfga loki prometheus; do
  grep -qE "^run -d --name bex-test-[0-9a-f]+-${svc} --label bex\.test-deps=1 --label bex\.test-root=${root} --label bex\.test-owner-pid=42424 " "$tmp/disk.log" \
    || fail "$svc container is missing required bex.test-* labels: $(cat "$tmp/disk.log")"
done
# up builds testdb and the migrated template on the server's postgres
# database, and env hands testdb to go test -exec (w22/m1209).
grep -qE "^go build -o $tmp/diskhome/tmp/bex-test-[0-9a-f]+/bin/testdb ./internal/testenv/cmd/testdb in $root/lego/backend GOWORK=off\$" "$tmp/disk.log" \
  || fail "up did not build testdb from lego/backend: $(cat "$tmp/disk.log")"
grep -qxF "testdb --template postgres://postgres:pw@127.0.0.1:54321/postgres?sslmode=disable" "$tmp/disk.log" \
  || fail "up did not build the template: $(cat "$tmp/disk.log")"
deps_disk env >"$tmp/disk-env" 2>&1 || fail "env failed after up: $(cat "$tmp/disk-env")"
grep -qE "^export BEX_TEST_DB_EXEC='$tmp/diskhome/tmp/bex-test-[0-9a-f]+/bin/testdb'\$" "$tmp/disk-env" \
  || fail "env does not hand testdb to go test: $(cat "$tmp/disk-env")"
# Postgres is pulled before the disk check, which runs in it, and the other
# images before their containers start.
deps_run() { PATH="$tmp/nosleep:$PATH" deps_disk up --check-space 2>"$tmp/err"; }
echo 1 >"$tmp/df.count"
pull_cases deps_run "$tmp/disk.log" 'postgres:17@sha256:[0-9a-f]{64}'
rm -f "$tmp/disk-heals"

# backend-test-deps.sh gc safety (w36/m1123): removes exited, missing-root, and
# >24h dead-lock/dead-owner labeled stacks + their shim dirs; never touches a
# live sibling checkout, a live owner pid, a <24h manual stack, or unlabeled /
# CAPD containers; --dry-run mutates nothing.
mkdir -p "$tmp/gcstub" "$tmp/gcroots/exited" "$tmp/gcroots/stale.lock" "$tmp/gcroots/stale" \
  "$tmp/gcroots/live-lock.lock" "$tmp/gcroots/live-lock" "$tmp/gcroots/live-owner" "$tmp/gcroots/fresh" \
  "$tmp/gctmp/bex-test-aaaa1111/bin" "$tmp/gctmp/bex-test-bbbb2222/bin" "$tmp/gctmp/bex-test-cccc3333/bin" \
  "$tmp/gctmp/bex-test-dddd4444/bin" "$tmp/gctmp/bex-test-eeee5555/bin" "$tmp/gctmp/bex-test-ffff6666/bin"
echo "99999999" >"$tmp/gcroots/stale.lock/pid"
echo "$$" >"$tmp/gcroots/live-lock.lock/pid"
cat >"$tmp/gc-inspect.json" <<JSON
[
  {"Id":"c1","Name":"/bex-test-aaaa1111-postgres","Created":"2026-12-15T00:00:00.000000000Z","State":{"Status":"exited"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gcroots/exited","bex.test-owner-pid":"$$"}}},
  {"Id":"c2","Name":"/bex-test-bbbb2222-postgres","Created":"2026-12-15T00:00:00.000000000Z","State":{"Status":"running"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gcroots/deleted-throwaway","bex.test-owner-pid":"99999998"}}},
  {"Id":"c3","Name":"/bex-test-cccc3333-postgres","Created":"2026-12-13T00:00:00.000000000Z","State":{"Status":"running"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gcroots/stale","bex.test-owner-pid":"99999998"}}},
  {"Id":"c4","Name":"/bex-test-dddd4444-postgres","Created":"2026-12-13T00:00:00.000000000Z","State":{"Status":"running"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gcroots/live-lock","bex.test-owner-pid":"99999998"}}},
  {"Id":"c5","Name":"/bex-test-eeee5555-postgres","Created":"2026-12-13T00:00:00.000000000Z","State":{"Status":"running"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gcroots/live-owner","bex.test-owner-pid":"$$"}}},
  {"Id":"c6","Name":"/bex-test-ffff6666-postgres","Created":"2026-12-14T23:00:00.000000000Z","State":{"Status":"running"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gcroots/fresh","bex.test-owner-pid":"99999998"}}},
  {"Id":"c7","Name":"/bex-control-plane","Created":"2026-12-01T00:00:00.000000000Z","State":{"Status":"exited"},"Config":{"Labels":{"io.x-k8s.kind.cluster":"bex"}}},
  {"Id":"c8","Name":"/bex-test-99999999-postgres","Created":"2026-12-01T00:00:00.000000000Z","State":{"Status":"exited"},"Config":{"Labels":{}}}
]
JSON
cat >"$tmp/gcstub/docker" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/gc-docker.log"
case "\$1" in
  ps) printf 'c1\nc2\nc3\nc4\nc5\nc6\nc7\nc8\n' ;;
  inspect) cat "$tmp/gc-inspect.json" ;;
  rm) exit 0 ;;
esac
STUB
chmod +x "$tmp/gcstub/docker"
# 2026-12-15T01:00:00Z = 1797296400
gc_now=1797296400
# On macOS the script moves a TMPDIR outside $HOME to under it, where the
# Docker VM can mount it, and macOS's mktemp -d puts $tmp in /var/folders: a
# HOME of the test's own keeps $tmp/gctmp the directory gc cleans, on Linux
# and macOS alike, and leaves the real home alone.
gc_deps() { HOME="$tmp" TMPDIR="$tmp/gctmp" BEX_TEST_GC_NOW="$gc_now" PATH="$tmp/gcstub:$PATH" bash "$root/scripts/backend-test-deps.sh" gc "$@"; }
gc_dry=$(gc_deps --dry-run) \
  || fail "backend-test-deps gc --dry-run failed"
grep -q 'would remove 3 container(s) (3 kept)' <<<"$gc_dry" || fail "gc --dry-run summary unexpected: $gc_dry"
grep -q '^rm ' "$tmp/gc-docker.log" && fail "gc --dry-run must not call docker rm: $(cat "$tmp/gc-docker.log")"
grep -q '^ps -a --filter label=bex\.test-deps=1' "$tmp/gc-docker.log" || fail "gc did not filter on label=bex.test-deps=1: $(cat "$tmp/gc-docker.log")"
[ -d "$tmp/gctmp/bex-test-aaaa1111" ] || fail "gc --dry-run removed shim dir"

rm -f "$tmp/gc-docker.log"
gc_out=$(gc_deps) \
  || fail "backend-test-deps gc failed"
grep -q 'removed 3 container(s) (3 kept)' <<<"$gc_out" || fail "gc summary unexpected: $gc_out"
rm_line=$(grep '^rm -f -v ' "$tmp/gc-docker.log" || true)
for want in bex-test-aaaa1111-postgres bex-test-bbbb2222-postgres bex-test-cccc3333-postgres; do
  grep -q "$want" <<<"$rm_line" || fail "gc did not remove $want: $rm_line"
done
for keep in bex-test-dddd4444-postgres bex-test-eeee5555-postgres bex-test-ffff6666-postgres bex-control-plane bex-test-99999999-postgres; do
  grep -q "$keep" <<<"$rm_line" && fail "gc must never touch $keep: $rm_line"
done
for gone_shim in bex-test-aaaa1111 bex-test-bbbb2222 bex-test-cccc3333; do
  [ ! -e "$tmp/gctmp/$gone_shim" ] || fail "gc did not clean shim dir $gone_shim"
done
for kept_shim in bex-test-dddd4444 bex-test-eeee5555 bex-test-ffff6666; do
  [ -d "$tmp/gctmp/$kept_shim" ] || fail "gc removed active/kept shim dir $kept_shim"
done

# Backend deps teardown in ship-gates.sh (w36/m1123): always tears down on
# failure, signal, and lock-contention throwaway worktrees (before $throwaway
# is deleted), and honors BEX_TEST_KEEP_DEPS_ON_FAIL=1 only on reusable trees.
mkdir -p "$repo/lego/backend/internal/teardown"
echo "v1" >"$repo/lego/backend/internal/teardown/a.txt"
commit "backend change for teardown tests"

# 1. Default failure on reusable tree tears down deps.
rm -f "$tmp/cli.log" "$tmp/deps-detail.log"
if CLI_FAIL='test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' cli_gate HEAD~1; then fail "failing backend test must block"; fi
grep -qxF "deps down" "$tmp/cli.log" || fail "failing backend test did not tear down backend-test-deps: $(cat "$tmp/cli.log")"

# 2. BEX_TEST_KEEP_DEPS_ON_FAIL=1 preserves deps on a reusable tree failure.
rm -f "$tmp/cli.log" "$tmp/deps-detail.log"
if BEX_TEST_KEEP_DEPS_ON_FAIL=1 CLI_FAIL='test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' cli_gate HEAD~1; then fail "failing backend test with KEEP_DEPS must block"; fi
grep -qxF "deps down" "$tmp/cli.log" && fail "BEX_TEST_KEEP_DEPS_ON_FAIL=1 tore down deps on reusable tree: $(cat "$tmp/cli.log")"
grep -q "keeping backend test deps up for inspection" "$tmp/err" || fail "missing KEEP_DEPS notice: $(cat "$tmp/err")"

# 3. BEX_TEST_KEEP_DEPS_ON_FAIL=1 still tears down on success.
rm -f "$tmp/cli.log" "$tmp/deps-detail.log"
BEX_TEST_KEEP_DEPS_ON_FAIL=1 cli_gate HEAD~1 || fail "passing backend test with KEEP_DEPS failed: $(cat "$tmp/err")"
grep -qxF "deps down" "$tmp/cli.log" || fail "passing backend test did not tear down deps: $(cat "$tmp/cli.log")"

# 4. Lock-contention throwaway worktree tears down unconditionally BEFORE
# $throwaway is deleted, even when BEX_TEST_KEEP_DEPS_ON_FAIL=1 is set.
mkdir -p "$tmp/tree.lock"
echo "$$" >"$tmp/tree.lock/pid"
rm -f "$tmp/cli.log" "$tmp/deps-detail.log"
if BEX_TEST_KEEP_DEPS_ON_FAIL=1 CLI_FAIL='test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' cli_gate HEAD~1; then
  rm -rf "$tmp/tree.lock"
  fail "failing throwaway backend test must block"
fi
rm -rf "$tmp/tree.lock"
down_detail=$(grep '^down ' "$tmp/deps-detail.log" || true)
[ -n "$down_detail" ] || fail "throwaway backend failure did not tear down deps: $(cat "$tmp/deps-detail.log" 2>/dev/null)"
grep -q 'exists=1' <<<"$down_detail" || fail "throwaway down did not run before worktree deletion: $down_detail"
throwaway_root=$(sed -n 's/^down root=\([^ ]*\) .*/\1/p' <<<"$down_detail")
[ -n "$throwaway_root" ] && [ "$throwaway_root" != "$tmp/tree" ] || fail "expected throwaway worktree root, got: $down_detail"
[ ! -e "$throwaway_root" ] || fail "throwaway worktree was not deleted after down: $throwaway_root"

# 5. Integration packages run four at a time only on databases of their own:
# deps that name no testdb fail the gate before any of them shares one
# database (w22/m1209).
touch "$tmp/deps-no-exec"
rm -f "$tmp/cli.log" "$tmp/deps-detail.log"
if cli_gate HEAD~1; then fail "the backend suite ran without testdb: $(cat "$tmp/err") $(cat "$tmp/cli.log")"; fi
rm -f "$tmp/deps-no-exec"
grep -q "printed no BEX_TEST_DB_EXEC" "$tmp/err" || fail "missing testdb error: $(cat "$tmp/err")"
grep -q "go test -count=1 -p" "$tmp/cli.log" && fail "integration packages ran without testdb: $(cat "$tmp/cli.log")"
grep -qxF "deps down" "$tmp/cli.log" || fail "a gate without testdb did not tear down deps: $(cat "$tmp/cli.log")"

# 5. SIGTERM during backend suite tears down deps and releases the lock.
rm -f "$tmp/cli.log" "$tmp/deps-detail.log" "$tmp/backend-blocked"
touch "$tmp/backend-blocks"
(BEX_TEST_KEEP_DEPS_ON_FAIL=1 cli_gate HEAD~1) &
sig_wrapper_pid=$!
# Up to a minute: the gate's whole start comes first, and a shared host at load
# 130 once took longer than the 5 seconds this allowed.
for _ in $(seq 1 1200); do
  [ -e "$tmp/backend-blocked" ] && break
  /bin/sleep 0.05
done
[ -e "$tmp/backend-blocked" ] || {
  kill -TERM "$sig_wrapper_pid" 2>/dev/null || true
  wait "$sig_wrapper_pid" 2>/dev/null || true
  rm -f "$tmp/backend-blocks"
  fail "backend suite did not reach blocking go test for SIGTERM test"
}
real_gate_pid=$(cat "$tmp/tree.lock/pid" 2>/dev/null || true)
[ -n "$real_gate_pid" ] || fail "ship-gates.sh did not record its pid in tree.lock/pid"
grep -q "owner=${real_gate_pid}$" "$tmp/deps-detail.log" || fail "ship-gates.sh did not pass BEX_TEST_OWNER_PID=$real_gate_pid to backend-test-deps.sh: $(cat "$tmp/deps-detail.log")"
kill -TERM "$real_gate_pid" 2>/dev/null || true
sig_rc=0
wait "$sig_wrapper_pid" || sig_rc=$?
rm -f "$tmp/backend-blocks" "$tmp/backend-blocked"
[ "$sig_rc" -ne 0 ] || fail "SIGTERM gate run unexpectedly succeeded"
grep -qxF "deps down" "$tmp/cli.log" || fail "SIGTERM did not tear down backend-test-deps: $(cat "$tmp/cli.log")"
[ ! -e "$tmp/tree.lock" ] || fail "SIGTERM left the worktree lock behind"

# Local Node/Go toolchain auto-detection (w36/001): when npx, yarn, or go is
# absent from PATH, ship-gates.sh appends the newest valid
# ~/.local/toolchains/node-*/bin, ~/.local/toolchains/bin, and
# ~/.local/toolchains/go/bin without shadowing explicit binaries earlier on PATH.
no_node_path=$(python3 -B - "$tmp/nonode-bin" <<'PY'
import os, sys

mirror = sys.argv[1]
out = []
idx = 0
for d in os.environ.get("PATH", "").split(":"):
    if not d or not os.path.isdir(d):
        continue
    if any(os.path.exists(os.path.join(d, t)) for t in ("npx", "yarn", "go")):
        sub = os.path.join(mirror, str(idx))
        idx += 1
        os.makedirs(sub, exist_ok=True)
        for name in os.listdir(d):
            if name in ("npx", "yarn", "go"):
                continue
            try:
                os.symlink(os.path.join(d, name), os.path.join(sub, name))
            except OSError:
                pass
        out.append(sub)
    else:
        out.append(d)
print(":".join(out))
PY
)
if PATH="$no_node_path" command -v npx >/dev/null 2>&1 || PATH="$no_node_path" command -v yarn >/dev/null 2>&1 || PATH="$no_node_path" command -v go >/dev/null 2>&1; then
  fail "test setup failed to strip npx/yarn/go from PATH"
fi
mkdir -p "$tmp/tc-gh" "$tmp/explicit-npx" \
  "$tmp/tc-home/.local/toolchains/node-v20.9.0/bin" \
  "$tmp/tc-home/.local/toolchains/node-v22.0.0/bin" \
  "$tmp/tc-home/.local/toolchains/node-v23.0.0/bin" \
  "$tmp/tc-home/.local/toolchains/go/bin" \
  "$tmp/tc-home/.local/toolchains/bin"
cp "$tmp/gh" "$tmp/tc-gh/gh"
printf '#!/bin/sh\necho "node-v20.9.0 $*" >>"%s"\nexit 0\n' "$tmp/npx-resolve.log" >"$tmp/tc-home/.local/toolchains/node-v20.9.0/bin/npx"
printf '#!/bin/sh\necho "node-v22.0.0 $*" >>"%s"\nexit 0\n' "$tmp/npx-resolve.log" >"$tmp/tc-home/.local/toolchains/node-v22.0.0/bin/npx"
printf '#!/bin/sh\necho "shared-bin-yarn $*" >>"%s"\nexit 0\n' "$tmp/yarn-resolve.log" >"$tmp/tc-home/.local/toolchains/bin/yarn"
printf '#!/bin/sh\necho "toolchain-go $*" >>"%s"\n[ "$*" != "env GOROOT" ] || echo "%s"\n' "$tmp/go-resolve.log" "$tmp/goroot" >"$tmp/tc-home/.local/toolchains/go/bin/go"
printf '#!/bin/sh\necho "explicit-npx $*" >>"%s"\nexit 0\n' "$tmp/npx-resolve.log" >"$tmp/explicit-npx/npx"
chmod +x \
  "$tmp/tc-home/.local/toolchains/node-v20.9.0/bin/npx" \
  "$tmp/tc-home/.local/toolchains/node-v22.0.0/bin/npx" \
  "$tmp/tc-home/.local/toolchains/bin/yarn" \
  "$tmp/tc-home/.local/toolchains/go/bin/go" \
  "$tmp/explicit-npx/npx"

tc_gate() {
  (cd "$repo" && HOME="$tmp/tc-home" BEX_SHIP_GATES_TREE="$tmp/tree" BEX_GITLEAKS_BIN="$tmp/gitleaks" PATH="$1" bash scripts/ship-gates.sh "$2") 2>"$tmp/err"
}

printf '# Toolchain\n' >"$repo/docs/toolchain.md"
commit "docs for toolchain auto-detect"
rm -f "$tmp/npx-resolve.log"
tc_gate "$tmp/tc-gh:$no_node_path" HEAD~1 || fail "ship-gates did not resolve npx from ~/.local/toolchains/node-v22.0.0/bin: $(cat "$tmp/err")"
grep -q '^node-v22\.0\.0 ' "$tmp/npx-resolve.log" || fail "expected node-v22.0.0 npx to run: $(cat "$tmp/npx-resolve.log" 2>/dev/null)"

# Natural version ordering picks v22.10.0 over v22.9.0 (lexical order would reverse them).
mkdir -p "$tmp/tc-home/.local/toolchains/node-v22.9.0/bin" "$tmp/tc-home/.local/toolchains/node-v22.10.0/bin"
printf '#!/bin/sh\necho "node-v22.9.0 $*" >>"%s"\nexit 0\n' "$tmp/npx-resolve.log" >"$tmp/tc-home/.local/toolchains/node-v22.9.0/bin/npx"
printf '#!/bin/sh\necho "node-v22.10.0 $*" >>"%s"\nexit 0\n' "$tmp/npx-resolve.log" >"$tmp/tc-home/.local/toolchains/node-v22.10.0/bin/npx"
chmod +x "$tmp/tc-home/.local/toolchains/node-v22.9.0/bin/npx" "$tmp/tc-home/.local/toolchains/node-v22.10.0/bin/npx"
rm -f "$tmp/npx-resolve.log"
tc_gate "$tmp/tc-gh:$no_node_path" HEAD~1 || fail "ship-gates failed with multiple node toolchains: $(cat "$tmp/err")"
grep -q '^node-v22\.10\.0 ' "$tmp/npx-resolve.log" || fail "expected newest version node-v22.10.0 to win: $(cat "$tmp/npx-resolve.log" 2>/dev/null)"

# Explicit npx earlier on PATH still wins even while yarn is absent from PATH.
rm -f "$tmp/npx-resolve.log"
tc_gate "$tmp/explicit-npx:$tmp/tc-gh:$no_node_path" HEAD~1 || fail "explicit PATH npx failed: $(cat "$tmp/err")"
grep -q '^explicit-npx ' "$tmp/npx-resolve.log" || fail "explicit PATH npx did not win over ~/.local/toolchains: $(cat "$tmp/npx-resolve.log" 2>/dev/null)"

# Dashboard gate resolves yarn from ~/.local/toolchains/bin when absent from PATH.
echo 'export const tc = 1' >"$repo/dashboard/tc.ts"
commit "dashboard for toolchain auto-detect"
rm -f "$tmp/yarn-resolve.log"
tc_gate "$tmp/tc-gh:$no_node_path" HEAD~1 || fail "ship-gates did not resolve yarn from ~/.local/toolchains/bin: $(cat "$tmp/err")"
for want in "shared-bin-yarn install --immutable" "shared-bin-yarn lint" "shared-bin-yarn test"; do
  grep -qxF "$want" "$tmp/yarn-resolve.log" || fail "expected '$want' from ~/.local/toolchains/bin/yarn: $(cat "$tmp/yarn-resolve.log" 2>/dev/null)"
done

# Go format check resolves go from ~/.local/toolchains/go/bin when absent from PATH.
printf '// Licensed under the Apache License, Version 2.0.\n\npackage tc\n' >"$repo/lego/tc.go"
commit "go file for toolchain auto-detect"
rm -f "$tmp/go-resolve.log"
tc_gate "$tmp/tc-gh:$no_node_path" HEAD~1 || fail "ship-gates did not resolve go from ~/.local/toolchains/go/bin: $(cat "$tmp/err")"
grep -qxF "toolchain-go env GOROOT" "$tmp/go-resolve.log" || fail "expected go from ~/.local/toolchains/go/bin: $(cat "$tmp/go-resolve.log" 2>/dev/null)"

# --detach, --status (w2/133) and --wait (w36/044): the run's state and exit
# status come from a status file, never from a pipeline.
sg() { PATH="$tmp:$PATH" bash "$root/scripts/ship-gates.sh" "$@" >"$tmp/out" 2>"$tmp/err"; }
status_is() { # <want exit> <want state>
  local rc=0
  sg --status || rc=$?
  [ "$rc" = "$1" ] || fail "--status exited $rc, want $1: $(cat "$tmp/out" "$tmp/err")"
  grep -qx "state=$2" "$tmp/out" || fail "--status: want state=$2: $(cat "$tmp/out")"
}
wait_is() { # <seconds> <want exit> <want state>: --wait answers as --status does
  local rc=0
  sg --wait "$1" || rc=$?
  [ "$rc" = "$2" ] || fail "--wait $1 exited $rc, want $2: $(cat "$tmp/out" "$tmp/err")"
  grep -q "^state=$3" "$tmp/out" || fail "--wait $1: want state=$3: $(cat "$tmp/out")"
  cp "$tmp/out" "$tmp/waited"
  sg --status || true
  cmp -s "$tmp/out" "$tmp/waited" || fail "--wait $1 and --status print different things: $(cat "$tmp/waited" "$tmp/out")"
}
rm -f "$BEX_SHIP_GATES_STATUS_FILE" # earlier foreground runs recorded theirs
rc=0
sg --status || rc=$?
[ "$rc" = 3 ] || fail "--status with no run recorded: want exit 3, got $rc"
sg --status HEAD && fail "--status with a base ref must be a usage error"
sg --detach && fail "--detach without a base ref must be a usage error"
wait_is 60 3 none
for bad in "--wait" "--wait soon" "--wait -5" "--wait 5 HEAD" "--detach --wait 5 HEAD"; do
  rc=0
  # shellcheck disable=SC2086 # one argument per word
  sg $bad || rc=$?
  [ "$rc" = 2 ] && grep -q '^usage:' "$tmp/err" && [ ! -s "$tmp/out" ] \
    || fail "$bad must be a usage error with no state on stdout, got exit $rc: $(cat "$tmp/out" "$tmp/err")"
done

# running: a gh that takes several seconds holds the run open.
stub "[$(r success completed 10)]"
gh_stub <<STUB
# The status writer ignores hangups. The commands it starts must not inherit
# that disposition (internal/sandbox's exec tests inspect shell traps).
python3 -B -c 'import signal
if signal.getsignal(signal.SIGHUP) == signal.SIG_IGN:
    open("$tmp/ignored-hup", "w").close()'
sleep 8
exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
STUB
# As on macOS, whose bash 3.2 has no BASHPID: the detached run died on it before
# it recorded anything.
echo 'unset BASHPID' >"$tmp/no-bashpid"
BASH_ENV="$tmp/no-bashpid" sg --detach HEAD || fail "--detach failed: $(cat "$tmp/out" "$tmp/err")"
grep -qx "state=running" "$tmp/out" || fail "--detach must print state=running: $(cat "$tmp/out")"
grep -q "warning: HEAD has no commit that HEAD lacks" "$tmp/err" || fail "--detach did not say at once that there is nothing to test: $(cat "$tmp/err")"
head_sha=$(git -C "$root" rev-parse HEAD)
tree_sha=$(git -C "$root" rev-parse 'HEAD^{tree}')
grep -qx "head=$head_sha" "$tmp/out" && grep -qx "tree=$tree_sha" "$tmp/out" || fail "status lacks head/tree: $(cat "$tmp/out")"
grep -qx "log=$tmp/detach/gates.log" "$tmp/out" || fail "status lacks the log path: $(cat "$tmp/out")"
status_is 2 running
wait_is 0 2 running
wait_is 1 2 running
rc=0
sg --detach HEAD || rc=$?
[ "$rc" = 3 ] || fail "a second --detach while running: want exit 3, got $rc"
# The detached gate survives a hangup without changing what the tests see.
kill -HUP "$(sed -n 's/^pid=//p' "$BEX_SHIP_GATES_STATUS_FILE")"
wait_is 120 0 passed # it returns when the run ends, not after the two minutes
[ "$(($(date +%s) - $(sed -n 's/^finished=//p' "$tmp/waited")))" -lt 60 ] || fail "--wait slept on after the run had ended"
[ ! -f "$tmp/ignored-hup" ] || fail "detached commands inherited ignored SIGHUP"
status_is 0 passed
grep -qx "exit=0" "$tmp/out" || fail "passed status lacks exit=0: $(cat "$tmp/out")"
# passed for another tree is stale, not a pass.
sed -i.bak "s/^tree=.*/tree=0000000000000000000000000000000000000000/" "$BEX_SHIP_GATES_STATUS_FILE"
status_is 1 passed
grep -q "^stale:" "$tmp/out" || fail "a stale pass must say so: $(cat "$tmp/out")"
wait_is 60 1 passed
# failed: a base ref that does not exist fails the gate; the exit status is kept.
stub "[$(r success completed 10)]"
sg --detach no-such-ref || fail "--detach itself must succeed even when the gate fails: $(cat "$tmp/out" "$tmp/err")"
wait_is 120 1 failed
status_is 1 failed
grep -qx "exit=[1-9][0-9]*" "$tmp/out" || fail "failed status lacks the exit status: $(cat "$tmp/out")"
# a run killed before it could record its end is reported failed, exit 255.
sed -i.bak -e "s/^state=.*/state=running/" -e "s/^pid=.*/pid=999999/" "$BEX_SHIP_GATES_STATUS_FILE"
status_is 1 failed
grep -qx "exit=255" "$tmp/out" || fail "a dead run must report exit=255: $(cat "$tmp/out")"
sed -i.bak -e "s/^state=.*/state=running/" -e "s/^pid=.*/pid=999999/" "$BEX_SHIP_GATES_STATUS_FILE"
wait_is 60 1 failed
grep -qx "exit=255" "$tmp/out" || fail "--wait on a dead run must report exit=255: $(cat "$tmp/out")"
# --stop ends the gate itself, which runs in a session of its own, and what it
# started; so does a TERM to the recorded pid. The run is then a failure, and
# with none running --stop has nothing to do.
gh_stub <<STUB
exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
STUB
real_git=$(command -v git)
mkdir -p "$tmp/held"
cat >"$tmp/held/git" <<STUB
#!/bin/sh
case "\$*" in "worktree add"* | *"checkout -q --force"*) echo "\$PPID" >"$tmp/held.pid"; sleep 3 ;; esac
exec "$real_git" "\$@"
STUB
chmod +x "$tmp/held/git"
for how in stop term; do
  rm -f "$tmp/held.pid"
  PATH="$tmp/held:$PATH" sg --detach HEAD || fail "--detach failed: $(cat "$tmp/out" "$tmp/err")"
  # As long as the gate runs: on a starved CPU it took over 30 s to get there (w6/442).
  until [ -s "$tmp/held.pid" ]; do
    rc=0
    sg --status || rc=$?
    [ "$rc" = 2 ] || break
    sleep 0.1
  done
  gate_process=$(cat "$tmp/held.pid") || fail "the detached gate never reached its worktree: $(cat "$tmp/detach/gates.log")"
  if [ "$how" = term ]; then kill -TERM "$(sed -n 's/^pid=//p' "$BEX_SHIP_GATES_STATUS_FILE")"; else
    sg --stop || fail "--stop exited $?: $(cat "$tmp/out" "$tmp/err")"
    grep -qx "state=failed" "$tmp/out" || fail "--stop did not print the ended run: $(cat "$tmp/out")"
  fi
  wait_is 60 1 failed
  grep -qx "exit=143" "$tmp/out" || fail "$how: a stopped run must report exit=143: $(cat "$tmp/out")"
  if kill -0 "$gate_process" 2>/dev/null; then fail "$how: the gate outlived its status: $(ps -p "$gate_process" -o pid=,args=)"; fi
done
cp "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/stopped"
sg --stop || fail "--stop with nothing running exited $?: $(cat "$tmp/out" "$tmp/err")"
cmp -s "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/stopped" || fail "--stop with nothing running changed the verdict: $(cat "$BEX_SHIP_GATES_STATUS_FILE")"
sg --stop HEAD && fail "--stop with a base ref must be a usage error"
# a run that records its pass and ends between the two reads has passed: this
# sed records it when the pid is asked for.
real_sed=$(command -v sed)
mkdir -p "$tmp/late-pass"
cat >"$tmp/late-pass/sed" <<STUB
#!/bin/sh
case "\$*" in *'^pid='*) "$real_sed" -i.bak -e 's/^state=running/state=passed/' "$BEX_SHIP_GATES_STATUS_FILE" ;; esac
exec "$real_sed" "\$@"
STUB
chmod +x "$tmp/late-pass/sed"
for late in "--status" "--wait 60"; do
  sed -i.bak -e "s/^state=.*/state=running/" -e "s/^pid=.*/pid=999999/" -e "s/^tree=.*/tree=$tree_sha/" "$BEX_SHIP_GATES_STATUS_FILE"
  # shellcheck disable=SC2086 # one argument per word
  PATH="$tmp/late-pass:$PATH" bash "$root/scripts/ship-gates.sh" $late >"$tmp/out" 2>"$tmp/err" \
    || fail "$late called a pass recorded between its reads a failure: $(cat "$tmp/out" "$tmp/err")"
done
# a foreground run records its verdict too, for the pre-push hook (w2/134).
rm -f "$BEX_SHIP_GATES_STATUS_FILE"
stub "[$(r success completed 10)]"
bash "$root/scripts/ship-gates.sh" HEAD >/dev/null 2>&1 || fail "foreground gate against HEAD failed"
status_is 0 passed
grep -qx "base=HEAD" "$tmp/out" || fail "foreground status lacks base=: $(cat "$tmp/out")"
bash "$root/scripts/ship-gates.sh" no-such-ref >/dev/null 2>&1 && fail "a bad base ref passed"
status_is 1 failed

# In the middle of a rebase, merge or cherry-pick HEAD is not yet the change to
# push: a stopped rebase sits on the base, and a gate started there passed the
# base. Such a start is refused, detached or not, and leaves the recorded
# verdict alone, which --status and --wait still print. The checkout here is a
# linked worktree, whose .git is a file.
half="$tmp/half"
git -C "$repo" worktree add -q -b half "$half"
half_git() { git -C "$half" -c core.hooksPath=/dev/null -c commit.gpgsign=false "$@"; }
half_gate() { (cd "$half" && PATH="$tmp:$PATH" bash scripts/ship-gates.sh "$@") >"$tmp/out" 2>"$tmp/err"; }
for who in theirs mine; do
  half_git checkout -q -b "$who" half
  mkdir -p "$half/docs"
  echo "$who" >"$half/docs/half.txt"
  half_git add docs/half.txt
  half_git commit -qm "$who"
done
half_git format-patch -q -1 theirs -o "$tmp/half-patch"
cp "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/verdict"
start_refused() { # <operation in progress>
  local start rc
  for start in "--detach theirs" "theirs"; do
    rc=0
    # shellcheck disable=SC2086 # one argument per word
    half_gate $start || rc=$?
    [ "$rc" = 1 ] && [ ! -s "$tmp/out" ] && grep -q "git $1 is in progress in $half.*git $1 --continue.*git $1 --abort" "$tmp/err" \
      || fail "ship-gates $start during a $1 exited $rc: $(cat "$tmp/out" "$tmp/err")"
    cmp -s "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/verdict" || fail "ship-gates $start during a $1 changed the recorded verdict: $(cat "$BEX_SHIP_GATES_STATUS_FILE")"
  done
  for start in "--status" "--wait 60"; do
    rc=0
    # shellcheck disable=SC2086 # one argument per word
    half_gate $start || rc=$?
    [ "$rc" = 1 ] && cmp -s "$tmp/out" "$tmp/verdict" || fail "$start during a $1 exited $rc: $(cat "$tmp/out" "$tmp/err")"
  done
}
stops() { half_git "$@" >"$tmp/out" 2>&1 && fail "git $* met no conflict: $(cat "$tmp/out")"; return 0; }
for command in "rebase theirs" "rebase --apply theirs" "merge theirs" "cherry-pick theirs" "revert theirs" "am $tmp/half-patch/0001-theirs.patch"; do
  # shellcheck disable=SC2086 # one argument per word
  stops $command
  start_refused "${command%% *}"
  half_git "${command%% *}" --abort
done
# The first of two picks resolved with a plain commit: only the second is left.
stops cherry-pick theirs "$(git -C "$repo" rev-parse HEAD~1)"
half_git commit -qam "theirs, resolved"
start_refused cherry-pick
half_git cherry-pick --quit
half_git reset -q --hard HEAD~1
# Another checkout of the repository is not held up, and a run with nothing to
# push says so.
stops rebase theirs
cli_gate HEAD || fail "a rebase in another checkout stopped the gate: $(cat "$tmp/err")"
grep -q "warning: HEAD has no commit that HEAD lacks" "$tmp/err" || fail "a gate with nothing to push gave no warning: $(cat "$tmp/err")"
half_git rebase --abort
repo=$half cli_gate half || fail "the gate failed after the rebase had ended: $(cat "$tmp/err")"
if grep -q "HEAD has no commit" "$tmp/err"; then fail "a push with a commit was called empty: $(cat "$tmp/err")"; fi

echo "ship-gates.test: ok"
