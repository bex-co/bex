#!/usr/bin/env bash
# Supply-chain + runtime guard for bex's GitHub Actions (w7/m65, m1/m59, m62):
#
#  0. One workflow shape: the checks below read a workflow line by line, so one
#     written in a form they cannot read fails first.
#  1. Every third-party `uses:` ref is pinned to a full 40-hex commit SHA, so a
#     retagged/compromised upstream release (the 2025 tj-actions/changed-files
#     attack vector) can never change what runs in CI. `.github/dependabot.yml`
#     keeps the pins fresh; adding/upgrading an action requires reviewing its
#     upstream action.yml, release notes, inputs, permissions, and nested
#     composite actions first, then updating the pinned SHA + `# vX.Y.Z` comment.
#  2. The reviewed inventory (Node 24-compatible majors) is diffed against the
#     tree so a new/changed action can't slip in unreviewed.
#  3. No end-of-life Node 20 runtime; every Gitleaks scan goes through the
#     checksum-pinned scripts/gitleaks.sh, and deploy.yml keeps its w1/m59
#     supersession wiring.
#  4. Workflows fetching admin.conf pin the SSH host and keep the fetched
#     kubeconfig alive until their last cluster command.
#  5. GitHub-hosted runners (owner decision 2026-11-09; ADR083 amendment,
#     `.pm/DO_NOT_DO.md` #CI-RUNNERS re-opened): every job `runs-on` is the
#     scalar `ubuntu-24.04-arm` (default) or `ubuntu-latest` (x64, for
#     linux/amd64 image work only), and no workflow mentions `self-hosted`.
#  6. Credential boundary: a credential-bearing job (secrets, environment, a
#     write token, or `secrets:` passed to a reusable workflow) in a
#     `pull_request` workflow must reject PR events, and a registry-publishing
#     job without an environment is main-only and holds no secret beyond
#     GITHUB_TOKEN (what the retired bex-build pool enforced).
#  7. Public-fork isolation: any job in a `pull_request` workflow, a call of a
#     reusable workflow included, must either reject fork PRs by repository
#     identity or reject all PR events.
#  8. Secretless image build (ADR080 F2, w2/m89): a job that builds images with
#     docker/build-push-action executes repo-controlled code, so it may
#     reference no secret beyond the registry-push GITHUB_TOKEN and must not
#     carry an `environment:` gate — deploy credentials belong to a separate
#     environment-gated job consuming the build's digests.
#  9. Production-secret confinement (w3/m173, ADR083 obligation 5,
#     `.pm/DO_NOT_DO.md` #ENV-REVIEWERS): every secret a workflow reads, except
#     GITHUB_TOKEN, is listed in scripts/production-secrets.txt and read by
#     name. A job may read one only while running in one of the environments
#     that table assigns to it, and no workflow may reference one above `jobs:`
#     (where it would reach every job). With every production-* environment
#     main-only and the secrets in environment scope, a workflow on any other
#     branch cannot obtain them.
# 12. Locked tools: a credentialed job never fetches a package at run time
#     (`npx <pkg>@…`, `npx --yes`, `pnpm dlx`, …); it runs a binary `npm ci`
#     installed from a lockfile.
# 13. Pinned BuildKit: every docker/setup-buildx-action step boots the
#     `helper-buildkit` pin from the toolchain-freshness inventory.
# 14. No capped push queue: a workflow that runs on push never queues its runs
#     with a workflow-level `queue: max`.
# 15. A superseded deploy changes nothing: in deploy.yml's `deploy` job, every
#     step after the digest write-back requires `env.SUPERSEDED != 'true'`.
# 16. No dropped or overlapping deploy: deploy.yml queues dispatches apart from
#     pushes, and its `deploy` job runs one at a time in a fixed group.
# 17. Whole sparse checkouts: a job whose checkout lists single paths lists
#     every script its steps run, and every script those run.
# 18. No cache beside a credential: a credentialed job restores no Actions cache.
# 19. No tests beside a credential: a credentialed job runs no test suite.
# 20. One yq: every workflow that installs yq installs the same version.
# 21. A whole secret scan: .gitleaks.toml keeps the default rules, and each of its
#     allowlists narrows one rule by a shape that no made-up key has.
#
# Setting WORKFLOWS_DIR overrides the scanned tree; the self-test
# (github-actions-validate.test.sh) points it at fixtures to exercise the
# portable checks (SHA pin, Node 20 absence) in isolation. Only the default,
# override-free invocation additionally runs the canonical-tree checks (reviewed
# inventory diff + deploy.yml content), which pin this repo's specific tree.
set -euo pipefail
cd "$(dirname "$0")/.."

# The seam is "was an override supplied?", not a path string-compare — so an
# explicit WORKFLOWS_DIR=.github/workflows (or a differently-spelled path to the
# same tree) can't silently drop the canonical checks.
if [ -n "${WORKFLOWS_DIR:-}" ]; then
  canonical_tree=0
else
  canonical_tree=1
  WORKFLOWS_DIR=".github/workflows"
fi

# Third-party `uses:` refs, comment-stripped, with fully-commented lines and the
# 3 local `./` reusable-workflow refs excluded (path refs to this repo, exempt).
third_party_refs() {
  grep -vhE '^[[:space:]]*#' "$WORKFLOWS_DIR"/*.yml 2>/dev/null \
    | grep -oE 'uses:[[:space:]]+[^[:space:]#]+' \
    | awk '{print $2}' | grep -v '^\./' | sort -u
}

collect_workflow_files() {
  if [ "$canonical_tree" -eq 1 ]; then
    find .github/workflows -name '*.yml' 2>/dev/null | LC_ALL=C sort
  else
    find "$WORKFLOWS_DIR" -name '*.yml' 2>/dev/null | LC_ALL=C sort
  fi
}

# 0. One workflow shape. Every check here, and scripts/lib/public_log_check.py,
# reads a workflow line by line, without a YAML library. The same workflow in
# another valid form (a flow map, a quoted key, a deeper indent, a wrapped value)
# would pass them unread, so this refuses each such form and names the one to
# write. The text of a block scalar (`run: |`) is a string and is skipped.
unread_shapes() {
  python3 - "$WORKFLOWS_DIR" <<'PY'
import pathlib, re, sys

NAME = r"[A-Za-z0-9_-]+"
SCOPES = r"permissions:(?: (?:\{\}|read-all|write-all))?(?: +#.*)?"
# What a line directly under each of these is, and how to write it.
FORMS = {
    "file": (rf"(?:on|jobs):|{SCOPES}|(?!(?:on|jobs|permissions):){NAME}:(?: .*)?",
             "a top-level key as a plain `name:` at the start of its line"),
    "on": (rf"{NAME}:|workflow_(?:dispatch|call): \{{\}}",
           "`on:` alone on its line, each trigger under it as a bare `name:` two spaces in, and a trigger's own"
           " lines deeper (`workflow_dispatch: {}` and `workflow_call: {}` may be empty maps)"),
    "jobs": (rf"{NAME}:", "`jobs:` alone on its line, and each job under it as a bare `name:` two spaces in"),
    "job": (rf"{SCOPES}|(?!permissions:){NAME}:(?: .*)?",
            "a job's key as a plain `name:` four spaces in, and the key's own lines deeper"),
    "permissions": (rf"{NAME}: (?:read|write|none)(?: +#.*)?",
                    "`permissions:` alone on its line (or with `{}`, `read-all` or `write-all`), and each scope"
                    " under it two spaces deeper, as `scope: read`, `scope: write` or `scope: none`"),
}
ENTRY = r"(?:- +)*"
# What no line may hold, whatever it is under: the last matches one that starts
# neither a key nor a list item, so it continues the value above it.
REFUSED = (
    (rf"""{ENTRY}(?:(?:{NAME}: +)?(?:[\[{{].*?)?["']{NAME}["']\s*|{NAME} +):""", "the key as a plain `name:`, without quotes"),
    (rf"{ENTRY}(?:{NAME}: +)?[&*]\w", "the value out, without a YAML anchor or alias"),
    (rf"(?!{ENTRY}{NAME}:(?: |$)|- )", "the value on its key's line, or in a `|` or `>-` block"),
)
SCALAR = re.compile(rf"( *{ENTRY})(?:{NAME}:|-) +[|>][-+0-9]*(?: +#.*)?")

for path in sorted(pathlib.Path(sys.argv[1]).rglob("*.y*ml")):
    if path.suffix == ".yaml":
        print(f"{path}: name it {path.stem}.yml, the extension the checks read")
        continue
    scalar = None  # the indent of the key whose block scalar this is
    parents = [["file", -2, False]]  # its form, its indent, and whether a line under it was read
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = line.rstrip()
        text = line.lstrip(" ")
        indent = len(line) - len(text)
        if not text or (scalar is not None and indent > scalar):
            continue
        scalar = None
        if text.startswith("#"):
            continue
        opened = SCALAR.fullmatch(line)
        if opened:
            scalar = len(opened[1])
        while indent <= parents[-1][1]:
            parents.pop()
        parent, above, read = parents[-1]
        parents[-1][2] = True
        write = next((form for shape, form in REFUSED if re.match(shape, text)), None)
        if indent == above + 2:
            key = text.split(":")[0]
            if not re.fullmatch(FORMS[parent][0], text):
                write = write or FORMS.get(key, FORMS[parent])[1]
            elif parent == "jobs":
                parents.append(["job", indent, False])
            elif key in ("on", "jobs", "permissions"):
                parents.append([key, indent, False])
        elif not read:
            write = write or FORMS[parent][1]
        if write:
            print(f"{path}:{number}: write {write}")
PY
}
shape_problems="$(unread_shapes)"
if [ -n "$shape_problems" ]; then
  echo "FAIL: a workflow is written in a form the checks below cannot read (check 0):" >&2
  printf '%s\n' "$shape_problems" >&2
  exit 1
fi

# 1. SHA-pin enforcement: every third-party ref must be a full 40-hex commit SHA.
unpinned="$(third_party_refs | grep -vE '@[0-9a-f]{40}$' || true)"
if [ -n "$unpinned" ]; then
  echo "FAIL: third-party action refs must be pinned to a full 40-hex commit SHA (not a mutable tag):" >&2
  printf '  %s\n' $unpinned >&2
  exit 1
fi

# 3a. No end-of-life Node 20 runtime.
if grep -REn "node-version:[[:space:]]*['\"]?20(['\"]|$)" "$WORKFLOWS_DIR"; then
  echo "FAIL: workflows must not install the end-of-life Node 20 runtime" >&2
  exit 1
fi

# 3b. One tracking-issue path (w6/m161). Every scheduled monitor opens, updates
# and closes its issue through scripts/ops/lib/tracking-issue.sh, which retries a
# lost create only after re-listing; a hand-rolled `gh issue create` or
# `gh issue edit` can open a duplicate or skip the label.
direct_issue_writes="$(grep -HnE 'gh issue (create|edit)([^[:alnum:]_-]|$)' "$WORKFLOWS_DIR"/*.yml 2>/dev/null \
  | grep -vE '^[^:]+:[0-9]+:[[:space:]]*#' | cut -d: -f1,2 || true)"
if [ -n "$direct_issue_writes" ]; then
  echo "FAIL: workflows must open/update tracking issues with scripts/ops/lib/tracking-issue.sh, not gh issue create/edit:" >&2
  printf '  %s\n' $direct_issue_writes >&2
  exit 1
fi

# 3c. One image-signing path (w22/137). A workflow signs and attests a pushed
# image through scripts/ops/sign-image.sh, which retries a brief Rekor or
# registry error within bounded attempts; a bare `cosign sign` or `cosign attest`
# gives up after cosign's one built-in retry and leaves the image pushed but
# unsigned. deploy.yml (several images at once, skipping a present SBOM) and
# native-base-image.yml (Rekor v2 signing config) sign their own way, and
# cli-release.yml signs a blob.
direct_signing="$(grep -HnE 'cosign[[:space:]]+(sign|attest)([^[:alnum:]_]|$)' "$WORKFLOWS_DIR"/*.yml 2>/dev/null \
  | grep -vE '^[^:]+:[0-9]+:[[:space:]]*#' \
  | grep -vE '^([^:]*/)?(deploy|cli-release|native-base-image)\.yml:' | cut -d: -f1,2 || true)"
if [ -n "$direct_signing" ]; then
  echo "FAIL: workflows must sign and attest images with scripts/ops/sign-image.sh, not cosign sign/attest (check 3c):" >&2
  printf '  %s\n' $direct_signing >&2
  exit 1
fi

# 4. Host-key pin coverage (w1/m68 F3). scripts/ops/lib/ssh-hostkey.sh falls back to
# StrictHostKeyChecking=accept-new when no pin is supplied, so a workflow that
# fetches /etc/kubernetes/admin.conf over SSH without wiring BEX_SSH_KNOWN_HOSTS
# trusts a first-seen control-plane key and hands every later step whatever
# kubeconfig that host returned. w1/m66 wired two of the three such workflows and
# missed openbao-restore-drill.yml — the one that then uses the OpenBao unseal
# keys and root token. This derives the list from the tree rather than naming
# workflows, so a NEW admin.conf fetcher is caught the day it is added. A
# fetcher runs one of the scripts (`bash|sh <script>`, or `run: <script>`); a
# workflow that only names one, such as a shellcheck file list,
# fetches nothing. Check 11 reads the same rule (RUNS_FETCHER in
# scripts/lib/public_log_check.py); change both together.
admin_conf_fetchers() {
  grep -lE '((^|[[:space:];&|(])(bash|sh)[[:space:]]+|run:[[:space:]]+)(\./)?scripts/(ops/fetch-app-kubeconfig|verify-substrate)\.sh' "$WORKFLOWS_DIR"/*.yml 2>/dev/null || true
}
unpinned_fetchers=""
for wf in $(admin_conf_fetchers); do
  grep -Fq 'BEX_SSH_KNOWN_HOSTS' "$wf" || unpinned_fetchers="$unpinned_fetchers $wf"
done
if [ -n "$unpinned_fetchers" ]; then
  echo "FAIL: these workflows fetch admin.conf over SSH without wiring the BEX_SSH_KNOWN_HOSTS pin," >&2
  echo "      so they trust the control-plane host key on first use:" >&2
  printf '  %s\n' $unpinned_fetchers >&2
  exit 1
fi

# 4a. Kubeconfig credential lifetime. The SSH key can and should be scrubbed as
# soon as admin.conf has been fetched, but deleting app.kubeconfig in that same
# step leaves KUBECONFIG pointing at a missing file. kubectl then falls back to
# localhost:8080 and every real cluster operation fails. Derived from the same
# fetcher inventory as the host-key check so new credentialed workflows inherit
# the guard automatically.
invalid_kubeconfig_lifetimes=""
for wf in $(admin_conf_fetchers); do
  cleanup_count="$(grep -cF 'rm -f -- "$RUNNER_TEMP/app.kubeconfig"' "$wf" || true)"
  cleanup_line="$(grep -nF 'rm -f -- "$RUNNER_TEMP/app.kubeconfig"' "$wf" \
    | tail -n 1 | cut -d: -f1 || true)"
  last_cluster_line="$(grep -nE '(^|[^[:alnum:]_-])(kubectl|helm|clusterctl)([^[:alnum:]_-]|$)' "$wf" \
    | grep -vE '^[0-9]+:[[:space:]]*#' | tail -n 1 | cut -d: -f1 || true)"
  if [ "$cleanup_count" -ne 1 ] \
    || { [ -n "$last_cluster_line" ] && [ "${cleanup_line:-0}" -le "$last_cluster_line" ]; }; then
    invalid_kubeconfig_lifetimes="$invalid_kubeconfig_lifetimes $wf"
  fi
done
if [ -n "$invalid_kubeconfig_lifetimes" ]; then
  echo "FAIL: these workflows delete app.kubeconfig before their last cluster command (or do not scrub it exactly once):" >&2
  printf '  %s\n' $invalid_kubeconfig_lifetimes >&2
  exit 1
fi

# 4b. ADR050 Tier A decrypt custody. A workflow that runs a
# scripts/ops/restore-*.sh with dotenv loading disabled supplies the script's whole
# environment itself — and since 2026-08-04 every Tier A snapshot is
# age-encrypted, so omitting AGE_BACKUP_PRIVATE_KEY fails at the decrypt step.
# Derived from the tree so a future etcd/KeyValue restore workflow is caught
# the day it is added.
restore_workflows() {
  local workflow
  while IFS= read -r workflow; do
    grep -lE 'scripts/ops/restore-[a-z]+\.sh' "$workflow" 2>/dev/null || true
  done < <(collect_workflow_files)
}
restore_workflow_files=()
restore_workflow_count=0
while IFS= read -r wf; do
  if [ -n "$wf" ]; then
    restore_workflow_files+=("$wf")
    restore_workflow_count=$((restore_workflow_count + 1))
  fi
done < <(restore_workflows)
keyless_restores=()
ageless_restores=()
keyless_restore_count=0
ageless_restore_count=0
if [ "$restore_workflow_count" -gt 0 ]; then
  for wf in "${restore_workflow_files[@]}"; do
    grep -Fq 'RESTORE_SKIP_DOTENV' "$wf" || continue
    if ! grep -Fq 'AGE_BACKUP_PRIVATE_KEY' "$wf"; then
      keyless_restores+=("$wf")
      keyless_restore_count=$((keyless_restore_count + 1))
    fi
    if ! grep -Eq '^[[:space:]]+RESTORE_AGE_IMAGE:[[:space:]]+[^[:space:]#]+@sha256:[0-9a-f]{64}([[:space:]#]|$)' "$wf"; then
      if ! grep -Fq 'AGE_LINUX_ARM64_SHA256: c6878a324421b69e3e20b00ba17c04bc5c6dab0030cfe55bf8f68fa8d9e9093a' "$wf" \
        || ! grep -Fq 'age-v${AGE_VERSION}-linux-arm64.tar.gz' "$wf" \
        || ! grep -Fq 'sha256sum --check --strict' "$wf" \
        || ! grep -Fq '>>"$GITHUB_PATH"' "$wf"; then
        ageless_restores+=("$wf")
        ageless_restore_count=$((ageless_restore_count + 1))
      fi
    fi
  done
fi
if [ "$keyless_restore_count" -gt 0 ]; then
  echo "FAIL: these workflows run a restore script with RESTORE_SKIP_DOTENV but never pass" >&2
  echo "      AGE_BACKUP_PRIVATE_KEY, so an .age snapshot fails at the decrypt step (ADR050):" >&2
  printf '  %s\n' "${keyless_restores[@]}" >&2
  exit 1
fi
if [ "$ageless_restore_count" -gt 0 ]; then
  echo "FAIL: these workflows can receive an encrypted restore but provide neither" >&2
  echo "      a digest-pinned RESTORE_AGE_IMAGE nor a checksum-pinned age CLI:" >&2
  printf '  %s\n' "${ageless_restores[@]}" >&2
  exit 1
fi

# 5. GitHub-hosted runners (owner decision 2026-11-09, re-opening
# .pm/DO_NOT_DO.md #CI-RUNNERS; ADR083 amendment). Every job runs on a fresh
# GitHub-hosted VM that is discarded afterwards, so no job inherits another
# job's files, tools or credentials. `runs-on` is exactly one scalar label:
# `ubuntu-24.04-arm` by default (native ARM64, so the pinned *_linux_arm64
# tool downloads and scripts/ops/hashicorp-install.sh stay valid) or
# `ubuntu-latest` (x64) for linux/amd64 image work that would otherwise run
# under QEMU. Matrix/expression labels, runner groups and every `self-hosted`
# mention fail: the operator-custodied pools are retired, and a stale label
# would queue forever rather than run.
invalid_runner_contract=""
self_hosted_mentions=""
for wf in $(collect_workflow_files); do
  mentions="$(grep -n 'self-hosted' "$wf" | cut -d: -f1 | sed "s|^|$wf:|" || true)"
  [ -z "$mentions" ] || self_hosted_mentions="${self_hosted_mentions}${self_hosted_mentions:+
}${mentions}"
  violations="$(awk -v file="$wf" '
    /^[[:space:]]*runs-on:/ {
      if ($0 ~ /^    runs-on: (ubuntu-24\.04-arm|ubuntu-latest)[[:space:]]*$/) next
      print file ":" NR ": runs-on must be the scalar ubuntu-24.04-arm (default) or ubuntu-latest (amd64 image work)"
    }
  ' "$wf")"
  [ -z "$violations" ] || invalid_runner_contract="${invalid_runner_contract}${invalid_runner_contract:+
}${violations}"
done
if [ -n "$self_hosted_mentions" ]; then
  echo "FAIL: workflows must not mention self-hosted runners — bex CI runs on GitHub-hosted runners (ADR083 amendment 2026-11-09, .pm/DO_NOT_DO.md #CI-RUNNERS):" >&2
  printf '  %s\n' $self_hosted_mentions >&2
  exit 1
fi
if [ -n "$invalid_runner_contract" ]; then
  echo "FAIL: every job must run on exactly one approved GitHub-hosted runner label:" >&2
  printf '%s\n' "$invalid_runner_contract" >&2
  exit 1
fi

# What a job's own `if:` requires, for checks 6 and 7. That line alone decides
# whether the job starts: the same words in a comment, a step or a script do not.
# shellcheck disable=SC2016 # an awk program: nothing here is the shell's
JOB_IF_AWK='
  # The condition of the job in text: the line of its `if:`, without a comment
  # or the ${{ }} around the whole. With anything beside its ${{ }}, GitHub
  # reads a string, which is always true, so that is no condition.
  function job_if(text,    cond) {
    if (!match(text, /\n    if: [^\n]*/)) return ""
    cond = substr(text, RSTART + 9, RLENGTH - 9)
    sub(/[[:space:]]+#.*/, "", cond)
    if (cond ~ /^[[:space:]]*\$\{\{.*\}\}[[:space:]]*$/) { sub(/\$\{\{/, "", cond); sub(/\}\}[[:space:]]*$/, "", cond) }
    gsub(/^[[:space:]]+|[[:space:]]+$/, "", cond)
    return cond ~ /\$\{\{|\}\}/ ? "" : cond
  }
  # Whether cond holds only when term does: it is term, or joins term to the
  # rest with `&&`, outside any parentheses and with no `||` beside it.
  function requires(cond, term) {
    while (sub(/\([^()]*\)/, "", cond)) {}
    return cond !~ /\|\|/ && index(" && " cond " && ", " && " term " && ") > 0
  }
  function not_event(event) { return "github.event_name != \047" event "\047" }
'

# 6. Credential boundary, keyed on what the retired trust pools signaled.
#
# 6a (was "bex-ci holds no credential; bex-production rejects PRs"): a job that
# can run for a pull_request must hold nothing worth stealing. A job holding
# repository/environment secrets, an `environment:`, write-all or any write
# token scope, or passing `secrets:` to the reusable workflow it calls, in a
# workflow a pull_request(_target) triggers, must reject that event before
# GitHub schedules it (the infra.yml terraform shape). A top-level secret or
# write permission applies to every job in the workflow. The rejection must be
# an ANDed `github.event_name != 'pull_request'` on the job's `if:`; the fork
# guard's `… || same repository` form still admits PRs.
#
# 6b (was the bex-build pool, w6/m155): a registry-publishing job
# (`packages: write`, job- or workflow-level) without an environment is
# main-only image publication. It may hold GITHUB_TOKEN write scopes but no
# other secret and not write-all, and its `if:` must AND in
# github.ref == 'refs/heads/main' (no `||`, no negation). Environment-gated
# publishers (the deploy job) are production jobs instead: checks 8 and 9.
runner_trust_violations() {
  local wf
  for wf in $(collect_workflow_files); do
    awk -v file="$wf" "$JOB_IF_AWK"'
      function check_job() {
        if (job == "" || block !~ /\n    (runs-on|uses):/) return
        foreign_secret = workflow_foreign_secret || block_foreign_secret(block)
        environment = block ~ /\n    environment:/
        job_write_all = block ~ /\n    permissions:[[:space:]]*write-all([[:space:]]|$)/
        credentialed = workflow_credentialed \
          || block ~ /\$\{\{[[:space:]]*secrets\./ \
          || whole_secrets(block) || block ~ /\n    secrets:/ \
          || environment || job_write_all \
          || block ~ /\n      [A-Za-z0-9_-]+:[[:space:]]*write([[:space:]]|$)/
        own_permissions = block ~ /\n    permissions:/
        publishes = block ~ /\n      packages:[[:space:]]*write([[:space:]]|$)/ \
          || job_write_all || (!own_permissions && (workflow_packages_write || workflow_write_all))
        if (credentialed && ((has_pull_request && !requires(job_if(block), not_event("pull_request"))) \
          || (has_pull_request_target && !requires(job_if(block), not_event("pull_request_target"))))) {
          print file ":" job ": credential-bearing job must reject pull_request events"
        }
        if (publishes && !environment) {
          if (foreign_secret) print file ":" job ": registry-publishing job may hold only GITHUB_TOKEN, not another secret"
          if (workflow_write_all || job_write_all) print file ":" job ": registry-publishing job must not use write-all"
          if (!main_gated(job_if(block))) print file ":" job ": registry-publishing job must be gated to refs/heads/main"
        }
      }
      # The condition ANDs in the exact main ref; any `||` or negation (other
      # than a `!=` comparison) could re-open other refs.
      function main_gated(cond) {
        if (cond ~ /\|\|/) return 0
        gsub(/!=/, "", cond)
        if (cond ~ /!/) return 0
        return cond ~ /(^|&&[[:space:]]*)github\.ref == \047refs\/heads\/main\047[[:space:]]*(&&|$)/
      }
      # The whole secrets object inside an expression, e.g. toJSON(secrets):
      # it carries every secret at once.
      function whole_secrets(text) {
        return text ~ /\$\{\{[^}]*[^A-Za-z0-9_.]secrets[[:space:]]*(\)|\}\})/
      }
      # A secrets.<NAME> reference other than GITHUB_TOKEN (dot or bracket form;
      # context names are case-insensitive), or the whole secrets object.
      function block_foreign_secret(text,    rest, name) {
        if (whole_secrets(text)) return 1
        rest = text
        while (match(rest, /secrets(\.[A-Za-z0-9_]+|\[[^]]*\])/)) {
          name = substr(rest, RSTART + 7, RLENGTH - 7)
          gsub(/^[.[]|[]"\047 ]/, "", name)
          if (toupper(name) != "GITHUB_TOKEN") return 1
          rest = substr(rest, RSTART + RLENGTH)
        }
        return 0
      }
      !in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*write([[:space:]]|$)/ { workflow_credentialed = 1 }
      !in_jobs && /^  packages:[[:space:]]*write([[:space:]]|$)/ { workflow_packages_write = 1 }
      !in_jobs && /^permissions:[[:space:]]*write-all([[:space:]]|$)/ { workflow_credentialed = 1 }
      !in_jobs && /\$\{\{[[:space:]]*secrets\./ { workflow_credentialed = 1 }
      !in_jobs && block_foreign_secret($0) { workflow_foreign_secret = 1 }
      !in_jobs && /^permissions:[[:space:]]*write-all([[:space:]]|$)/ { workflow_write_all = 1 }
      /^  pull_request:[[:space:]]*$/ { has_pull_request = 1 }
      /^  pull_request_target:[[:space:]]*$/ { has_pull_request_target = 1 }
      /^jobs:[[:space:]]*$/ { in_jobs = 1; next }
      in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ {
        check_job()
        job = $1
        sub(/:$/, "", job)
        block = "\n" $0
        next
      }
      in_jobs && job != "" { block = block "\n" $0 }
      END { check_job() }
    ' "$wf"
  done
}

# 6c. A reusable workflow that publishes to the registry must not be handed
# secrets by its caller (`secrets:` mapping or `secrets: inherit`): the
# callee's own scan cannot see what the caller passes.
build_caller_violations() {
  local wf callee name
  for callee in $(collect_workflow_files); do
    grep -qE '^ *packages:[[:space:]]*write([[:space:]]|$)' "$callee" || continue
    name="$(basename "$callee")"
    for wf in $(collect_workflow_files); do
      awk -v file="$wf" -v callee="$name" '
        function check() {
          if (job != "" && block ~ ("\n    uses: \\./\\.github/workflows/" callee) && block ~ /\n    secrets:/)
            print file ":" job ": passes secrets to " callee ", which publishes to the registry"
        }
        /^jobs:[[:space:]]*$/ { in_jobs = 1; next }
        in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { check(); job = $1; sub(/:$/, "", job); block = "\n" $0; next }
        in_jobs && job != "" { block = block "\n" $0 }
        END { check() }
      ' "$wf"
    done
  done
}

# 6b. Checkout size (w6/m157). .pm board evidence is ~93% of the tree, and a
# full checkout of it held production runners for 31 minutes. Every
# actions/checkout step uses a sparse checkout (skipping /.pm/ unless it re-
# includes the board paths it reads) or says why it needs everything with a
# `# full-checkout: <reason>` comment on the line above.
checkout_violations() {
  local wf
  for wf in $(collect_workflow_files); do
    awk -v file="$wf" '
      function flush() {
        if (open && !sparse && !full) print file ":" line ": actions/checkout must use a sparse-checkout that skips /.pm/, or carry a # full-checkout: <reason> comment"
        open = 0
      }
      /^[[:space:]]*(- )?uses:[[:space:]]*actions\/checkout@/ {
        flush()
        open = 1; sparse = 0; line = NR; full = (prev ~ /#[[:space:]]*full-checkout:[[:space:]]*[^[:space:]]/)
        indent = match($0, /[^ ]/)
        prev = $0; next
      }
      open {
        if ($0 ~ /^[[:space:]]*$/) { prev = $0; next }
        if (match($0, /[^ ]/) <= indent || $0 ~ /^[[:space:]]*- /) flush()
        else if ($0 ~ /sparse-checkout:/) sparse = 1
      }
      { prev = $0 }
      END { flush() }
    ' "$wf"
  done
}
checkout_problems="$(checkout_violations)"
if [ -n "$checkout_problems" ]; then
  echo "FAIL: a checkout fetches the whole tree, .pm board evidence included:" >&2
  printf '%s\n' "$checkout_problems" >&2
  exit 1
fi

trust_violations="$(runner_trust_violations; build_caller_violations)"
if [ -n "$trust_violations" ]; then
  echo "FAIL: credentials reach pull_request jobs, or registry publication escapes main:" >&2
  printf '%s\n' "$trust_violations" >&2
  exit 1
fi

# 7. Public-fork isolation. A public fork can control code reached by `make`,
# package-manager, and test steps without editing the workflow itself. Every
# job in a pull_request workflow therefore has to prove one of two
# things before GitHub schedules it: the PR head belongs to this repository, or
# the job excludes pull_request events entirely. This is defense in depth with
# the repository's "Require approval for all external contributors" setting;
# neither control substitutes for the other. The proof is in the job's own `if:`:
# the identity test, the event test, or `<event test> || <identity test>` (in
# parentheses beside anything else), alone or joined to the rest with `&&`.
pull_request_workflows() {
  grep -lE '^  pull_request(_target)?:' "$WORKFLOWS_DIR"/*.yml 2>/dev/null || true
}

unguarded_pr_jobs() {
  local wf
  for wf in $(pull_request_workflows); do
    awk -v file="$wf" "$JOB_IF_AWK"'
      function rejects_forks(cond, event,    same, guard, at) {
        same = "github.event.pull_request.head.repo.full_name == github.repository"
        guard = not_event(event) " || " same
        if (cond == guard) return 1
        if (at = index(cond, "(" guard ")")) cond = substr(cond, 1, at - 1) same substr(cond, at + length(guard) + 2)
        return requires(cond, same) || requires(cond, not_event(event))
      }
      function check_job() {
        if (job == "" || block !~ /\n    (runs-on|uses):/) return
        if ((has_pull_request && !rejects_forks(job_if(block), "pull_request")) \
          || (has_pull_request_target && !rejects_forks(job_if(block), "pull_request_target"))) print file ":" job
      }
      /^  pull_request:[[:space:]]*$/ { has_pull_request = 1 }
      /^  pull_request_target:[[:space:]]*$/ { has_pull_request_target = 1 }
      /^jobs:[[:space:]]*$/ { in_jobs = 1; next }
      in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ {
        check_job()
        job = $1
        sub(/:$/, "", job)
        block = "\n" $0
        next
      }
      in_jobs && job != "" { block = block "\n" $0 }
      END { check_job() }
    ' "$wf"
  done
}

unguarded_fork_jobs="$(unguarded_pr_jobs)"
if [ -n "$unguarded_fork_jobs" ]; then
  echo "FAIL: jobs reachable from pull_request must reject public fork heads:" >&2
  printf '  %s\n' $unguarded_fork_jobs >&2
  echo "      Require github.event.pull_request.head.repo.full_name == github.repository," >&2
  echo "      or explicitly exclude pull_request events from the job, in its own if: on one" >&2
  echo "      line, joined to any other condition with &&." >&2
  exit 1
fi

# 8. Secretless image build (ADR080 F2, closed by w2/m89). An image-build job
# executes repo-controlled code — Dockerfiles, go builds, yarn scripts — so any
# secret in its scope is exfiltratable by a poisoned dependency. Its whole
# credential budget is the registry-push GITHUB_TOKEN; deploy credentials live
# only in a separate environment-gated job consuming the build's digests. A
# secret referenced above `jobs:` leaks into every job, so a workflow that
# builds images must not declare one there either.
secretless_build_violations() {
  local wf
  for wf in $(collect_workflow_files); do
    awk -v file="$wf" '
      # Any secrets reference beyond the exact registry token is a violation,
      # including bracket/format() forms GitHub also resolves: strip the exact
      # allowed name to a marker, then flag every remaining secrets ref and any
      # longer name that merely starts with GITHUB_TOKEN.
      function has_disallowed_secret(text) {
        gsub(/secrets\.GITHUB_TOKEN/, "\001", text)
        return text ~ /\001[A-Za-z0-9_]/ || text ~ /secrets[.\[]/
      }
      function check_job() {
        if (job == "" || block !~ /docker\/build-push-action/) return
        if (header_secret || has_disallowed_secret(block)) {
          print file ":" job ": image-build job must reference no secret beyond the registry-push GITHUB_TOKEN"
        }
        if (block ~ /\n    environment:/) {
          print file ":" job ": image-build job must not carry an environment gate — deploy credentials belong to the deploy job"
        }
      }
      !in_jobs {
        if (has_disallowed_secret($0)) header_secret = 1
      }
      /^jobs:[[:space:]]*$/ { in_jobs = 1; next }
      in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ {
        check_job()
        job = $1
        sub(/:$/, "", job)
        block = "\n" $0
        next
      }
      in_jobs && job != "" { block = block "\n" $0 }
      END { check_job() }
    ' "$wf"
  done
}

build_secret_violations="$(secretless_build_violations)"
if [ -n "$build_secret_violations" ]; then
  echo "FAIL: image builds must stay secretless (ADR080 F2, w2/m89):" >&2
  printf '%s\n' "$build_secret_violations" >&2
  exit 1
fi

# 9. Production-secret confinement. The table is shared with scripts/gh-secrets.sh
# so the environment that holds a secret and the job allowed to read it can
# never disagree. The canonical tree always uses the real table; a fixture run
# applies check 9 only when the self-test supplies PRODUCTION_SECRETS_FILE, so
# fixtures written for the other checks may name real secrets freely.
if [ "$canonical_tree" -eq 1 ]; then
  PRODUCTION_SECRETS_FILE="scripts/production-secrets.txt"
else
  PRODUCTION_SECRETS_FILE="${PRODUCTION_SECRETS_FILE:-}"
fi
production_secret_violations() {
  local wf
  for wf in $(collect_workflow_files); do
    awk -v file="$wf" '
      FILENAME == ARGV[1] {
        sub(/#.*/, "")
        if (NF >= 2) allowed[$1] = "," $2 ","
        next
      }
      function report(where, name, env) {
        if (name == "") {
          print file ":" where ": reads the secrets context without naming one secret (such as toJSON(secrets)); read each secret as secrets.NAME"
        } else if (!(name in allowed)) {
          print file ":" where ": reads secret " name ", which the table does not list; add it with the environment(s) that hold it"
        } else if (where == header_scope) {
          print file ":" where ": references production secret " name " above jobs:, which exposes it to every job"
        } else if (env == "") {
          print file ":" where ": reads production secret " name " outside a production environment (allowed: " substr(allowed[name], 2, length(allowed[name]) - 2) ")"
        } else {
          print file ":" where ": reads production secret " name " in environment " env " (allowed: " substr(allowed[name], 2, length(allowed[name]) - 2) ")"
        }
      }
      # Check every read of the secrets context in the ${{ }} expressions of
      # text. An expression ends at the first }} outside a quoted literal. Each
      # token is a literal, or a dotted name with an optional [literal] index;
      # one that starts at secrets and names no secret has an empty name.
      # GitHub matches context and secret names in any case.
      function check_reads(text, where, env,   expr, token, name) {
        while (match(text, /\$\{\{([^}\047]|}[^}]|\047[^\047]*\047)*/)) {
          expr = toupper(substr(text, RSTART + 3, RLENGTH - 3))
          text = substr(text, RSTART + RLENGTH)
          while (match(expr, /\047[^\047]*\047|[A-Z0-9_.-]+([[:space:]]*\[[[:space:]]*\047[^\047]*\047[[:space:]]*\])?/)) {
            token = substr(expr, RSTART, RLENGTH)
            expr = substr(expr, RSTART + RLENGTH)
            if (token !~ /^SECRETS([^A-Z0-9_-]|$)/) continue
            name = ""
            if (token ~ /^SECRETS\.[A-Z0-9_]+$/) name = substr(token, 9)
            else if (token ~ /^SECRETS[[:space:]]*\[/) { split(token, quoted, "\047"); name = quoted[2] }
            if (name == "GITHUB_TOKEN" || seen[where SUBSEP name]++) continue
            if (env == "" || !(name in allowed) || index(allowed[name], "," env ",") == 0) report(where, name, env)
          }
        }
      }
      function check_job() {
        if (job == "") return
        check_reads(block, job, env)
        # `secrets: inherit` hands over every secret. A local callee is one of
        # the files scanned here, so its own reads are checked.
        if (block ~ /\n    secrets:[[:space:]]*inherit/ && block !~ /\n    uses:[[:space:]]*\.\//) report(job, "", env)
      }
      BEGIN { header_scope = "(workflow-level)" }
      { line = $0; sub(/^[[:space:]]*#.*/, "", line) }
      /^jobs:[[:space:]]*$/ { in_jobs = 1; next }
      !in_jobs { header = header "\n" line; next }
      /^  [A-Za-z0-9_-]+:[[:space:]]*$/ {
        check_job()
        job = $1; sub(/:$/, "", job); block = ""; env = ""; env_block = 0
        next
      }
      /^    environment:/ {
        value = $0; sub(/^    environment:[[:space:]]*/, "", value); sub(/[[:space:]]*#.*/, "", value)
        if (value == "") { env_block = 1; next }
        # Flow mapping `{ name: x, url: … }` or a scalar.
        if (value ~ /^\{/) { if (match(value, /name:[[:space:]]*[^,}[:space:]]+/)) { value = substr(value, RSTART, RLENGTH); sub(/^name:[[:space:]]*/, "", value) } else value = "" }
        gsub(/["\047]/, "", value); env = value
      }
      env_block && /^      name:[[:space:]]*/ {
        env = $0; sub(/^      name:[[:space:]]*/, "", env); sub(/[[:space:]]*#.*/, "", env); gsub(/["\047]/, "", env)
      }
      env_block && !/^      / { env_block = 0 }
      { block = block "\n" line }
      END { check_reads(header, header_scope, ""); check_job() }
    ' "$PRODUCTION_SECRETS_FILE" "$wf"
  done
}

production_violations=""
if [ -n "$PRODUCTION_SECRETS_FILE" ]; then
  [ -r "$PRODUCTION_SECRETS_FILE" ] || { echo "FAIL: production-secret table missing: $PRODUCTION_SECRETS_FILE" >&2; exit 1; }
  production_violations="$(production_secret_violations)"
fi
if [ -n "$production_violations" ]; then
  echo "FAIL: every workflow secret must be listed in scripts/production-secrets.txt and read by name inside its assigned environment (check 9, w3/m173):" >&2
  printf '%s\n' "$production_violations" >&2
  exit 1
fi

# 10. Bounded CI jobs (w9/m173): every job holding no credential (no secret,
# environment or write token: exactly the class the retired `bex-ci` pool
# ran) sets a job-level timeout-minutes. Without one a hung step holds a
# runner for GitHub's 6 h default: a go-lint checkout stuck from 08:54 to
# 12:30 on 2026-11-06 left deploy tests queued, and hosted jobs still share
# the org's concurrent-job limit. Budgets are measured, about 2.5x the recent
# successful maximum. Credentialed production jobs are out of scope until
# their budgets are measured. A fixture run applies it only when the self-test
# sets BOUNDED_JOBS_CHECK=1, so fixtures written for other checks need no
# timeout.
unbounded_ci_jobs=""
if [ "$canonical_tree" -eq 1 ] || [ "${BOUNDED_JOBS_CHECK:-0}" = 1 ]; then
  unbounded_ci_jobs="$(python3 - "$WORKFLOWS_DIR" <<'PY'
import pathlib, re, sys
# Text scan (no YAML library assumed): jobs sit at two-space indent under
# `jobs:`, their keys at four.
SECRET = re.compile(r"\$\{\{[^}]*\bsecrets\b|write-all")
HEADER_WRITE = re.compile(r"^  [A-Za-z0-9_-]+:\s*write\b")
JOB_CREDENTIAL = re.compile(r"^    environment:|^      [A-Za-z0-9_-]+:\s*write\b")
for path in sorted(pathlib.Path(sys.argv[1]).glob("*.yml")):
    job, in_jobs, header_credential = None, False, False
    def report():
        if job and runs and not bounded and not credential:
            print(f"{path.name}:{job}")
    for line in path.read_text().splitlines():
        if re.match(r"^jobs:\s*$", line):
            in_jobs = True
            continue
        if not in_jobs:
            if SECRET.search(line) or HEADER_WRITE.match(line):
                header_credential = True
            continue
        if re.match(r"^\S", line):
            report()
            job, in_jobs = None, False
            continue
        head = re.match(r"^  ([A-Za-z0-9_-]+):\s*$", line)
        if head:
            report()
            job, runs, bounded, credential = head.group(1), False, False, header_credential
            continue
        if job is None:
            continue
        if re.match(r"^    runs-on:", line):
            runs = True
        elif re.match(r"^    timeout-minutes:", line):
            bounded = True
        if SECRET.search(line) or JOB_CREDENTIAL.match(line):
            credential = True
    report()
PY
)"
fi
if [ -n "$unbounded_ci_jobs" ]; then
  echo "FAIL: uncredentialed jobs without a job-level timeout-minutes (a hung step would hold a runner for 6 h):" >&2
  echo "$unbounded_ci_jobs" >&2
  exit 1
fi

# 11. Public production logs (w5/m501, ADR019 §Decision 5). This repository is
# public, so every run log is too: a job holding production credentials prints
# no raw kubectl read of tenant or node state, and calls a script that offers
# --public-log with it. The rules are in scripts/lib/public_log_check.py. A
# fixture run applies the check only when the self-test sets PUBLIC_LOG_CHECK=1.
public_log_violations=""
if [ "$canonical_tree" -eq 1 ] || [ "${PUBLIC_LOG_CHECK:-0}" = 1 ]; then
  public_log_violations="$(python3 -B scripts/lib/public_log_check.py "$WORKFLOWS_DIR")" \
    || { echo "FAIL: check 11 (scripts/lib/public_log_check.py) could not run" >&2; exit 1; }
fi
if [ -n "$public_log_violations" ]; then
  echo "FAIL: a production job prints raw cluster state into this public repository's Actions log (check 11, w5/m501, ADR019 §Decision 5):" >&2
  printf '%s\n' "$public_log_violations" >&2
  exit 1
fi

# 12. Locked tools beside credentials. `npx <pkg>@<version>` (and `npx --yes`,
# `npm exec`, `pnpm dlx`, `yarn dlx`, `bunx`) resolves and installs a fresh,
# unlocked dependency graph on every run, install scripts included: the
# version names only the top package, and on CI npx fetches whatever the
# local tree lacks without asking. In a job holding a credential (a secret,
# an environment or a write token) that graph runs next to it, so such a job
# installs the tool from a lockfile with `npm ci` (tools/eas for
# mobile-release.yml) and runs the installed binary. An uncredentialed job
# (docs.yml's `npx --yes prettier@…`) may still use npx.
#
# 13. Pinned BuildKit. Every docker/setup-buildx-action step boots its builder
# from `driver-opts: image=` set to the `helper-buildkit` pin in
# lego/operator/internal/build/toolchain-freshness.json, either literally or as
# `${{ steps.<id>.outputs.image }}` from an earlier step of the same job that
# pulls that pin (a literal in the step, or native-common-qualify.py bootstrap,
# which reads the inventory row itself). Without it buildx boots its default
# `moby/buildkit:buildx-stable-1`, a moving tag, and builds every image with
# whatever that tag names that day; no workflow may mention that tag.
#
# 18. No cache beside a credential. Another job wrote what an Actions cache
# holds, and a tool that finds its files there does not check them again. So a
# job holding a credential sets `cache-mode: none`, which GitHub enforces, or
# turns the cache off in each action that would restore one.
#
# 19. No tests beside a credential. A test suite runs code that nothing shipped
# contains: the test files and the packages only they load. So a job holding a
# credential runs none (TESTS lists the runners); a job without one does, and
# the credentialed job `needs` it. A script's own self-test (`*.test.sh`,
# `python3 -m unittest`) loads no package, so a job may run it before it uses
# that script.
tool_pin_violations() {
  local files=() wf
  for wf in $(collect_workflow_files); do
    files+=("$wf")
  done
  [ "${#files[@]}" -gt 0 ] || return 0
  python3 - lego/operator/internal/build/toolchain-freshness.json "${files[@]}" <<'PY'
import json, re, sys

inventory, files = sys.argv[1], sys.argv[2:]
try:
    rows = [r for r in json.load(open(inventory))["images"] if r.get("id") == "helper-buildkit"]
except (OSError, ValueError, KeyError) as err:
    print(f"{inventory}: cannot read the helper-buildkit pin: {err}")
    sys.exit(0)
if len(rows) != 1 or not re.fullmatch(r"moby/buildkit:v\d+\.\d+\.\d+@sha256:[0-9a-f]{64}", rows[0].get("committed", "")):
    print(f"{inventory}: helper-buildkit must be exactly one moby/buildkit:vX.Y.Z@sha256:<digest> row")
    sys.exit(0)
PIN = rows[0]["committed"]

SECRET = re.compile(r"\$\{\{[^}]*\bsecrets\b")
WRITES = re.compile(r"^(?:  |      )[A-Za-z0-9_-]+:\s*write\b|^(?:    )?permissions:\s*write-all\b")
FETCH = re.compile(r"(?<![\w./-])(?:npx|bunx|pnpm\s+dlx|yarn\s+dlx|npm\s+(?:exec|x))(?=\s|$)")
# A runner by its name, on PATH or in node_modules/.bin, with the flags that may
# stand before its `test`.
TESTS = re.compile(r"""(?:(?<![\w./-])|(?<=/\.bin/))(?:
    (?:go|cargo|make)\s+(?:-C[ =]?\S+\s+|[-+]\S+\s+)*test
  | (?:yarn|npm|pnpm)\s+(?:(?:run|workspace\s+\S+|--?(?:C|cwd|dir|filter|prefix|workspace)\s+\S+|-\S+)\s+)*test
  | node\s+(?:[^\s;&|]+\s+)*--test
  | jest | vitest | pytest | playwright
)(?![\w-])""", re.X)
# The input that turns off the cache an action restores by default.
CACHE_SWITCH = {
    "actions/setup-go": "cache",
    "aquasecurity/setup-trivy": "cache",
    "aquasecurity/trivy-action": "cache",
    "docker/setup-qemu-action": "cache-image",
}
OUTPUT_REF = re.compile(r"^\$\{\{\s*steps\.([A-Za-z0-9_-]+)\.outputs\.image\s*\}\}$")

def indent(line):
    return len(line) - len(line.lstrip(" "))

def code(line):
    """The line without a full-line comment (YAML or shell)."""
    return "" if line.lstrip().startswith("#") else line

def jobs(lines):
    """(name, header line number, [(number, line)]) per job under `jobs:`."""
    out, in_jobs, current = [], False, None
    header = []
    for number, line in enumerate(lines, 1):
        if re.match(r"^jobs:\s*$", line):
            in_jobs = True
            continue
        if not in_jobs:
            header.append((number, line))
            continue
        if re.match(r"^\S", line):
            in_jobs = False
            continue
        head = re.match(r"^  ([A-Za-z0-9_-]+):\s*(#.*)?$", line)
        if head:
            current = (head.group(1), number, [])
            out.append(current)
        elif current:
            current[2].append((number, line))
    return header, out

def steps(body):
    """[(start number, [(number, line)])] for each list item under `steps:`."""
    out, step_indent, inside = [], None, False
    for number, line in body:
        if re.match(r"^    steps:\s*$", line):
            inside, step_indent = True, None
            continue
        if not inside or not line.strip() or line.lstrip().startswith("#"):
            if inside and out and line.strip():
                out[-1][1].append((number, line))
            continue
        if step_indent is None and line.lstrip().startswith("- "):
            step_indent = indent(line)
        if step_indent is None or indent(line) < step_indent:
            inside = False
            continue
        if indent(line) == step_indent and line.lstrip().startswith("- "):
            out.append((number, [(number, line)]))
        elif out:
            out[-1][1].append((number, line))
    return out

def driver_images(step):
    """Every image= value of the step's driver-opts (inline or block scalar)."""
    values, collect = [], None
    for _, line in step:
        if collect is not None:
            if line.strip() and indent(line) <= collect:
                collect = None
            else:
                values.append(line)
                continue
        match = re.match(r"^(\s+)driver-opts:\s*(.*)$", code(line))
        if match:
            value = re.sub(r"\s+#.*$", "", match.group(2)).strip()
            if value in ("", "|", "|-", ">", ">-"):
                collect = len(match.group(1))
            else:
                values.append(value)
    found = []
    for value in values:
        found += re.findall(r"image=(\$\{\{.*?\}\}|[^\s,\"']+)", value)
    return found

def step_id(step):
    first_indent = indent(step[0][1]) + 2
    for _, line in step:
        match = re.match(r"^\s*(?:- )?id:\s*([A-Za-z0-9_-]+)\s*(#.*)?$", line)
        if match and (line.lstrip().startswith("- ") or indent(line) == first_indent):
            return match.group(1)
    return None

def pulls_pin(step):
    text = "\n".join(code(line) for _, line in step)
    return PIN in text or re.search(r"native-common-qualify\.py\s+bootstrap\b", text) is not None

def restores_cache(step):
    text = "\n".join(code(line) for _, line in step)
    def given(name):
        match = re.search(rf"^\s+{name}:[ \t]*(.*?)[ \t]*(?:#.*)?$", text, re.M)
        return match.group(1).strip("\"'") if match else ""
    uses = re.search(r"uses:\s*([\w./-]+)@", text)
    action = uses.group(1) if uses else ""
    if action in CACHE_SWITCH:
        return given(CACHE_SWITCH[action]) != "false"
    if action == "actions/setup-node":  # by default only for npm, which no package.json here names
        return given("cache") != ""
    if action == "docker/setup-buildx-action":  # only a buildx it downloads
        return given("version") != "" and given("cache-binary") != "false"
    return action in ("actions/cache", "actions/cache/restore") or "type=gha" in text

def cache_mode(lines, indent):
    """The cache-mode key at this indent, or None."""
    found = (re.match(rf"^{indent}cache-mode:\s*([\w-]+)", line) for _, line in lines)
    return next((match.group(1) for match in found if match), None)

for path in files:
    try:
        lines = open(path, encoding="utf-8").read().splitlines()
    except OSError as err:
        print(f"{path}: cannot read: {err}")
        continue
    for number, line in enumerate(lines, 1):
        if "buildx-stable-1" in line:
            print(f"{path}:{number}: names the moving moby/buildkit:buildx-stable-1 tag; boot the helper-buildkit pin {PIN}")
    header, parsed = jobs(lines)
    for name, _, body in parsed:
        # A job's own permissions replace the workflow's.
        own_permissions = any(l.startswith("    permissions:") for _, l in body)
        credential = (
            any(WRITES.match(l) for _, l in (body if own_permissions else header))
            or any(l.startswith("    environment:") for _, l in body)
            or any(SECRET.search(code(l)) for _, l in header + body))
        if credential:
            for number, line in body:
                if FETCH.search(code(line)):
                    print(f"{path}:{number}: job {name}: holds a credential but fetches an unlocked package at run time; install it from a lockfile with npm ci and run the installed binary")
                if TESTS.search(code(line)):
                    print(f"{path}:{number}: job {name}: holds a credential but runs tests; run them in a job without one, which this one needs")
            if (cache_mode(body, "    ") or cache_mode(header, "")) != "none":
                for start, step in steps(body):
                    if restores_cache(step):
                        print(f"{path}:{start}: job {name}: holds a credential but restores an Actions cache; set cache-mode: none on the job")
        earlier = {}
        for start, step in steps(body):
            text = "\n".join(code(l) for _, l in step)
            if re.search(r"uses:\s*docker/setup-buildx-action@", text):
                images = driver_images(step)
                if not images:
                    print(f"{path}:{start}: job {name}: setup-buildx-action sets no driver-opts image=, so buildx boots its moving default builder; set image={PIN}")
                for image in images:
                    ref = OUTPUT_REF.match(image)
                    if image == PIN:
                        continue
                    if ref:
                        source = earlier.get(ref.group(1))
                        if source is None:
                            print(f"{path}:{start}: job {name}: driver-opts image={image} names no earlier step of this job")
                        elif not pulls_pin(source):
                            print(f"{path}:{start}: job {name}: driver-opts image={image} comes from a step that does not pull the helper-buildkit pin {PIN}")
                        continue
                    print(f"{path}:{start}: job {name}: driver-opts image={image} is not the helper-buildkit pin {PIN}")
            ident = step_id(step)
            if ident:
                earlier[ident] = step
PY
}
tool_pin_problems="$(tool_pin_violations)"
if [ -n "$tool_pin_problems" ]; then
  echo "FAIL: a credentialed job fetches an unlocked package, restores an Actions cache or runs tests, or a buildx builder is not the reviewed BuildKit pin (checks 12, 13, 18 and 19):" >&2
  printf '%s\n' "$tool_pin_problems" >&2
  exit 1
fi

# 14. No capped push queue. `queue: max` keeps at most 100 pending runs in a
# group and GitHub fails the next one with no job ("Queue is full for
# concurrency group"), so a push workflow that serializes its runs this way
# turns main red, with that push unchecked, once pushes outpace the runners
# (repo-artifact-guard, 2026-12-23). Key the group by github.run_id when every
# push needs its own run, or drop `queue` when the newest run covers the rest.
capped_push_queues=""
for wf in $(collect_workflow_files); do
  if awk '/^[^[:space:]#]/ { top = $1 }
      top == "on:" && /^  push:/ { push = 1 }
      top == "concurrency:" && /^  queue:[[:space:]]*max([[:space:]]|$)/ { queue = 1 }
      END { exit !(push && queue) }' "$wf"; then
    capped_push_queues="$capped_push_queues $wf"
  fi
done
if [ -n "$capped_push_queues" ]; then
  echo "FAIL: a workflow that runs on push queues its runs with 'queue: max', which fails a push's run once 100 are pending (check 14); key the group by github.run_id instead:" >&2
  printf '  %s\n' $capped_push_queues >&2
  exit 1
fi

# 15. A superseded deploy changes nothing. The write-back sets SUPERSEDED when
# the live pin is newer than the run's commit, or a generated digest field was
# reshaped. The checkout is then still that commit, so a later step would apply
# an older tree to production. Each one carries `env.SUPERSEDED != 'true'`, one
# that is skipped through another step's outcome included, so that an `always()`
# cannot bring it back. The named exceptions change nothing on the cluster.
#
# 16. No dropped or overlapping deploy. In a group shared with pushes, the next push
# replaces a pending dispatch, finds a fresh pin and deploys nothing. With two
# groups, only the deploy job's own keeps a push's rollout and a dispatch's
# apart: it needs one fixed name, room for every waiting run and no cancelling.
deploy_violations() {
  python3 - "$1" <<'PY'
import re, sys

path = sys.argv[1]
WRITE_BACK = "pin image digests in GitOps (write-back)"
EXCEPT = {"get app cluster kubeconfig", "scrub SSH credentials", "final credential scrub"}
GUARD = "env.SUPERSEDED != 'true'"
GROUP = "bex-production-deploy${{ github.event_name == 'workflow_dispatch' && '-dispatched' || '' }}"

lines = [line for line in open(path, encoding="utf-8").read().splitlines() if not line.lstrip().startswith("#")]
text = "\n".join(lines) + "\n"
job = re.search(r"^  deploy:\n(.*?)(?=^  \S|\Z)", text, re.M | re.S)
if not job:
    sys.exit(f"{path}: has no deploy job")

def concurrency(text, indent):
    block = re.search(rf"^{indent}concurrency:\n((?:{indent}  .*\n)+)", text, re.M)
    return dict(re.findall(r"^ *([a-z-]+): (.*?)(?: +#.*)?$", block.group(1), re.M)) if block else {}

queue = concurrency(text, "")
if queue.get("group") != GROUP or queue.get("cancel-in-progress") != "false":
    print(f"{path}: dispatches must not share a group with pushes, whose next run drops a pending one: want group: {GROUP} and cancel-in-progress: false")
queue = concurrency(job.group(1), "    ")
if "${{" in queue.get("group", "${{") or queue.get("queue") != "max" or queue.get("cancel-in-progress") != "false":
    print(f"{path}: the deploy job must run one at a time across pushes and dispatches: want a concurrency group without an expression, queue: max and cancel-in-progress: false")

steps = re.split(r"^      - ", job.group(1), flags=re.M)[1:]

def key(step, name):
    found = re.search(rf"^(?:        )?{name}:[ \t]*(.*?)[ \t]*$", step, re.M)
    return found.group(1) if found else ""

names = [key(step, "name") for step in steps]
if WRITE_BACK not in names:
    sys.exit(f"{path}: the deploy job has no step named {WRITE_BACK!r}")
for step, name in list(zip(steps, names))[names.index(WRITE_BACK) + 1:]:
    condition = re.sub(r"^\$\{\{(.*)\}\}$", r"\1", key(step, "if"))
    if name not in EXCEPT and ("||" in condition or GUARD not in [term.strip() for term in condition.split("&&")]):
        print(f"{path}: deploy step {name or step.splitlines()[0]!r} must be skipped in a superseded run: AND {GUARD} into its if:")
PY
}
deploy_problems=""
if [ "$canonical_tree" -eq 1 ] || [ -f "$WORKFLOWS_DIR/deploy.yml" ]; then
  deploy_problems="$(deploy_violations "$WORKFLOWS_DIR/deploy.yml" 2>&1)" || deploy_problems="${deploy_problems:-deploy.yml could not be read}"
fi
if [ -n "$deploy_problems" ]; then
  echo "FAIL: deploy.yml could drop a deploy, run two at once, or apply an older commit over a newer one (checks 15-16):" >&2
  printf '%s\n' "$deploy_problems" >&2
  exit 1
fi

# 17. Whole sparse checkouts. A script moved out of a listed path is missing only
# when the job runs: secret-scan-alert.sh called tracking-issue.sh, which moved
# to scripts/ops/lib/ on 2026-12-20, so a found secret would have alerted nobody.
# What a step runs is read as scripts/ci_test_inputs.py reads it, and followed
# through shell scripts, not through what a Python or Node script loads.
sparse_checkout_violations() {
  python3 -B - "$@" <<'PY'
import pathlib, re, subprocess, sys

sys.path.insert(0, "scripts")
import ci_test_inputs as cti

# Named in a message, never run.
NAMED = {("scripts/repo-artifact-guard.sh", "scripts/pm-roll-closed.py")}
tracked = set(subprocess.run(["git", "ls-files"], check=True, capture_output=True, text=True).stdout.splitlines())

def runs(text, source):
    paths = {path for value, run in cti.shell_words(text) if run for path in cti.shell_paths(value, source, tracked)}
    return {path for path in paths if path.endswith((".sh", ".py", ".js", ".mjs")) and (source, path) not in NAMED}

def listed(path, patterns, cone):
    folder = path.rpartition("/")[0]
    for pattern in patterns:
        base = pattern.strip("/").removesuffix("/**")
        # A cone also holds the files directly in each folder above it.
        if path == base or path.startswith(base + "/") or (cone and (not folder or base.startswith(folder + "/"))):
            return True
    return False

for workflow in sys.argv[1:]:
    text = pathlib.Path(workflow).read_text(encoding="utf-8")
    for name, job in re.findall(r"^  ([\w-]+):\n((?:(?:    .*)?\n)+)", text[text.find("\njobs:\n") + 1:], re.M):
        checkouts = [step.split("\n      - ")[0] + "\n" for step in job.split("uses: actions/checkout@")[1:]]
        sparse = [re.search(r"^( +)sparse-checkout: *(?:\|\n((?:\1 +.*\n)+)|(\S.*)\n)", step, re.M) for step in checkouts]
        patterns = [pattern for block in sparse if block for pattern in (block[2] or block[3]).split()]
        if not sparse or None in sparse or "/*" in patterns:
            continue
        cone = "sparse-checkout-cone-mode: false" not in job
        wanted = dict.fromkeys(runs(job, workflow), "a step")
        queue = [*wanted]
        while queue:
            script = queue.pop()
            if script.endswith(".sh"):
                found = runs(pathlib.Path(script).read_text(encoding="utf-8"), script) - wanted.keys()
                wanted.update(dict.fromkeys(found, script))
                queue += found
        for path in sorted(wanted):
            if not listed(path, patterns, cone):
                print(f"{workflow}: job {name}: {wanted[path]} runs {path}, which the job's sparse checkout leaves out")
PY
}
# shellcheck disable=SC2046 # one workflow path a word, as above
sparse_problems="$(sparse_checkout_violations $(collect_workflow_files) 2>&1)" || sparse_problems="${sparse_problems:-the sparse checkouts could not be read}"
if [ -n "$sparse_problems" ]; then
  echo "FAIL: a job runs a script its sparse checkout leaves out (check 17):" >&2
  printf '%s\n' "$sparse_problems" >&2
  exit 1
fi

# 20. One yq. ship-gates.sh reads a push's YAML with the version gitops.yml
# pins, so one that another workflow installs could still refuse the push.
yq_pins="$(awk ' # <version> TAB <file>:<line> of each yq a workflow pins or fetches
  /^ *#/ { next }
  match($0, /YQ_VERSION(: *|=)/) { print substr($0, RSTART + RLENGTH) "\t" FILENAME ":" FNR; next }
  /mikefarah\/yq/ && !/\/download\/v\$\{YQ_VERSION\}\// {
    version = match($0, /\/download\/v[0-9.]+\//) ? substr($0, RSTART + 11, RLENGTH - 12) : "no version"
    print version "\t" FILENAME ":" FNR
  }' "$WORKFLOWS_DIR"/*.yml)"
if [ "$(cut -f1 <<<"$yq_pins" | sort -u | wc -l)" -gt 1 ]; then
  echo "FAIL: workflows install different versions of yq; give each the one gitops.yml pins, which ship-gates.sh uses too (check 20):" >&2
  printf '%s\n' "$yq_pins" >&2
  exit 1
fi

# 21. A whole secret scan. Tuning the scan's config must never quietly turn the
# scan off, so the file has one form: the default rules, then allowlists with the
# keys below in this order. Each narrows generic-api-key, the only rule that has
# needed it (another rule needs an edit here), by one regex, which gitleaks
# searches for in a finding's value or in the whole finding. A regex that matches
# a made-up key in either is too wide.
gitleaks_config_problems() {
  python3 - "$1" <<'PY'
import base64, hashlib, pathlib, re, sys, uuid, warnings

ALLOWLIST = re.compile(r'''description = "([^"]*)"
targetRules = \["generic-api-key"\]
(?:regexTarget = "(?:secret|match)"
)?regexes = \[(?:'){3}((?:(?!'{3}).)*)(?:'){3}\]''')

# Made here, so that the scan does not report this file.
digest = hashlib.sha256(b"made up").digest()
letters = re.sub(r"\W", "", base64.b64encode(digest * 2).decode())
keys = [chars[:size] for chars in (digest.hex(), digest.hex().upper(), letters) for size in (20, 32, 40, 64)]
keys += [str(uuid.UUID(bytes=digest[:16])), base64.b64encode(digest).decode(), "sk_live_" + letters[:24], "ghp_" + letters[:36]]
found = [f'{name} = "{key}"' for name in ("api_key", "access_token", "client_secret", "password") for key in keys]

warnings.simplefilter("error")  # a [[:class:]], which Python reads as something else
lines = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8").splitlines()
head, *allowlists = "\n".join(line for line in lines if line and not line.startswith("#")).split("\n[[allowlists]]\n")
if head != "[extend]\nuseDefault = true":
    print("start it with [extend] and useDefault = true, and add only [[allowlists]]")
for number, text in enumerate(allowlists, 1):
    form = ALLOWLIST.fullmatch(text)
    if not form:
        print(f"allowlist {number}: write description, targetRules = [\"generic-api-key\"], regexTarget"
              " (\"secret\" or \"match\", or leave it out) and one '''regex''' in regexes, in this order")
        continue
    try:
        wide = any(re.search(form[2], probe) for probe in keys + found)
    except (re.error, Warning) as err:
        print(f"allowlist {number} ({form[1]}): this check cannot read its regex: {err}")
        continue
    if wide:
        print(f"allowlist {number} ({form[1]}): its regex matches a made-up key too; describe only the shape that is never one")
PY
}
gitleaks_config=.gitleaks.toml
[ "$canonical_tree" -eq 1 ] || gitleaks_config="$WORKFLOWS_DIR/.gitleaks.toml"
gitleaks_problems=""
if [ -e "$gitleaks_config" ]; then
  gitleaks_problems="$(gitleaks_config_problems "$gitleaks_config" 2>&1)" || gitleaks_problems="${gitleaks_problems:-it could not be read}"
fi
if [ -n "$gitleaks_problems" ]; then
  echo "FAIL: .gitleaks.toml could hide a real credential from the secret scan (check 21):" >&2
  printf '%s\n' "$gitleaks_problems" >&2
  exit 1
fi

# The remaining checks pin the canonical tree's reviewed inventory + deploy.yml
# wiring; they don't apply to a fixture dir, so stop here under an override.
if [ "$canonical_tree" -eq 0 ]; then
  echo "PASS: third-party refs SHA-pinned, Node 20 absent, hosted-runner contract, credential boundary, public-fork isolation, production-secret confinement, locked credentialed tools without an Actions cache or tests, pinned BuildKit and bounded jobs (when requested) intact (fixture: $WORKFLOWS_DIR)"
  exit 0
fi

# 2. Reviewed inventory (SHA-pinned; sorted to match third_party_refs). Keep in
# lockstep with the workflow tree — a Dependabot actions bump updates both.
expected_actions='actions/cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9
actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333
actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5
actions/setup-node@8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce
actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9
aquasecurity/setup-trivy@81e514348e19b6112ce2a7e3ecbafe19c1e1f567
aquasecurity/trivy-action@ed142fd0673e97e23eac54620cfb913e5ce36c25
azure/setup-helm@2f5e7bc67f1f9972ab16657bb795f36d8f04de0e
azure/setup-kubectl@bda439f5f36b99b262ebdcd3613869bddb064c8e
docker/build-push-action@c3c9e263c25d99ce0380d002d59b67737d91b0dc
docker/login-action@8aa5831fb8d48d8f76594c7ddde61ae58019f550
docker/setup-buildx-action@f87e5991a6d7451dcb8d9637bfbc97413f497069
docker/setup-qemu-action@99012661954931238ded8c8b007157a8430204e1
oras-project/setup-oras@ac735097e22fe643015b0d19645f7c9a69942128
sigstore/cosign-installer@881c63bd87e38389154debd8331404ce7ca8a3ab'

if ! diff -u <(printf '%s\n' "$expected_actions") <(third_party_refs); then
  echo "FAIL: GitHub Action refs differ from the reviewed SHA-pinned inventory" >&2
  exit 1
fi

if ! grep -Fq 'bash "$here/ci-fetch-verified.sh"' scripts/gitleaks.sh \
  || ! grep -Fq 'bash scripts/gitleaks.sh ' .github/workflows/deploy.yml \
  || ! grep -Fq 'bash scripts/gitleaks.sh ' .github/workflows/secret-scan.yml \
  || ! grep -Fq 'bash scripts/gitleaks.sh ' scripts/ship-gates.sh \
  || grep -qiE 'gitleaks/releases|gitleaks-action' .github/workflows/*.yml; then
  echo "FAIL: every secret scan must run the checksum-verified Gitleaks CLI through scripts/gitleaks.sh" >&2
  exit 1
fi
if ! grep -Fqx '  SHELLCHECK_VERSION: 0.11.0' .github/workflows/scripts.yml \
  || ! grep -Fqx '  SHELLCHECK_LINUX_ARM64_SHA256: 12b331c1d2db6b9eb13cfca64306b1b157a86eb69db83023e261eaa7e7c14588' .github/workflows/scripts.yml \
  || ! grep -Fq 'shellcheck-v${SHELLCHECK_VERSION}.linux.aarch64.tar.xz' .github/workflows/scripts.yml; then
  echo "FAIL: scripts workflow must checksum-pin its rootless ShellCheck install" >&2
  exit 1
fi
if ! grep -Eqx '  YQ_VERSION: [0-9]+\.[0-9]+\.[0-9]+' .github/workflows/gitops.yml; then
  echo "FAIL: gitops.yml must pin yq in a line \`  YQ_VERSION: X.Y.Z\`, which ship-gates.sh reads (check 20)" >&2
  exit 1
fi
if grep -Fq 'hashicorp/setup-terraform@' .github/workflows/infra.yml \
  || [ "$(grep -cF 'bash scripts/ops/hashicorp-install.sh terraform "$TERRAFORM_VERSION" "$TERRAFORM_LINUX_ARM64_SHA256"' .github/workflows/infra.yml)" -ne 2 ] \
  || ! grep -Fq 'TERRAFORM_LINUX_ARM64_SHA256: 0ca5d6977c7c46bfa4bbe030030b911e897cf0cb72bff5525fb76c10f1c3409a' .github/workflows/infra.yml; then
  echo "FAIL: infra must install checksum-pinned Terraform without setup-terraform's host unzip dependency" >&2
  exit 1
fi
if grep -Fq 'hashicorp/setup-packer@' .github/workflows/snapshot.yml \
  || ! grep -Fq 'bash scripts/ops/hashicorp-install.sh packer "$PACKER_VERSION" "$PACKER_LINUX_ARM64_SHA256"' .github/workflows/snapshot.yml \
  || ! grep -Fq 'PACKER_VERSION: 1.11.2' .github/workflows/snapshot.yml \
  || ! grep -Fq 'PACKER_LINUX_ARM64_SHA256: dd296d743dd4593304307583cff5290bba9b868fc2b0b605b64566f8141ca728' .github/workflows/snapshot.yml; then
  echo "FAIL: snapshot must install checksum-pinned Packer without setup-packer's host unzip dependency" >&2
  exit 1
fi

# w1/m59: a superseded deploy run must be neutralized at the write-back (never
# red, never a stale pin). block-eden-mono w1/m25: a push or scheduled run
# builds only when the `changes` gate found a deployable commit after a
# production pin at least 6 hours old.
# Pin both so neither can silently drift.
if ! grep -Eq '^  changes:' .github/workflows/deploy.yml \
  || ! grep -Fq 'python3 scripts/ops/deploy_latency.py --changed --min-pin-age-hours "$min_age"' .github/workflows/deploy.yml \
  || ! grep -Fq 'push | schedule) min_age=6 ;;' .github/workflows/deploy.yml \
  || ! grep -Fq "if: needs.changes.outputs.deploy == 'true' && github.ref == 'refs/heads/main'" .github/workflows/deploy.yml \
  || [ "$(grep -cF 'bash scripts/ops/deploy-superseded.sh "$GITHUB_SHA"' .github/workflows/deploy.yml)" -lt 1 ]; then
  echo "FAIL: deploy.yml lost the w1/m25 scheduled change gate or the w1/m59 write-back guard (scripts/ops/deploy-superseded.sh)" >&2
  exit 1
fi
# actions/checkout points origin/main at the run's own commit; the gate must
# read main's live tip, or a run queued behind a deploy deploys a second time.
if ! grep -Fq 'run: git fetch --no-tags --filter=blob:none origin +refs/heads/main:refs/remotes/origin/main' .github/workflows/deploy.yml; then
  echo "FAIL: deploy.yml's changes gate must fetch main's live tip before deploy_latency.py reads the pin" >&2
  exit 1
fi
if [ "$(grep -cF "steps.app_kubeconfig.outcome == 'success'" .github/workflows/deploy.yml)" -lt 4 ]; then
  echo "FAIL: deploy.yml always-run rollout checks must require a successfully fetched app kubeconfig" >&2
  exit 1
fi

# Anti-vacuity for check 4: the pin-coverage loop passes trivially over a tree
# with no admin.conf fetchers, so pin the known three (deploy, app-cluster,
# openbao-restore-drill). Removing a fetcher is fine; silently having none is not.
if [ "$(admin_conf_fetchers | wc -l | tr -d ' ')" -lt 3 ]; then
  echo "FAIL: expected at least 3 workflows fetching admin.conf over SSH — the pin-coverage check (4) has gone vacuous" >&2
  exit 1
fi

if [ "${#restore_workflow_files[@]}" -lt 1 ]; then
  echo "FAIL: expected at least 1 workflow running scripts/ops/restore-*.sh — the age-key check (4b) has gone vacuous" >&2
  exit 1
fi

# Anti-vacuity for check 5: it inspects only the lines it recognizes as
# runs-on, so a reformatted tree with none would pass. Pin a floor of
# approved labels.
if [ "$(grep -RhE '^    runs-on: (ubuntu-24\.04-arm|ubuntu-latest)[[:space:]]*$' .github/workflows 2>/dev/null | wc -l | tr -d ' ')" -lt 20 ]; then
  echo "FAIL: expected GitHub-hosted runs-on across the workflow tree — the runner check (5) has gone vacuous" >&2
  exit 1
fi

echo "PASS: third-party actions SHA-pinned, reviewed inventory current, Node 20 absent, Gitleaks + supersession wiring intact, admin.conf fetchers host-key pinned with valid kubeconfig lifetimes, GitHub-hosted runner contract, bounded uncredentialed jobs, credential boundary, public-fork isolation, production-secret confinement, locked credentialed tools without an Actions cache or tests and pinned BuildKit intact"
