# shellcheck shell=bash
# The throwaway repository scripts/ship-gates*.test.sh run ship-gates.sh in, and
# the stubs on its PATH. Sourced first by each of them, under set -euo pipefail:
# it sets $root (the checkout), $tmp (removed at exit) and $repo, defines gate,
# cli_gate and the helpers around them, and leaves $repo on a clean main.

# The throwaway repos below commit and rebase. A hosted runner has no git
# identity, and rebase_change's rebase (46f3c17265) failed there for want of
# one, so every git call here gets a fixed one, whatever the caller's config.
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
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
within() { # <seconds> <command...>
  local end=$((SECONDS + $1))
  shift
  until "$@"; do
    [ "$SECONDS" -lt "$end" ] || return 1
    /bin/sleep 0.05
  done
}
# Whether no heavy analysis of a gate here has the lock.
lock_free() {
  python3 -c 'import fcntl, sys; fcntl.flock(open(sys.argv[1]), fcntl.LOCK_EX | fcntl.LOCK_NB)' "$BEX_HEAVY_LOCK_FILE" 2>/dev/null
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
# One run: <conclusion> <status> <hour> [branch] [event]. The hour is its
# createdAt, the only thing that orders runs.
r() {
  printf '{"conclusion":"%s","status":"%s","headSha":"%02dabc123def4","headBranch":"%s","event":"%s","url":"https://example.test/runs/%d","createdAt":"2026-10-05T%02d:00:00Z"}' \
    "$1" "$2" "$3" "${4:-main}" "${5:-push}" "$3" "$3"
}

# The dashboard gate (w6/m159), in a throwaway repo with a stubbed yarn: a
# dashboard change runs lint and test from dashboard/, a failing check blocks,
# and a push without dashboard changes runs nothing.
repo="$tmp/repo"
mkdir -p "$repo/scripts" "$repo/dashboard" "$repo/docs" "$repo/.github/scripts" "$repo/.github/workflows" "$repo/lego/operator"
cp "$root/scripts/ship-gates.sh" "$root/scripts/backend_gate.py" "$root/scripts/operator_gate.py" "$root/scripts/dashboard_test_selection.py" "$root/scripts/dashboard_image_env.py" "$root/scripts/repo-artifact-guard.sh" "$root/scripts/ci_test_inputs.py" "$root/scripts/gitleaks.sh" "$root/scripts/manifest_flag_guard.py" "$root/scripts/manifest_secret_guard.py" "$root/scripts/migration_order_guard.py" "$root/scripts/pm-board-validate.py" "$root/scripts/pm_gates.py" "$root/scripts/pm_numbers.py" "$root/scripts/secret-argv-validate.sh" "$root/scripts/production-secrets.txt" "$root/scripts/workspace_id_guard.py" "$root/scripts/ci_fix_overlap.py" "$root/scripts/board_ref_guard.py" "$root/scripts/env-example-validate.sh" "$root/scripts/agent-context-budget.py" "$repo/scripts/"
cp "$root/scripts/docs-links-validate.sh" "$root/scripts/adr018-owners.py" "$root/scripts/render-ledger-owners.py" "$root/scripts/kind-kubeconfig-validate.sh" "$repo/scripts/"
cp "$root/scripts/go_lint_gate.py" "$root/scripts/heavy_lock.py" "$root/scripts/envtest_procs.py" "$repo/scripts/"
# The gate sources its ~/.local/toolchains lookup, docker isolation and image pulls from scripts/lib/.
mkdir -p "$repo/scripts/lib"
cp "$root/scripts/lib/toolchains-path.sh" "$root/scripts/lib/helm-isolated.sh" "$root/scripts/lib/docker-pull.sh" "$root/scripts/lib/suite-groups.sh" "$root/scripts/lib/parity_ledger_owners.py" "$repo/scripts/lib/"
# Gate 24 reads the board, the ADR018 sections and the three Render ledgers.
mkdir -p "$repo/.pm/w9/done" "$repo/docs/ADR018" "$repo/docs/render-artifacts"
echo '# Owner' | tee "$repo/.pm/w9/001.md" >"$repo/.pm/w9/002.md"
printf '# Section\n\n**Unsigned divergence:** owned by w9/001.\n' >"$repo/docs/ADR018/section.md"
for ledger in docs-pages render-changelog dashboard-operations; do
  printf '| Page | Disposition | Pointer |\n| --- | --- | --- |\n| %s | gap | w9/002 |\n' "$ledger" >"$repo/docs/render-artifacts/$ledger.md"
done
# manifest_flag_guard.py imports deploy_latency.py from scripts/ops/; gate 20
# reads every workflow and CODEOWNERS through ops_boundary_guard.py.
mkdir -p "$repo/scripts/ops"
cp "$root/.github/CODEOWNERS" "$repo/.github/"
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
# Where the dashboard gate reads the settings its build takes.
cat >"$repo/.github/workflows/deploy.yml" <<'YML'
jobs:
  build:
    steps:
      - id: build_dashboard
        with:
          build-args: |
            VITE_API_URL=https://api.example.test/graphql
            BEX_MOBILE_APPLE_TEAM_ID=${{ vars.BEX_MOBILE_APPLE_TEAM_ID }}
      - id: next
YML
# What the CLI and analytics gates read from the tree they test: cli-test.yml's
# own trigger paths, gitops.yml's Postgres pin, the CLI pin check and the two
# analytics suites, as stubs that log what ran and fail on demand, and the
# backend dependencies' script.
cp "$root/.github/workflows/"{cli,backend,operator,mobile}-test.yml "$repo/.github/workflows/"
mkdir -p "$repo/lego/backend/internal/"{leaf,unit,db}
echo 'package leaf' >"$repo/lego/backend/internal/leaf/leaf.go"
echo 'package db // BEX_TEST_DB_URI' >"$repo/lego/backend/internal/db/db_test.go"
printf 'env:\n  YQ_VERSION: 4.44.6\nsteps:\n  - run: |\n      image=postgres:17@sha256:%s\n' "$(printf '0123456789abcdef%.0s' 1 2 3 4)" >"$repo/.github/workflows/gitops.yml"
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
# Gate 35's edge tests, which need Docker and are run for real by test (edge):
# log where they ran and the time limit, and fail, as they do, on demand.
cat >"$repo/scripts/edge-tests.sh" <<STUB
#!/bin/sh
echo "ran \$PWD \$BEX_EDGE_TESTS_TIMEOUT" >>"$tmp/edge.log"
[ ! -e "$tmp/edge-fails" ] || { echo "edge-tests: failed: TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik" >&2; exit 1; }
STUB
# Gate 36 runs the real script on stand-ins for npm and Node: npm logs what it
# was asked, fails the agents' install or a test on demand, and hangs in a test
# that started an agent in a process group of its own.
cp "$root/scripts/agent-driver-tests.sh" "$repo/scripts/"
mkdir -p "$repo/lego/agent-image/driver" "$repo/lego/backend/internal/agentsession" "$tmp/driverstub"
echo '{}' >"$repo/lego/agent-image/driver/package.json"
echo '{"profiles":[{"id":"claude","npmPackage":"@stub/claude@1.0.0"},{"id":"deepseek","npmPackage":"@stub/dsh@2.0.0"},{"id":"codex","npmPackage":"@stub/codex@3.0.0"}]}' \
  >"$repo/lego/backend/internal/agentsession/agent-profiles.json"
printf '#!/bin/sh\n[ ! -e "%s/node-old" ] || { echo v20.9.0; exit 0; }\necho v22.17.1\n' "$tmp" >"$tmp/driverstub/node"
cat >"$tmp/driverstub/npm" <<STUB
#!/bin/sh
prefix=none
[ "\$1 \$2" != "install --prefix" ] || prefix=\$3
echo "\${PWD#$tmp/tree/} BIN=\${BEX_TEST_AGENT_BIN:+set} \$(echo "\$*" | sed "s|\$prefix|PREFIX|")" >>"$tmp/driver.log"
case "\$1" in
  install)
    [ ! -e "$tmp/npm-fails" ] || { echo "npm error code ETARGET" >&2; exit 1; }
    mkdir -p "\$prefix/node_modules/.bin"
    dirname "\$prefix" >"$tmp/driver.work" ;;
  test)
    [ -d "\$BEX_TEST_AGENT_BIN" ] || exit 1
    if [ -e "$tmp/driver-blocks" ]; then
      python3 -c 'import os; os.setpgid(0, 0); print(os.getpid(), flush=True); os.execvp("sleep", ["sleep", "300"])' >"$tmp/driver.agent" &
      while :; do /bin/sleep 0.1; done
    fi
    echo "ok 1 - a driver test"
    [ ! -e "$tmp/driver-fails" ] || { echo "not ok 2 - a driver test that fails on purpose"; exit 1; } ;;
esac
STUB
chmod +x "$tmp/driverstub/node" "$tmp/driverstub/npm"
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
# Its other half, on the same lists: fails, as scripts/obs-scrape-keep-check.sh
# does, for each alert the scrape configuration does not name, and lists files
# with git, as it does.
printf 'Drawn\nUndrawn\nNewer\n' >"$repo/deploy/gitops/base/prometheus.yaml"
cat >"$repo/scripts/obs-scrape-keep-check.sh" <<STUB
#!/bin/sh
cd "\$(dirname "\$0")/.." && echo ran >>"$tmp/keep.log"
git ls-files --cached --others deploy | grep -q . || { echo "FAIL: found no reader" >&2; exit 1; }
if grep -vxF -f deploy/gitops/base/prometheus.yaml deploy/gitops/base/rules/alerting_rules.yml >"$tmp/dropped"; then
  sed 's/^/FAIL: /; s/\$/ is kept by no scrape job/' "$tmp/dropped" >&2
  exit 1
fi
STUB
# And that check's self-test, which edits a keep rule by its text: fails, as it
# does, when the scrape configuration no longer holds the rule.
cat >"$repo/scripts/obs-scrape-keep-check.test.sh" <<STUB
#!/bin/sh
cd "\$(dirname "\$0")/.." && echo ran >>"$tmp/keep-test.log"
git ls-files --cached --others deploy | grep -q . || { echo "FAIL: found no reader" >&2; exit 1; }
grep -qx Newer deploy/gitops/base/prometheus.yaml || { echo "AssertionError: update this test with the keep rule: Newer (\$\$)" >&2; exit 1; }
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
    tool=\${2%@*}
    case "\$tool" in
      */yq/v4) # Go names it yq, not v4
        tool=yq
        [ ! -e "$tmp/yq-build-fails" ] || { echo "go: no yq (stub)" >&2; exit 1; }
        printf '#!/bin/sh\necho pinned yq %s\n' "\${2#*@}" >"\$GOBIN/yq" ;;
      *) printf '#!/bin/sh\ncat "\$4"\n' >"\$GOBIN/\${tool##*/}" ;; # fga model transform --file MODEL
    esac
    chmod +x "\$GOBIN/\${tool##*/}"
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
if [ "\$1" = build ]; then env | grep ^VITE_ | sort >"$tmp/build.env"; fi
if [ "\$1" = test ] && [ -e "$tmp/check-overlap" ]; then
  [ -z "\${BEX_TEST_DB_URI:-}" ] || exit 1
  "$tmp/overlap" dashboard backend || exit 1
fi
[ "\$1" = "\${YARN_FAIL:-}" ] || [ "\$1 \${2:-}" = "\${YARN_FAIL:-}" ] && exit 1
# vitest list --filesOnly: the related files it was given, as if each were a
# test, and on demand a line that names no file.
if [ "\$1 \${2:-}" = "vitest list" ]; then
  echo "BEX_VITEST_RELATED=\$(printf %s "\${BEX_VITEST_RELATED-unset}" | tr '\\n' ' ')" >>"$tmp/yarn.log"
  printf '%s\\n' "\${BEX_VITEST_RELATED:-}"
  [ ! -e "$tmp/list-noise" ] || echo 'Collecting tests…'
fi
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
commit "the toolchain gofmt is taken from"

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
