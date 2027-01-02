#!/usr/bin/env bash
# Self-test for scripts/github-actions-validate.sh (w7/m65 t002/t006). The
# anti-tautology pattern (m60/m62): a guard with no proven red case proves
# nothing. This exercises the portable SHA-pin/runtime checks against throwaway
# fixture trees (via WORKFLOWS_DIR) — a mutable tag, a too-short/too-long SHA,
# and a Node 20 runtime must turn it red; a 40-hex pin, a local ./ reusable ref,
# and a fully-commented tag ref must stay green — then confirms the real tree
# passes end-to-end and the dashboard audit gate + dependabot config are present.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$here/github-actions-validate.sh"
root="$(cd "$here/.." && pwd)"
[ -x "$SCRIPT" ] || { echo "FAIL: $SCRIPT not executable" >&2; exit 1; }

fails=0
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

PINNED='azure/setup-kubectl@829323503d1be3d00ca8346e5391ca0b07a9ab0d # v5.1.0'
SHA40='3d3c42e5aac5ba805825da76410c181273ba90b1' # the 40-hex commit for v7.0.1

# assert <label> <want-rc> <workflow-body> [expected-stderr-substring] [file name]
# Writes the body to a fresh fixture dir (as ci.yml by default), runs the
# validator over it via WORKFLOWS_DIR (absolute — the script cd's to repo root),
# checks the exit code, and (when given) that stderr names the offending ref.
assert() {
  local label="$1" want="$2" body="$3" needle="${4:-}"
  local dir="$tmp/wf-$RANDOM-$RANDOM"
  mkdir -p "$dir"
  printf '%s\n' "$body" >"$dir/${5:-ci.yml}"
  [ "${5:-}" != .gitleaks.toml ] || body "      - uses: $PINNED" >"$dir/ci.yml" # never a tree without a workflow
  set +e
  local err; err="$(WORKFLOWS_DIR="$dir" "$SCRIPT" 2>&1 >/dev/null)"
  local got=$?
  set -e
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $label — exit $got, want $want" >&2; fails=$((fails + 1)); return
  fi
  if [ -n "$needle" ] && ! grep -qF "$needle" <<<"$err"; then
    echo "FAIL: $label — stderr did not name '$needle'" >&2; fails=$((fails + 1)); return
  fi
  echo "ok: $label (exit $got)"
}

body() { printf 'jobs:\n  x:\n    steps:\n%s' "$1"; }

# --- check 0: every workflow has the shape the other checks read -------------
JOBS="$(body "      - uses: $PINNED")"
ON_FORM='write `on:` alone on its line, each trigger under it as a bare `name:`'
JOBS_FORM='write `jobs:` alone on its line, and each job under it as a bare `name:`'
SCOPES_FORM='write `permissions:` alone on its line'
# RED: the extension, and each form of `on:` other than a block of bare names.
assert "a .yaml file fails" 1 $'on:\n  push:\n'"$JOBS" "ci.yaml: name it ci.yml" ci.yaml
assert "a list of triggers fails" 1 $'on: [push, pull_request]\n'"$JOBS" "ci.yml:1: $ON_FORM"
assert "a scalar trigger fails" 1 $'on: push\n'"$JOBS" "ci.yml:1: $ON_FORM"
assert "a flow map of triggers fails" 1 $'on: {push: {branches: [main]}}\n'"$JOBS" "ci.yml:1: $ON_FORM"
assert "a quoted on: fails" 1 $'"on":\n  - push\n'"$JOBS" "ci.yml:1: write the key as a plain"
assert "a trigger with an empty map fails" 1 $'on:\n  push: {}\n'"$JOBS" "ci.yml:2: $ON_FORM"
assert "a trigger with a comment fails" 1 $'on:\n  push: # note\n'"$JOBS" "ci.yml:2: $ON_FORM"
assert "triggers four spaces in fail" 1 $'on:\n    push:\n'"$JOBS" "ci.yml:2: $ON_FORM"
# RED: a job key that is not a bare name, after one that is.
assert "a job key with a comment fails" 1 "$JOBS"$'\n  y: # note\n    steps:\n      - run: echo ok' "ci.yml:5: $JOBS_FORM"
assert "a quoted job key fails" 1 "$JOBS"$'\n  "y":\n    steps:\n      - run: echo ok' "ci.yml:5: write the key as a plain"
assert "jobs four spaces in fail" 1 $'jobs:\n    x:\n        steps:\n          - run: echo ok' "ci.yml:2: $JOBS_FORM"
# RED: permissions other than one `scope: level` a line, on the workflow or a job.
assert "a flow map of permissions fails" 1 $'permissions: {contents: read}\n'"$JOBS" "ci.yml:1: $SCOPES_FORM"
assert "a job's flow map of permissions fails" 1 $'jobs:\n  x:\n    permissions: {contents: read}' "ci.yml:3: $SCOPES_FORM"
assert "permissions four spaces in fail" 1 $'permissions:\n    contents: read\n'"$JOBS" "ci.yml:2: $SCOPES_FORM"
assert "a quoted permission level fails" 1 $'permissions:\n  contents: "read"\n'"$JOBS" "ci.yml:2: $SCOPES_FORM"
# RED: a step's action under a quoted key, in a flow map or not; a value on the
# lines below its key, where a formatter moves a long one; and a YAML alias.
assert "a quoted uses: fails" 1 "$(body "      - \"uses\": $PINNED")" "ci.yml:4: write the key as a plain"
assert "a quoted uses: in a flow map fails" 1 "$(body "      - {\"uses\": ${PINNED% #*}}")" "ci.yml:4: write the key as a plain"
assert "a uses: with its action on the next line fails" 1 "$(body "      - uses:
          $PINNED")" "ci.yml:5: write the value on its key's line"
assert "a condition wrapped onto a second line fails" 1 $'jobs:\n  x:\n    if: a\n      && b\n    steps:\n      - run: echo ok' \
  "ci.yml:4: write the value on its key's line"
assert "a YAML anchor fails" 1 $'jobs:\n  x:\n    steps: &steps\n      - run: echo ok\n  y:\n    steps: *steps' \
  "ci.yml:3: write the value out, without a YAML anchor or alias"
# GREEN: the empty maps in use, comments beside permissions, and a script or a
# string that holds any of the text above.
assert "the plain form passes" 0 "$(printf '%s\n' '# note' 'on:' '  push:' '    branches: ["main"]' '  schedule:' '    - cron: "7 5 * * 1"' \
  '  workflow_dispatch: {}' '  workflow_call: {}' 'permissions: {}' 'jobs:' '  # note' '  x:' '    permissions: # note' \
  '      contents: read # note' '    steps:' '      - run: |' "          cat >f <<'X'" '          "uses": *a' '          {"on": 1}' \
  '          X' "      - run: echo '{\"uses\": 1}'" "      - uses: $PINNED")"

# GREEN: a 40-hex-pinned ref passes.
assert "pinned ref passes" 0 "$(body "      - uses: $PINNED")"
# GREEN: local ./ reusable-workflow ref is exempt (path ref to this repo).
assert "local ./ ref exempt" 0 "$(body "      - uses: ./.github/workflows/backend-test.yml
      - uses: $PINNED")"
# GREEN: a fully-commented tag ref is skipped (it never executes).
assert "commented tag ref skipped" 0 "$(body "      # - uses: actions/checkout@v7
      - uses: $PINNED")"

# RED: a mutable tag ref fails and is named in the message.
assert "tag ref fails" 1 "$(body "      - uses: actions/checkout@v7")" "actions/checkout@v7"
# RED: a 39-hex (too short) SHA-like ref fails.
assert "39-hex ref fails" 1 "$(body "      - uses: actions/checkout@${SHA40%?}")" "actions/checkout@"
# RED: a 41-hex (too long) SHA-like ref fails.
assert "41-hex ref fails" 1 "$(body "      - uses: actions/checkout@${SHA40}a")" "actions/checkout@"
# RED: an end-of-life Node 20 runtime fails (portable runtime check).
assert "node 20 fails" 1 "$(body "      - uses: $PINNED
        with:
          node-version: '20'")"
# RED: a direct `gh issue create`/`gh issue edit` fails, named by file:line;
# GREEN: the helper call and a commented mention pass (w6/m161).
assert "direct gh issue create fails" 1 "$(body "      - uses: $PINNED
      - run: gh issue create --title t --body b")" "ci.yml:5"
assert "direct gh issue edit fails" 1 "$(body "      - run: gh issue edit 1 --body b")" "ci.yml:4"
assert "tracking-issue helper passes" 0 "$(body "      # gh issue create is not called directly
      - uses: $PINNED
      - run: bash scripts/ops/lib/tracking-issue.sh open --label l --title t --body-file f")"
# RED: a workflow that signs or attests with cosign itself, not through
# scripts/ops/sign-image.sh, fails, named by file:line (check 3c, w22/137);
# GREEN: the script call, `cosign verify` and a commented mention pass.
assert "inline cosign sign fails" 1 "$(body "      - uses: $PINNED
      - run: |
          cosign sign --yes --oidc-provider=github-actions \"\$REF\"")" "ci.yml:6"
assert "inline cosign attest fails" 1 "$(body "      - run: cosign attest --yes --type spdxjson --predicate s.json \"\$REF\"")" "ci.yml:4"
assert "sign-image.sh passes" 0 "$(body "      # cosign sign is not called directly
      - uses: $PINNED
      - run: bash scripts/ops/sign-image.sh \"\$REF\"
      - run: cosign verify --certificate-identity-regexp x \"\$REF\"")"

# RED: a push workflow that queues its runs with `queue: max`: at 100 pending
# runs GitHub fails the next push's (check 14).
# GREEN: `queue: max` where no push starts the run, or on one job.
queue_body() { printf '%s\nconcurrency:\n  group: g\n  queue: max\n%s' "$1" "$(body "      - uses: $PINNED")"; }
assert "push workflow with queue: max fails" 1 "$(queue_body $'on:\n  push:')" "check 14"
assert "dispatched workflow with queue: max passes" 0 "$(queue_body $'on:\n  workflow_dispatch:')"
assert "job-level queue: max passes" 0 "$(printf 'on:\n  push:\njobs:\n  x:\n    concurrency:\n      group: g\n      queue: max\n    steps:\n      - uses: %s' "$PINNED")"

# --- ADR083 amendment 2026-11-09 / #CI-RUNNERS: GitHub-hosted runners --------
ARM=ubuntu-24.04-arm
job_body() {
  printf 'jobs:\n  x:\n    runs-on: %s\n    steps:\n%s' "$1" "$2"
}
# GREEN: the two approved hosted labels, scalar form.
assert "ubuntu-24.04-arm passes" 0 "$(job_body "$ARM" "      - uses: $PINNED")"
assert "ubuntu-latest passes" 0 "$(job_body ubuntu-latest "      - uses: $PINNED")"
# RED: the retired self-hosted pools, in any form, and any mention at all.
assert "self-hosted pool label fails" 1 "$(job_body "[self-hosted, Linux, ARM64, bex-ci]" "      - uses: $PINNED")" \
  "must not mention self-hosted runners"
assert "self-hosted mention in a comment fails" 1 "$(job_body "$ARM" "      # runs on the self-hosted pool
      - uses: $PINNED")" "ci.yml:5"
# RED: any other label, a list, an expression, or a runner group.
assert "unapproved hosted label fails" 1 "$(job_body ubuntu-22.04 "      - uses: $PINNED")" \
  "runs-on must be the scalar ubuntu-24.04-arm (default) or ubuntu-latest"
assert "list-form runs-on fails" 1 "$(job_body "[$ARM]" "      - uses: $PINNED")" \
  "runs-on must be the scalar"
assert "expression runs-on fails" 1 "$(job_body "\${{ matrix.os }}" "      - uses: $PINNED")" \
  "runs-on must be the scalar"
assert "runner-group mapping fails" 1 "$(printf 'jobs:\n  x:\n    runs-on:\n      group: bex-ci\n      labels: [%s]\n    steps:\n      - uses: %s' "$ARM" "$PINNED")" \
  "runs-on must be the scalar"
# GREEN: hosted runners have sudo; the disk-cleanup step needs it.
assert "sudo step passes on hosted runners" 0 "$(job_body ubuntu-latest "      - run: sudo rm -rf /usr/share/dotnet
      - uses: $PINNED")"

# --- check 6a: credentials never reach a pull_request job ---------------------
pr_wf() { # <job if-line or empty> <job extra lines> [trigger]
  printf 'on:\n  %s:\njobs:\n  x:\n%b    runs-on: %s\n%b    steps:\n      - uses: %s' \
    "${3:-pull_request}" "${1:+    $1\n}" "$ARM" "$2" "$PINNED"
}
pr_call() { # <job if-line or empty> <job extra lines> [trigger]: a job that calls a reusable workflow
  printf 'on:\n  %s:\njobs:\n  x:\n%b    uses: ./.github/workflows/reusable.yml\n%b' "${3:-pull_request}" "${1:+    $1\n}" "$2"
}
SAME_REPO="if: github.event_name != 'pull_request' || github.event.pull_request.head.repo.full_name == github.repository"
assert "secret in a PR job fails" 1 "$(pr_wf "$SAME_REPO" '    env:\n      T: ${{ secrets.PRODUCTION_TOKEN }}\n')" \
  "x: credential-bearing job must reject pull_request events"
assert "write token in a PR job fails" 1 "$(pr_wf "$SAME_REPO" '    permissions:\n      contents: write\n')" \
  "credential-bearing job must reject pull_request events"
assert "workflow write-all in a PR workflow fails" 1 "$(printf 'permissions: write-all\n%s' "$(pr_wf "$SAME_REPO" '')")" \
  "credential-bearing job must reject pull_request events"
assert "environment in a PR job fails" 1 "$(pr_wf "$SAME_REPO" '    environment: production-deploy\n')" \
  "credential-bearing job must reject pull_request events"
assert "toJSON(secrets) in a PR job fails" 1 "$(pr_wf "$SAME_REPO" '    env:\n      ALL: ${{ toJSON(secrets) }}\n')" \
  "credential-bearing job must reject pull_request events"
# RED: a same-repository gate alone still lets a branch PR read the secret.
assert "same-repository gate does not admit a credentialed PR job" 1 "$(pr_wf "if: github.event.pull_request.head.repo.full_name == github.repository" '    environment: production-deploy\n')" \
  "credential-bearing job must reject pull_request events"
# RED: pull_request_target needs its own exclusion.
assert "credentialed pull_request_target job fails" 1 "$(pr_wf "if: github.event_name != 'pull_request' || github.event.pull_request.head.repo.full_name == github.repository" '    environment: production-deploy\n' pull_request_target)" \
  "credential-bearing job must reject pull_request events"
# RED: the event test in a comment, under a `!`, beside an `||`, or beside a
# ${{ }}, which makes the whole line a string and so always true.
for cond in "always() # github.event_name != 'pull_request'" "!(github.event_name != 'pull_request')" \
  "always() || github.event_name != 'pull_request'" "\${{ always() }} && github.event_name != 'pull_request'"; do
  assert "credentialed PR job with if: $cond fails" 1 "$(pr_wf "if: $cond" '    environment: production-infra\n')" \
    "credential-bearing job must reject pull_request events"
done
# RED: a call of a reusable workflow holds what it passes on.
for extra in 'secrets: inherit' 'secrets:\n      token: x' 'permissions:\n      contents: write'; do
  assert "reusable call with $extra in a PR workflow fails" 1 "$(pr_call "$SAME_REPO" "    $extra\n")" \
    "x: credential-bearing job must reject pull_request events"
done
assert "credentialed reusable call under pull_request_target fails" 1 "$(pr_call "$SAME_REPO" '    secrets: inherit\n' pull_request_target)" \
  "x: credential-bearing job must reject pull_request events"
# GREEN: the same call with PR events excluded, or with nothing to pass on.
assert "PR-excluded reusable call with secrets passes" 0 "$(pr_call "if: github.event_name != 'pull_request'" '    secrets: inherit\n')"
assert "uncredentialed reusable call passes" 0 "$(pr_call "$SAME_REPO" '')"
# GREEN: the infra.yml terraform shape -- PR events excluded before scheduling.
assert "PR-excluded credentialed job passes" 0 "$(pr_wf "if: github.event_name != 'pull_request'" '    environment: production-infra\n    env:\n      T: ${{ secrets.PRODUCTION_TOKEN }}\n')"
# GREEN: an uncredentialed same-repository PR job, and credentials off PR workflows.
assert "uncredentialed PR job passes" 0 "$(pr_wf "$SAME_REPO" '')"
assert "secret in a push-only workflow passes" 0 "$(job_body "$ARM" "      - env:
          TOKEN: \${{ secrets.PRODUCTION_TOKEN }}
        run: ./deploy")"

# --- ADR080 F2 / w2/m89: secretless image build ------------------------------
BUILD_PUSH='docker/build-push-action@c3c9e263c25d99ce0380d002d59b67737d91b0dc # v7.4.0'
# RED: a deploy-class secret in an image-build job is exfiltratable by any
# poisoned build input — exactly the pre-split deploy.yml shape.
assert "deploy secret in image-build job fails" 1 "$(job_body "$ARM" "      - uses: $BUILD_PUSH
      - env:
          HCLOUD_TOKEN: \${{ secrets.HCLOUD_TOKEN }}
        run: ./deploy")" "image-build job must reference no secret beyond the registry-push GITHUB_TOKEN"
# RED: an environment gate on the build job would scope every environment
# secret into repo-controlled build code.
assert "environment gate on image-build job fails" 1 "$(printf 'jobs:\n  x:\n    runs-on: %s\n    environment: production-deploy\n    steps:\n      - uses: %s' "$ARM" "$BUILD_PUSH")" \
  "image-build job must not carry an environment gate"
# RED: a workflow-header secret leaks into every job, including the build.
assert "workflow-header secret with image build fails" 1 "$(printf 'env:\n  TOKEN: ${{ secrets.PRODUCTION_TOKEN }}\njobs:\n  x:\n    runs-on: %s\n    steps:\n      - uses: %s' "$ARM" "$BUILD_PUSH")" \
  "image-build job must reference no secret beyond the registry-push GITHUB_TOKEN"
# GREEN: the registry-push GITHUB_TOKEN is the build job's entire credential
# budget (the post-split deploy.yml build job shape).
assert "registry-only image-build job passes" 0 "$(job_body ubuntu-latest "      - env:
          REGISTRY_TOKEN: \${{ secrets.GITHUB_TOKEN }}
        run: docker login
      - uses: $BUILD_PUSH")"
# RED: the bracket secrets form GitHub also resolves must not slip past.
assert "bracket-form secret in image-build job fails" 1 "$(job_body "$ARM" "      - uses: $BUILD_PUSH
      - env:
          TOKEN: \${{ secrets['HCLOUD_TOKEN'] }}
        run: ./deploy")" "image-build job must reference no secret beyond the registry-push GITHUB_TOKEN"
# GREEN: deploy-class secrets remain legal in a non-build job: the secretless
# rule keys on the image build.
assert "deploy secret in non-build job passes" 0 "$(job_body "$ARM" "      - env:
          TOKEN: \${{ secrets.PRODUCTION_TOKEN }}
        run: ./deploy")"

# --- check 6b: main-only registry publication (was the bex-build pool) --------
build_job() {
  printf 'jobs:\n  x:\n    if: %s\n    runs-on: %s\n    permissions:\n      contents: read\n      packages: write\n      id-token: write\n%b    steps:\n%s' \
    "${1:-github.ref == 'refs/heads/main'}" "$ARM" "${2:-}" "${3:-      - uses: $PINNED}"
}
# GREEN: a main-gated job with GITHUB_TOKEN write scopes and secrets.GITHUB_TOKEN.
assert "main-only GITHUB_TOKEN publisher passes" 0 "$(build_job "" "" "      - env:
          GHCR_TOKEN: \${{ secrets.GITHUB_TOKEN }}
        run: ./publish")"
# RED: any other secret, dot or bracket form, or via the workflow header.
assert "deploy secret on a publisher fails" 1 "$(build_job "" "" "      - env:
          T: \${{ secrets.BEX_SSH_PRIVATE_KEY }}
        run: ./x")" "registry-publishing job may hold only GITHUB_TOKEN"
assert "bracket-form secret on a publisher fails" 1 "$(build_job "" "" "      - env:
          T: \${{ secrets['HCLOUD_TOKEN'] }}
        run: ./x")" "registry-publishing job may hold only GITHUB_TOKEN"
assert "workflow-header secret reaching a publisher fails" 1 "$(printf 'env:\n  T: ${{ secrets.HCLOUD_TOKEN }}\n%s' "$(build_job)")" \
  "registry-publishing job may hold only GITHUB_TOKEN"
assert "toJSON(secrets) on a publisher fails" 1 "$(build_job "" "" "      - env:
          ALL: \${{ toJSON(secrets) }}
        run: ./x")" "registry-publishing job may hold only GITHUB_TOKEN"
assert "lower-case github_token on a publisher passes" 0 "$(build_job "" "" "      - env:
          T: \${{ secrets.github_token }}
        run: ./publish")"
# RED: write-all, or a job not gated to main.
assert "write-all on a publisher fails" 1 "$(printf 'permissions: write-all\n%s' "$(build_job)")" \
  "registry-publishing job must not use write-all"
assert "ungated publisher fails" 1 "$(build_job "always()")" \
  "registry-publishing job must be gated to refs/heads/main"
assert "main lookalike gate fails" 1 "$(build_job "github.ref == 'refs/heads/main-x'")" \
  "registry-publishing job must be gated to refs/heads/main"
assert "ORed main gate fails" 1 "$(build_job "github.ref == 'refs/heads/main' || true")" \
  "registry-publishing job must be gated to refs/heads/main"
assert "negated term beside the main gate fails" 1 "$(build_job "github.ref == 'refs/heads/main' && !cancelled()")" \
  "registry-publishing job must be gated to refs/heads/main"
assert "main gate only in a comment on the if: line fails" 1 "$(build_job "always() # && github.ref == 'refs/heads/main'")" \
  "registry-publishing job must be gated to refs/heads/main"
assert "main gate only in a comment fails" 1 "$(build_job "always()" "    # if: github.ref == 'refs/heads/main'\n")" \
  "registry-publishing job must be gated to refs/heads/main"
# RED: workflow-level packages: write reaches a job without its own permissions.
assert "workflow-level packages write on an ungated job fails" 1 "$(printf 'permissions:\n  contents: read\n  packages: write\njobs:\n  x:\n    runs-on: %s\n    steps:\n      - uses: %s' "$ARM" "$PINNED")" \
  "registry-publishing job must be gated to refs/heads/main"
# GREEN: ANDed gates, either side, including a != comparison (deploy.yml build).
assert "ANDed main gate passes" 0 "$(build_job "github.ref == 'refs/heads/main' && needs.plan.outputs.ok == 'true'")"
assert "deploy build gate shape passes" 0 "$(build_job "needs.changes.outputs.deploy == 'true' && github.ref == 'refs/heads/main'")"
# GREEN: an environment-gated publisher is a production job (checks 8/9).
assert "environment-gated publisher passes" 0 "$(build_job "github.ref == 'refs/heads/main'" "    environment: production-deploy\n" "      - env:
          T: \${{ secrets.HCLOUD_TOKEN }}
        run: ./deploy")"
# RED: a PR workflow must keep PR events off a publisher (check 6a).
assert "publisher in a PR workflow fails" 1 "$(printf 'on:\n  pull_request:\n%s' "$(build_job)")" \
  "credential-bearing job must reject pull_request events"
assert "caller passing secrets to a publishing workflow fails" 1 "$(printf '%s\n  caller:\n    uses: ./.github/workflows/ci.yml\n    secrets: inherit\n' "$(build_job)")" \
  "which publishes to the registry"

# Checkout size (w6/m157): skip /.pm/ or name why the job needs it.
CHECKOUT='actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1'
assert "full-tree checkout fails" 1 "$(job_body "$ARM" "      - uses: $CHECKOUT")" \
  "actions/checkout must use a sparse-checkout that skips /.pm/"
assert "sparse checkout skipping .pm passes" 0 "$(job_body "$ARM" "      - uses: $CHECKOUT
        with:
          filter: blob:none
          sparse-checkout-cone-mode: false
          sparse-checkout: |
            /*
            !/.pm/")"
assert "named full checkout passes" 0 "$(job_body "$ARM" "      # full-checkout: gitleaks scans every tracked byte
      - uses: $CHECKOUT")"
assert "full-checkout without a reason fails" 1 "$(job_body "$ARM" "      # full-checkout:
      - uses: $CHECKOUT")" "actions/checkout must use a sparse-checkout"

# --- check 7: public-fork isolation for every PR-reachable job ---------------
pr_job_body() {
  printf 'on:\n  pull_request:\njobs:\n  x:\n    %s\n    runs-on: %s\n    steps:\n      - uses: %s' "$1" "$ARM" "$PINNED"
}
# RED: a pull_request job without a repository-identity gate runs fork code
# in this repository's CI (cache scope, runner minutes, logs).
assert "unguarded fork PR job fails" 1 "$(pr_job_body "name: unguarded")" \
  "reject public fork heads"
assert "unguarded reusable call fails" 1 "$(pr_call '' '')" "reject public fork heads"
# GREEN: same-repository PR branches continue to run, while fork heads skip.
assert "same-repository PR guard passes" 0 "$(pr_job_body "if: github.event_name != 'pull_request' || github.event.pull_request.head.repo.full_name == github.repository")"
# GREEN: a job in a mixed-event workflow may instead exclude all PR events.
assert "PR-excluded job passes" 0 "$(pr_job_body "if: github.event_name != 'pull_request'")"
# RED: the guard where it does not decide whether the job starts: in a comment,
# a script, a step's `if:`, or the job's `if:` beside an `||`, a `!` or a ${{ }}.
FORK_GUARD="${SAME_REPO#if: }"
assert "fork guard in a comment fails" 1 "$(pr_job_body "# $SAME_REPO")" "reject public fork heads"
assert "fork guard in a comment on the if: line fails" 1 "$(pr_job_body "if: always() # $FORK_GUARD")" "reject public fork heads"
assert "fork guard in an echo fails" 1 "$(pr_job_body 'name: x')"$'\n'"      - run: echo \"$FORK_GUARD\"" "reject public fork heads"
assert "fork guard on a step fails" 1 "$(pr_job_body 'name: x')"$'\n'"      - $SAME_REPO"$'\n        run: make test' "reject public fork heads"
for cond in "always() || $FORK_GUARD" "always() || ($FORK_GUARD)" "$FORK_GUARD || inputs.force" "!($FORK_GUARD)" \
  "(inputs.force || ($FORK_GUARD)) && always()" "\${{ always() }} && ($FORK_GUARD)" "github.event_name != 'pull_request_target'"; do
  assert "PR job with if: $cond fails" 1 "$(pr_job_body "if: $cond")" "reject public fork heads"
done
# RED: pull_request_target needs its own event test here too.
assert "pull_request_target job with the pull_request guard fails" 1 "$(pr_wf "$SAME_REPO" '' pull_request_target)" "reject public fork heads"
# GREEN: the guard joined to other conditions with `&&`, as the workflows write it.
for cond in "needs.gate.outputs.run == 'true' && ($FORK_GUARD)" "\${{ !cancelled() && ($FORK_GUARD) }}" "$FORK_GUARD # note" \
  "github.event_name == 'pull_request' && github.event.pull_request.head.repo.full_name == github.repository" \
  "(inputs.a || inputs.b) && github.event_name != 'pull_request'"; do
  assert "PR job with if: $cond passes" 0 "$(pr_job_body "if: $cond")"
done

# --- check 10: bounded uncredentialed jobs (opt-in for fixtures) --------------
export BOUNDED_JOBS_CHECK=1
assert "uncredentialed job without a timeout fails" 1 "$(job_body "$ARM" "      - uses: $PINNED")" \
  "ci.yml:x"
assert "uncredentialed job with a timeout passes" 0 "$(printf 'jobs:\n  x:\n    runs-on: %s\n    timeout-minutes: 10\n    steps:\n      - uses: %s' "$ARM" "$PINNED")"
assert "secret-holding job without a timeout passes" 0 "$(job_body "$ARM" "      - env:
          T: \${{ secrets.PRODUCTION_TOKEN }}
        run: ./deploy")"
assert "environment job without a timeout passes" 0 "$(printf 'jobs:\n  x:\n    runs-on: %s\n    environment: production-observe\n    steps:\n      - uses: %s' "$ARM" "$PINNED")"
assert "write-token job without a timeout passes" 0 "$(printf 'jobs:\n  x:\n    if: github.ref == '"'"'refs/heads/main'"'"'\n    runs-on: %s\n    permissions:\n      issues: write\n    steps:\n      - uses: %s' "$ARM" "$PINNED")"
assert "second job is checked on its own" 1 "$(printf 'jobs:\n  a:\n    runs-on: %s\n    environment: production-observe\n    steps:\n      - uses: %s\n  b:\n    runs-on: %s\n    steps:\n      - uses: %s' "$ARM" "$PINNED" "$ARM" "$PINNED")" \
  "ci.yml:b"
unset BOUNDED_JOBS_CHECK

# --- w5/m501 check 11: a production job's log is public ----------------------
# The deleted run 44033022163 printed `kubectl get pods -A -o wide` and
# `describe nodes` straight to this public repository's log.
export PUBLIC_LOG_CHECK=1
prod_job() {
  printf 'jobs:\n  x:\n    runs-on: %s\n    environment: production-cluster\n    steps:\n%s' "$ARM" "$1"
}
assert "production kubectl get pods -A to the log fails" 1 "$(prod_job "      - run: kubectl get pods -A")" \
  'ci.yml:6: job x: `kubectl get` prints to this public log'
assert "production describe nodes fails" 1 "$(prod_job "      - run: |
          set -e
          kubectl describe nodes | grep -E 'Allocated'")" 'ci.yml:8: job x: `kubectl describe`'
assert "production node list in a pipeline that prints fails" 1 "$(prod_job "      - run: kubectl get nodes -o wide | sort")" '`kubectl get`'
assert "production kubectl wait on every node fails" 1 "$(prod_job "      - run: kubectl wait --for=condition=Ready node --all")" '`kubectl wait`'
assert "-o wide in a platform namespace fails" 1 "$(prod_job "      - run: kubectl -n auth get pods -o wide")" '`kubectl get`'
assert "describe pod in a platform namespace fails" 1 "$(prod_job "      - run: kubectl -n bex-system describe pods -l app=x")" '`kubectl describe`'
assert "a tenant namespace by variable fails" 1 "$(prod_job "      - run: kubectl -n \"\$NS\" get events")" '`kubectl get`'
assert "a continued command line is one command" 1 "$(prod_job "      - run: |
          kubectl get pods \\
            -A --field-selector=status.phase=Pending")" 'ci.yml:7: job x'
assert "the admin.conf fetch makes a job production" 1 "$(body "      - env:
          BEX_SSH_KNOWN_HOSTS: \${{ secrets.BEX_SSH_KNOWN_HOSTS }}
        run: |
          bash scripts/ops/fetch-app-kubeconfig.sh \"\$RUNNER_TEMP/app.kubeconfig\"
          kubectl get pods -A
          rm -f -- \"\$RUNNER_TEMP/app.kubeconfig\"")" '`kubectl get`'
assert "-o before the resource still reads nodes" 1 "$(prod_job "      - run: kubectl -n bex-system get -o name nodes")" '`kubectl get`'
assert "-o before the verb still describes pods" 1 "$(prod_job "      - run: kubectl -o yaml -n auth describe pods")" '`kubectl describe`'
assert "a platform component's logs fail (they carry what tenants sent)" 1 "$(prod_job "      - run: kubectl -n bex-system logs deploy/bex-api --tail=30")" '`kubectl logs`'
assert "a command run in a platform pod fails" 1 "$(prod_job "      - run: |
          kubectl -n bex-system exec -i \"\$primary\" -c postgres -- \\
            psql -At -d bex -c \"SELECT 1\"")" 'ci.yml:7: job x: `kubectl exec`'
assert "stdout sent to stderr still reaches the log" 1 "$(prod_job "      - run: kubectl get pods -A >&2")" '`kubectl get`'
assert "stdout sent to a terminal device still reaches the log" 1 "$(prod_job "      - run: |
          kubectl get pods -A >/dev/stderr")" 'ci.yml:7: job x: `kubectl get`'
assert "stdout appended to a terminal device still reaches the log" 1 "$(prod_job "      - run: |
          kubectl get pods -A | sort >> /dev/stderr")" 'ci.yml:7: job x: `kubectl get`'
assert "a loop over the output may print it" 1 "$(prod_job "      - run: |
          kubectl get pods -A | while read -r p; do echo \"\$p\"; done")" 'ci.yml:7: job x: `kubectl get`'
assert "--all-namespaces=true leaves the platform namespace" 1 "$(prod_job "      - run: kubectl -n monitoring get pods --all-namespaces=true")" '`kubectl get`'
assert "-A=true leaves the platform namespace" 1 "$(prod_job "      - run: kubectl -n monitoring get pods -A=true")" '`kubectl get`'
for o in "-o json" "-o yaml" "-oyaml" "-o=json" "--output yaml" "--output=json" "-o \"json\""; do
  assert "a whole object ($o) from a platform namespace fails" 1 "$(prod_job "      - run: kubectl -n bex-system get pods $o")" '`kubectl get`'
done
for r in "get secrets -o yaml" "get secret x" "describe secret x" "get configmaps,secrets" "get deploy/x secret/y -o name" \
  "get secret x -o yaml | python3 scripts/ops/lib/public_log.py" \
  "get --template '{{.data}}' secret x" "get -v 6 secret x" "get -L app secret x"; do
  assert "a Secret read fails: $r" 1 "$(prod_job "      - run: kubectl -n secrets $r")" 'prints a Secret to this public log'
done
for r in "--raw /api/v1/secrets" "--raw=/api/v1/secrets" "--raw /api/v1/secrets | python3 scripts/ops/lib/public_log.py"; do
  assert "an API path read fails: $r" 1 "$(prod_job "      - run: kubectl -n bex-system get $r")" 'prints an API path to this public log'
done
for quoted in "'\`'" "'\$('" '\`' '\$\(' '"<("'; do
  assert "a quoted $quoted captures nothing" 1 "$(prod_job "      - run: echo $quoted && kubectl get pods -A")" '`kubectl get`'
done
assert "a --public-log script called without it fails" 1 "$(prod_job "      - run: bash scripts/ops/cluster-diagnose.sh \"\$SID\"")" \
  'scripts/ops/cluster-diagnose.sh supports --public-log'
assert "redacted, captured, redirected and platform reads pass" 0 "$(prod_job "      - run: |
          set -o pipefail
          kubectl get pods -A | python3 scripts/ops/lib/public_log.py
          kubectl get nodes -o wide \\
            | grep -v NotReady | python3 scripts/ops/lib/public_log.py
          n=\"\$(kubectl get pods -A -o name | wc -l)\"
          for p in \$(kubectl get pods -A -o name); do :; done
          kubectl wait --for=condition=Ready node --all --timeout=600s >/dev/null
          kubectl get pods -A -o name | grep -q .
          kubectl -n argocd get applications
          kubectl -n auth describe deploy openfga | tail -20
          kubectl -n bex-system logs deploy/bex-api --tail=30 | python3 scripts/ops/lib/public_log.py
          kubectl get pods -A 2>&1 | python3 scripts/ops/lib/public_log.py
          kubectl -n bex-system exec deploy/bex-api -c api -- /api version | python3 scripts/ops/lib/public_log.py
          kubectl -n bex-system exec deploy/bex-api -c api -- /api version >\"\$RUNNER_TEMP/version\"
          v=\"\$(kubectl -n bex-system exec deploy/bex-api -c api -- /api version)\"
          kubectl -n argocd get application openfga -o yaml | grep -A25 operationState: | python3 scripts/ops/lib/public_log.py
          kubectl -n argocd get application openfga -o jsonpath='{.status.health.status}'
          kubectl -n auth get secret x -o yaml >>\"\$RUNNER_TEMP/secret\"
          s=\"\$(kubectl -n auth get secret x -o jsonpath='{.data.key}')\"
          until kubectl -n auth get secret x >/dev/null 2>&1; do sleep 5; done
          s=\"it's (\$(kubectl get pods -A))\"
          s=\"\`kubectl get pods -A\`\"
          diff <(kubectl get pods -A) \"\$RUNNER_TEMP/pods\" >/dev/null
          kubectl get --raw /readyz >/dev/null
          kubectl -n secrets get pod secret
          kubectl apply -f manifest.yaml
          bash scripts/ops/cluster-diagnose.sh \"\$SID\" --public-log")"
assert "a reviewed public-log comment passes" 0 "$(prod_job "      - run: |
          # public-log: fixture namespaces only, created by this job
          # (the sweep below deletes them)
          kubectl get ns -o name")"
assert "a review comment covers only the next command" 1 "$(prod_job "      - run: |
          # public-log: fixture namespaces only
          kubectl get ns -o name
          kubectl get pods -A")" 'ci.yml:9: job x'
assert "a job without production credentials is not checked" 0 "$(job_body "$ARM" "      - run: kubectl get pods -A")"
# A shellcheck file list that names a fetcher runs none, so the job holds no
# credentials and the --public-log scripts it lists need no flag (308c2b1ae3).
assert "a lint list naming a fetcher is not production" 0 "$(job_body "$ARM" "      - run: >-
          shellcheck scripts/verify-substrate.sh
          scripts/ops/cluster-diagnose.sh")"
unset PUBLIC_LOG_CHECK

# --- w1/m68 F3: host-key pin coverage for admin.conf fetchers ---------------
# RED: a workflow that fetches admin.conf over SSH without wiring the pin. This
# is exactly the shape openbao-restore-drill.yml had — the whole reason m66's
# fix was incomplete — so it is the case that must be proven red.
assert "unpinned admin.conf fetcher fails" 1 "$(body "      - uses: $PINNED
      - run: bash scripts/ops/fetch-app-kubeconfig.sh \"\$RUNNER_TEMP/app.kubeconfig\"")" \
  "trust the control-plane host key on first use"
# RED: the same for the substrate verifier, the other SSH entry point.
assert "unpinned verify-substrate fails" 1 "$(body "      - uses: $PINNED
      - run: bash scripts/verify-substrate.sh")" \
  "trust the control-plane host key on first use"
# GREEN: wiring the secret satisfies it.
assert "pinned admin.conf fetcher passes" 0 "$(body "      - uses: $PINNED
      - env:
          BEX_SSH_KNOWN_HOSTS: \${{ secrets.BEX_SSH_KNOWN_HOSTS }}
        run: |
          bash scripts/ops/fetch-app-kubeconfig.sh \"\$RUNNER_TEMP/app.kubeconfig\"
          kubectl get nodes
          rm -f -- \"\$RUNNER_TEMP/app.kubeconfig\"")"
# GREEN: a workflow that never fetches admin.conf is unaffected.
assert "non-fetcher unaffected" 0 "$(body "      - uses: $PINNED
      - run: make test")"
# GREEN: naming the scripts in a shellcheck file list runs neither of them
# (scripts.yml, 308c2b1ae3), so it needs no pin.
assert "shellcheck list naming the fetchers unaffected" 0 "$(body "      - uses: $PINNED
      - run: >-
          shellcheck
          scripts/ops/fetch-app-kubeconfig.test.sh
          scripts/ops/primary-ip-headroom.sh scripts/verify-substrate.sh")"
# RED: running a fetcher directly as the step's command is still a fetch.
assert "unpinned direct-run verify-substrate fails" 1 "$(body "      - uses: $PINNED
      - run: ./scripts/verify-substrate.sh")" \
  "trust the control-plane host key on first use"

# RED: scrubbing the fetched kubeconfig before cluster work reproduces deploy
# run 32913749053's localhost:8080 failure.
assert "premature kubeconfig scrub fails" 1 "$(body "      - uses: $PINNED
      - env:
          BEX_SSH_KNOWN_HOSTS: \${{ secrets.BEX_SSH_KNOWN_HOSTS }}
        run: |
          bash scripts/ops/fetch-app-kubeconfig.sh \"\$RUNNER_TEMP/app.kubeconfig\"
          rm -f -- \"\$RUNNER_TEMP/app.kubeconfig\"
      - run: kubectl get nodes")" \
  "delete app.kubeconfig before their last cluster command"
# RED: an early scrub plus a final scrub is still broken during the workload.
assert "duplicate kubeconfig scrub fails" 1 "$(body "      - uses: $PINNED
      - env:
          BEX_SSH_KNOWN_HOSTS: \${{ secrets.BEX_SSH_KNOWN_HOSTS }}
        run: |
          bash scripts/ops/fetch-app-kubeconfig.sh \"\$RUNNER_TEMP/app.kubeconfig\"
          rm -f -- \"\$RUNNER_TEMP/app.kubeconfig\"
      - run: kubectl get nodes
      - run: rm -f -- \"\$RUNNER_TEMP/app.kubeconfig\"")" \
  "do not scrub it exactly once"

# --- w8/m30 t005 / ADR050: restore workflows must carry the age decrypt key --
# RED: a restore workflow that disables dotenv but never passes the key. This is
# exactly what failed run 32814333448 — the drill's env list predated Tier A
# encryption — so it is the case that must be proven red.
assert "keyless restore workflow fails" 1 "$(body "      - uses: $PINNED
      - env:
          RESTORE_SKIP_DOTENV: \"1\"
        run: bash scripts/ops/restore-openbao.sh --target-namespace restore-x --verify-path p")" \
  "AGE_BACKUP_PRIVATE_KEY"
# RED: the key alone is insufficient when the runner has no age executable.
assert "keyed restore without age runtime fails" 1 "$(body "      - uses: $PINNED
      - env:
          RESTORE_SKIP_DOTENV: \"1\"
          AGE_BACKUP_PRIVATE_KEY: \${{ secrets.AGE_BACKUP_PRIVATE_KEY }}
        run: bash scripts/ops/restore-openbao.sh --target-namespace restore-x --verify-path p")" \
  "RESTORE_AGE_IMAGE"
# GREEN: a digest-pinned fallback image gives the restore helper an age runtime.
assert "keyed restore with pinned age runtime passes" 0 "$(body "      - uses: $PINNED
      - env:
          RESTORE_SKIP_DOTENV: \"1\"
          AGE_BACKUP_PRIVATE_KEY: \${{ secrets.AGE_BACKUP_PRIVATE_KEY }}
          RESTORE_AGE_IMAGE: example.invalid/age@sha256:0000000000000000000000000000000000000000000000000000000000000000
        run: bash scripts/ops/restore-openbao.sh --target-namespace restore-x --verify-path p")"
# GREEN: a restore invocation that keeps dotenv loading gets the key from .env.
assert "dotenv restore unaffected" 0 "$(body "      - uses: $PINNED
      - run: bash scripts/ops/restore-etcd.sh")"

# --- check 12: no unlocked package fetch beside a credential -----------------
# RED: the pre-lock mobile-release.yml shape — npx resolves eas-cli's whole
# graph afresh next to EXPO_TOKEN.
assert "credentialed job with npx foo@1.2.3 fails" 1 "$(job_body "$ARM" "      - env:
          T: \${{ secrets.PRODUCTION_TOKEN }}
        run: npx foo@1.2.3 build")" "job x: holds a credential but fetches an unlocked package"
assert "environment job with npx --yes fails" 1 "$(printf 'jobs:\n  x:\n    runs-on: %s\n    environment: production-release\n    steps:\n      - run: npx --yes prettier@3.4.2 --check .' "$ARM")" \
  "fetches an unlocked package"
assert "write-token job with npx fails" 1 "$(printf 'jobs:\n  x:\n    runs-on: %s\n    permissions:\n      contents: write\n    steps:\n      - run: |\n          npx @scope/tool@2.0.0' "$ARM")" \
  "ci.yml:8: job x"
assert "workflow-level secret reaching an npx job fails" 1 "$(printf 'env:\n  T: ${{ secrets.PRODUCTION_TOKEN }}\n%s' "$(job_body "$ARM" "      - run: npm exec --yes foo@1")")" \
  "fetches an unlocked package"
assert "credentialed job with pnpm dlx fails" 1 "$(job_body "$ARM" "      - env:
          T: \${{ secrets.PRODUCTION_TOKEN }}
        run: pnpm dlx foo")" "fetches an unlocked package"
# GREEN: docs.yml's uncredentialed prettier; a credentialed job running a
# binary npm ci installed from a lockfile; a commented-out npx.
assert "uncredentialed npx --yes prettier passes" 0 "$(job_body "$ARM" "      - run: npx --yes prettier@3.4.2 --check \"**/*.md\"")"
assert "credentialed job running a locked binary passes" 0 "$(job_body "$ARM" "      - working-directory: tools/eas
        run: npm ci --ignore-scripts
      - env:
          T: \${{ secrets.PRODUCTION_TOKEN }}
        run: tools/eas/node_modules/.bin/eas build --non-interactive")"
assert "commented npx in a credentialed job passes" 0 "$(job_body "$ARM" "      - env:
          T: \${{ secrets.PRODUCTION_TOKEN }}
        run: |
          # was: npx eas-cli@24.11.0 build
          ./build")"

# --- check 18: no Actions cache beside a credential --------------------------
BUILDKIT_PIN="$(python3 -c 'import json, sys; print(next(r["committed"] for r in json.load(open(sys.argv[1]))["images"] if r["id"] == "helper-buildkit"))' \
  "$root/lego/operator/internal/build/toolchain-freshness.json")"
cache_job() { # <job lines, the credential included> <uses> [with lines]
  printf 'jobs:\n  x:\n    runs-on: %s\n%b    steps:\n      - uses: %s\n        with:\n%b' "$ARM" "$1" "$2@$SHA40" "${3:-          key: v\n}"
}
RELEASE='    environment: production-release\n'
PUSHES='    permissions:\n      contents: write\n'
# RED: an environment, a write token or a secret beside each action that
# restores a cache by default, or is told to.
for action in actions/setup-go actions/cache actions/cache/restore docker/setup-qemu-action aquasecurity/setup-trivy aquasecurity/trivy-action; do
  assert "$action's cache in an environment job fails" 1 "$(cache_job "$RELEASE" "$action")" "ci.yml:6: job x: holds a credential but restores an Actions cache"
done
assert "a cache in a write-token job fails" 1 "$(cache_job "$PUSHES" actions/setup-go '          cache-dependency-path: go.sum\n')" "restores an Actions cache"
assert "a cache in a secret-holding job fails" 1 "$(cache_job '    env:\n      T: ${{ secrets.PRODUCTION_TOKEN }}\n' actions/setup-go)" "restores an Actions cache"
assert "setup-node with a cache fails" 1 "$(cache_job "$RELEASE" actions/setup-node '          cache: npm\n')" "restores an Actions cache"
assert "a buildx it downloads is cached and fails" 1 "$(cache_job "$RELEASE" docker/setup-buildx-action "          version: v0.30.0\n          driver-opts: image=$BUILDKIT_PIN\n")" "restores an Actions cache"
assert "a build that reads the Actions cache fails" 1 "$(cache_job "$PUSHES" docker/build-push-action '          cache-from: type=gha\n')" "restores an Actions cache"
assert "a cache switched by an expression fails" 1 "$(cache_job "$RELEASE" actions/setup-go '          cache: ${{ inputs.cache }}\n')" "restores an Actions cache"
assert "a job's own cache-mode wins over the workflow's" 1 "$(printf 'cache-mode: none\n%s' "$(cache_job "$RELEASE    cache-mode: read\n" actions/setup-go)")" "restores an Actions cache"
# GREEN: the job takes no cache, or the action's own is off.
assert "cache-mode none on the job passes" 0 "$(cache_job "$RELEASE    cache-mode: none\n" actions/cache)"
assert "cache-mode none on the workflow passes" 0 "$(printf 'cache-mode: none\n%s' "$(cache_job "$RELEASE" actions/cache)")"
assert "setup-go without its cache passes" 0 "$(cache_job "$RELEASE" actions/setup-go '          cache: false # built from source\n')"
assert "setup-qemu without its cache passes" 0 "$(cache_job "$RELEASE" docker/setup-qemu-action '          cache-image: false\n')"
assert "setup-node without a cache passes" 0 "$(cache_job "$RELEASE" actions/setup-node '          node-version: "24"\n')"
# GREEN: a job without a credential, a test suite's, keeps its cache.
assert "a cache in an uncredentialed job passes" 0 "$(cache_job '' actions/setup-go)"

# --- check 19: no tests beside a credential ----------------------------------
SIGNS='    permissions:\n      contents: read\n      id-token: write\n'
READS='    permissions:\n      contents: read\n'
test_job() { # <job lines, the credential included> [run value]
  printf 'jobs:\n  x:\n    runs-on: %s\n%b    steps:\n      - run: %b' "$ARM" "$1" "${2:-go test ./...}"
}
# RED: each kind of credential, the job's own or the workflow's.
assert "tests in a write-token job fail" 1 "$(test_job "$PUSHES")" "ci.yml:7: job x: holds a credential but runs tests"
assert "tests in a signing job fail" 1 "$(test_job "$SIGNS")" "but runs tests"
assert "tests in an environment job fail" 1 "$(test_job "$READS$RELEASE")" "but runs tests"
assert "tests in a secret-holding job fail" 1 "$(test_job "$READS"'    env:\n      T: ${{ secrets.PRODUCTION_TOKEN }}\n')" "but runs tests"
assert "tests under a workflow that may write fail" 1 "$(printf 'permissions:\n  contents: write\n%s' "$(test_job '')")" "but runs tests"
assert "tests under a workflow's secret fail" 1 "$(printf 'env:\n  T: ${{ secrets.PRODUCTION_TOKEN }}\n%s' "$(test_job "$READS")")" "but runs tests"
# RED: each runner, and the forms a step writes it in.
for run in 'go -C lego/cli test ./...' 'make -C lego/operator test' 'cargo test --locked' 'yarn test' 'yarn test:unit' 'yarn --cwd dashboard test' \
  'npm run test:integration' 'pnpm -r test' 'node --require ./setup.js --test a.js' 'node_modules/.bin/jest' 'yarn vitest run' 'python3 -m pytest' \
  'npx playwright test' '|\n          cd lego/cli && GOWORK=off go test -race ./...'; do
  assert "'$run' beside a credential fails" 1 "$(test_job "$RELEASE" "$run")" "but runs tests"
done
# GREEN: a job without a credential tests, also under a workflow that may write;
# a credentialed job builds, and tests its own script before it uses the token.
assert "tests in a job without a credential pass" 0 "$(test_job "$READS")"
assert "a job's own permissions win over the workflow's" 0 "$(printf 'permissions:\n  id-token: write\n%s' "$(test_job "$READS")")"
assert "a build in a release job passes" 0 "$(test_job "$RELEASE$SIGNS" '|\n          # go test ran in another job\n          go build ./cmd/test\n          yarn build && test -d dist')"
assert "a script's self-test beside issues: write passes" 0 "$(test_job '    permissions:\n      issues: write\n' '|\n          bash scripts/ci-red-streak.test.sh\n          python3 -m unittest scripts/test_ci_red_streak.py')"

# --- check 13: every buildx builder boots the reviewed BuildKit pin ---------
BUILDX='docker/setup-buildx-action@f87e5991a6d7451dcb8d9637bfbc97413f497069 # v4.4.1'
OTHER_DIGEST="moby/buildkit:v0.30.0@sha256:$(printf '%064d' 0)"
buildx_with() { # <driver-opts value>
  job_body "$ARM" "      - uses: $BUILDX
        with:
          driver-opts: $1"
}
# RED: no driver-opts boots buildx's moving default builder.
assert "setup-buildx without driver-opts fails" 1 "$(job_body "$ARM" "      - uses: $BUILDX")" \
  "ci.yml:5: job x: setup-buildx-action sets no driver-opts image="
assert "setup-buildx with only other driver-opts fails" 1 "$(buildx_with "network=host")" \
  "sets no driver-opts image="
assert "tag-only BuildKit image fails" 1 "$(buildx_with "image=moby/buildkit:v0.30.0")" \
  "image=moby/buildkit:v0.30.0 is not the helper-buildkit pin"
assert "BuildKit digest other than helper-buildkit fails" 1 "$(buildx_with "image=$OTHER_DIGEST")" \
  "is not the helper-buildkit pin"
assert "any buildx-stable-1 mention fails" 1 "$(buildx_with "image=$BUILDKIT_PIN
      # pre-pull moby/buildkit:buildx-stable-1")" "names the moving moby/buildkit:buildx-stable-1 tag"
# GREEN: the literal pin, inline or in a block scalar beside other options.
assert "pinned BuildKit digest passes" 0 "$(buildx_with "image=$BUILDKIT_PIN")"
assert "pinned BuildKit in a driver-opts block passes" 0 "$(buildx_with "|
            network=host
            image=$BUILDKIT_PIN")"
# GREEN: deploy.yml's shape — a pre-pull step carrying the pin hands the ref
# that succeeded (Docker Hub or mirror) to setup-buildx.
prepull() { # <pre-pull image> [order: before|after]
  local pull="      - id: buildkit
        env:
          BUILDKIT_IMAGE: $1
        run: docker pull \"\$BUILDKIT_IMAGE\" && echo \"image=\$BUILDKIT_IMAGE\" >>\"\$GITHUB_OUTPUT\""
  local buildx="      - uses: $BUILDX
        with:
          driver-opts: image=\${{ steps.buildkit.outputs.image }}"
  if [ "${2:-before}" = before ]; then
    job_body "$ARM" "$pull
$buildx"
  else
    job_body "$ARM" "$buildx
$pull"
  fi
}
assert "output of a pinned pre-pull passes" 0 "$(prepull "$BUILDKIT_PIN")"
# GREEN: native-common-image.yml's qualify jobs — bootstrap reads the pin from
# the inventory row itself.
assert "native-common bootstrap output passes" 0 "$(job_body "$ARM" "      - id: buildkit
        run: python3 .github/scripts/native-common-qualify.py bootstrap \"\$QUALIFICATION_ROOT\"
      - id: buildx
        uses: $BUILDX
        with:
          driver-opts: image=\${{ steps.buildkit.outputs.image }}")"
# RED: the output of a step that pulls a tag, or of no earlier step.
assert "output of a tag-only pre-pull fails" 1 "$(prepull "moby/buildkit:v0.30.0")" \
  "comes from a step that does not pull the helper-buildkit pin"
assert "output of a later step fails" 1 "$(prepull "$BUILDKIT_PIN" after)" \
  "names no earlier step of this job"
assert "output of another job's step fails" 1 "$(printf 'jobs:\n  a:\n    runs-on: %s\n    steps:\n      - id: buildkit\n        env:\n          BUILDKIT_IMAGE: %s\n        run: docker pull "$BUILDKIT_IMAGE"\n  b:\n    runs-on: %s\n    steps:\n      - uses: %s\n        with:\n          driver-opts: image=${{ steps.buildkit.outputs.image }}' "$ARM" "$BUILDKIT_PIN" "$ARM" "$BUILDX")" \
  "job b: driver-opts image=\${{ steps.buildkit.outputs.image }} names no earlier step"

# --- check 20: every workflow installs the same yq ----------------------------
# RED: another version in any of the workflows that install one, by its line.
yq_pin="$(sed -n 's/^  YQ_VERSION: //p' "$root/.github/workflows/gitops.yml")"
yq_workflows=(acceptance clusterapi-validate edge-test gitops sign-in-acceptance)
mkdir "$tmp/yq"
for i in "${!yq_workflows[@]}"; do
  sed -E "s#(YQ_VERSION(=|: )|yq/releases/download/v)${yq_pin//./\\.}#\\10.0.$i#" \
    "$root/.github/workflows/${yq_workflows[i]}.yml" >"$tmp/yq/${yq_workflows[i]}.yml"
done
yq_err="$(WORKFLOWS_DIR="$tmp/yq" "$SCRIPT" 2>&1 >/dev/null)" && yq_err="it passed"
for i in "${!yq_workflows[@]}"; do
  if grep -qF "0.0.$i"$'\t'"$tmp/yq/${yq_workflows[i]}.yml:" <<<"$yq_err"; then
    echo "ok: another yq in ${yq_workflows[i]}.yml is refused"
  else
    echo "FAIL: another yq in ${yq_workflows[i]}.yml — not refused by its line: $yq_err" >&2
    fails=$((fails + 1))
  fi
done

# --- check 21: no allowlist hides a real credential from the secret scan -----
# The repository's own .gitleaks.toml with one more allowlist.
allowlisted() { # <targetRules> <regexes> [regexTarget]
  cat "$root/.gitleaks.toml"
  printf '\n[[allowlists]]\ndescription = "one more"\ntargetRules = [%s]\nregexTarget = "%s"\nregexes = [%s]\n' "$1" "${3:-secret}" "$2"
}
generic='"generic-api-key"'
assert "a narrow allowlist passes" 0 "$(allowlisted "$generic" "'''^req-[0-9]{12}\$'''")" "" .gitleaks.toml
for regex in '.*' '' '^[0-9a-f]{64}$' '(?i)^[0-9A-F-]{36}$' '^[A-Za-z0-9+/]{40,}={0,2}$' '^[a-z]+_' '[[:alnum:]]{20}'; do
  assert "an allowlist for '$regex' fails" 1 "$(allowlisted "$generic" "'''$regex'''")" "(one more): " .gitleaks.toml
done
assert "an allowlist for a key's name fails" 1 "$(allowlisted "$generic" "'''(?i)api_?key'''" match)" \
  "(one more): its regex matches a made-up key" .gitleaks.toml
assert "a second regex in an allowlist fails" 1 "$(allowlisted "$generic" "'''^req-''', '''.*'''")" "write description, targetRules" .gitleaks.toml
for rules in '"github-pat"' "$generic, \"github-pat\"" ''; do
  assert "an allowlist for the rules [$rules] fails" 1 "$(allowlisted "$rules" "'''^req-[0-9]{12}\$'''")" "write description, targetRules" .gitleaks.toml
done
assert "a line-wide allowlist fails" 1 "$(allowlisted "$generic" "'''^req-[0-9]{12}\$'''" line)" "write description, targetRules" .gitleaks.toml
for line in '\[extend\]' 'useDefault = true'; do
  assert "a config without $line fails" 1 "$(grep -vx "$line" "$root/.gitleaks.toml")" "start it with [extend]" .gitleaks.toml
done

# GREEN: the real canonical tree passes end-to-end (inventory + deploy wiring).
if "$SCRIPT" >/dev/null 2>&1; then
  echo "ok: real tree passes"
else
  echo "FAIL: real tree — validator red on the canonical .github/workflows" >&2
  fails=$((fails + 1))
fi

# Durable structural guards for the sibling deliverables (m58 "can't be silently
# deleted" spirit): the dashboard audit gate and the dependabot config.
dash="$root/.github/workflows/dashboard-test.yml"
crit='yarn npm audit .*--severity[= ]critical'
# Present + severity intact (deletion / critical→high downgrade turns this red)
# AND the gate isn't neutered inline with `|| true` (a weakening this catches).
if grep -Eq "$crit" "$dash" \
  && grep -Eq 'yarn npm audit .*--severity[= ]high' "$dash" \
  && ! grep -E "$crit" "$dash" | grep -q '|| true'; then
  echo "ok: dashboard audit gate present (critical gate + high warn, gate not neutered)"
else
  echo "FAIL: dashboard-test.yml lost/neutered its yarn npm audit critical-gate + high-warn steps" >&2
  fails=$((fails + 1))
fi

# The job that builds Render's MCP server from upstream's main holds no
# credential, so check 18 does not cover it: it still uses no Actions cache and
# leaves no token in its checkout.
drift_job="$(awk '/^  [a-z-]+:$/ { inside = ($1 == "render-mcp:") } inside' "$root/.github/workflows/render-schema-drift.yml")"
if grep -qx '    cache-mode: none' <<<"$drift_job" && grep -qx '          persist-credentials: false' <<<"$drift_job"; then
  echo "ok: the render-mcp job uses no cache and leaves no token in its checkout"
else
  echo "FAIL: render-schema-drift.yml's render-mcp job needs cache-mode: none and persist-credentials: false" >&2
  fails=$((fails + 1))
fi

# --- check 9: production-secret confinement (w3/m173, #ENV-REVIEWERS) ---------
secrets_table="$tmp/production-secrets.txt"
printf '%s\n' '# fixture table' 'PROD_TOKEN production-deploy,production-observe' >"$secrets_table"
read_job() { # <environment-line-or-empty> <expression>
  printf 'jobs:\n  x:\n    runs-on: ubuntu-24.04-arm\n%s    steps:\n      - run: echo ok\n        env:\n          T: ${{ %s }}' "$1" "$2"
}
prod_job() { read_job "$1" "secrets.$2"; } # <environment-line-or-empty> <secret-name>
export PRODUCTION_SECRETS_FILE="$secrets_table"
# GREEN: the secret is read inside one of its assigned environments.
assert "production secret in assigned environment passes" 0 "$(prod_job '    environment: production-observe
' PROD_TOKEN)"
# GREEN: the mapping form (environment: {name: …}) is understood.
assert "production secret in mapping-form environment passes" 0 "$(prod_job '    environment:
      name: production-deploy
' PROD_TOKEN)"
# RED: a secret the table does not list, whatever environment the job runs in.
assert "unlisted secret fails" 1 "$(prod_job '' OTHER_TOKEN)" "x: reads secret OTHER_TOKEN, which the table does not list"
assert "unlisted secret in a production environment fails" 1 "$(prod_job '    environment: production-deploy
' OTHER_TOKEN)" "x: reads secret OTHER_TOKEN, which the table does not list"
# GREEN: GITHUB_TOKEN is minted for each run and never stored.
assert "GITHUB_TOKEN needs no table line" 0 "$(prod_job '' GITHUB_TOKEN)"
# The bracket form reads the same secret, so the same rules hold.
assert "bracket reference in assigned environment passes" 0 "$(read_job '    environment: production-deploy
' "secrets['PROD_TOKEN']")"
assert "bracket reference without environment fails" 1 "$(read_job '' "secrets[ 'PROD_TOKEN' ]")" \
  "reads production secret PROD_TOKEN outside a production environment"
assert "bracket reference to an unlisted secret fails" 1 "$(read_job '' "secrets['OTHER_TOKEN']")" "reads secret OTHER_TOKEN"
# RED: GitHub matches context and secret names in any case.
assert "lower-case reference fails" 1 "$(read_job '' "Secrets.prod_token")" "reads production secret PROD_TOKEN outside"
# RED: a }} inside a literal does not end the expression.
assert "reference after a literal holding }} fails" 1 "$(read_job '' "format('{{\"t\":\"{0}\"}}', secrets.PROD_TOKEN)")" \
  "reads production secret PROD_TOKEN outside"
# RED: a read that names no secret could be any of them, even in an environment.
for whole in 'toJSON(secrets)' 'toJSON(secrets.*)' 'secrets[matrix.name]'; do
  assert "$whole fails" 1 "$(read_job '    environment: production-deploy
' "$whole")" "x: reads the secrets context without naming one secret"
done
assert "workflow-level toJSON(secrets) fails" 1 "$(printf 'env:\n  T: ${{ toJSON(secrets) }}\n%s' "$(body '      - run: echo ok')")" \
  "(workflow-level): reads the secrets context without naming one secret"
# `secrets: inherit` reads nothing itself: a local callee is scanned like any
# workflow, and nothing here sees what another repository's workflow reads.
assert "secrets: inherit to a local workflow passes" 0 "$(printf 'jobs:\n  x:\n    uses: ./.github/workflows/ci.yml\n    secrets: inherit')"
assert "secrets: inherit to another repository's workflow fails" 1 "$(printf 'jobs:\n  x:\n    uses: o/r/.github/workflows/w.yml@%s\n    secrets: inherit' "$SHA40")" \
  "x: reads the secrets context without naming one secret"
# GREEN: the word alone is not a read: a path, a namespace, a quoted literal,
# another context's key.
assert "text and literals naming secrets pass" 0 "$(printf 'on:\n  push:\n    paths:\n      - "internal/secrets.go"\njobs:\n  x:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      - run: kubectl -n secrets get pods\n        if: ${{ github.event.inputs.secrets == '\''secrets'\'' && steps.secrets.outputs.ok }}')"
# RED: no environment at all.
assert "production secret without environment fails" 1 "$(prod_job '' PROD_TOKEN)" \
  "reads production secret PROD_TOKEN outside a production environment"
# RED: an environment the table does not assign to that secret.
assert "production secret in wrong environment fails" 1 "$(prod_job '    environment: production-release
' PROD_TOKEN)" "in environment production-release"
# RED: workflow-level env exposes the secret to every job.
assert "workflow-level production secret fails" 1 "$(printf 'env:\n  T: ${{ secrets.PROD_TOKEN }}\n%s' "$(prod_job '    environment: production-deploy
' PROD_TOKEN)")" "above jobs:"
# GREEN: a commented-out reference is not a read.
assert "commented production secret ignored" 0 "$(printf 'jobs:\n  x:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      # T: ${{ secrets.PROD_TOKEN }}\n      - run: echo ok')"
# RED: a job reads its secrets in its own environment, not the previous job's.
assert "a job does not inherit the previous job's environment" 1 "$(printf 'jobs:\n  a:\n    runs-on: ubuntu-24.04-arm\n    environment: production-deploy\n    steps:\n      - run: echo ok\n  b:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      - run: echo ok\n        env:\n          T: ${{ secrets.PROD_TOKEN }}')" \
  "b: reads production secret PROD_TOKEN outside a production environment"
# GREEN: mapping form with a trailing comment on `environment:`.
assert "commented mapping-form environment passes" 0 "$(prod_job '    environment: # gate
      name: production-observe
' PROD_TOKEN)"
# GREEN: flow-mapping form.
assert "flow-mapping environment passes" 0 "$(prod_job '    environment: { name: production-deploy, url: https://bex.co }
' PROD_TOKEN)"
unset PRODUCTION_SECRETS_FILE

# Scan the patch actually present in the immutable release image, including
# when its readable tag names only the major/minor line. A latest-release
# lookup would pass over vulnerabilities still embedded in the pinned image.
go_fixture="$tmp/release-go"
mkdir -p "$go_fixture/bin" "$go_fixture/lego"
resolver=$(yq -r '.jobs.govulncheck.steps[] | select(.id == "goline") | .run' "$root/.github/workflows/govulncheck.yml")
cat >"$go_fixture/bin/docker" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$DOCKER_ARGS"
echo "$1" >>"$DOCKER_ARGS.calls"
[ "$(wc -l <"$DOCKER_ARGS.calls")" -gt "${FAILED_CALLS:-0}" ] || exit 1
printf '%s\n' "$IMAGE_GO_VERSION"
EOF
printf '#!/usr/bin/env bash\n' >"$go_fixture/bin/sleep"
chmod +x "$go_fixture/bin/docker" "$go_fixture/bin/sleep"
release_image="golang:1.26@sha256:$(printf '%064d' 1)"
# The real builder line carries --platform=$BUILDPLATFORM (w6/m158).
printf 'FROM --platform=$BUILDPLATFORM %s AS builder\n' "$release_image" >"$go_fixture/lego/Dockerfile"
if (cd "$go_fixture" && PATH="$go_fixture/bin:$PATH" \
    DOCKER_ARGS="$go_fixture/docker-args" IMAGE_GO_VERSION=go1.26.8 \
    GITHUB_OUTPUT="$go_fixture/output" bash -euo pipefail -c "$resolver") \
  && grep -qx 'version=1.26.8' "$go_fixture/output" \
  && grep -qxF "$release_image" "$go_fixture/docker-args" \
  && [ "$(yq -r '.jobs.govulncheck.steps[] | select(.name == "Scan the Go platform modules (fail on any reachable vuln)") | .env.GOTOOLCHAIN' "$root/.github/workflows/govulncheck.yml")" = local ]; then
  echo "ok: govulncheck scans the pinned image's patch without toolchain auto-upgrades"
else
  echo "FAIL: govulncheck toolchain differs from the release image" >&2
  fails=$((fails + 1))
fi
# A Docker Hub error is no finding: four failed pulls are retried, a fifth
# fails the step.
for failed in 4 5; do
  rm -f "$go_fixture/output" "$go_fixture/docker-args.calls"
  rc=0
  (cd "$go_fixture" && PATH="$go_fixture/bin:$PATH" FAILED_CALLS="$failed" \
    DOCKER_ARGS="$go_fixture/docker-args" IMAGE_GO_VERSION=go1.26.8 \
    GITHUB_OUTPUT="$go_fixture/output" bash -euo pipefail -c "$resolver") >/dev/null 2>&1 || rc=$?
  read_version=no
  if grep -qsx 'version=1.26.8' "$go_fixture/output"; then read_version=yes; fi
  case "$failed:$rc:$read_version" in
    4:0:yes | 5:1:no) echo "ok: release Go resolver after $failed failed pulls exits $rc" ;;
    *)
      echo "FAIL: release Go resolver after $failed failed pulls: exit $rc, version read: $read_version" >&2
      fails=$((fails + 1))
      ;;
  esac
done
for bad in unpinned malformed-version; do
  printf 'FROM %s AS builder\n' "$release_image" >"$go_fixture/lego/Dockerfile"
  image_version=not-a-go-version
  if [ "$bad" = unpinned ]; then
    printf 'FROM golang:1.26 AS builder\n' >"$go_fixture/lego/Dockerfile"
    image_version=go1.26.8
  fi
  if (cd "$go_fixture" && PATH="$go_fixture/bin:$PATH" \
      DOCKER_ARGS="$go_fixture/docker-args" IMAGE_GO_VERSION="$image_version" \
      GITHUB_OUTPUT="$go_fixture/output" bash -euo pipefail -c "$resolver") >"$go_fixture/error" 2>&1; then
    echo "FAIL: release Go resolver accepted $bad" >&2
    fails=$((fails + 1))
  else
    echo "ok: release Go resolver rejects $bad"
  fi
done

dependabot="$root/.github/dependabot.yml"
# Every Go module that ships builds standalone (GOWORK=off), so each needs its
# own Dependabot directory; one missing means its advisories never get a PR
# (w1/m174: reachable x/net advisories sat red for six days with none).
go_dirs="$(yq -N '[.updates[] | select(."package-ecosystem" == "gomod") | .directories[]] | sort | join(",")' "$dependabot" 2>/dev/null || true)"
# Every npm tree gets its bumps as PRs like the dashboard: the mobile app, the
# locked eas-cli and expo-mcp (tools/), both plugins and the native base
# image's Node tools. A tree left out raised alerts that never got a PR
# (w37/m1142); so did the seccomp generator's Go module.
npm_dirs="$(yq -N '[.updates[] | select(."package-ecosystem" == "npm") | .directory] | sort | join(",")' "$dependabot" 2>/dev/null || true)"
if grep -q 'package-ecosystem: *"\?github-actions' "$dependabot" 2>/dev/null \
  && [ "$npm_dirs" = "/dashboard,/deploy/native-base,/mobile,/plugins/opencode/bex,/plugins/pi/bex,/tools/eas,/tools/expo-mcp" ] \
  && [ "$go_dirs" = "/lego/backend,/lego/cli,/lego/operator,/lego/types,/scripts/seccomp-render-v1" ]; then
  echo "ok: dependabot.yml declares github-actions, every npm tree and every lego/ Go module"
else
  echo "FAIL: .github/dependabot.yml missing github-actions, an npm tree, or a lego/ Go module (npm directories: '$npm_dirs', gomod directories: '$go_dirs')" >&2
  fails=$((fails + 1))
fi

# The mobile release installs eas-cli from tools/eas with npm ci (check 12):
# package.json names one exact version, the lock records it with an integrity
# hash for every package, the version satisfies mobile/eas.json's cli.version,
# and the release job runs npm ci there.
if eas_err="$(python3 - "$root" <<'PY' 2>&1
import json, pathlib, re, sys
root = pathlib.Path(sys.argv[1])
pkg = json.loads((root / "tools/eas/package.json").read_text())
lock = json.loads((root / "tools/eas/package-lock.json").read_text())
cli = json.loads((root / "mobile/eas.json").read_text())["cli"]["version"]
want = pkg["dependencies"]["eas-cli"]
assert re.fullmatch(r"\d+\.\d+\.\d+", want), f"eas-cli must be one exact version, not {want!r}"
assert lock["packages"][""]["dependencies"] == pkg["dependencies"], "package-lock.json is stale against package.json"
assert lock["packages"]["node_modules/eas-cli"]["version"] == want, "package-lock.json locks another eas-cli"
loose = [name for name, entry in lock["packages"].items() if name and not entry.get("integrity", "").startswith("sha512-")]
assert not loose, f"lock entries without an integrity hash: {loose[:5]}"
floor = re.fullmatch(r">=\s*(\d+)\.(\d+)\.(\d+)", cli)
assert floor, f"unexpected eas.json cli.version {cli!r}"
assert tuple(map(int, want.split("."))) >= tuple(map(int, floor.groups())), f"eas-cli {want} does not satisfy {cli}"
release = (root / ".github/workflows/mobile-release.yml").read_text()
assert "        working-directory: tools/eas\n        run: npm ci " in release, "mobile-release.yml no longer runs npm ci in tools/eas"
PY
)"; then
  echo "ok: tools/eas locks one exact eas-cli that mobile/eas.json accepts, installed with npm ci"
else
  echo "FAIL: tools/eas eas-cli lock: $eas_err" >&2
  fails=$((fails + 1))
fi

# A CLI release without the Homebrew tap key fails before it publishes, instead
# of skipping Homebrew and ending green (w4/862). Runs the step's own script.
if tap_err="$(python3 - "$root" <<'PY' 2>&1
import os, pathlib, re, subprocess, sys, textwrap
text = (pathlib.Path(sys.argv[1]) / ".github/workflows/cli-release.yml").read_text()
release = text.split("\n  release:\n", 1)[1]
steps = re.split(r"(?m)^      - ", release)[1:]
def step(name):
    found = [i for i, s in enumerate(steps) if s.startswith(f"name: {name}\n")]
    assert len(found) == 1, f"cli-release.yml has {len(found)} steps named {name!r}"
    return found[0]
check, publish, brew = map(step, ("require the Homebrew tap key", "publish GitHub release", "publish Homebrew formula"))
assert check < publish < brew, "the tap key is not required before the release is published"
for i in (check, brew):
    assert "TAP_KEY: ${{ secrets.BEX_TAP_PUSH_KEY }}" in steps[i], f"step {i} does not read BEX_TAP_PUSH_KEY"
    assert not re.search(r"(?m)^        (if|continue-on-error):", steps[i]), f"step {i} can be skipped or ignored"
script = textwrap.dedent(steps[check].split("        run: |\n", 1)[1])
def run(key):
    return subprocess.run(["bash", "-e", "-c", script], env={**os.environ, "TAP_KEY": key}, capture_output=True, text=True)
missing, present = run(""), run("not-a-key")
assert missing.returncode == 1 and "::error::BEX_TAP_PUSH_KEY is not set" in missing.stderr, f"a missing key: {missing}"
assert present.returncode == 0 and not present.stdout + present.stderr, "a present key is refused or printed"
PY
)"; then
  echo "ok: a CLI release without the Homebrew tap key fails before it publishes"
else
  echo "FAIL: cli-release.yml Homebrew tap key: $tap_err" >&2
  fails=$((fails + 1))
fi

# deploy.yml itself, changed one way at a time (checks 15-16). The mutation is
# Python over `t`, the file's text, and must change it.
assert_deploy() { # <label> <want-rc> <mutation> [expected-stderr-substring]
  local label="$1" want="$2" mutation="$3" needle="${4:-}" dir err got=0
  dir="$tmp/wf-$RANDOM-$RANDOM"
  mkdir -p "$dir"
  python3 - "$root/.github/workflows/deploy.yml" "$dir/deploy.yml" "$mutation" <<'PY' || { echo "FAIL: $label: the mutation did not apply" >&2; fails=$((fails + 1)); return; }
import re, sys
before = open(sys.argv[1]).read()
scope = {"t": before, "re": re}
exec(sys.argv[3], scope)
if sys.argv[3] and scope["t"] == before:
    sys.exit(1)
open(sys.argv[2], "w").write(scope["t"])
PY
  err="$(WORKFLOWS_DIR="$dir" "$SCRIPT" 2>&1 >/dev/null)" || got=$?
  if [ "$got" -ne "$want" ] || { [ -n "$needle" ] && ! grep -qF "$needle" <<<"$err"; }; then
    echo "FAIL: $label — exit $got, want $want naming '$needle': $err" >&2
    fails=$((fails + 1))
    return
  fi
  echo "ok: $label (exit $got)"
}
guard="        if: \${{ env.SUPERSEDED != 'true' }}\\n"
model="      - name: apply authorization model\\n"
assert_deploy "deploy.yml as it is passes" 0 ""
assert_deploy "a step after the write-back without the superseded guard fails" 1 \
  "t = t.replace(\"$model$guard\", \"$model\")" "deploy step 'apply authorization model'"
assert_deploy "a superseded guard that another condition can bypass fails" 1 \
  "t = t.replace(\"$model$guard\", \"$model\" + \"$guard\".replace(' }}', ' || always() }}'))" "deploy step 'apply authorization model'"
assert_deploy "always() on a step skipped only through another step fails" 1 \
  "t = t.replace(\"steps.roll_bex.outcome == 'success' && env.SUPERSEDED != 'true'\", \"steps.roll_bex.outcome == 'success'\")" \
  "deploy step 'write the OpenSandbox tenant-lookup credential'"
assert_deploy "a new unnamed step after the write-back fails" 1 \
  "t = t.replace('      - name: apply prod app-of-apps\\n', '      - run: kubectl apply -f x.yaml\\n      - name: apply prod app-of-apps\\n')" \
  "run: kubectl apply -f x.yaml"
assert_deploy "a renamed write-back fails instead of checking nothing" 1 \
  "t = t.replace('name: pin image digests in GitOps (write-back)', 'name: pin')" "has no step named"
assert_deploy "pushes and dispatches in one group fail" 1 \
  "t = re.sub(r'(?m)^(  group: bex-production-deploy).*', r'\\1', t)" "dispatches must not share a group with pushes"
one_at_a_time="the deploy job must run one at a time"
job_group="      group: reviewed-helm-mirror\\n      queue: max\\n      cancel-in-progress: false\\n"
assert_deploy "a deploy job whose group depends on the event fails" 1 \
  "t = t.replace('group: reviewed-helm-mirror', 'group: deploy-\${{ github.event_name }}')" "$one_at_a_time"
assert_deploy "a deploy job that keeps one pending run fails" 1 \
  "t = t.replace('$job_group', '$job_group'.replace('      queue: max\\n', ''))" "$one_at_a_time"
assert_deploy "a deploy job that cancels the running deploy fails" 1 \
  "t = t.replace('$job_group', '$job_group'.replace('false', 'true'))" "$one_at_a_time"
assert_deploy "a deploy job without a group fails" 1 \
  "t = t.replace('    concurrency:\\n$job_group', '')" "$one_at_a_time"

assert_deploy "a script run through another script, outside the sparse checkout, fails" 1 \
  "t = t.replace('            /scripts/ops/lib/\\n', '            /scripts/lib/\\n')" \
  "job secret-scan-alert: scripts/secret-scan-alert.sh runs scripts/ops/lib/tracking-issue.sh"
assert_deploy "a script a step runs, outside the sparse checkout, fails" 1 \
  "t = t.replace('            /scripts/gitleaks.sh\\n', '')" "job secret-scan: a step runs scripts/gitleaks.sh"

if [ "$fails" -eq 0 ]; then
  echo "PASS: github-actions-validate.sh"
else
  echo "FAIL: $fails case(s)" >&2
  exit 1
fi
