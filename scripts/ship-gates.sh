#!/usr/bin/env bash
# ship-gates.sh — the checks /land runs after committing and before pushing
# (w5/m112). Exits non-zero only when THIS push's own code fails. What a push
# changes is diffed from the merge base of <base> and HEAD (`base...HEAD`), so
# a checkout behind <base> is not gated on <base>'s newer changes (w7/108):
#
#   1. Main's CI status is reported, never enforced (user decision
#      2026-10-21: never stop or wait because main is red). When the newest
#      completed (not cancelled, skipped or neutral) run on main of
#      `deploy (bex via Argo)` or of a test suite (each runs on main pushes touching
#      its inputs, batched after a pass) failed or timed out, the gate prints a warning
#      naming it so the caller pauses to fix CI first, then ships either way.
#      Pass --fixes-red-main when this push is that fix: it only changes the
#      message. One read per workflow, no waiting.
#   2. The push changes lego/backend, lego/types, the seeded authz model or
#      scripts/backend_gate.py and the backend suite fails. Integration packages
#      run four at a time against fresh Postgres, OpenFGA, OpenBao and Loki
#      (scripts/backend-test-deps.sh), each on a database of its own cloned
#      from a migrated template (testdb, w22/m1209). Pure packages run in
#      parallel.
#      This one blocks: a failure here is the push's own defect, fixed before
#      it ships.
#   3. The push changes dashboard/ (markdown excluded) or the backend's GraphQL
#      schema, which its types are generated from, and the dashboard's own CI
#      checks fail: `yarn lint` (typecheck, eslint, knip) whole, and the
#      tests the push can reach (those related to its changed src/ files, a
#      locale standing for the files that name its keys, plus every test that
#      reads a file from disk, scripts/dashboard_test_selection.py, listed by
#      `vitest list` with the setup files left out, w22/163; the full
#      `yarn test` when it changes config, dependencies or src/test/),
#      then, unless it changes only tests, `yarn build` and the built server's
#      check (`yarn test:built-server`), which the dashboard image runs too. It
#      builds with the VITE_* settings deploy.yml builds the image with
#      (scripts/dashboard_image_env.py), and a push that changes one runs this.
#      dashboard-test.yml runs the full suite on main. Blocks: four red
#      mains in two days were dashboard pushes nothing checked before CI (w6/m159),
#      and d7d5a8029f failed the built server's check, which stopped every
#      deploy (w36/014).
#   4. A commit in the push adds a build artifact or evidence dump: a blob over
#      1 MiB or a binary/archive under .pm/ (scripts/repo-artifact-guard.sh,
#      w6/100 D10), or leaves a markdown file it changes at 768 KiB or more
#      (512 KiB or more only warns; split it, w10/m607). Blocks; this is also
#      what stops a stale checkout from replaying pre-rewrite history.
#   5. The push changes a file the native qualification records by name
#      (native-common-qualify.py source-paths), a .github/scripts native module
#      or a native-* workflow, and the native suites fail (about a minute).
#      Blocks: one-line native edits passed every local check and turned
#      native-common red for hours (w6/107).
#   6. The push changes a test source, a suite workflow or the checker, and a
#      file a suite's tests read is missing from that suite's trigger paths
#      (scripts/ci_test_inputs.py). Blocks: a change to the unlisted file would
#      skip the suite on every push until the next batched deploy.
#   7. A commit in the push carries what looks like a credential
#      (scripts/gitleaks.sh over base..HEAD). Blocks: the repository is
#      public, and this is the last point where it is not yet published
#      (ADR019 §6).
#   8. A pushed commit's message carries a skip-CI marker. Blocks: GitHub then
#      runs no workflow for the whole push, the secret scan and the test
#      suites included (07a4238f1 did, quoting one in its body).
#   9. The push adds a flag to a bex-built container's args under
#      lego/operator/config that the pinned image does not define
#      (scripts/manifest_flag_guard.py). Blocks: Argo applies the manifest at
#      the push while the image moves only at the next pin, so the running
#      binary exits on the unknown flag (f114fdd9f crash-looped the manager for
#      about 35 minutes, w8/331). Or a manifest the push changes there or
#      under deploy/gitops newly references a Secret that a scripts/ops step
#      or deploy.yml names and the pin's commit does not
#      (scripts/manifest_secret_guard.py). Blocks: Argo applies the reference
#      at the push while the Secret comes only with the next deploy, up to 6
#      hours later (a64ac7af7d's Issuer went live without its token while
#      sandbox URLs moved to its domain, w22/059). Ship the installer,
#      dispatch deploy.yml, then the reference once that run succeeds.
#  10. The push adds a backend migration numbered at or below the highest one
#      on the base (scripts/migration_order_guard.py). Blocks: a database
#      already past that number, production included, skips it for good while
#      every fresh CI database applies it (0283 landed below a live 0284, and
#      the audit log answered 500 until a repair migration, w4/701), or HEAD
#      holds a `.down.sql`. Blocks: the schema only moves forward, and nothing
#      runs a down migration (w22/m1224).
#  11. A tracked shell script, or a document's shell block, at HEAD passes a
#      production credential in a curl header, user or request body argument, or
#      as an argument of jq, psql, awk, env or kubectl exec
#      (scripts/secret-argv-validate.sh), where `ps` shows it to every local
#      user. Blocks: pass it on stdin or in the environment, to curl through
#      scripts/ops/lib/curl-auth.sh (w3/m472).
#  12. The push changes .pm/ or bex-api's startup passes, and adds a milestone
#      number its own workstream already uses, leaves an open/blocked task with
#      an id: differing from its path, or leaves a one-time startup pass with no
#      open item that deletes it (scripts/pm-board-validate.py --head HEAD).
#      Blocks before push so a rebased .pm filing cannot turn references.yml
#      red on main.
#  13. The push adds a workspace id under .pm/ or docs/ that is neither one of
#      bex's own fixtures (scripts/lib/first_party_workspaces.txt) nor marked
#      `(disposable)` on its line (scripts/workspace_id_guard.py). A warning,
#      never a stop: the board is public, so another tenant's id is hashed or
#      left out (AGENTS.md), but most ids a push adds are disposable QA and
#      drill workspaces.
#  14. The push changes a path cli-test.yml runs on (read from the workflow's
#      own push paths, less those the backend suite of gate 2 already covers)
#      and a step of its job fails, run with CI=true as a hosted runner sets
#      it: scripts/ops/bex-cli-validate.sh, `go test ./...` in lego/cli, and
#      `go test ./internal/cliauth ./internal/api` in lego/backend (left to
#      gate 2 when that runs). Blocks: ed70568c4 turned test (bex CLI) red
#      with a test that fails only under CI=true, and nothing here ran the
#      CLI (w21/117).
#  15. The push changes a file scripts/test_cli_analytics.py or
#      scripts/test_product_analytics.py reads (the two analytics SQL files,
#      the Grafana values, an edited migration) or either test, and they fail
#      against the postgres:17 digest gitops.yml's cli-analytics job pins, in
#      a container of its own that every way out of the gate removes. Blocks:
#      ed1452f75 turned gitops.yml red through scripts/cli-analytics.sql
#      (w21/117).
#  16. A markdown file the push adds or changes is not prettier-clean at HEAD
#      (prettier@3.4.2 with HEAD's .prettierignore and every prettier config,
#      nested ones included), or prettier cannot run.
#      Blocks: docs.yml checks every file after the push, and eight red mains
#      since 2026-10 were formatting.
#  17. A Go file the push adds under lego/ lacks the Apache-2.0 header of
#      lego/operator/hack/boilerplate.go.txt (generated files exempt). Blocks.
#  18. At HEAD, a workflow reads a secret that neither .env.example nor
#      infra/ops.conf knows, or .env.example holds a value or a setting
#      (scripts/env-example-validate.sh --rev HEAD; a local .env's extra names
#      only warn), or agent-facing prose is over its context budget
#      (scripts/agent-context-budget.py --rev HEAD). Blocks: conventions live
#      in checks, and prose must earn its bytes (2026-12-04 ablation).
#  19. A relative link checked by references.yml is broken at HEAD
#      (scripts/docs-links-validate.sh). Check every push since moving any
#      target can break a link in an unchanged document.
#  20. At HEAD, a workflow job that holds a credential (a secret other than
#      GITHUB_TOKEN, or id-token: write) runs a script outside scripts/ops/,
#      sources any other file or builds a Go package
#      (scripts/ops_boundary_guard.py). Blocks: on 2026-12-15 a stolen token
#      changed scripts such jobs run, and one CODEOWNERS line on scripts/ops/
#      can name who approves a change to them. It also fails when CODEOWNERS
#      is missing, leaves out a path whose owners approve changes, or names
#      one person.
#  21. A pushed commit's message, a line the push adds to Markdown under
#      .pm/, docs/ or .claude/ or to an AGENTS.md or CLAUDE.md, or the comment
#      on a line it adds to code names a milestone or task without its
#      workstream instead of as `wN/mN` or `wN/mN/tNNN`
#      (scripts/board_ref_guard.py). Blocks: milestone numbers are per
#      workstream, so a bare one names no one milestone.
#  22. The push changes a path operator-test.yml runs on, or
#      scripts/operator_gate.py, and an operator test it can reach fails
#      (scripts/operator_gate.py selects them): internal/controller's Ginkgo
#      suite, built once and run as CI's four shards at once, and the other
#      tests of the packages it reaches, with the envtest control plane from a
#      cache every run shares. Blocks: 888f91beb6 turned test (operator) red for
#      ten pushes while CI's verdict came over an hour late (w22/m1207). A
#      stopped gate leaves none of their processes (scripts/envtest_procs.py).
#  23. Retired: a line budget for scripts/ (2026-12-22 to 2026-12-23, user
#      decision). Four script commits in five add lines, so it stopped work and
#      rewarded deleting a guard; gate 25 keeps unused scripts out instead.
#  24. At HEAD, an ADR018 divergence or a Render ledger row names no live owner
#      (scripts/adr018-owners.py, scripts/render-ledger-owners.py) and it did at
#      the merge base. Blocks: 24 of references.yml's last 25 red runs failed
#      here, often on a .pm-only push that closed a row's last owner (w1/307).
#      An error the merge base has too only warns: a red main never blocks.
#  25. The push adds a script under scripts/ that nothing runs and
#      scripts/manual-scripts.txt does not list (scripts/script_callers.py,
#      whose whole list gate 32 checks). Blocks: a one-off is not committed, and
#      a script nobody runs rots unseen (user decision 2026-12-23).
#  26. The push changes Go code, a go.mod, go.sum or go.work, or a golangci
#      config, and golangci-lint finds an issue the merge base does not have in
#      a package it changes, on a changed line or not (w4/871), or deadcode
#      finds unreachable code in a module it touches (scripts/go_lint_gate.py),
#      one heavy analysis at a time on the machine (scripts/heavy_lock.py).
#      Blocks: workers ran the full `make lint` by hand instead, and four
#      deadcode runs at once ran the machine out of memory (w22/m1221).
#      go-lint.yml runs all of it after the push. A clean rebase skips it with
#      the suites, but golangci-lint runs again for a module whose
#      .golangci.yml, or the pinned golangci-lint version, the rebase changed
#      (w6/458): a limit main had just lowered was not applied to the push.
#  27. The push changes a path mobile-test.yml runs on (read from the workflow;
#      markdown excluded) and the app's checks fail: the generated GraphQL
#      types match the backend's checked-in schema, then `yarn test` (format,
#      typecheck, lint, unit tests, Expo config), or only the unit tests when
#      nothing under mobile/ changed. CI bundles the apps after the push.
#      Blocks: both red mobile mains between 2026-12-11 and 2026-12-23
#      were stale generated types (5c0fed3358, 81e90a48bc).
#  28. The push carries a fix(ci) commit for a file that another fix(ci) on
#      <base> changed in the last 12 hours (scripts/ci_fix_overlap.py). A
#      warning, never a stop: two sessions that see the same red main can fix
#      it twice, and a rebase then keeps both.
#  29. The first suite about to start finds under 20 GiB free on the disk that
#      holds this gate's worktree or Go's build cache. Blocks, though nothing is
#      wrong with the push: a disk that fills up partway ends a suite with a
#      compiler error that looks like a broken change (w36/054). A push that
#      starts no suite is not asked, and free space that cannot be read only
#      warns. Under 200 GiB on the build cache's disk (its loops add about 250
#      GiB a day) it first removes the Go cache files unused for 24 hours, at
#      most once an hour and in the background while the suites have room, and
#      nothing else (user decision 2026-12-26). A refusal after that cleanup
#      says more files age out every hour, so a later run often passes, and
#      prints a `date gate:` three hours ahead to park on instead.
#      BEX_SHIP_GATES_GOCACHE_GC_GIB moves that limit; 0 never removes any.
#  30. The push changes an edge plugin under deploy/gitops/charts/traefik-plugins,
#      the base Traefik values or the guard, and a plugin's ConfigMap name,
#      which kustomize derives from its files, is not the one the values mount
#      (scripts/traefik-plugin-configmap-guard.sh names the one to set). Blocks:
#      Traefik loads a plugin only at startup, so the edge kept the old code,
#      and gitops (render) failed only after the push (684d63573b, 1767826bed,
#      w8-routine/527).
#  31. The push changes the platform alert rules, the Grafana values or the
#      check, and leaves an alert whose backing series no dashboard draws
#      (scripts/obs-coverage-check.sh, under a second). Blocks: three alerts
#      without a panel turned gitops.yml red in two weeks (fixed by 01794b731e,
#      d3d96a67e9 and 5956e2a1f8). An alert the merge base already left without
#      one only warns. The same for a change to the rules, the dashboards or the
#      scrape configuration that reads a metric its scrape job drops
#      (scripts/obs-scrape-keep-check.sh, under a second; 2b5c499580), or that
#      fails that check's self-test, which edits the keep rules by their text
#      (about 2 seconds; 305a874286 changed one and turned gitops.yml red).
#  32. The push changes a path scripts.yml runs on (read from the workflow),
#      and one of its static checks or a fast script test the push can break
#      fails at HEAD, again when run alone, and not at the merge base
#      (scripts/scripts_gate.py; the tests from run_tests.py --changed, the
#      slowest named and left to CI). The tests in its BY_READS also run when
#      the push changes a file they or their scripts name: w22/m1229's overlay
#      change broke clusterapi-validate.test.sh unseen, and e2753878f's ledger
#      row render-changelog-drift.test.sh (w37/098). Blocks: scripts
#      (test) was the workflow most often red on main, 37 of its newest 200
#      failed runs (w6/m1171). A failure that does not repeat or that the
#      merge base has too only warns; scripts.yml runs everything after the
#      push.
#  33. The push changes an input or the committed copy of a file that a workflow
#      generates again and compares, and at HEAD its generator fails or changes
#      it: the operator's CRDs, role and deepcopy code (`make manifests
#      generate`), lego/go.work.sum, the authz model.json, the email palette or
#      the Kratos courier templates. Seconds, before any suite starts. Blocks:
#      4f955d6da7 passed its gate twice and turned test (operator) red on a type
#      controller-gen cannot read, and the API server drops a field that a stale
#      CRD lacks (w34-routine/664). What the merge base fails too only warns.
#  34. The push changes a GitOps manifest, dashboard or alert rule, or a file
#      gitops-validate.sh reads, and that script or an alert-rule test the push
#      can break fails at HEAD and not at the merge base
#      (scripts/gitops_gate.py; about 40 seconds, beside the suites). Blocks:
#      gitops (render) failed 9 of 100 runs on main, each for something no
#      gate here read (w7/m1099). A failure the merge base has too, a missing
#      tool and a network failure only warn; gitops.yml runs everything after
#      the push.
#  35. The push changes what Argo CD rolls the edge from (the Traefik image pin
#      and settings in deploy/gitops/base/values/traefik.values.yaml, an edge
#      plugin under deploy/gitops/charts/traefik-plugins), the routes and
#      budgets in deploy/gitops/charts/kratos-submit-limits or the edge's tests,
#      and one of those tests fails or does not run on the pinned image
#      (scripts/edge-tests.sh: the operator's Test…OnTheDeployedTraefik
#      functions and scripts/test_edge_*.py in Docker, about two minutes beside
#      the suites). Blocks, also when Docker cannot run them: Argo CD syncs
#      main by itself and rolls the edge within minutes, so CI after the push
#      is too late, and nothing ran the Go tests (w37/075). test (edge) runs
#      them after the push and before each deploy.
#  36. The push changes the agent driver (lego/agent-image/driver, markdown
#      excluded), the agents agent-profiles.json pins or the script that runs
#      the driver's tests, and one of those tests fails
#      (scripts/agent-driver-tests.sh, which test (backend) runs too, three
#      to seven minutes beside the suites). Blocks, also when npm cannot
#      install the pinned agents: a test that failed only in CI stopped a
#      production deploy, and nothing here ran the driver's tests (w6/489).
#
# Gates 2, 3, 5, 6, 14, 15, 19, 20, 22, 24, 25, 26, 27, 30, 31, 32, 33, 34, 35 and 36 and the gofmt check run in a detached worktree at HEAD,
# never in the working tree: a gate run beside an edit in progress tested the
# edit (a false failure), and an uncommitted file a test needed would pass a
# push whose commit lacks it. One worktree per checkout, reused so Go's build
# cache and dashboard/node_modules stay warm across pushes. Passing heavy-suite
# verdicts last BEX_SHIP_GATES_CACHE_TTL seconds (default 3600), and every run
# deletes the expired ones. Gate 2
# compares the last passing backend tree to HEAD package by package, or the
# push's base when it has none, and runs only the changed packages and their
# importers; a shared input (types, a migration, go.mod, ...) runs them all,
# as does BEX_SHIP_GATES_NO_CACHE=1. Gates
# 3, 5, 14, 15, 22 and 27 hash their complete input sets. Only a different commit
# can reuse results. Same-HEAD runs and BEX_SHIP_GATES_NO_CACHE=1 run fresh.
# A push whose own change (its diff from the merge base, hunk positions and
# blob ids left out) already passed within the TTL reruns no suite at all: a
# clean rebase over <base>'s newer commits leaves that change as it was, and
# those commits are CI's to test after the push (deploy.yml tests again before
# it builds an image), so a race to push costs the fast gates, in seconds, and
# never a suite run (user decision 2026-12-20). A resolved conflict or a new
# commit changes the own change, and every suite it reaches runs again.
# A gate already running from this checkout makes the next one use a
# throwaway worktree.
# Every Go command here builds with -trimpath, which leaves the checkout's
# directory out of a build's cache key, so the gate of one checkout reuses what
# another's compiled (w36/055). A test finds its files from its package
# directory, which go test runs it in: under -trimpath, runtime.Caller names no
# file on disk.
# Gates 30, 32 and 34 read YAML with the yq version gitops.yml pins, not the
# caller's. It is built once per version, beside the worktrees, for every
# checkout's gate; when it cannot be, they warn and use the caller's.
# BEX_SHIP_GATES_TREE overrides the worktree path.
#
#   bash scripts/ship-gates.sh [--fixes-red-main] <base-ref>   # e.g. origin/main
#   bash scripts/ship-gates.sh --detach [--fixes-red-main] <base-ref>
#   bash scripts/ship-gates.sh --status
#   bash scripts/ship-gates.sh --wait SECONDS
#   bash scripts/ship-gates.sh --stop
#
# --detach (w2/133): a gate can outlast a caller's foreground limit (Bash caps
# one at 10 minutes), so --detach starts the same run in the background, prints
# the status file and returns at once with exit 0 (3 when a detached run of
# this repository is already running, 2 on bad usage). The run's output goes to
# the log named in the status file. In the middle of a rebase, merge or
# cherry-pick neither it nor a foreground run starts: exit 1, with the status
# file left as it was. --status prints the status file and exits:
#   0  state=passed and tree= is the tree of the current HEAD
#   1  state=failed, with the suites that failed named on a last line, or
#      state=passed for a tree other than HEAD's (stale: the HEAD moved or was
#      rebased since; run the gate again)
#   2  state=running
#   3  no detached run has been recorded for this repository
# Read the verdict from this exit status, never from a pipeline's.
# --wait SECONDS (w36/044) is a --status that first waits, up to SECONDS, for
# the run to leave state=running. It prints what --status prints then and exits
# the same way, so exit 2 means still running: wait again. With no live run it
# returns at once. Bad usage also exits 2, with the usage on stderr and no
# state= line. The callers' instructions say --wait 270, one to a request: a
# subagent's prompt cache lasts 5 minutes. From 2026-12-20 to 2026-12-28, 701 of
# the 706 requests of /loopx workers that followed a tool wait of over 5 minutes
# wrote the whole context again, 334,000 tokens at the mean, and 682 of those
# waits were several calls chained in one request; of the 4,781 that followed a
# wait of 2 to 4.8 minutes, 5 did.
# --stop ends the recorded run, detached or not, with every suite it started and
# all those started (scripts/lib/suite-groups.sh; a closed terminal and Ctrl-C
# do the same to a run in it), waits up to two minutes for that and prints the
# status: exit 0 when no run is
# left, also when none was running, and 2 while one still is. The run is then
# state=failed, exit=143. It sends TERM to pid=, which does the same by hand;
# a KILL there would leave a detached gate running.
#
# Status file: <dir>/<repo id>.status, where <dir> is $BEX_SHIP_GATES_STATUS_DIR
# or ${XDG_CACHE_HOME:-$HOME/.cache}/bex-ship-gates and <repo id> is the first 8
# hex digits of SHA-1 of the repository's `git rev-parse --git-common-dir`
# (physical path, no newline); $BEX_SHIP_GATES_STATUS_FILE names the file
# itself. One `key=value` per line, written atomically, keys in this order:
#   state=    running | passed | failed
#   run=      a token unique to this run
#   pid=      pid of the process that runs the gate, or for a detached run
#             waits for it and passes TERM on; a running state whose pid is
#             gone is reported as failed with exit=255 (the run was killed)
#   head=     commit SHA the run started on
#   tree=     tree SHA of that commit (the input the verdict is for)
#   base=     the <base-ref> argument
#   started=  epoch seconds
#   finished= epoch seconds; empty while running
#   exit=     the gate's exit status; empty while running
#   log=      absolute path of the run's stdout+stderr
# Gates run against HEAD's committed tree, so a verdict holds for exactly that
# tree= and for no other.
#
# A foreground run (no --detach) records its verdict in the same file (w2/134),
# with log= empty, unless a live run already owns the file. The pre-push hook
# (scripts/githooks/pre-push, installed by scripts/install-git-hooks.sh) asks
# `loopx-guard.py pushcheck` for a state=passed whose base= is origin/main and
# whose tree= is that of the pushed commit; a run with another base proves
# nothing about a push to main and does not count.
set -euo pipefail

case " ${GOFLAGS:-} " in
  *" -trimpath "*) ;;
  *) export GOFLAGS="${GOFLAGS:+$GOFLAGS }-trimpath" ;;
esac

fixes_red_main=0
detach=0
status_only=0
stop=0
wait_for="" # seconds; set by --wait and --stop only
base=""
child_args=()
usage_bad=0
while [ $# -gt 0 ]; do
  arg=$1
  shift
  case "$arg" in
    --fixes-red-main) fixes_red_main=1; child_args+=("$arg") ;;
    --detach) detach=1 ;;
    --status) status_only=1 ;;
    --stop) status_only=1 stop=1 wait_for=120 ;;
    --wait)
      status_only=1 wait_for=${1:-}
      [ $# = 0 ] || shift
      case "$wait_for" in "" | *[!0-9]* | ???????*) usage_bad=1 ;; esac
      ;;
    *) base=$arg; child_args+=("$arg") ;;
  esac
done
if [ "$status_only" = 1 ]; then
  [ "$detach" = 0 ] && [ "$fixes_red_main" = 0 ] && [ -z "$base" ] || usage_bad=1
else
  [ -n "$base" ] || usage_bad=1
fi
if [ "$usage_bad" = 1 ]; then
  echo "usage: $0 [--detach] [--fixes-red-main] <base-ref> | $0 --status | $0 --wait SECONDS | $0 --stop" >&2
  exit 2
fi
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

status_common=$(cd "$(git rev-parse --git-common-dir)" && pwd -P)
status_dir=${BEX_SHIP_GATES_STATUS_DIR:-"${XDG_CACHE_HOME:-$HOME/.cache}/bex-ship-gates"}
status_file=${BEX_SHIP_GATES_STATUS_FILE:-"$status_dir/$(printf '%s' "$status_common" | shasum | cut -c1-8).status"}
status_get() { sed -n "s/^$1=//p" "$status_file" 2>/dev/null | head -n 1; }
status_pid_alive() { [ -n "$1" ] && [ "$1" -gt 0 ] 2>/dev/null && kill -0 "$1" 2>/dev/null; }
status_live() { [ "$(status_get state)" = running ] && status_pid_alive "$(status_get pid)"; }
status_write() { # state finished [exit] — writes the file from the st_* variables
  local tmp
  tmp=$(mktemp "$(dirname "$status_file")/.status.XXXXXX")
  printf 'state=%s\nrun=%s\npid=%s\nhead=%s\ntree=%s\nbase=%s\nstarted=%s\nfinished=%s\nexit=%s\nlog=%s\n' \
    "$1" "$st_run" "$st_pid" "$st_head" "$st_tree" "$st_base" "$st_started" "$2" "${3:-}" "$st_log" >"$tmp"
  mv "$tmp" "$status_file"
}
status_load() {
  st_run=$(status_get run) st_pid=$(status_get pid) st_head=$(status_get head) st_tree=$(status_get tree)
  st_base=$(status_get base) st_started=$(status_get started) st_log=$(status_get log)
}
if [ "$status_only" = 1 ]; then
  [ -f "$status_file" ] || {
    echo "state=none (no detached ship-gates run recorded for this repository)"
    [ "$stop" = 1 ] && exit 0
    exit 3
  }
  if [ "$stop" = 1 ] && status_live; then
    kill -TERM "$(status_get pid)" 2>/dev/null || true
  fi
  if [ -n "$wait_for" ]; then
    wait_until=$((SECONDS + 10#$wait_for))
    while status_live && [ "$SECONDS" -lt "$wait_until" ]; do sleep 1; done
  fi
  # A run records its verdict just before its process ends, so the state is read
  # again once the process is gone: only a killed run still says running.
  if ! status_live && [ "$(status_get state)" = running ]; then
    status_load
    status_write failed "$(date +%s)" 255
  fi
  state=$(status_get state)
  cat "$status_file"
  [ "$stop" = 0 ] || [ "$state" = running ] || exit 0
  case "$state" in
    running) exit 2 ;;
    passed) [ "$(status_get tree)" = "$(git rev-parse 'HEAD^{tree}')" ] && exit 0
      echo "stale: HEAD's tree is $(git rev-parse 'HEAD^{tree}'), the verdict is for another" ;;
    # A stopped run (129, 130, 143) or a killed one (255) judged no suite.
    failed) case "$(status_get exit)" in
        129 | 130 | 143 | 255) ;;
        *) grep '^ship-gates: failed suites: ' "$(status_get log)" 2>/dev/null | tail -n 1 || true ;;
      esac ;;
  esac
  exit 1
fi
# In the middle of a rebase, merge or cherry-pick HEAD is not yet the change to
# push: after a pull that stopped on a conflict it is <base>, and a run started
# then passed <base>. Git keeps the state of each in this checkout's own git
# directory, which in a linked worktree is not .git. A series of picks whose
# current one was committed by hand has only its sequencer left.
for unfinished in rebase-merge:rebase rebase-apply/applying:am rebase-apply:rebase MERGE_HEAD:merge \
  CHERRY_PICK_HEAD:cherry-pick REVERT_HEAD:revert sequencer:cherry-pick; do
  [ -e "$(git rev-parse --git-path "${unfinished%:*}")" ] || continue
  op=${unfinished#*:}
  echo "ship-gates: not started: a git $op is in progress in $root, so HEAD is not the change you will push. Resolve what git status lists and run git $op --continue, or drop it with git $op --abort; then start the gate again" >&2
  exit 1
done
# Nothing to push is no reason to stop, but the pass would read as one for a
# change that is not committed yet. A base that does not exist fails below.
if [ "$(git rev-list --count "$base..HEAD" 2>/dev/null || true)" = 0 ]; then
  echo "ship-gates: warning: HEAD has no commit that $base lacks, so this run tests no change of yours; commit it first" >&2
fi
if [ "$detach" = 1 ]; then
  mkdir -p "$(dirname "$status_file")"
  if status_live; then
    echo "ship-gates: a detached run is already running (pid $(status_get pid)); poll it with --status" >&2
    cat "$status_file"
    exit 3
  fi
  st_run="$$-$(date +%s)"
  st_head=$(git rev-parse HEAD)
  st_tree=$(git rev-parse 'HEAD^{tree}')
  st_base=$base
  st_started=$(date +%s)
  st_log="${status_file%.status}.log"
  (
    trap '' HUP
    # Not $BASHPID: macOS's bash 3.2 has none, and set -u would end this subshell.
    st_pid=$(exec sh -c 'echo $PPID')
    status_write running ""
    rc=0
    # Keep the status writer alive on hangup. Give the gate its own session
    # so commands it tests see normal signals, including Python's ignored PIPE.
    # No signal to this process reaches that session, so TERM is passed on, and
    # the gate, a background job for the trap to run at once, ends its suites.
    BEX_SHIP_GATES_DETACHED=1 python3 -B -c '
import os, signal, sys
os.setsid()
for sig in (signal.SIGHUP, signal.SIGPIPE):
    signal.signal(sig, signal.SIG_DFL)
os.execvp("bash", ["bash", *sys.argv[1:]])' "$root/scripts/ship-gates.sh" "${child_args[@]}" >"$st_log" 2>&1 </dev/null &
    gate=$!
    trap 'kill -TERM "$gate" 2>/dev/null || true' TERM
    wait "$gate" || rc=$?
    while kill -0 "$gate" 2>/dev/null; do # the trap ended that wait early
      rc=0
      wait "$gate" || rc=$?
    done
    if [ "$rc" = 0 ]; then status_write passed "$(date +%s)" 0; else status_write failed "$(date +%s)" "$rc"; fi
  ) >/dev/null 2>&1 </dev/null &
  disown $! 2>/dev/null || true
  for _ in $(seq 1 100); do
    [ "$(status_get run)" = "$st_run" ] && break
    sleep 0.1
  done
  [ "$(status_get run)" = "$st_run" ] || {
    echo "ship-gates: the detached run did not record its status" >&2
    exit 1
  }
  cat "$status_file"
  exit 0
fi

# A foreground run records its verdict in the same status file (w2/134), so the
# pre-push hook (scripts/githooks/pre-push, loopx-guard.py pushcheck) accepts a
# push after either way of running the gate. It leaves alone a status file
# whose run is still live (a detached run, or another foreground one) and the
# detached child, whose wrapper writes the verdict.
status_finish() { :; }
if [ -z "${BEX_SHIP_GATES_DETACHED:-}" ] && mkdir -p "$(dirname "$status_file")" 2>/dev/null \
  && ! status_live; then
  st_run="$$-$(date +%s)" st_pid=$$ st_head=$(git rev-parse HEAD) st_tree=$(git rev-parse 'HEAD^{tree}')
  st_base=$base st_started=$(date +%s) st_log=""
  status_write running "" 2>/dev/null || true
  status_finish() { # <exit status of the run>
    if [ "$(status_get run)" = "$st_run" ]; then
      if [ "$1" = 0 ]; then status_write passed "$(date +%s)" 0; else status_write failed "$(date +%s)" "$1"; fi
    fi 2>/dev/null || true
  }
  trap 'status_finish $?' EXIT
fi

# A non-interactive shell on a dev host may lack the ~/.local/toolchains Node,
# Go and render tools (w36/001): append them when npx, yarn, go, or gate 30's
# kubectl or yq is missing, after PATH, so a caller's own tools still win.
# shellcheck source=lib/toolchains-path.sh
. "$root/scripts/lib/toolchains-path.sh"
toolchains_path npx yarn go kubectl yq
# No suite here needs a registry login (CI has none), so no pull asks the
# caller's credential store: on a Mac that opens a password dialog.
# shellcheck source=lib/helm-isolated.sh
. "$root/scripts/lib/helm-isolated.sh"
isolate_docker

# One GraphQL request reads every workflow. It costs one point of a budget of
# its own, where two REST calls a workflow used up the hourly limit that every
# session of one GitHub user shares, and the gate then shipped without knowing
# whether main was red (w36/051). It takes each workflow's newest runs and no
# branch filter: that turns GitHub's run listing into a search, which can answer
# with a page of only old runs (it once blocked a green main on a month-old
# failure). These workflows also run on pull requests and manual dispatches, so
# filter the branch and event here and take the newest verdict by createdAt; the
# verdict filter is ci-red-streak.sh's. A batched deploy run that deploys
# nothing concludes success, so the suites, which since then run in their own
# workflows, are read directly.
red_main=0
ci_answer=$(mktemp)
workflows="deploy.yml $(python3 -B scripts/ci_test_inputs.py --suites)"
ci_params="" ci_reads="" ci_args=() n=0
for workflow in $workflows; do # gh fills in {owner} and {repo} from the git remote
  ci_params="$ci_params \$w$n: URI!"
  ci_reads="$ci_reads w$n: resource(url: \$w$n) { ...newest }"
  ci_args+=(-F "w$n=https://github.com/{owner}/{repo}/actions/workflows/$workflow")
  n=$((n + 1))
done
# gh exits 1 when the answer carries an error, and still prints what was read.
read_ci() { # <answer file>; gh's stderr goes to <answer file>.err
  gh api graphql "${ci_args[@]}" -f query="query($ci_params) {$ci_reads }
  fragment newest on Workflow { runs(first: 20, orderBy: {field: CREATED_AT, direction: DESC}) { nodes {
    event createdAt url checkSuite { status conclusion branch { name } commit { oid } }
  } } }" >"$1" 2>"$1.err" || true
}
read_ci "$ci_answer"
# An exported GH_TOKEN or GITHUB_TOKEN that GitHub refuses hides gh's own
# keyring login, so every read answers 401 and the gate cannot tell a red main.
# Read again without them; when that answers, this run drops them for every
# later gh call too, as loopx-guard.py's gh_json does.
if grep -q 'HTTP 401' "$ci_answer.err" && [ -n "${GH_TOKEN:-}${GITHUB_TOKEN:-}" ]; then
  (unset GH_TOKEN GITHUB_TOKEN && read_ci "$ci_answer.retry")
  if [ -s "$ci_answer.retry" ] && ! grep -q 'HTTP 401' "$ci_answer.retry.err"; then
    mv "$ci_answer.retry" "$ci_answer"
    mv "$ci_answer.retry.err" "$ci_answer.err"
    unset GH_TOKEN GITHUB_TOKEN
    echo "ship-gates: GitHub refused the exported GH_TOKEN/GITHUB_TOKEN, so this run uses gh's own login (fix or unset the variable in your shell)" >&2
  fi
  rm -f "$ci_answer.retry" "$ci_answer.retry.err"
fi
# Repository security settings (w3/m365): a warning, never a stop. Push
# protection is readable only with an admin token, which shippers hold and the
# daily github-repo-security-drift workflow's GITHUB_TOKEN does not, so this is
# where it is checked in full. It runs in the background, one try per call, and
# is read at the end; an unreadable answer (no gh, no network) is quiet. It
# starts after the CI read, so it uses the login that read answered with.
security_out=$(mktemp)
GH_RETRY_ATTEMPTS=1 bash scripts/github-repo-security-drift.sh >"$security_out" 2>/dev/null &
security_pid=$!
unread="" n=0
for workflow in $workflows; do
  latest=$(jq -r --arg read "w$n" '.data[$read].runs.nodes | if type != "array" then "unread" else
      map(select(.event != "pull_request") | .checkSuite + {createdAt, url}
        | select(.branch.name == "main" and .status == "COMPLETED"
            and (.conclusion | IN(null, "CANCELLED", "SKIPPED", "NEUTRAL") | not)))
      | max_by(.createdAt) | if . == null then "none"
        else "\(.conclusion | ascii_downcase) \(.commit.oid[0:9]) \(.createdAt) \(.url)" end
    end' "$ci_answer" 2>/dev/null) || latest=""
  n=$((n + 1))
  read -r conclusion sha created url <<<"${latest:-unread}"
  case "$conclusion" in
    unread) unread="$unread $workflow" ;;
    none) [ "$workflow" != deploy.yml ] || echo "ship-gates: warning: no completed deploy run on main to judge" >&2 ;;
    failure | timed_out | startup_failure)
      echo "ship-gates: warning: main is red — $workflow run for $sha (created $created) ended $conclusion: $url" >&2
      red_main=1
      ;;
  esac
done
if [ -n "$unread" ]; then
  unread_why=$(head -n 1 "$ci_answer.err")
  [ -n "$unread_why" ] || [ ! -s "$ci_answer" ] || unread_why="GitHub knows no such workflow"
  echo "ship-gates: warning: could not read main's CI status for$unread: ${unread_why:-gh printed nothing} (if gh asks for a login: an invalid GH_TOKEN hides a keyring one, see \`gh auth status\`)" >&2
fi
rm -f "$ci_answer" "$ci_answer.err"
if [ "$red_main" = 1 ]; then
  if [ "$fixes_red_main" = 1 ]; then
    echo "ship-gates: this push is marked as the fix; shipping" >&2
  else
    echo "ship-gates: fix CI first if you can (ship the fix alone, then resume); if it cannot be fixed now, ship anyway — never stop or wait" >&2
  fi
fi

bash scripts/repo-artifact-guard.sh "$base"
bash scripts/secret-argv-validate.sh HEAD
bash scripts/kind-kubeconfig-validate.sh HEAD

leak_rc=0
bash scripts/gitleaks.sh "$base..HEAD" || leak_rc=$?
if [ "$leak_rc" = 1 ]; then
  echo "ship-gates: a commit in this push carries what looks like a credential (findings above, redacted): remove it from the unpushed commits and rotate it if it is real; if its shape is never a credential, allowlist that shape in .gitleaks.toml with the reason" >&2
  exit 1
elif [ "$leak_rc" != 0 ]; then
  echo "ship-gates: the secret scan could not run; unscanned commits are not pushed" >&2
  exit 1
fi
# Captured, not piped: under pipefail an early-exiting grep can SIGPIPE git.
messages=$(git log --format=%B "$base"..HEAD)
if grep -qiE '\[(skip ci|ci skip|no ci|skip actions|actions skip)\]' <<<"$messages"; then
  echo "ship-gates: a commit message in this push carries a skip-CI marker, so GitHub would run no workflow for the push; reword it" >&2
  exit 1
fi
python3 -B scripts/board_ref_guard.py "$base" HEAD
python3 -B scripts/manifest_flag_guard.py "$base" HEAD
python3 -B scripts/manifest_secret_guard.py "$base" HEAD
python3 -B scripts/migration_order_guard.py "$base" HEAD
if [ -n "$(git diff --name-only "$base"...HEAD -- .pm lego/backend/cmd/api/startup_passes.go)" ]; then
  python3 -B scripts/pm-board-validate.py --base "$base" --head HEAD >&2
fi
# Gate 13 warns only; the guard names each id itself.
python3 -B scripts/workspace_id_guard.py "$base" HEAD || true
# So does gate 28, on every run, the one after a lost push race included.
python3 -B scripts/ci_fix_overlap.py "$base" HEAD || true

# Gate 16: markdown this push changes is prettier-clean at HEAD, as docs.yml
# checks every file after the push (eight red mains since 2026-10 were
# formatting). One prettier run over HEAD's copies of those files, with HEAD's
# .prettierignore and configs, in a directory of its own; a prettier that
# cannot run fails the gate rather than passing unchecked markdown.
md_changed=()
while IFS= read -r -d '' f; do md_changed+=("$f"); done \
  < <(git diff -z --name-only --diff-filter=ACMR "$base"...HEAD -- '*.md')
if [ "${#md_changed[@]}" -gt 0 ]; then
  (
    md_tree=$(mktemp -d)
    trap 'rm -rf "$md_tree"' EXIT
    while IFS= read -r -d '' f; do
      mkdir -p "$md_tree/$(dirname "$f")"
      git show "HEAD:$f" >"$md_tree/$f"
    done < <(
      printf '%s\0' "${md_changed[@]}"
      # Every config prettier resolves, nested ones included: the empty
      # mobile/.prettierrc (defaults), not the root's proseWrap, governs
      # mobile/*.md, as it does for docs.yml's run from the checkout root.
      git ls-tree -r -z --name-only HEAD | tr '\0' '\n' \
        | grep -E '(^|/)(\.prettierrc(\.[a-z0-9]+)?|prettier\.config\.[a-z]+|\.editorconfig|package\.(json|yaml))$|^\.prettierignore$' \
        | tr '\n' '\0' || true
    )
    md_rc=0
    md_out=$(cd "$md_tree" && npx --yes prettier@3.4.2 --check -- "${md_changed[@]}" 2>&1) || md_rc=$?
    # Prettier exits 1 for unformatted files, but npx also exits 1 when it
    # cannot fetch prettier at all: only exit 1 with files named is a diff.
    unformatted=$(sed -n 's/^\[warn\] /  /p' <<<"$md_out" | grep -v 'Code style issues' || true)
    if [ "$md_rc" = 1 ] && [ -n "$unformatted" ]; then
      echo "ship-gates: prettier would change these files; run bash scripts/prettier-md.sh on them and amend:" >&2
      printf '%s\n' "$unformatted" >&2
      exit 1
    elif [ "$md_rc" != 0 ]; then
      echo "ship-gates: prettier could not check the markdown this push changes (exit $md_rc); unchecked markdown is not pushed:" >&2
      printf '%s\n' "$md_out" | tail -5 >&2
      exit 1
    fi
  ) || exit 1
fi
# Gate 17: a Go file this push adds carries the Apache-2.0 header
# (lego/operator/hack/boilerplate.go.txt); generated files are exempt.
go_unlicensed=()
while IFS= read -r -d '' f; do
  # sed, not head: an early exit would SIGPIPE git show under pipefail.
  if ! git show "HEAD:$f" | sed -n '1,20p' | grep -qE 'Licensed under the Apache License|^// Code generated'; then
    go_unlicensed+=("$f")
  fi
done < <(git diff -z --name-only --diff-filter=A "$base"...HEAD -- 'lego/*.go')
if [ "${#go_unlicensed[@]}" -gt 0 ]; then
  echo "ship-gates: new Go files lack the Apache-2.0 header; prepend lego/operator/hack/boilerplate.go.txt (YEAR → $(date +%Y)) and amend:" >&2
  printf '  %s\n' "${go_unlicensed[@]}" >&2
  exit 1
fi
# Gate 18: at HEAD, .env.example or infra/ops.conf knows every workflow secret,
# and .env.example holds nothing but secrets' names; agent-facing prose stays within its
# context budget. Both read HEAD's git objects, never the working tree.
bash scripts/env-example-validate.sh --rev HEAD >/dev/null
python3 -B scripts/agent-context-budget.py --rev HEAD

# Which gates this push needs, from git objects only. Captured, not piped into
# grep: under pipefail an early-exiting grep can SIGPIPE git and make a large
# change look like no change. A bad base fails the assignment, and set -e
# fails the gate closed.
go_changed=$(git diff --name-only --diff-filter=ACMR "$base"...HEAD -- 'lego/*.go')
backend_changed=$(git diff --name-only "$base"...HEAD -- lego/backend lego/types deploy/gitops/authz scripts/backend_gate.py ':(exclude)*.md')
graphql_schema=lego/backend/internal/api/testdata/schema.graphql
dashboard_changed=$(git diff --name-only "$base"...HEAD -- dashboard "$graphql_schema" ':(exclude)*.md')
# What of it can change the built server: everything but the tests, their
# fixtures, the shared test setup and the schema, whose types lint checks.
dashboard_built=$(grep -vE '\.(test|spec)\.[cm]?[jt]sx?$|/__tests__/|^dashboard/src/test/|^lego/' <<<"$dashboard_changed" || true)
all_changed=$(git diff --name-only "$base"...HEAD)
# The settings deploy.yml builds the image with are in the built server too.
if grep -qxF .github/workflows/deploy.yml <<<"$all_changed"; then
  image_env=$(python3 -B scripts/dashboard_image_env.py --rev HEAD)
  if [ "$image_env" != "$(python3 -B scripts/dashboard_image_env.py --rev "$(git merge-base "$base" HEAD)" 2>/dev/null)" ]; then
    dashboard_changed+=$'\n'.github/workflows/deploy.yml
    dashboard_built+=$'\n'.github/workflows/deploy.yml
  fi
fi
# The suite definitions and the native source list come from their modules (no
# copy to drift), captured first so a broken module fails the gate closed.
suite_inputs_changed=$(python3 -B scripts/ci_test_inputs.py --affected <<<"$all_changed")
native_sources=$(python3 -B .github/scripts/native-common-qualify.py source-paths)
native_changed=$({
  grep -xF -f <(printf '%s\n' "$native_sources") <<<"$all_changed"
  grep -E '^\.github/(scripts/[^/]*native[^/]*|workflows/native-[^/]*)$' <<<"$all_changed"
} || true)
# Gate 14: the paths cli-test.yml runs on, from the workflow itself so a path
# added there is never missed here, less what gate 2 covers: the backend suite
# runs lego/backend/internal and the authz model in full, and the CLI suite
# reads none of it.
cli_triggered=$(python3 -B scripts/ci_test_inputs.py --triggered .github/workflows/cli-test.yml <<<"$all_changed")
cli_changed=$(grep -vxF -f <(printf '%s\n' "$backend_changed") <<<"$cli_triggered" || true)
# Gate 22: the paths operator-test.yml runs on, from the workflow itself, and
# the selector; scripts/operator_gate.py picks the tests they reach.
operator_changed=$(python3 -B scripts/ci_test_inputs.py --triggered .github/workflows/operator-test.yml <<<"$all_changed")
grep -qxF scripts/operator_gate.py <<<"$all_changed" && operator_changed+=$'\n'scripts/operator_gate.py
# Gate 27: the paths mobile-test.yml runs on, from the workflow itself.
mobile_changed=$(python3 -B scripts/ci_test_inputs.py --triggered .github/workflows/mobile-test.yml <<<"$all_changed" \
  | sed '/\.md$/d')
# Gate 26: the packages golangci-lint checks and the modules deadcode analyses.
go_lint_plan=$(python3 -B scripts/go_lint_gate.py "$base" HEAD)
# Gate 32: the paths scripts.yml runs on, from the workflow itself.
scripts_changed=$(python3 -B scripts/ci_test_inputs.py --triggered .github/workflows/scripts.yml <<<"$all_changed")
# Gate 34: the paths gitops.yml runs on; scripts/gitops_gate.py narrows them.
gitops_changed=$(python3 -B scripts/ci_test_inputs.py --triggered .github/workflows/gitops.yml <<<"$all_changed")
# Gate 30: the edge plugins, the values that mount their ConfigMaps and the guard.
traefik_plugins_changed=$(git diff --name-only "$base"...HEAD -- deploy/gitops/charts/traefik-plugins \
  deploy/gitops/base/values/traefik.values.yaml scripts/traefik-plugin-configmap-guard.sh)
# Gate 35: what Argo CD rolls the edge from, and the edge's tests.
edge_changed=$(git diff --name-only "$base"...HEAD -- deploy/gitops/base/values/traefik.values.yaml \
  deploy/gitops/charts/traefik-plugins deploy/gitops/charts/kratos-submit-limits 'lego/operator/internal/controller/*_traefik_test.go' \
  'scripts/test_edge_*.py' scripts/edge-tests.sh)
# Gate 36: the agent driver, the agents it is tested with, and what tests it.
driver_changed=$(git diff --name-only "$base"...HEAD -- lego/agent-image/driver \
  lego/backend/internal/agentsession/agent-profiles.json scripts/agent-driver-tests.sh ':(exclude)*.md')
# Gate 31: what scripts/obs-coverage-check.sh reads, and the check.
alert_panel_inputs=(deploy/gitops/base/rules/alerting_rules.yml deploy/gitops/base/values/grafana.values.yaml
  scripts/obs-coverage-check.sh)
alert_panels_changed=$(git diff --name-only "$base"...HEAD -- "${alert_panel_inputs[@]}")
# Its readers are most of the tree, which would run it on nearly every push:
# only the rules, the dashboards and the scrape configuration start it.
scrape_keep_changed=$(git diff --name-only "$base"...HEAD -- deploy/gitops/base/prometheus.yaml \
  deploy/gitops/base/rules/alerting_rules.yml deploy/gitops/base/values/grafana.values.yaml \
  scripts/obs-scrape-keep-check.sh scripts/obs-scrape-keep-check.test.sh)
# Gate 33: what each generator reads and the copy it writes. controller-gen
# reads the types, and markers in any file of the operator: those that hold one
# on either side of the change, as a marker removed changes a copy too. Of the
# courier templates only the copy counts, as gate 2 tests their Go source.
marker_files=$(git grep -lF '+kubebuilder' "$(git merge-base "$base" HEAD)" HEAD -- 'lego/operator/*.go' | sed 's/^[^:]*://' || true)
codegen_changed=$({
  git diff --name-only --no-renames "$base"...HEAD -- lego/types lego/operator/{Makefile,go.mod,go.sum,hack/boilerplate.go.txt} \
    lego/operator/config/{crd/bases,rbac/role.yaml,webhook/manifests.yaml} ':(exclude)*.md' ':(exclude)*_test.go'
  git diff --name-only --no-renames "$base"...HEAD -- 'lego/operator/*.go' ':(exclude)*_test.go' | grep -xF -f <(printf '%s\n' "$marker_files")
} || true)
go_work_changed=$(git diff --name-only "$base"...HEAD -- lego/go.work lego/go.work.sum 'lego/*/go.mod' 'lego/*/go.sum')
authz_changed=$(git diff --name-only "$base"...HEAD -- deploy/gitops/authz/model.fga deploy/gitops/authz/model.json)
email_brand=(dashboard/src/style.css dashboard/scripts/generate-email-brand.mjs lego/backend/internal/email/brand_gen.go)
email_brand_changed=$(git diff --name-only "$base"...HEAD -- "${email_brand[@]}")
courier_templates=deploy/gitops/base/values/kratos-email-templates.values.yaml
courier_changed=$(git diff --name-only "$base"...HEAD -- "$courier_templates")
# Gate 15: what the cli-analytics job's two test files read. gitops.yml's own
# paths are all of lego/, scripts/ and deploy/ and would start Postgres on
# nearly every push. The tests apply a fixed list of migrations, so only an
# edit of an existing one is a read, never a new migration.
analytics_changed=$({
  git diff --name-only "$base"...HEAD -- scripts/cli-analytics.sql scripts/product-analytics.sql \
    scripts/test_cli_analytics.py scripts/test_product_analytics.py deploy/gitops/base/values/grafana.values.yaml
  git diff --name-only --diff-filter=MDR "$base"...HEAD -- lego/backend/internal/store/migrations
})
# What this push itself changes, wherever it sits on <base>: its diff from the
# merge base without the blob ids and hunk positions (function names included)
# that a rebase over commits elsewhere moves. Three lines of context stay, so
# an edit next to this push's own lines counts as a change to it. sed reads
# everything, so pipefail sees git's status and a bad base fails the gate.
own_change=$(git diff --binary --no-renames --no-color --no-ext-diff --no-textconv "$base"...HEAD \
  | sed -E '/^index /d; s/^@@ .*/@@/' | shasum -a 256 | cut -d' ' -f1)

# The longest any one step that can wait on Docker or a test may run, so a
# hung pull, container or test cannot hang the gate; 15 minutes covers a cold
# pull of the Postgres image.
step_timeout=${BEX_SHIP_GATES_STEP_TIMEOUT:-900}
# timeout(1) is not on macOS: run a command for at most <seconds>, then kill it
# and fail 124 as timeout does.
bounded() {
  python3 -B -c 'import subprocess, sys
try:
    sys.exit(subprocess.run(sys.argv[2:], timeout=float(sys.argv[1])).returncode)
except subprocess.TimeoutExpired:
    shown = " ".join(sys.argv[2:4])
    print(f"ship-gates: {shown} ... still running after {sys.argv[1]}s; killed", file=sys.stderr)
    sys.exit(124)
except OSError as exc:
    print(f"ship-gates: cannot run {sys.argv[2]}: {exc}", file=sys.stderr)
    sys.exit(127)' "$@"
}

# How the suites start and how a stopped gate ends them; sets gate_pid.
# shellcheck source=lib/suite-groups.sh
. "$root/scripts/lib/suite-groups.sh"
tree=""
lock=""
throwaway=""
analytics_db=""
backend_deps_tree=""
backend_deps_state=""
backend_pid=""
dashboard_pid=""
analytics_pid=""
cli_pid=""
native_pid=""
mobile_pid=""
operator_pid=""
go_lint_pid=""
scripts_pid=""
gitops_pid=""
edge_pid=""
driver_pid=""
interrupted=0
on_signal() { # <exit status>
  local pid
  # A suite being started is recorded first; start_suite then calls this again.
  [ -z "$suite_starting" ] || { suite_starting=$1; return 0; }
  trap - INT TERM HUP
  interrupted=1
  # The operator tests and gates 32, 34, 35 and 36, which start_apart started,
  # end what they started themselves, test containers included.
  for pid in "$operator_pid" "$scripts_pid" "$gitops_pid" "$edge_pid" "$driver_pid"; do
    [ -z "$pid" ] || kill -TERM "$pid" 2>/dev/null || true
  done
  signal_suites TERM
  exit "$1"
}
release_tree() {
  # Keep the detached candidate and its lock until any still-running suite
  # has finished using them, including on an interrupted check.
  local pid deps_state=""
  [ "$interrupted" = 0 ] || end_suites
  for pid in "$backend_pid" "$dashboard_pid" "$analytics_pid" "$cli_pid" "$native_pid" "$mobile_pid" "$operator_pid" "$go_lint_pid" "$scripts_pid" "$gitops_pid" "$edge_pid" "$driver_pid"; do
    [ -z "$pid" ] || wait "$pid" || true
  done
  [ -z "$suite_marks" ] || rm -rf "$suite_marks"
  # Backstop teardown for backend-test-deps (e.g. if run_backend_checks was
  # killed before its own EXIT trap ran, or on a throwaway worktree before
  # $throwaway is deleted so the hashed stack name still resolves).
  if [ -n "$backend_deps_state" ] && [ -f "$backend_deps_state" ]; then
    deps_state=$(cat "$backend_deps_state" 2>/dev/null || true)
  fi
  if [ -n "$backend_deps_tree" ] && [ "$deps_state" != "down" ]; then
    if [ -n "$throwaway" ] || [ "$interrupted" = 1 ] || [ "$deps_state" != "kept" ]; then
      if [ -f "$backend_deps_tree/scripts/backend-test-deps.sh" ]; then
        (cd "$backend_deps_tree" && bash scripts/backend-test-deps.sh down) || true
      fi
    fi
  fi
  [ -z "$backend_deps_state" ] || rm -f "$backend_deps_state"
  # The analytics Postgres goes however the gate ends: a failed suite, a
  # signal or a timeout.
  if [ -n "$analytics_db" ]; then
    bounded 60 docker rm -f -v "$analytics_db" >/dev/null 2>&1 || true
  fi
  if [ -n "$throwaway" ]; then
    git -C "$root" worktree remove --force "$tree" >/dev/null 2>&1 || true
    rm -rf "$throwaway"
  fi
  [ -z "$lock" ] || rm -rf "$lock"
  [ -z "${security_out:-}" ] || rm -f "$security_out"
}
trap 'rc=$?; release_tree; status_finish "$rc"' EXIT
trap 'on_signal 130' INT
trap 'on_signal 143' TERM
trap 'on_signal 129' HUP # a closed terminal
common_dir() { (cd "$1" && cd "$(git rev-parse --git-common-dir)" && pwd -P) 2>/dev/null; }
# Every input hash a suite ever passed leaves a verdict file, and one past the
# TTL can never be reused (suite_cache_read checks its age), so each run
# deletes those (w37/m1120). Only names the gate writes go, and a temporary
# file, which may be another gate's write about to be renamed, lives an hour.
suite_cache_prune() {
  python3 -B - "$suite_cache_dir" "$suite_cache_ttl" <<'PY'
import os, re, sys, time

if not sys.argv[2].isdigit():
    sys.exit()
ttl, now = int(sys.argv[2]), time.time()
for entry in os.scandir(sys.argv[1]):
    if re.fullmatch(r"[a-z]+-(?:[0-9a-f]{64}|last)", entry.name):
        limit = ttl
    elif entry.name.startswith(".tmp."):
        limit = max(ttl, 3600)
    else:
        continue
    try:
        if entry.is_file(follow_symlinks=False) and now - entry.stat(follow_symlinks=False).st_mtime > limit:
            os.unlink(entry.path)
    except OSError:
        pass  # another gate rewrote or removed it first
PY
}
prepare_tree() {
  # Keyed on the repository, not the checkout: linked worktrees (agent
  # checkouts) share one warm worktree instead of each leaving its own.
  common=$(common_dir .)
  tree=${BEX_SHIP_GATES_TREE:-"${XDG_CACHE_HOME:-$HOME/.cache}/bex-ship-gates/$(printf '%s' "$common" | shasum | cut -c1-8)"}
  suite_cache_dir=${BEX_SHIP_GATES_CACHE_DIR:-"${tree}.suites"}
  go_tools_dir="$(dirname "$tree")/go-lint-tools"
  suite_cache_ttl=${BEX_SHIP_GATES_CACHE_TTL:-3600}
  mkdir -p "$(dirname "$tree")" "$suite_cache_dir"
  suite_cache_prune
  # One gate at a time per worktree: a lock whose holder has exited is stale,
  # and a live one sends this gate to a throwaway worktree.
  if mkdir "$tree.lock" 2>/dev/null \
    || { ! kill -0 "$(cat "$tree.lock/pid" 2>/dev/null)" 2>/dev/null && rm -rf "$tree.lock" && mkdir "$tree.lock" 2>/dev/null; }; then
    lock="$tree.lock"
    echo $$ >"$lock/pid"
  else
    throwaway=$(mktemp -d)
    tree="$throwaway/tree"
  fi
  head=$(git rev-parse HEAD)
  if [ "$(common_dir "$tree")" = "$common" ]; then
    git -C "$tree" checkout -q --force --detach "$head"
    # Untracked files from an earlier commit go; ignored caches stay.
    git -C "$tree" clean -qfd
  else
    rm -rf "$tree"
    git worktree prune
    git worktree add -q --force --detach "$tree" "$head"
  fi
  # A new worktree inherits the caller's sparse patterns. Gate 19 needs
  # every link target, including board history omitted by scripts.yml.
  if [ "$(git -C "$tree" config --bool core.sparseCheckout)" = true ]; then
    git -C "$tree" sparse-checkout disable
  fi
  echo "ship-gates: testing $(git rev-parse --short HEAD) in $tree" >&2
  cd "$tree"
}

# Gate 19 needs committed sources and targets even on a board-only push.
prepare_tree
DOCS_LINKS_ROOT="$PWD" bash scripts/docs-links-validate.sh >&2
# Gate 20: credential-holding jobs run scripts only from scripts/ops/.
python3 -B scripts/ops_boundary_guard.py >&2

# Prints the path of a pinned tool, built once per version into the directory
# every checkout's gate shares, and renamed into place, as another gate may be
# building it too. Fails when the tool cannot be built.
shared_go_tool() ( # <package> <version> [Go toolchain to build it with]
  name=$1
  [[ ! ${name##*/} =~ ^v[0-9]+$ ]] || name=${name%/*} # Go names no binary after a major version
  name=${name##*/}
  tool="$go_tools_dir/$name-$2${3:+-$3}"
  if [ ! -x "$tool" ]; then
    echo "ship-gates: building the pinned $name into $tool" >&2
    build=$(mktemp -d)
    trap 'rm -rf "$build"' EXIT
    if ! { bounded "$step_timeout" env GOBIN="$build" ${3:+GOTOOLCHAIN="$3"} bash "$tree/lego/operator/hack/go-install.sh" "$1@$2" >&2 \
      && mkdir -p "$go_tools_dir" && cp "$build/$name" "$tool.$$" && mv -f "$tool.$$" "$tool"; }; then
      echo "ship-gates: could not build $1@$2 (above)" >&2
      exit 1
    fi
  fi
  echo "$tool"
)

# Prints a directory that holds only the yq CI runs, for gates 30, 32 and 34. A
# newer one on the caller's PATH accepts expressions CI's refuses: five pushes
# passed here with one and turned main red (fde3a5a436 fixed the last).
pinned_yq() (
  version=$(sed -n 's/^  YQ_VERSION: //p' .github/workflows/gitops.yml)
  [ -n "$version" ] || { # Go would install the latest
    echo "ship-gates: no YQ_VERSION in .github/workflows/gitops.yml" >&2
    exit 1
  }
  tool=$(shared_go_tool github.com/mikefarah/yq/v4 "v$version") || exit 1
  # Linked by a rename, and once: another gate may be running it.
  [ -x "$tool.bin/yq" ] || { mkdir -p "$tool.bin" && ln -sf "$tool" "$tool.bin/.yq.$$" && mv -f "$tool.bin/.yq.$$" "$tool.bin/yq"; } || exit 1
  echo "$tool.bin"
)
yq_dir=""
if [ -n "$traefik_plugins_changed$scripts_changed$gitops_changed" ]; then
  if yq_dir=$(pinned_yq); then
    export PATH="$yq_dir:$PATH"
  else # not the push's fault
    echo "ship-gates: warning: without the yq gitops.yml pins (above), this run uses $(command -v yq || echo none); CI may refuse what it accepts" >&2
  fi
fi

# Gate 30: Traefik mounts each edge plugin by the name its files hash to.
if [ -n "$traefik_plugins_changed" ]; then
  bash scripts/traefik-plugin-configmap-guard.sh
fi

# Stop on the errors a check reports at HEAD and not at the merge base, and only
# warn of the rest. Each side is judged by its own copy of the check, as its
# workflow judged it, so a push that tightens a check answers for what it newly
# fails.
block_new_errors() ( # <function printing the errors in the current directory> <refusal> <warning> <path the check reads>...
  errors=$1 refusal=$2 warning=$3
  shift 3
  sides=$(mktemp -d)
  trap 'rm -rf "$sides"' EXIT
  "$errors" >"$sides/head"
  [ -s "$sides/head" ] || exit 0
  mkdir "$sides/tree"
  git archive "$(git merge-base "$base" HEAD)" "$@" | tar -x -C "$sides/tree"
  cd "$sides/tree"
  "$errors" >"$sides/base"
  # Line numbers do not count: an edit above an inherited error moves it.
  LC_ALL=C awk '{ key = $0; gsub(/,line=[0-9]+|\.md:[0-9]+|\.go:[0-9]+:[0-9]+/, "", key) }
    FILENAME == ARGV[1] { inherited[key]++; next }
    inherited[key]-- <= 0' "$sides/base" "$sides/head" >"$sides/new"
  if [ -s "$sides/new" ]; then
    echo "ship-gates: $refusal:" >&2
    cat "$sides/new" >&2
    exit 1
  fi
  echo "ship-gates: warning: $warning:" >&2
  cat "$sides/head" >&2
)

# Gate 31: every alert's backing series is on a dashboard, or was not before
# this push.
panel_errors() { # a crash gives its last line
  local out
  out=$(bash scripts/obs-coverage-check.sh 2>&1) || grep -E '^ +(UNCOVERED|ERROR) ' <<<"$out" || tail -n 1 <<<"$out"
}
if [ -n "$alert_panels_changed" ]; then
  block_new_errors panel_errors \
    "this push leaves an alert without a Grafana panel; draw its series in deploy/gitops/base/values/grafana.values.yaml, or waive it with the reason in scripts/obs-coverage-check.sh" \
    "alerts without a Grafana panel, already so at the merge base (gitops.yml is red on them)" \
    "${alert_panel_inputs[@]}"
fi
keep_errors() { # a crash gives its last line
  local out
  [ -e .git ] || git init -q . # the merge base's files: the check lists its readers with git
  out=$(bash scripts/obs-scrape-keep-check.sh 2>&1) || grep '^FAIL: ' <<<"$out" || tail -n 1 <<<"$out"
}
keep_test_errors() { # passes or fails as a whole; what it says goes to stderr, at HEAD alone
  local out at_base=""
  [ -e .git ] || { at_base=1 && git init -q .; } # as for keep_errors
  out=$(bash scripts/obs-scrape-keep-check.test.sh 2>&1) && return
  [ -n "$at_base" ] || printf '%s\n' "$out" >&2
  echo "FAIL: scripts/obs-scrape-keep-check.test.sh"
}
if [ -n "$scrape_keep_changed" ]; then
  block_new_errors keep_errors \
    "this push leaves a metric something reads out of its scrape job's keep-list; add it in deploy/gitops/base/prometheus.yaml" \
    "metrics read but not stored, already so at the merge base (gitops.yml is red on them)" \
    deploy lego scripts .github docs
  block_new_errors keep_test_errors \
    "this push breaks the keep-list check's self-test (above), which names the keep rules by their text; update it with them" \
    "the keep-list check's self-test fails (above), already so at the merge base (gitops.yml is red on it)" \
    deploy lego scripts .github docs
fi

# Gate 24: every divergence and ledger row that had a live owner at the merge
# base still has one.
owner_errors() { # a crash gives its last line
  local check out
  for check in adr018-owners.py render-ledger-owners.py; do
    out=$(python3 -B "scripts/$check" 2>&1) || grep '^::error' <<<"$out" || tail -n 1 <<<"$out"
  done
}
block_new_errors owner_errors \
  "this push leaves a divergence or ledger row with no live owner; point it at the open or blocked item that owns the rest, or settle the row" \
  "rows without a live owner, already so at the merge base (references.yml is red on them)" \
  .pm docs scripts

# Compute a deterministic SHA-256 fingerprint of a heavy suite's complete
# tracked input set at HEAD (every blob inside the suite's roots, its workflow's
# push.paths when present, and scripts/ship-gates.sh itself). Any change to any
# input — including rebase conflict resolutions or remote commits touching the
# suite's own or out-of-tree reads — changes the key and forces a fresh run.
suite_cache_key() { # <suite> [extra]
  python3 -B - "$1" "${2:-}" "$native_sources" <<'PY'
import hashlib, os, pathlib, re, subprocess, sys

suite, extra, native_sources_raw = sys.argv[1], sys.argv[2], sys.argv[3]
sys.path.insert(0, os.path.join(os.getcwd(), "scripts"))
try:
    import ci_test_inputs
except Exception:
    ci_test_inputs = None

out = subprocess.run(
    ["git", "ls-tree", "-r", "-z", "HEAD"],
    check=True, capture_output=True,
).stdout.decode("utf-8", "surrogateescape")

blobs = {}
for entry in out.split("\0"):
    if not entry:
        continue
    meta, path = entry.split("\t", 1)
    _, kind, sha = meta.split()
    if kind == "blob":
        blobs[path] = sha

def workflow_patterns(rel):
    if ci_test_inputs is None or rel not in blobs:
        return []
    p = pathlib.Path(rel)
    if not p.is_file():
        return []
    try:
        filters = ci_test_inputs.path_filters(p.read_text())
    except Exception:
        return []
    return filters.get("push") or []

def matches_any(path, patterns):
    return ci_test_inputs is not None and bool(patterns) and ci_test_inputs.covered(path, patterns)

selected = set()
always = {"scripts/ship-gates.sh"}
if suite == "dashboard":
    pats = workflow_patterns(".github/workflows/dashboard-test.yml")
    for path in blobs:
        if (path in always
            or (path.startswith("dashboard/") and not path.endswith(".md"))
            or matches_any(path, pats)):
            selected.add(path)
elif suite == "cli":
    pats = workflow_patterns(".github/workflows/cli-test.yml")
    always.add("scripts/ops/bex-cli-validate.sh")
    for path in blobs:
        if (path in always
            or path.startswith("lego/cli/")
            or (extra == "standalone" and path.startswith(("lego/backend/internal/cliauth/", "lego/backend/internal/api/")))
            or matches_any(path, pats)):
            selected.add(path)
elif suite == "analytics":
    exact = always | {
        "scripts/cli-analytics.sql",
        "scripts/product-analytics.sql",
        "scripts/test_cli_analytics.py",
        "scripts/test_product_analytics.py",
        "deploy/gitops/base/values/grafana.values.yaml",
        ".github/workflows/gitops.yml",
    }
    for path in blobs:
        if path in exact or path.startswith("lego/backend/internal/store/migrations/"):
            selected.add(path)
elif suite == "operator":
    pats = workflow_patterns(".github/workflows/operator-test.yml")
    always.add("scripts/operator_gate.py")
    for path in blobs:
        if path in always or path.startswith(("lego/operator/", "lego/types/")) or matches_any(path, pats):
            selected.add(path)
elif suite == "mobile":
    pats = workflow_patterns(".github/workflows/mobile-test.yml")
    for path in blobs:
        if path in always or (matches_any(path, pats) and not path.endswith(".md")):
            selected.add(path)
elif suite == "native":
    exact = always | {p for p in native_sources_raw.splitlines() if p}
    native_re = re.compile(r"^\.github/(scripts/[^/]*native[^/]*|workflows/native-[^/]*)$")
    for path in blobs:
        if path in exact or native_re.match(path):
            selected.add(path)
else:
    sys.exit(2)

h = hashlib.sha256()
h.update(f"{suite}\0{extra}\0".encode())
for path in sorted(selected):
    h.update(f"{blobs[path]}\t{path}\n".encode("utf-8", "surrogateescape"))
print(h.hexdigest())
PY
}

suite_cache_read() { # <suite> <key> — sets cached_head, cached_ts and age
  [ "${BEX_SHIP_GATES_NO_CACHE:-0}" != "1" ] || return 1
  local f="$suite_cache_dir/${1}-${2}"
  [ -f "$f" ] || return 1
  local now
  { read -r cached_head && read -r cached_ts; } <"$f" 2>/dev/null || return 1
  [[ "$cached_head" =~ ^[0-9a-f]{40}$ && "$cached_ts" =~ ^[1-9][0-9]*$ ]] || return 1
  # Reuse only across a different commit SHA (e.g. a clean rebase onto a newer
  # origin/main whose new commits left this suite's inputs identical). An
  # explicit re-run on the same HEAD always executes fresh.
  [ "$cached_head" != "$head" ] || return 1
  now=$(date +%s)
  age=$((now - cached_ts))
  [ "$age" -ge 0 ] && [ "$age" -le "$suite_cache_ttl" ] || return 1
}

suite_cache_hit() {
  local cached_head cached_ts age
  suite_cache_read "$@" || return 1
  echo "ship-gates: $1 inputs unchanged since passing run (${cached_head:0:10}, ${age}s ago) — reusing cached result (set BEX_SHIP_GATES_NO_CACHE=1 to force)" >&2
  return 0
}

suite_cache_write() { # <suite> <key> [original full pass time]
  local f="$suite_cache_dir/${1}-${2}"
  local tmp_f
  tmp_f=$(mktemp "$suite_cache_dir/.tmp.XXXXXX")
  printf '%s\n%s\n' "$head" "${3:-$(date +%s)}" >"$tmp_f"
  mv -f "$tmp_f" "$f"
}

# Own-change reuse (see the header) skips only the suites: every fast gate
# still runs against the current <base>.
own_change_passed() { # sets own_passed_head, the commit it passed at
  local cached_head cached_ts age
  suite_cache_read own "$own_change" || return 1
  own_passed_head=$cached_head
  echo "ship-gates: this push's own change passed every suite at ${cached_head:0:10} (${age}s ago); no suite re-runs for $base's newer commits, which CI tests (set BEX_SHIP_GATES_NO_CACHE=1 to force)" >&2
}
own_reused=0 own_passed_head=""
if own_change_passed; then
  own_reused=1
  analytics_changed="" cli_changed="" native_changed="" backend_changed="" dashboard_changed="" mobile_changed="" operator_changed=""
  gitops_changed="" edge_changed="" driver_changed=""
  # Gate 26 skips with the suites, except golangci-lint on a module whose rules
  # <base>'s newer commits changed.
  [ -z "$go_lint_plan" ] || go_lint_plan=$(python3 -B scripts/go_lint_gate.py --relint "$own_passed_head" HEAD <<<"$go_lint_plan")
fi

# The Go files this push changes must be gofmt-clean: only the operator's
# golangci-lint config runs the formatters, so backend, types and cli files
# drifted without any gate noticing (w21/060). A failing gofmt fails the gate
# closed.
# gofmt comes from the toolchain CI's go lint formats with, lego/cli/go.mod's go
# line (go-lint.yml, and the Makefile's GO_LINT_TOOLCHAIN for fmt-check), never
# from PATH: gofmt's output changes between Go releases, and an older PATH gofmt
# refused main's own formatting (w7/066).
if [ -n "$go_changed" ]; then
  gofmt_bin="$(GOTOOLCHAIN="go$(sed -n 's/^go //p' lego/cli/go.mod)" go env GOROOT)/bin/gofmt" || {
    echo "ship-gates: cannot resolve the pinned toolchain's gofmt (lego/cli/go.mod)" >&2
    exit 1
  }
  unformatted=$(xargs "$gofmt_bin" -l <<<"$go_changed")
  if [ -n "$unformatted" ]; then
    echo "ship-gates: gofmt would change these files; run $gofmt_bin -w on them and amend:" >&2
    printf '%s\n' "$unformatted" >&2
    exit 1
  fi
fi
if [ -n "$suite_inputs_changed" ]; then
  python3 -B scripts/ci_test_inputs.py >&2
fi

# Gate 33. Each check prints the lines its generator changes in the committed
# copy, or what a failing generator says. The generators write over files the
# suites read, so the checks end before a suite starts. A push whose suites are
# reused runs them too: a clean rebase can leave a copy stale.

changed_lines() { # <copy from before> <path> — each line that differs, after its file's name
  { diff -rNU0 "$1" "$2" || [ $? = 1 ]; } \
    | awk '/^(diff |--- |@@ )/ { next } /^\+\+\+ / { file = $2; next } { print file ": " $0 }'
}
codegen_errors() (
  # Built by the Go that reads the module: a tool an older Go built refuses it.
  go_version=$(cd lego/operator && GOWORK=off go env GOVERSION)
  controller_gen=$(shared_go_tool sigs.k8s.io/controller-tools/cmd/controller-gen \
    "$(sed -n 's/^CONTROLLER_TOOLS_VERSION ?= //p' lego/operator/Makefile)" "${go_version%% *}") || exit 1
  before=$(mktemp -d)
  trap 'rm -rf "$before"' EXIT
  cp -R lego/types lego/operator/config "$before/"
  if out=$(bounded "$step_timeout" make -s -C lego/operator CONTROLLER_GEN="$controller_gen" -o controller-gen manifests generate 2>&1); then
    changed_lines "$before/types" lego/types
    changed_lines "$before/config" lego/operator/config
  else # its paths without this directory, and without make's own last line
    out=${out//"$PWD/"/}
    grep -vE '^make(\[[0-9]+\])?: ' <<<"$out" || echo "make manifests generate failed and named no error"
  fi
)
go_work_errors() (
  unset GOWORK
  before=$(mktemp)
  trap 'rm -f "$before"' EXIT
  cp lego/go.work.sum "$before"
  # One command over the four modules, as go-lint.yml runs it: a single module can miss lines.
  if out=$(cd lego && bounded "$step_timeout" go list -deps -test ./types/... ./operator/... ./backend/... ./cli/... 2>&1 >/dev/null); then
    changed_lines "$before" lego/go.work.sum
  else
    printf '%s\n' "$out"
  fi
)
authz_errors() (
  release=$(grep -m1 -oE 'openfga/cli/releases/download/v[0-9.]+' .github/workflows/gitops.yml) || {
    echo "ship-gates: no fga release in .github/workflows/gitops.yml" >&2
    exit 1
  }
  fga=$(shared_go_tool github.com/openfga/cli/cmd/fga "${release##*/}") || exit 1
  if out=$("$fga" model transform --file deploy/gitops/authz/model.fga 2>&1); then
    [ "$(jq -S . <<<"$out")" = "$(jq -S . deploy/gitops/authz/model.json)" ] \
      || echo "deploy/gitops/authz/model.json is not what $fga model transform --file deploy/gitops/authz/model.fga prints"
  else
    printf '%s\n' "$out"
  fi
)
email_brand_errors() {
  local out
  out=$(node dashboard/scripts/generate-email-brand.mjs --check 2>&1) || printf '%s\n' "$out"
}
courier_errors() { # a crash gives its last line
  local out
  out=$(cd lego/backend && GOWORK=off bounded "$step_timeout" go test -count=1 -run '^TestKratosCourierTemplatesInSync$' ./internal/email 2>&1) \
    || grep -E 'is stale|templates missing' <<<"$out" || tail -n 1 <<<"$out"
}
check_generated() { # <changed files> <what compares it after the push> <function> <what is wrong and what to run> <path the check reads>...
  [ -z "$1" ] || block_new_errors "$3" "$4; $2 fails on it" "$2 is already red at the merge base on a generated file" "${@:5}"
}
generated_started=$SECONDS
check_generated "$codegen_changed" "test (operator)" codegen_errors \
  "committed codegen is stale, or controller-gen fails — run 'make manifests generate' from lego/operator/ and commit the result" lego
check_generated "$go_work_changed" go-lint.yml go_work_errors \
  "lego/go.work.sum is stale, or go list fails — run (cd lego && go list -deps -test ./types/... ./operator/... ./backend/... ./cli/... >/dev/null) and commit lego/go.work.sum" lego
check_generated "$authz_changed" gitops.yml authz_errors \
  "the authz model.json is not the one model.fga generates — write it with the command below and commit it" \
  deploy/gitops/authz .github/workflows/gitops.yml
check_generated "$email_brand_changed" "test (dashboard)" email_brand_errors \
  "the emails' palette is stale — run 'yarn generate:email-brand' in dashboard/ and commit the result" "${email_brand[@]}"
check_generated "$courier_changed" "test (backend)" courier_errors \
  "the Kratos courier templates are not the ones their Go source writes — regenerate them as lego/backend/internal/email/kratos_templates_gen_test.go says and commit the result" \
  lego "$courier_templates"
if [ -n "$codegen_changed$go_work_changed$authz_changed$email_brand_changed$courier_changed" ]; then
  echo "ship-gates: this push's generated files checked in $((SECONDS - generated_started))s" >&2
  # After a warning the suites still test what the commit holds.
  git checkout -q --force
  git clean -qfd
fi

# Runs a suite's step in another directory; its failure ends the suite. That of
# a plain (cd DIR && COMMAND) would not on a Mac: set -e of bash 3.2 goes on
# after a ( ) that failed.
# The step is a background child that this waits for, so a suite's TERM trap
# stops it at once; a foreground child would hold the trap until it exits.
# child_pid names the child for that trap. The body of a suite with such a trap
# is { }: a ( ) one would run a process below the one the trap is for.
run_in_dir() { # <dir> <command...>
  local dir=$1 rc=0
  shift
  (cd "$dir" && exec "$@") &
  child_pid=$!
  wait "$child_pid" || rc=$?
  child_pid=""
  return "$rc"
}

run_analytics_checks() (
  echo "ship-gates: CLI/product analytics inputs changed — running their SQL suites against the CI-pinned Postgres" >&2
  # The digest gitops.yml's cli-analytics job runs, read from it so the two
  # cannot drift.
  analytics_image=$(grep -m1 -oE 'postgres:17@sha256:[0-9a-f]{64}' .github/workflows/gitops.yml) || {
    echo "ship-gates: no postgres:17 digest pin in .github/workflows/gitops.yml" >&2
    exit 1
  }
  # One limit over every attempt; bounded runs a command, not a function.
  bounded "$step_timeout" bash "$root/scripts/lib/docker-pull.sh" "$analytics_image" || {
    echo "ship-gates: could not pull $analytics_image (is Docker running?)" >&2
    exit 1
  }
  # Unpublished: the suites reach it through `docker exec`, as in CI.
  bounded "$step_timeout" docker run -d --rm --name "$analytics_db" --label bex-ship-gates=analytics \
    -e POSTGRES_PASSWORD=pw "$analytics_image" >/dev/null || {
    echo "ship-gates: could not start $analytics_image (is Docker running?)" >&2
    exit 1
  }
  analytics_ready=0
  for _ in $(seq 1 90); do
    if bounded 10 docker exec "$analytics_db" pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1; then
      analytics_ready=1
      break
    fi
    sleep 1
  done
  [ "$analytics_ready" = 1 ] || {
    echo "ship-gates: the analytics Postgres did not become ready" >&2
    exit 1
  }
  BEX_CLI_ANALYTICS_TEST_CONTAINER="$analytics_db" bounded "$step_timeout" \
    python3 -B -m unittest scripts/test_cli_analytics.py scripts/test_product_analytics.py
  bounded 60 docker rm -f -v "$analytics_db" >/dev/null 2>&1 || true
  suite_cache_write analytics "$1"
)

run_cli_checks() (
  echo "ship-gates: bex CLI inputs changed — running cli-test.yml's steps with CI=true" >&2
  # As a hosted runner runs them: CI=true, which ed70568c4's test failed only
  # under, and no cluster of the caller's.
  export CI=true
  unset KUBECONFIG
  bash scripts/ops/bex-cli-validate.sh
  run_in_dir lego/cli go test ./...
  # Gate 2 covers both packages, including any reusable verdicts.
  if [ -z "$backend_changed" ]; then
    run_in_dir lego/backend go test ./internal/cliauth ./internal/api
  fi
  suite_cache_write cli "$1"
)

run_native_checks() (
  echo "ship-gates: native qualification sources changed — running the native suites" >&2
  python3 -B -m unittest discover -s .github/scripts -p 'test_native_oci_*.py'
  suite_cache_write native "$1"
)

run_mobile_checks() (
  echo "ship-gates: mobile inputs changed — checking the app's generated types and running its tests" >&2
  install_log=$(mktemp)
  run_in_dir mobile yarn install --frozen-lockfile >"$install_log" 2>&1 || {
    cat "$install_log" >&2
    exit 1
  }
  rm -f "$install_log"
  run_in_dir mobile yarn codegen
  git --no-pager diff --exit-code -- mobile/src/generated-graphql >&2 || {
    echo "ship-gates: the app's GraphQL types are stale (above): run \`yarn codegen\` in mobile/ and amend" >&2
    exit 1
  }
  if grep -q '^mobile/' <<<"$mobile_changed"; then
    run_in_dir mobile yarn test
  else
    run_in_dir mobile yarn test:unit
  fi
  suite_cache_write mobile "$1"
)

run_backend_checks() {
  deps_active=0
  types_pid=""
  sub_interrupted=0
  unit_pid=""
  child_pid=""
  cleanup_backend_deps() {
    local rc=$? pid
    for pid in "$child_pid" "$unit_pid" "$types_pid"; do
      [ -n "$pid" ] || continue
      kill -TERM "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
    done
    [ "$deps_active" = 1 ] || return "$rc"
    # Tear down on failure, signal, and throwaway worktrees so failed or
    # interrupted runs never orphan bex-test-* containers and volumes.
    # Reusable worktrees can keep deps on test failure only when opted in.
    if [ "$sub_interrupted" = 0 ] && [ "$rc" -ne 0 ] && [ "${BEX_TEST_KEEP_DEPS_ON_FAIL:-0}" = "1" ] && [ -z "$throwaway" ]; then
      [ -z "$backend_deps_state" ] || printf 'kept\n' >"$backend_deps_state"
      echo "ship-gates: keeping backend test deps up for inspection (BEX_TEST_KEEP_DEPS_ON_FAIL=1)" >&2
      return "$rc"
    fi
    bash scripts/backend-test-deps.sh down || return "$rc"
    [ -z "$backend_deps_state" ] || printf 'down\n' >"$backend_deps_state"
    return "$rc"
  }
  trap cleanup_backend_deps EXIT
  trap 'sub_interrupted=1; exit 130' INT
  trap 'sub_interrupted=1; exit 143' TERM

  # Without a passing run of its own in the last hour, the gate compares the
  # push with its base: the base's packages are CI's to prove, so only what
  # the push changes, and what imports it, runs here. BEX_SHIP_GATES_NO_CACHE=1
  # runs the whole suite.
  if ! suite_cache_read backend last; then
    cached_head="" cached_ts=""
    [ "${BEX_SHIP_GATES_NO_CACHE:-0}" = 1 ] || cached_head=$(git merge-base "$base" "$head" 2>/dev/null || true)
  fi
  plan=$(python3 -B scripts/backend_gate.py "$cached_head" "$head")
  stamp=""
  serial=()
  # A developer's cluster and provisioned services must never reach the
  # parallel tests. An overlooked integration test should fail loudly.
  unset KUBECONFIG BEX_TEST_DB_URI BEX_TEST_OPENFGA_URL BEX_TEST_LOKI_URL \
    BEX_TEST_PROM_URL BEX_TEST_OPENBAO_KV_URL BEX_TEST_OPENBAO_KV_TOKEN BEX_TEST_DB_EXEC
  export GOWORK=off BEX_TEST_REQUIRE_DEPS=1
  # -timeout 60m: other loops' gates share this machine, and under their load
  # internal/api and internal/store passed 30 minutes with nothing wrong on
  # 2026-12-26 (5.5 and 2.5 minutes in CI, w6/m1172). A hung test still
  # ends.
  while read -r phase args; do
    case "$phase" in
      full)
        (cd lego/types && exec go test -count=1 ./...) &
        types_pid=$!
        ;;
      reuse) stamp=$cached_ts ;;
      parallel)
        read -r -a units <<<"$args"
        (cd lego/backend && exec go test -count=1 -timeout 60m "${units[@]}") &
        unit_pid=$!
        ;;
      serial) read -r -a serial <<<"$args" ;;
      *) echo "ship-gates: invalid backend test plan" >&2; exit 1 ;;
    esac
  done <<<"$plan"

  if [ "${#serial[@]}" -gt 0 ]; then
    echo "ship-gates: backend/types/authz changed — starting fresh backend dependencies" >&2
    printf 'starting\n' >"$backend_deps_state"
    run_in_dir . env BEX_TEST_OWNER_PID="$gate_pid" bash scripts/backend-test-deps.sh up --check-space
    deps_env=$(bash scripts/backend-test-deps.sh env)
    eval "$deps_env"
    deps_active=1
    # testdb runs each test binary on a database of its own, so packages that
    # reset or sweep shared tables can run side by side.
    if [ -z "${BEX_TEST_DB_EXEC:-}" ]; then
      echo "ship-gates: backend-test-deps.sh env printed no BEX_TEST_DB_EXEC" >&2
      exit 1
    fi
    # The three packages whose tests make the most small calls in turn run in
    # parts: with several gates on the machine a call into Docker takes tens
    # of milliseconds, and internal/api passed 60 minutes having computed for
    # under two (w9-routine/172). The timeout is each part's.
    export BEX_TEST_DB_PARTS="agentsessions=4 api=4 store=4"
    run_in_dir lego/backend go test -count=1 -timeout 60m -p 4 -exec "$BEX_TEST_DB_EXEC" "${serial[@]}"
    deps_active=0
    bash scripts/backend-test-deps.sh down
    printf 'down\n' >"$backend_deps_state"
  fi
  if [ -n "$unit_pid" ]; then
    wait "$unit_pid"
    unit_pid=""
  fi
  if [ -n "$types_pid" ]; then
    wait "$types_pid"
    types_pid=""
  fi
  # Incremental passes must not extend the lifetime of packages we reused.
  suite_cache_write backend last "$stamp"
}

run_dashboard_checks() (
  echo "ship-gates: dashboard, its GraphQL schema or its image's settings changed — running its lint (typecheck, eslint, knip) and tests${dashboard_built:+, then the built server}" >&2
  install_log=$(mktemp)
  run_in_dir dashboard yarn install --immutable >"$install_log" 2>&1 || {
    cat "$install_log" >&2
    exit 1
  }
  rm -f "$install_log"
  run_in_dir dashboard yarn lint
  # The full suite runs in dashboard-test.yml after the push; here only the
  # tests this push can reach (scripts/dashboard_test_selection.py). vitest 5's
  # `related` follows the setup files too, which reach every locale, so the
  # tests are listed with them left out (vitest.config.ts) and run with them
  # (w22/163).
  selected=$(python3 -B scripts/dashboard_test_selection.py <<<"$dashboard_changed")
  if [ "$selected" = full ]; then
    run_in_dir dashboard yarn test
  elif [ -z "$selected" ]; then
    echo "ship-gates: dashboard — no test can reach this push's changes" >&2
  else
    listed=$(cd dashboard && BEX_VITEST_RELATED="$selected" yarn vitest list --filesOnly)
    if [ -z "$listed" ]; then
      echo "ship-gates: dashboard — vitest list named no test, though the tests that read files always run" >&2
      exit 1
    fi
    tests=()
    while IFS= read -r path; do
      if [ ! -f "dashboard/$path" ]; then
        echo "ship-gates: dashboard — vitest list printed \"$path\", which is no file under dashboard/" >&2
        exit 1
      fi
      tests+=("$path")
    done <<<"$listed"
    echo "ship-gates: dashboard — running the ${#tests[@]} tests this push can reach, related to $(wc -l <<<"$selected" | tr -d ' ') inputs" >&2
    run_in_dir dashboard yarn vitest run "${tests[@]}"
  fi
  # Last: the build rewrites src/routeTree.gen.ts, which lint and the tests read.
  if [ -n "$dashboard_built" ]; then
    run_in_dir dashboard python3 -B ../scripts/dashboard_image_env.py yarn build
    run_in_dir dashboard yarn test:built-server
  fi
  suite_cache_write dashboard "$1"
)

# Gate 26: golangci-lint on the packages this push changes, for issues the
# merge base does not have, then deadcode on the modules it touches. The pinned
# tools are built as `make golangci-lint deadcode` builds them, once per
# version, into a directory every checkout's gate shares.
run_go_lint_checks() {
  child_pid=""
  trap '[ -z "$child_pid" ] || kill -TERM "$child_pid" 2>/dev/null; exit 143' TERM
  tools="$go_tools_dir/$({
    grep -E '^(GOLANGCI_LINT|DEADCODE)_VERSION' lego/operator/Makefile
    sed -n 's/^go //p' lego/cli/go.mod
    cat lego/operator/.custom-gcl.yml
  } | shasum | cut -c1-12)"
  if [ ! -x "$tools/golangci-lint" ] || [ ! -x "$tools/deadcode" ]; then
    echo "ship-gates: building the pinned golangci-lint and deadcode into $tools" >&2
    build=$(mktemp -d)
    run_in_dir lego/operator make -s LOCALBIN="$build" golangci-lint deadcode >&2
    mkdir -p "$tools"
    for tool in golangci-lint deadcode; do
      cp "$(realpath "$build/$tool")" "$tools/.$tool.$$" && mv -f "$tools/.$tool.$$" "$tools/$tool"
    done
    rm -rf "$build"
  fi
  failed=0
  while read -r kind module args; do
    if [ "$kind" = lint ]; then
      # shellcheck disable=SC2086 # one package pattern per word
      run_in_dir . python3 -B scripts/heavy_lock.py python3 -B scripts/go_lint_gate.py \
        --lint "$tools/golangci-lint" "$base" "$module" $args >&2 || failed=1
    elif [ "$kind" = deadcode ]; then
      # shellcheck disable=SC2086 # one module per word
      run_in_dir . bash lego/operator/hack/deadcode.sh "$tools/deadcode" $module $args >&2 || {
        echo "ship-gates: deadcode found unreachable code (above), maybe in a file this push did not change but whose last caller it removed: delete it, or call it, and amend" >&2
        failed=1
      }
    fi
  done <<<"$go_lint_plan"
  exit "$failed"
}

# Started only in the background (start_apart run_operator_checks KEY), so its
# body is the background job itself and the TERM the gate sends on a signal
# reaches the traps below; a ( ) body would run one process further down, out of
# reach.
run_operator_checks() {
  work=$(mktemp -d)
  child_pid="" packages_pid="" shard_pids=""
  # Every test runs under this: when it ends or gets TERM, or the gate dies,
  # even by KILL, it ends what the test left, the envtest control plane too.
  # The control plane's data, over 100 MB, goes with $work.
  supervised=(env TMPDIR="$work" python3 -B "$PWD/scripts/envtest_procs.py" run "$gate_pid")
  stop_operator_tests() {
    local rc=$? pid
    for pid in $child_pid $packages_pid $shard_pids; do kill -TERM "$pid" 2>/dev/null || true; done
    for pid in $child_pid $packages_pid $shard_pids; do wait "$pid" 2>/dev/null || true; done
    rm -rf "$work" || true
    return "$rc"
  }
  trap stop_operator_tests EXIT
  trap 'exit 143' TERM
  # As CI's jobs run them: no cluster of the caller's, no opt-in Docker
  # tests, and the module built standalone as the image builds it.
  unset KUBECONFIG BEX_TEST_VALKEY BEX_TEST_ZOT BEX_TEST_PUBLISH
  export GOWORK=off LC_ALL=C
  plan=$(python3 -B scripts/operator_gate.py "$(git merge-base "$base" "$head")" "$head")
  controller=0 packages=""
  while read -r group args; do
    case "$group" in
      "") ;;
      controller) controller=1 ;;
      packages) packages=$args ;;
      *) echo "ship-gates: invalid operator test plan" >&2; exit 1 ;;
    esac
  done <<<"$plan"
  if [ "$controller" = 0 ] && [ -z "$packages" ]; then
    echo "ship-gates: the operator inputs this push changes reach no operator test" >&2
    suite_cache_write operator "$1"
    exit 0
  fi
  # The worktree has no bin/k8s: the control plane comes from a cache every
  # run shares, as CI restores it from its Actions cache.
  run_in_dir lego/operator env ENVTEST_ASSETS_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/bex-envtest" \
    make -s setup-envtest >"$work/envtest"
  KUBEBUILDER_ASSETS=$(tail -n 1 "$work/envtest")
  [ -d "$KUBEBUILDER_ASSETS" ] || {
    echo "ship-gates: make setup-envtest named no envtest directory: $(cat "$work/envtest")" >&2
    exit 1
  }
  export KUBEBUILDER_ASSETS
  # One heavy analysis at a time on the machine (scripts/heavy_lock.py): this
  # job and what supervises each test hold the lock on fd 9 until they and the
  # tests have ended. The tests do not have it, so no process one leaves behind
  # can keep it (w34-routine/594).
  exec 9>>"$(python3 -B scripts/heavy_lock.py --path)"
  run_in_dir . python3 -B scripts/heavy_lock.py --fd 9 "the operator tests ship-gates runs in $PWD"
  started=$SECONDS
  if [ -n "$packages" ]; then
    # shellcheck disable=SC2086 # one package per word
    (cd lego/operator && exec "${supervised[@]}" go test -count=1 -timeout 30m -skip '^TestControllers$' $packages) &
    packages_pid=$!
  fi
  if [ "$controller" = 1 ]; then
    # One build for CI's four shards (lego/operator/hack/controller_shard.py),
    # run at once; each runs where go test would, in the package directory.
    run_in_dir lego/operator "${supervised[@]}" go test -c -o "$work/controller.test" ./internal/controller
    for shard in 1 2 3 4; do
      python3 -B lego/operator/hack/controller_shard.py "$shard" 4 >"$work/focus-$shard"
      # shellcheck disable=SC2046 # one -ginkgo.focus-file flag per line, no spaces
      (cd lego/operator/internal/controller && exec "${supervised[@]}" "$work/controller.test" \
        -test.run '^TestControllers$' -test.timeout 30m -ginkgo.no-color $(cat "$work/focus-$shard")) >"$work/shard-$shard.log" 2>&1 &
      shard_pids="$shard_pids $!"
    done
  fi
  failed=0
  if [ -n "$packages_pid" ]; then
    wait "$packages_pid" || failed=1
    packages_pid=""
  fi
  shard=0 failed_shards=""
  for pid in $shard_pids; do
    shard=$((shard + 1))
    wait "$pid" || failed_shards="$failed_shards $shard"
  done
  shard_pids=""
  for shard in $failed_shards; do
    echo "ship-gates: operator controller shard $shard of 4 failed:" >&2
    cat "$work/shard-$shard.log" >&2
  done
  if [ -n "$failed_shards" ]; then
    echo "ship-gates: the operator controller specs that failed:" >&2
    for shard in $failed_shards; do
      sed -n '/^Summarizing [0-9]* Failure/,/^Ran [0-9]/p' "$work/shard-$shard.log" | grep -F '[FAIL]' >&2 \
        || echo "  shard $shard ended before its summary; its output is above" >&2
    done
    failed=1
  fi
  [ "$failed" = 0 ] || exit 1
  echo "ship-gates: operator tests passed in $((SECONDS - started))s" >&2
  suite_cache_write operator "$1"
  exit 0 # without it, bash 3.2 ends this background job and runs no EXIT trap
}

# Gate 29, asked by each suite about to start and answered once.
disk_checked=0
require_disk_space() {
  local gocache rows lowest free disk cache_free need_gib=20 gib=1048576 # in KiB, as df answers
  local gc_gib=${BEX_SHIP_GATES_GOCACHE_GC_GIB:-200} gc_log="$status_dir/gocache-gc.log" cleaned=0 before park
  [ "$disk_checked" = 0 ] || return 0
  disk_checked=1
  if ! [[ $gc_gib =~ ^[0-9]{1,6}$ ]]; then
    echo "ship-gates: warning: BEX_SHIP_GATES_GOCACHE_GC_GIB is not a number of GiB; using 200" >&2
    gc_gib=200
  fi
  gocache=$(go env GOCACHE 2>/dev/null) || gocache=""
  # A cache not made yet will be on the disk of its nearest existing parent.
  while [ -n "$gocache" ] && [ ! -e "$gocache" ]; do gocache=$(dirname "$gocache"); done
  read_free_space
  if [ -n "$cache_free" ] && [ "$cache_free" -lt $((10#$gc_gib * gib)) ]; then
    mkdir -p "$status_dir"
    if [ "$free" -lt $((need_gib * gib)) ]; then
      echo "ship-gates: $(gib_text "$free") GiB free on $disk; removing the Go build cache files unused for 24 hours before the suites start" >&2
      bash "$root/scripts/local-cache-gc.sh" --apply --gocache-only >"$gc_log" 2>&1 </dev/null \
        || echo "ship-gates: warning: the Go build cache cleanup failed; see $gc_log" >&2
      before=$free cleaned=1
      read_free_space
    elif [ -z "$(find "$gc_log" -mmin -60 2>/dev/null)" ]; then
      # The log's age is what keeps other clones' gates from cleaning too. The
      # cleanup may outlive this gate, so it holds none of its files.
      echo "ship-gates: $(gib_text "$cache_free") GiB free on the Go build cache's disk; removing its files unused for 24 hours in the background ($gc_log)" >&2
      nohup nice bash "$root/scripts/local-cache-gc.sh" --apply --gocache-only >"$gc_log" 2>&1 </dev/null &
    fi
  fi
  if [ -z "$free" ]; then
    echo "ship-gates: warning: could not read the free space on the disk that holds the build caches; starting the suites without that check" >&2
  elif [ "$free" -lt $((need_gib * gib)) ]; then
    {
      echo "ship-gates: $(gib_text "$free") GiB free on $disk, which holds the build caches; the suites need $need_gib GiB, so none was started. This says nothing about the push."
      if [ "$cleaned" = 1 ]; then
        # Three hours ahead, as a gate scripts/pm_gates.py reads (DATE_FORM).
        park=$(python3 -B -c 'import datetime as d; print(f"{d.datetime.now(d.timezone.utc) + d.timedelta(hours=3):%Y-%m-%dT%H:%MZ}")')
        echo "ship-gates: this run first removed the Go build cache files unused for 24 hours ($(gib_text "$before") → $(gib_text "$free") GiB free); more age out every hour and each run removes them, so run the gate again later. To park instead: date gate: $park."
      fi
      echo "ship-gates: what else to clean up is the user's choice. This command frees more space; then run the gate again:"
      echo "  bash scripts/local-cache-gc.sh --apply"
    } >&2
    exit 1
  fi
}
# Sets require_disk_space's own variables: the fuller disk's space and mount
# point, and the build cache's.
read_free_space() {
  # -P and -k give GNU's and macOS's df the same columns: 1024-byte blocks,
  # used, available, capacity%, mount point (which may hold spaces). It answers
  # in the order asked, so the cache's row is the last.
  rows=$(df -Pk "$tree" "${gocache:-$tree}" 2>/dev/null \
    | sed -nE 's/^.* [0-9]+ +[0-9]+ +([0-9]+) +[0-9]+% +(.*)$/\1 \2/p') || true
  lowest=$(sort -n <<<"$rows" | sed -n 1p)
  read -r free disk <<<"$lowest"
  cache_free=""
  [ -z "$gocache" ] || cache_free=$(sed -n '$s/ .*//p' <<<"$rows")
}
gib_text() { echo "$(($1 / 1048576)).$(($1 % 1048576 * 10 / 1048576))"; } # <KiB>

# Every suite reads the same detached candidate and runs at once. They write in
# their own module directories, the backend dependency environment stays in its
# subshell, and each Docker container has its own name.
if [ -n "$analytics_changed" ]; then
  analytics_key=$(suite_cache_key analytics)
  if ! suite_cache_hit analytics "$analytics_key"; then
    require_disk_space
    analytics_db="bex-ship-gates-analytics-$$"
    start_suite analytics run_analytics_checks "$analytics_key"
    analytics_pid=$!
  fi
fi
if [ -n "$cli_changed" ]; then
  cli_mode="standalone"
  [ -z "$backend_changed" ] || cli_mode="with-backend"
  cli_key=$(suite_cache_key cli "$cli_mode")
  if ! suite_cache_hit cli "$cli_key"; then
    require_disk_space
    start_suite cli run_cli_checks "$cli_key"
    cli_pid=$!
  fi
fi
if [ -n "$native_changed" ]; then
  native_key=$(suite_cache_key native)
  if ! suite_cache_hit native "$native_key"; then
    require_disk_space
    start_suite native run_native_checks "$native_key"
    native_pid=$!
  fi
fi
if [ -n "$backend_changed" ]; then
  require_disk_space
  backend_deps_tree="$tree"
  backend_deps_state=$(mktemp)
  printf 'down\n' >"$backend_deps_state"
  start_suite backend run_backend_checks
  backend_pid=$!
fi
if [ -n "$dashboard_changed" ]; then
  dashboard_settings=""
  [ -z "$dashboard_built" ] || dashboard_settings=$(python3 -B scripts/dashboard_image_env.py)
  dashboard_key=$(suite_cache_key dashboard "${dashboard_built:+built }$dashboard_settings")
  if ! suite_cache_hit dashboard "$dashboard_key"; then
    require_disk_space
    start_suite dashboard run_dashboard_checks "$dashboard_key"
    dashboard_pid=$!
  fi
fi
if [ -n "$mobile_changed" ]; then
  mobile_key=$(suite_cache_key mobile)
  if ! suite_cache_hit mobile "$mobile_key"; then
    require_disk_space
    start_suite mobile run_mobile_checks "$mobile_key"
    mobile_pid=$!
  fi
fi
if [ -n "$operator_changed" ]; then
  operator_key=$(suite_cache_key operator)
  if ! suite_cache_hit operator "$operator_key"; then
    require_disk_space
    start_apart run_operator_checks "$operator_key" </dev/null
    operator_pid=$!
  fi
fi
if [ -n "$go_lint_plan" ]; then
  require_disk_space
  start_suite go_lint run_go_lint_checks
  go_lint_pid=$!
fi
# Gate 32: its static checks judge HEAD's whole tree, so they run on every
# push that runs scripts.yml; its tests are a suite, reused with the others.
if [ -n "$scripts_changed" ]; then
  scripts_args=(--timeout "$step_timeout")
  [ "$own_reused" = 0 ] || scripts_args+=(--no-tests)
  start_apart python3 -B scripts/scripts_gate.py "${scripts_args[@]}" "$base" <<<"$all_changed"
  scripts_pid=$!
fi
if [ -n "$gitops_changed" ]; then
  start_apart python3 -B scripts/gitops_gate.py --timeout "$step_timeout" --yq-dir "$yq_dir" "$base" <<<"$all_changed"
  gitops_pid=$!
fi
if [ -n "$edge_changed" ]; then
  require_disk_space
  start_apart env BEX_EDGE_TESTS_TIMEOUT="$step_timeout" bash scripts/edge-tests.sh </dev/null
  edge_pid=$!
fi
if [ -n "$driver_changed" ]; then
  require_disk_space
  start_apart bash scripts/agent-driver-tests.sh </dev/null
  driver_pid=$!
fi
# Every suite runs to its end, so the output ends with whichever took longest,
# often one that passed: the last line names the ones that failed.
suite_status=0
failed_suites=""
for suite in analytics cli native backend dashboard mobile operator go_lint scripts gitops edge driver; do
  pid="${suite}_pid"
  [ -z "${!pid}" ] || wait "${!pid}" || {
    suite_status=$?
    failed_suites="$failed_suites${failed_suites:+, }$suite (exit $suite_status)"
  }
done
analytics_pid=""
cli_pid=""
native_pid=""
backend_pid=""
dashboard_pid=""
mobile_pid=""
operator_pid=""
go_lint_pid=""
scripts_pid=""
gitops_pid=""
edge_pid=""
driver_pid=""
if [ "$suite_status" -ne 0 ]; then
  echo "ship-gates: failed suites: $failed_suites" >&2
  exit "$suite_status"
fi
security_rc=0
wait "$security_pid" || security_rc=$?
cd "$root"
if [ "$security_rc" -eq 1 ]; then
  echo "ship-gates: warning: the repository's secret scanning or a ruleset drifted (w3/m365), which only its owner changes:" >&2
  grep '^DRIFT' "$security_out" >&2 || true
fi
rm -f "$security_out"
# A reuse keeps the pass it reused, so the TTL still counts from a real run.
[ "$own_reused" = 1 ] || suite_cache_write own "$own_change"
echo "ship-gates: ok" >&2
