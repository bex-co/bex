#!/usr/bin/env bash
# ship-gates.checks.test.sh — what the gates of ship-gates.sh refuse, in a
# throwaway repository: links, the board, formats, scripts, GitOps checks, the
# edge, the agent driver and alert panels. ship-gates.apps.test.sh tests the
# rest beside it: one file took six minutes on a hosted runner (w37/094).
set -euo pipefail
# shellcheck source=scripts/lib/ship-gates-fixture.sh
. "$(dirname "$0")/lib/ship-gates-fixture.sh"
# The registry ship-gates.apps.test.sh starts from too, where a case adds this
# script; gate 32 checks every one is run or registered.
echo '2099-01-01 scripts/cli-analytics-bootstrap.sh By hand' >"$repo/scripts/manual-scripts.txt"
commit registry
echo 'docs' >"$repo/docs/a.md"
commit docs
rm -f "$tmp/yarn.log"
gate HEAD~1 || fail "a docs-only push failed the gate: $(cat "$tmp/err")"
[ ! -e "$tmp/yarn.log" ] || fail "a push without dashboard changes ran yarn: $(cat "$tmp/yarn.log")"
[ ! -e "$tmp/generated.log" ] || fail "a push no GitOps check reads built a tool: $(cat "$tmp/generated.log")"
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
# tests the comparison with the merge base and what only warns). They read YAML
# with the yq gitops.yml pins, whatever yq the caller's PATH holds.
mkdir -p "$tmp/gitopsbin"
for tool in kubectl helm ssh-keygen sha256sum promtool; do printf '#!/bin/sh\nexit 0\n' >"$tmp/gitopsbin/$tool"; done
printf '#!/bin/sh\necho the yq of the caller\n' >"$tmp/gitopsbin/yq"
chmod +x "$tmp/gitopsbin/"*
gitops_gate() { PATH="$tmp/gitopsbin:$PATH" gate "$@"; }
cp "$root/scripts/gitops_gate.py" "$repo/scripts/"
{ printf 'on:\n  push:\n    paths:\n      - "deploy/**"\n      - "docs/**"\n'; cat "$repo/.github/workflows/gitops.yml"; } >"$tmp/gitops.yml"
cp "$tmp/gitops.yml" "$repo/.github/workflows/gitops.yml"
printf 'echo "rules $1" >>"%s"\n' "$tmp/gitops.log" >"$repo/scripts/gitops-alert-rules.sh"
printf 'echo "validate $PWD, $(yq --version)" >>"%s"\n! grep -r REFUSED deploy/gitops || { echo "FAIL: the manifest is refused"; exit 1; }\n' \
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
[ "$(sort "$tmp/gitops.log")" = "$(printf 'rules --changed\nvalidate %s, pinned yq v4.44.6' "$tmp/tree")" ] \
  || fail "gate 34 did not run both scripts in the tree at HEAD, with the pinned yq: $(cat "$tmp/gitops.log")"
# A yq that cannot be built is not the push's fault: the caller's stands in.
rm -r "$tmp/go-lint-tools"
touch "$tmp/yq-build-fails"
rm "$tmp/gitops.log"
gitops_gate HEAD~1 || fail "a yq that cannot be built refused a push: $(cat "$tmp/err")"
grep -qx "validate $tmp/tree, the yq of the caller" "$tmp/gitops.log" || fail "gate 34 did not use the caller's yq: $(cat "$tmp/gitops.log")"
grep -q "could not build github.com/mikefarah/yq/v4@v4.44.6" "$tmp/err" && grep -q "warning: without the yq gitops.yml pins (above), this run uses $tmp/gitopsbin/yq" "$tmp/err" \
  || fail "the yq that stood in was not named: $(cat "$tmp/err")"
rm "$tmp/yq-build-fails"
echo 'kind: REFUSED' >"$repo/deploy/gitops/base/app.yaml"
commit gate34-broken
if gitops_gate HEAD~1; then fail "a broken manifest passed gate 34"; fi
grep -q "FAIL: the manifest is refused" "$tmp/err" || fail "gate 34 did not show the check's message: $(cat "$tmp/err")"
grep -qF "run it with: PATH=\"$tmp/go-lint-tools/yq-v4.44.6.bin:\$PATH\" GITOPS_RULES_JOB=1 bash " "$tmp/err" \
  || fail "gate 34's command would use another yq: $(cat "$tmp/err")"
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
# Gate 35 (w37/075): a push that changes the edge's image pin, a plugin, the
# sign-in submits' chart or the edge's tests runs them once, on the tree at HEAD and within the step limit,
# and their failure blocks with its message.
mkdir -p "$repo/deploy/gitops/charts/traefik-plugins/clientipheaders" "$repo/deploy/gitops/charts/kratos-submit-limits" "$repo/deploy/gitops/base/values"
for changed in deploy/gitops/charts/traefik-plugins/clientipheaders/.traefik.yml deploy/gitops/base/values/traefik.values.yaml \
  deploy/gitops/charts/kratos-submit-limits/middleware.yaml scripts/test_edge_probe.py scripts/edge-tests.sh; do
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
# That check's self-test, with it: a keep rule whose text changes can pass the
# check and break the self-test, which gitops.yml alone would then run (w37/098).
[ -e "$tmp/keep-test.log" ] || fail "a push that changes the alert rules did not run the keep-list check's self-test"
printf 'Drawn\nUndrawn\nNewest\n' >"$repo/deploy/gitops/base/prometheus.yaml"
commit "a keep rule the self-test names"
if gate HEAD~1; then fail "a push that breaks only the keep-list check's self-test must be refused"; fi
grep -q "this push breaks the keep-list check's self-test" "$tmp/err" && grep -q "AssertionError: update this test with the keep rule: Newer" "$tmp/err" \
  || fail "the gate did not say what the self-test failed on: $(cat "$tmp/err")"
echo Drawn >>"$rules" # the scrape configuration would start the CLI suite
commit "an edit of the rules on top of it"
gate HEAD~1 || fail "a self-test main already fails blocked a push: $(cat "$tmp/err")"
grep -q "warning: the keep-list check's self-test fails" "$tmp/err" || fail "an inherited self-test failure was not reported: $(cat "$tmp/err")"
[ "$(grep -c AssertionError "$tmp/err")" = 1 ] || fail "the merge base's self-test output was shown as this push's: $(cat "$tmp/err")"
git -C "$repo" reset -q --hard HEAD~2

echo "ship-gates.checks.test: ok"
