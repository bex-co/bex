#!/usr/bin/env bash
# ship-gates.checks.test.sh — what the gates of ship-gates.sh refuse, in a
# throwaway repository: links, the board, formats, scripts, manifests, secrets,
# commit messages, and the dashboard, mobile, native, CLI and analytics suites.
set -euo pipefail
# shellcheck source=scripts/lib/ship-gates-fixture.sh
. "$(dirname "$0")/lib/ship-gates-fixture.sh"
# A later case adds this script; gate 32 checks every one is run or registered.
echo '2099-01-01 scripts/cli-analytics-bootstrap.sh By hand' >"$repo/scripts/manual-scripts.txt"
commit registry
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

# Gate 34: a push that breaks a GitOps check blocks with its message, and one
# that touches nothing the checks read starts none (scripts/test_gitops_gate.py
# tests the comparison with the merge base and what only warns).
mkdir -p "$tmp/gitopsbin"
for tool in kubectl helm yq ssh-keygen sha256sum promtool; do printf '#!/bin/sh\nexit 0\n' >"$tmp/gitopsbin/$tool"; done
chmod +x "$tmp/gitopsbin/"*
gitops_gate() { PATH="$tmp/gitopsbin:$PATH" gate "$@"; }
cp "$root/scripts/gitops_gate.py" "$repo/scripts/"
{ printf 'on:\n  push:\n    paths:\n      - "deploy/**"\n      - "docs/**"\n'; cat "$repo/.github/workflows/gitops.yml"; } >"$tmp/gitops.yml"
cp "$tmp/gitops.yml" "$repo/.github/workflows/gitops.yml"
printf 'echo "rules $1" >>"%s"\n' "$tmp/gitops.log" >"$repo/scripts/gitops-alert-rules.sh"
printf 'echo "validate $PWD" >>"%s"\n! grep -r REFUSED deploy/gitops || { echo "FAIL: the manifest is refused"; exit 1; }\n' \
  "$tmp/gitops.log" >"$repo/scripts/gitops-validate.sh"
commit gate34-checks
echo more >>"$repo/docs/notes.md"
commit gate34-docs
rm -f "$tmp/gitops.log"
gitops_gate HEAD~1 || fail "a docs push failed gate 34: $(cat "$tmp/err")"
[ ! -e "$tmp/gitops.log" ] || fail "a push the GitOps checks do not read started them: $(cat "$tmp/gitops.log")"
echo 'kind: A' >"$repo/deploy/gitops/base/app.yaml"
commit gate34-manifest
gitops_gate HEAD~1 || fail "a good manifest failed gate 34: $(cat "$tmp/err")"
[ "$(sort "$tmp/gitops.log")" = "$(printf 'rules --changed\nvalidate %s' "$tmp/tree")" ] \
  || fail "gate 34 did not run both scripts in the tree at HEAD: $(cat "$tmp/gitops.log")"
echo 'kind: REFUSED' >"$repo/deploy/gitops/base/app.yaml"
commit gate34-broken
if gitops_gate HEAD~1; then fail "a broken manifest passed gate 34"; fi
grep -q "FAIL: the manifest is refused" "$tmp/err" || fail "gate 34 did not show the check's message: $(cat "$tmp/err")"
grep -q "ship-gates: ok" "$tmp/err" && fail "a refused gate 34 still reported ok"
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
rm -f "$tmp/traefik.log" "$tmp/edge.log"
gate HEAD~1 || fail "a push of another chart failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/traefik.log" ] || fail "a push that touches no edge plugin ran the guard: $(cat "$tmp/traefik.log")"
[ ! -e "$tmp/panels.log" ] || fail "a push that touches no alert rule or dashboard ran the panel check"
[ ! -e "$tmp/edge.log" ] || fail "a push that touches nothing Argo CD rolls the edge from ran the edge tests: $(cat "$tmp/edge.log")"
git -C "$repo" reset -q --hard HEAD~1
# Gate 35 (w37/075): a push that changes the edge's image pin, a plugin or the
# edge's tests runs them once, on the tree at HEAD and within the step limit,
# and their failure blocks with its message.
mkdir -p "$repo/deploy/gitops/charts/traefik-plugins/clientipheaders" "$repo/deploy/gitops/base/values"
for changed in deploy/gitops/charts/traefik-plugins/clientipheaders/.traefik.yml deploy/gitops/base/values/traefik.values.yaml \
  scripts/test_edge_probe.py scripts/edge-tests.sh; do
  echo "# an edge change to $changed" >>"$repo/$changed"
  commit "change $changed"
  rm -f "$tmp/edge.log"
  BEX_SHIP_GATES_STEP_TIMEOUT=600 gate HEAD~1 || fail "$changed: a push whose edge tests pass failed the gate: $(cat "$tmp/err")"
  [ "$(cat "$tmp/edge.log" 2>/dev/null)" = "ran $tmp/tree 600" ] || fail "$changed: the edge tests did not run once on the tree at HEAD: $(cat "$tmp/edge.log" 2>/dev/null)"
  touch "$tmp/edge-fails"
  if gate HEAD~1; then fail "$changed: a push whose edge tests fail passed the gate"; fi
  rm "$tmp/edge-fails"
  grep -qF "edge-tests: failed: TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik" "$tmp/err" || fail "$changed: the edge tests' failure was not shown: $(cat "$tmp/err")"
  grep -qF "failed suites: edge" "$tmp/err" || fail "$changed: the failed suite was not named: $(cat "$tmp/err")"
  git -C "$repo" reset -q --hard HEAD~1
done
# Gate 36 (w6/489): a push that changes the agent driver, the agents it is
# tested with or the script that tests it runs the driver's tests once, on the
# tree at HEAD, with every pinned agent but DeepSeek's installed; any other
# push, one of the driver's markdown included, runs none.
driver_gate() { rm -f "$tmp/driver.log" "$tmp/driver.work" && PATH="$tmp/driverstub:$PATH" cli_gate "$@"; }
driver_ran="lego/agent-image/driver BIN= ci --ignore-scripts --no-audit --no-fund
lego/agent-image/driver BIN= install --prefix PREFIX @stub/claude@1.0.0 @stub/codex@3.0.0 --ignore-scripts --no-audit --no-fund
lego/agent-image/driver BIN=set test"
for changed in lego/agent-image/driver/src/acp.ts lego/agent-image/driver/test/pinned-agents.ts \
  lego/backend/internal/agentsession/agent-profiles.json scripts/agent-driver-tests.sh; do
  mkdir -p "$(dirname "$repo/$changed")"
  echo >>"$repo/$changed"
  commit "change $changed"
  driver_gate HEAD~1 || fail "$changed: a push whose driver tests pass failed the gate: $(cat "$tmp/err")"
  [ "$(cat "$tmp/driver.log" 2>/dev/null)" = "$driver_ran" ] || fail "$changed: the driver's tests did not run once with the pinned agents: $(cat "$tmp/driver.log" 2>/dev/null)"
  [ ! -e "$(cat "$tmp/driver.work")" ] || fail "$changed: the installed agents were left behind"
  git -C "$repo" reset -q --hard HEAD~1
done
for changed in lego/agent-image/Dockerfile lego/agent-image/driver/NOTES.md lego/backend/internal/agentsession/profiles.txt; do
  echo "# not the driver's" >>"$repo/$changed"
  commit "change $changed"
  driver_gate HEAD~1 || fail "$changed: a push beside the driver failed the gate: $(cat "$tmp/err")"
  [ ! -e "$tmp/driver.log" ] || fail "$changed: a push that does not change the driver ran its tests: $(cat "$tmp/driver.log")"
  git -C "$repo" reset -q --hard HEAD~1
done
# A failing test blocks and is named. So does a host that cannot install the
# agents or has too old a Node, with what to do and no test run without them.
echo "export {}" >"$repo/lego/agent-image/driver/index.ts"
commit "a driver change"
driver_refused() { # <flag> <what the refusal says>...
  local flag=$1 want
  shift
  touch "$tmp/$flag"
  if driver_gate HEAD~1; then fail "$flag: the driver push passed the gate"; fi
  rm "$tmp/$flag"
  for want in "failed suites: driver (exit 1)" "$@"; do
    grep -qF "$want" "$tmp/err" || fail "$flag: the refusal does not say '$want': $(cat "$tmp/err")"
  done
}
driver_refused driver-fails "not ok 2 - a driver test that fails on purpose"
[ ! -e "$(cat "$tmp/driver.work")" ] || fail "a failed run left the installed agents behind"
driver_refused npm-fails "npm error code ETARGET" "npm could not install the pinned agents (@stub/claude@1.0.0 @stub/codex@3.0.0)" "npm ping"
driver_refused node-old "need Node 22 or later and npm on PATH (node here: v20.9.0), so none ran"
[ ! -e "$tmp/driver.log" ] || fail "an old Node ran npm: $(cat "$tmp/driver.log")"
# A run past its limit is stopped and says so. A stopped gate leaves no agent
# running, though the driver gives each its own process group, and no installed
# agents.
if BEX_AGENT_DRIVER_TESTS_TIMEOUT=0 driver_gate HEAD~1; then fail "driver tests past their limit passed the gate"; fi
grep -q "agent-driver-tests: still running after .*; stopped: npm ci" "$tmp/err" || fail "the limit was not named: $(cat "$tmp/err")"
touch "$tmp/driver-blocks"
driver_gate HEAD~1 &
driver_wrapper=$!
for _ in $(seq 1 600); do [ ! -s "$tmp/driver.agent" ] || break; /bin/sleep 0.1; done
[ -s "$tmp/driver.agent" ] || { kill -TERM "$driver_wrapper"; fail "the driver's tests did not start: $(cat "$tmp/err")"; }
kill -TERM "$(cat "$tmp/tree.lock/pid")"
if wait "$driver_wrapper"; then fail "a stopped gate passed"; fi
driver_agent=$(cat "$tmp/driver.agent")
case "$(ps -o stat= -p "$driver_agent" || true)" in
  "" | Z*) ;;
  *) kill -KILL "$driver_agent"; fail "a stopped gate left an agent of the driver's tests running" ;;
esac
[ ! -e "$(cat "$tmp/driver.work")" ] || fail "a stopped gate left the installed agents behind"
rm "$tmp/driver-blocks"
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
# Its other half: an alert on a metric its scrape job drops, judged the same way.
[ -e "$tmp/keep.log" ] || fail "a push that changes the alert rules did not check the keep-lists"
rm "$tmp/keep.log"
echo Dropped | tee -a "$rules" >>"$repo/deploy/gitops/base/values/grafana.values.yaml"
commit "an alert on a dropped metric"
if gate HEAD~1; then fail "an alert on a metric no scrape job keeps must block the push"; fi
grep -q "out of its scrape job's keep-list" "$tmp/err" && grep -qx "FAIL: Dropped is kept by no scrape job" "$tmp/err" \
  || fail "the keep-list gate did not name the metric: $(cat "$tmp/err")"
echo Drawn >>"$rules"
commit "an edit of the rules beside it"
gate HEAD~1 || fail "a metric main already dropped blocked a push: $(cat "$tmp/err")"
grep -q "warning: metrics read but not stored" "$tmp/err" || fail "an inherited dropped metric was not reported: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~2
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
# reach; dashboard-test.yml runs the whole suite after the push. vitest lists
# them with the setup files left out, given the related files in
# BEX_VITEST_RELATED (vitest.config.ts), and the list runs with them (w22/163).
mkdir -p "$repo/dashboard/src"
echo 'export const near = 1' >"$repo/dashboard/src/near.ts"
commit "dashboard source"
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a dashboard source push failed the gate: $(cat "$tmp/err")"
grep -qx "dashboard lint" "$tmp/yarn.log" || fail "a dashboard source change skipped lint: $(cat "$tmp/yarn.log")"
grep -A1 -x "dashboard vitest list --filesOnly" "$tmp/yarn.log" | grep -qx "BEX_VITEST_RELATED=src/near.ts" \
  || fail "a dashboard source change did not list the tests related to it: $(cat "$tmp/yarn.log")"
grep -qx "dashboard vitest run src/near.ts" "$tmp/yarn.log" \
  || fail "a dashboard source change did not run the tests listed for it: $(cat "$tmp/yarn.log")"
grep -q "related --run" "$tmp/yarn.log" && fail "vitest related ran, which follows the setup files: $(cat "$tmp/yarn.log")"
grep -qx "dashboard test" "$tmp/yarn.log" && fail "a dashboard source change ran the full suite"
for step in "vitest list" "vitest run"; do
  rm -f "$tmp/yarn.log"
  if YARN_FAIL="$step" gate HEAD~1; then fail "a failing $step did not block the push"; fi
  grep -q "ship-gates: ok" "$tmp/err" && fail "a failing $step still reported ok"
done
grep -q "dashboard vitest run" "$tmp/yarn.log" || fail "the push was blocked before the listed tests ran: $(cat "$tmp/err")"
touch "$tmp/list-noise"
if gate HEAD~1; then fail "a vitest list line that names no file passed"; fi
grep -q 'vitest list printed "Collecting tests…", which is no file under dashboard/' "$tmp/err" \
  || fail "the gate did not name the line vitest list printed: $(cat "$tmp/err")"
rm "$tmp/list-noise"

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

# That build takes the settings deploy.yml gives the image, whatever the
# caller's environment and the checkout's own .env hold.
echo 'VITE_API_URL=http://localhost:8090/graphql' >"$repo/dashboard/.env"
VITE_API_URL=http://localhost:1 VITE_SHELL_WS_URL=ws://localhost:2 gate HEAD~1 || fail "a dashboard push failed the gate: $(cat "$tmp/err")"
rm "$repo/dashboard/.env"
[ "$(cat "$tmp/build.env")" = "VITE_API_URL=https://api.example.test/graphql" ] \
  || fail "the dashboard gate did not build with exactly the image's settings: $(cat "$tmp/build.env")"
[ ! -e "$tmp/tree/dashboard/.env" ] || fail "the gate's worktree holds the checkout's dashboard/.env"
git -C "$repo" reset -q --hard HEAD~1

# A push that only changes or adds one of those settings builds with it, since
# it changes the sizes the image build is held to. Another edit of deploy.yml
# runs no dashboard check, and a setting nothing can read before the deploy blocks.
deploy_yml="$repo/.github/workflows/deploy.yml"
sed -i.bak 's|^\( *\)VITE_API_URL=.*|\1VITE_API_URL=https://changed.example.test/graphql\
\1VITE_ADDED=1|' "$deploy_yml" && rm "$deploy_yml.bak"
commit "a changed and an added image setting"
rm -f "$tmp/yarn.log" "$tmp/build.env"
gate HEAD~1 || fail "a changed image setting failed the gate: $(cat "$tmp/err")"
[ "$(cat "$tmp/build.env" 2>/dev/null)" = "VITE_ADDED=1
VITE_API_URL=https://changed.example.test/graphql" ] || fail "a changed image setting did not reach the gate's build: $(cat "$tmp/build.env" 2>/dev/null)"
grep -qx "dashboard test:built-server" "$tmp/yarn.log" || fail "a changed image setting was built and not checked: $(cat "$tmp/yarn.log")"
echo '# a comment' >>"$deploy_yml"
commit "another edit of deploy.yml"
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "an edit of deploy.yml failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/yarn.log" ] || fail "an edit of deploy.yml that changes no image setting ran yarn: $(cat "$tmp/yarn.log")"
# shellcheck disable=SC2016 # GitHub's expression, not the shell's
sed -i.bak 's|VITE_ADDED=1|VITE_ADDED=${{ vars.ADDED }}|' "$deploy_yml" && rm "$deploy_yml.bak"
commit "an image setting from an expression"
if gate HEAD~1; then fail "an image setting the gate cannot read passed"; fi
grep -q "must give the dashboard's VITE_ADDED as a literal value" "$tmp/err" || fail "the unreadable setting was not named: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~3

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

echo "ship-gates.checks.test: ok"
