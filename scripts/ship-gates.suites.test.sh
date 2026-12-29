#!/usr/bin/env bash
# ship-gates.suites.test.sh — the operator tests, generated files and Go lint
# ship-gates.sh runs, what it reuses of an earlier run, the disk space it asks
# for, its test services and its toolchain lookup, in a throwaway repository.
set -euo pipefail
# shellcheck source=scripts/lib/ship-gates-fixture.sh
. "$(dirname "$0")/lib/ship-gates-fixture.sh"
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
  if grep -q 'failed suites' "$tmp/err"; then fail "a gate stopped by $sig blames a suite: $(tail -n 3 "$tmp/err")"; fi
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
# change runs neither, and a clean rebase of a passing push reruns neither, but
# for golangci-lint on a module whose rules the rebase changed (w6/458).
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
golint_rebase() { # <path> <line> — the push rebased over a base commit that appends the line
  git -C "$repo" checkout -q golint-base
  echo "$2" >>"$repo/$1"
  commit "$1: $2"
  git -C "$repo" checkout -q main
  git -C "$repo" rebase -q golint-base
  rm -f "$tmp/golint.log"
}
# From here golangci-lint finds an issue wherever it runs on the push.
touch "$tmp/lint-finds"
for unrelated in docs/golint.md lego/cli/internal/kept/kept.go lego/backend/.golangci.yml; do
  golint_rebase "$unrelated" "// a base line"
  cli_gate golint-base || fail "a cli push rebased over $unrelated failed the gate: $(cat "$tmp/err")"
  [ ! -e "$tmp/golint.log" ] || fail "a clean rebase over $unrelated re-ran the Go lint: $(cat "$tmp/golint.log")"
done
golint_rebase lego/cli/.golangci.yml "# a tighter limit"
if cli_gate golint-base; then fail "a push that breaks the lint rules its rebase brought passed the gate"; fi
grep -q "own change passed every suite" "$tmp/err" || fail "the rebased push did not reuse its pass: $(cat "$tmp/err")"
grep -q "golangci-lint runs again on lego/cli: its .golangci.yml changed" "$tmp/err" || fail "the second lint was not explained: $(cat "$tmp/err")"
grep -q "golangci-lint found issues this push adds to lego/cli" "$tmp/err" || fail "the refusal was not explained: $(cat "$tmp/err")"
rm "$tmp/lint-finds" "$tmp/golint.log"
cli_gate golint-base || fail "a push that keeps the new rules failed the gate: $(cat "$tmp/err")"
[ "$(cat "$tmp/golint.log")" = "lint lego/cli run ./internal/s3" ] || fail "more than the push's own package was linted again: $(cat "$tmp/golint.log")"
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
if YARN_FAIL="test" cli_gate HEAD~1; then fail "parallel dashboard failure was ignored"; fi
tail -n 1 "$tmp/err" | grep -q '^ship-gates: failed suites: dashboard (exit [0-9]*)$' || fail "the last line does not name the dashboard: $(tail -n 3 "$tmp/err")"
[ -f "$tmp/backend.started" ] && [ -f "$tmp/dashboard.started" ] || fail "the failing dashboard run did not join both suites"
rm -f "$tmp/backend.started" "$tmp/dashboard.started"
if CLI_FAIL='test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db' cli_gate HEAD~1; then fail "parallel backend failure was ignored"; fi
tail -n 1 "$tmp/err" | grep -q '^ship-gates: failed suites: backend (exit [0-9]*)$' || fail "the last line does not name the backend: $(tail -n 3 "$tmp/err")"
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
# A stop after that cleanup says what it freed and that a later run often
# passes, and gives a date gate three hours ahead in the form the board reads
# (scripts/pm_gates.py), so a worker parks on that, not on the user (w7/115).
rerun=$(grep -F 'run the gate again later' "$tmp/err" || true)
[ "$(grep -cF 'run the gate again later' "$tmp/err")" = 1 ] && grep -qF '(12.6 → 12.6 GiB free)' <<<"$rerun" \
  || fail "a stop after the cleanup did not say once what it freed and that a later run may pass: $(cat "$tmp/err")"
grep -A1 -F 'run the gate again later' "$tmp/err" | grep -qF "is the user's choice" \
  || fail "the rerun line did not come just before the user's choice: $(cat "$tmp/err")"
python3 -B - "$root/scripts" "$rerun" <<'PY' || fail "the stop's date gate is not one the board reads, three hours ahead: $rerun"
import sys, time
sys.path.insert(0, sys.argv[1])
import pm_gates
line = sys.argv[2]
ahead = (pm_gates.parse(line).after or 0) - time.time()
sys.exit(0 if not pm_gates.problems(line) and 3 * 3600 - 300 < ahead <= 3 * 3600 else 1)
PY
df_row 15728640 | df_says
mv "$tmp/df.out" "$tmp/df.after"
df_row 13212058 | df_says
if disk_gate; then fail "a cleanup that freed too little let the suites run"; fi
nothing_started "a cleanup that freed too little"
grep -qF '(12.6 → 15.0 GiB free)' "$tmp/err" || fail "a cleanup that freed too little did not say how much: $(cat "$tmp/err")"
# A stop with no cleanup before it, because the cache's disk has room or the
# limit is 0, says nothing about a later run.
no_rerun() { # <what the disk was>
  [ ! -e "$tmp/cli.log" ] || fail "$1: a suite started: $(cat "$tmp/cli.log")"
  [ ! -e "$tmp/gc-ran" ] || fail "$1: the gate cleaned up: $(cat "$tmp/gc-ran")"
  grep -qxF '  bash scripts/local-cache-gc.sh --apply' "$tmp/err" || fail "$1: the cleanup command was not named: $(cat "$tmp/err")"
  if grep -qE 'run the gate again later|date gate' "$tmp/err"; then fail "$1: a stop with no cleanup said a later run may pass: $(cat "$tmp/err")"; fi
}
{ df_row 13212058; df_row 499450612 /cache; } | df_says
if disk_gate; then fail "a nearly full worktree disk beside a roomy cache disk passed"; fi
no_rerun "a roomy cache disk beside a nearly full one"
df_row 13212058 | df_says
if BEX_SHIP_GATES_GOCACHE_GC_GIB=0 disk_gate; then fail "a nearly full disk that may not be cleaned passed"; fi
no_rerun "a nearly full disk that may not be cleaned"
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
# A HOME and TMPDIR of the test's own: up replaces the checkout's directory
# there, which a gate running in this checkout may be using.
mkdir -p "$tmp/diskhome/tmp"
deps_disk() { HOME="$tmp/diskhome" TMPDIR="$tmp/diskhome/tmp" PATH="$tmp/diskstub:$PATH" bash "$root/scripts/backend-test-deps.sh" "$@"; }
if deps_disk up --check-space 2>"$tmp/disk.err"; then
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
# up starts from an empty directory only the caller can write, and neither up
# nor env takes a link in its place.
deps_own=$(sed -n "s|^export BEX_TEST_DB_EXEC='\(.*\)/bin/testdb'\$|\1|p" "$tmp/disk-env")
touch "$deps_own/bin/left-behind"
chmod 777 "$deps_own"
deps_disk up 2>"$tmp/err" || fail "up did not replace its own directory: $(cat "$tmp/err")"
[ "$(ls "$deps_own/bin")" = testdb ] || fail "up kept what its directory held: $(ls "$deps_own/bin")"
[ "$(stat -c '%a' "$deps_own" 2>/dev/null || stat -f '%Lp' "$deps_own")" = 700 ] || fail "up's directory is not the caller's alone"
mv "$deps_own" "$tmp/deps-moved"
if deps_disk env >"$tmp/disk-env" 2>&1; then fail "env named a directory that is gone: $(cat "$tmp/disk-env")"; fi
mkdir "$tmp/deps-target"
ln -s "$tmp/deps-target" "$deps_own"
rm -f "$tmp/disk.log"
if deps_disk up 2>"$tmp/err"; then fail "up took a link for its directory"; fi
grep -q "refusing $deps_own: it is a symlink" "$tmp/err" || fail "up did not say why it refused: $(cat "$tmp/err")"
[ ! -e "$tmp/disk.log" ] || fail "up reached Docker before it refused: $(cat "$tmp/disk.log")"
if deps_disk env >"$tmp/disk-env" 2>"$tmp/err"; then fail "env took a link for up's directory"; fi
[ ! -s "$tmp/disk-env" ] || fail "env printed exports before it refused: $(cat "$tmp/disk-env")"
grep -q "refusing $deps_own: it is missing, a symlink" "$tmp/err" || fail "env did not say why it refused: $(cat "$tmp/err")"
[ -L "$deps_own" ] && [ -z "$(ls -A "$tmp/deps-target")" ] || fail "up or env followed the link: $(ls -A "$tmp/deps-target")"
rm "$deps_own"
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
cp "$tmp/gh" "$tmp/df" "$tmp/tc-gh/" # not the machine's df: a full disk would fail the suites below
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

echo "ship-gates.suites.test: ok"
