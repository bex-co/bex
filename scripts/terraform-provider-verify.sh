#!/usr/bin/env bash
set -euo pipefail

# Render Terraform provider compatibility (w9/m474): run render-oss/
# terraform-provider-render's own acceptance tests, unmodified and pinned, in
# go-vcr record mode (UPDATE_RECORDINGS=true) against a bex API, one resource
# package at a time, and print a per-test result table. Grades go to
# docs/terraform-compatibility-checklist.md.
#
# Usage: scripts/terraform-provider-verify.sh <package>... | all
#        scripts/terraform-provider-verify.sh examples [<example>...]
#        scripts/terraform-provider-verify.sh supplementary [<configuration>...]
#
# `examples` (w22/m1042) runs the provider's registry examples instead
# (examples/resources/<example>/resource.tf and import.sh at the pinned commit,
# with the provider release of that commit from the Terraform registry), each
# twice: as written, and with the attributes bex refuses by a recorded
# omission or non-goal removed. Each pass grades apply, a second plan that
# must be empty, import.sh's import into a fresh state, and destroy, then
# sweeps what is left. Default: every example but render_dedicated_ip.
#
# `supplementary` grades bex's own configurations the same way, once each:
# scripts/terraform-provider-verify/supplementary/<configuration>, for the
# resources and data sources no upstream test runs against a real API. Each
# data source is compared with the resource it reads.
#
# Required:
#   BEX_API_URL      bex-api origin, e.g. https://api.bex.co or
#                    http://localhost:54090 (a trailing /v1 is accepted)
#   RENDER_API_KEY   a bex API key (bearer form) for the workspace
#   RENDER_OWNER_ID  that workspace's tea- id
# Optional:
#   TF_VERIFY_RUN      run only the tests whose name matches this grep -E
#                      expression (default: every test)
#   TF_VERIFY_WORKDIR  clone, Terraform, logs and recordings (default: a new
#                      mktemp -d); must be outside this repository
#   TF_VERIFY_TIMEOUT  go test -timeout per test (default 60m)
#   TF_VERIFY_KEY_GRANTS
#                      run the provider's tests with a key holding only these
#                      grants (w22/m1043), Render's permission names and
#                      levels as POST /v1/api-keys takes them:
#                      {"grants":[{"permission":"services","level":"read"}]}.
#                      The key is minted for the run in RENDER_OWNER_ID and
#                      revoked when the script exits, failures included; only
#                      `go test` sees it. RENDER_API_KEY still takes the
#                      snapshot and the sweep, since a scoped key may not list
#                      everything a test leaves behind. Package runs only.
#   TF_VERIFY_SESSION_JAR
#                      with TF_VERIFY_KEY_GRANTS: the cookie jar of the Kratos
#                      session that mints and revokes the key (the jar
#                      `bash scripts/qa-login.sh` names on its logout line).
#                      Its member's role caps what the key may be granted.
#
# Rate limits (w22/077), package runs: before a test, the harness waits until
# the services Render's recording of it creates keep at most 20 of the run's
# service creates in any rolling hour (Render's per-user limit, which bex
# enforces), counting what each test's re-recording spent. A test whose
# recording shows it stopped on a rate limit (429, or GITHUB_RATE_LIMITED on a
# dev stack without a GitHub App token) is run once more after the refusal's
# Retry-After (an hour when it names none), or a 429's RateLimit-Reset when
# that is later (w22/082), and its row says so. A test that failed for any
# other reason is not rerun. Waits are printed to stderr.
#
# The tests create real services, datastores, env groups, projects and
# webhooks. Terraform destroys them at the end of each test; after it, every
# resource that appeared in the workspace while the test ran is deleted too, so
# use a workspace nobody else is creating resources in. Re-recorded
# cassettes and logs are run output: they stay in the work directory, never in
# git, and the script prints their sha256.

provider_repo=https://github.com/render-oss/terraform-provider-render.git
provider_commit=49d7c48f05108ce6adc213e08370b561ba6a193e # release v1.9.2, tip on 2026-12-07
provider_version=1.9.2 # the registry release built from provider_commit
terraform_version=1.17.2
terraform_sha256() {
  case "$1" in
  darwin_arm64) echo da0c7ef278a911347862758e7573a5907365e66485c2637cf5c217c5e227992e ;;
  darwin_amd64) echo 66b472dcc36cf770d83757ed4d002c476174842c05c68637b40a7e99519cf3e1 ;;
  linux_amd64) echo e6f16b2f0b137ee5729caa8c4e79a3bae4ee261acd198a1fcfa8584a6296605b ;;
  linux_arm64) echo 858e08c181a76b6b223e8c767a8e983922eebe2d062db949a2de66ce040c368c ;;
  *) return 1 ;;
  esac
}
# The provider's resource packages (internal/provider/<name>), each one row of
# the checklist.
packages=(backgroundworker cronjob dedicatedip envgroup keyvalue logstreams
  metricstream notifications postgres privateservice project redis
  registrycredential staticsite webhook webservice)
# The registry examples (examples/resources/<name>). render_dedicated_ip is
# not among them: dedicated IPs are a recorded non-goal.
examples=(render_background_worker render_cron_job render_env_group
  render_env_group_link render_postgres render_private_service render_project
  render_redis render_registry_credential render_static_site render_web_service)

repo_root="$(cd "$(dirname "$0")/.." && pwd -P)"
helper="$repo_root/scripts/terraform-provider-verify/helper.py"
supplementary_root="$repo_root/scripts/terraform-provider-verify/supplementary"
supplementary=()
for d in "$supplementary_root"/*/; do supplementary+=("$(basename "$d")"); done

usage() {
  echo "usage: scripts/terraform-provider-verify.sh <package>... | all" >&2
  echo "       scripts/terraform-provider-verify.sh examples [<example>...]" >&2
  echo "       scripts/terraform-provider-verify.sh supplementary [<configuration>...]" >&2
  echo "packages: ${packages[*]}" >&2
  echo "examples: ${examples[*]}" >&2
  echo "supplementary configurations: ${supplementary[*]}" >&2
  exit 2
}

[ "$#" -gt 0 ] || usage
mode=packages
kind="provider package"
choices=("${packages[@]}")
case "$1" in
  examples)
    mode=examples kind=example
    choices=("${examples[@]}")
    ;;
  supplementary)
    mode=supplementary kind=supplementary root_dir="$supplementary_root"
    choices=("${supplementary[@]}")
    ;;
esac
if [ "$mode" != packages ]; then
  shift
  [ "$#" -gt 0 ] || set -- "${choices[@]}"
fi
selected=()
for arg in "$@"; do
  if [ "$mode" = packages ] && [ "$arg" = all ]; then
    selected=("${packages[@]}")
    break
  fi
  [ "$arg" != render_dedicated_ip ] || { echo "error: render_dedicated_ip is a recorded non-goal (dedicated IPs); it has no grade to take" >&2; exit 2; }
  known=0
  for c in "${choices[@]}"; do [ "$c" = "$arg" ] && known=1; done
  [ "$known" = 1 ] || { echo "error: unknown $kind '$arg'" >&2; usage; }
  selected+=("$arg")
done

: "${BEX_API_URL:?set BEX_API_URL to the bex-api origin}"
: "${RENDER_API_KEY:?set RENDER_API_KEY to a bex API key}"
: "${RENDER_OWNER_ID:?set RENDER_OWNER_ID to the workspace tea- id}"
if [ -n "${TF_VERIFY_KEY_GRANTS:-}" ]; then
  [ "$mode" = packages ] || { echo "error: TF_VERIFY_KEY_GRANTS applies to provider package runs only" >&2; exit 2; }
  : "${TF_VERIFY_SESSION_JAR:?set TF_VERIFY_SESSION_JAR to the session cookie jar that mints the scoped key}"
fi
api_origin="${BEX_API_URL%/}"
api_origin="${api_origin%/v1}"
export BEX_API_URL="$api_origin"

# physical_path P: P with symlinks resolved, for a P that may not exist yet
# (its nearest existing ancestor is resolved), so the repository check runs
# before anything is created.
physical_path() {
  local dir="$1" rest=""
  case "$dir" in /*) ;; *) dir="$PWD/$dir" ;; esac
  while [ ! -d "$dir" ]; do
    rest="/$(basename "$dir")$rest"
    dir="$(dirname "$dir")"
  done
  echo "$(cd "$dir" && pwd -P)$rest"
}
work="$(physical_path "${TF_VERIFY_WORKDIR:-$(mktemp -d "${TMPDIR:-/tmp}/terraform-provider-verify.XXXXXX")}")"
case "$work/" in
"$repo_root"/*)
  echo "error: TF_VERIFY_WORKDIR $work is inside the repository; recordings and logs must stay out of git" >&2
  exit 2
  ;;
esac
mkdir -p "$work/logs" "$work/state"
echo "==> work directory: $work"

# Terraform: the pinned release, checked against the pinned checksum.
os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac
terraform="$work/terraform/terraform"
if [ ! -x "$terraform" ] || ! "$terraform" version | grep -qx "Terraform v$terraform_version"; then
  want="$(terraform_sha256 "${os}_$arch")" || { echo "error: no pinned Terraform checksum for ${os}_$arch" >&2; exit 1; }
  rm -rf "$work/terraform"
  mkdir -p "$work/terraform"
  zip="$work/terraform/terraform.zip"
  curl -sSfL -o "$zip" "https://releases.hashicorp.com/terraform/$terraform_version/terraform_${terraform_version}_${os}_$arch.zip"
  got="$(shasum -a 256 "$zip" | cut -d' ' -f1)"
  [ "$got" = "$want" ] || { echo "error: Terraform zip sha256 $got, want $want" >&2; exit 1; }
  unzip -oq "$zip" terraform -d "$work/terraform"
fi
echo "==> $("$terraform" version | head -1)"

# The provider: a fresh clone at the pinned commit. It is downloaded code, so
# nothing from it runs except `go test` on the packages named here (no make,
# no scripts). The directory keeps the repository's name: the tests find
# their example configurations by walking up to a "terraform-provider-render"
# directory (internal/provider/testhelpers/path.go).
src="$work/terraform-provider-render"
if [ ! -d "$src/.git" ]; then
  git init -q "$src"
  git -C "$src" fetch -q --depth 1 "$provider_repo" "$provider_commit"
  git -C "$src" -c advice.detachedHead=false checkout -q FETCH_HEAD
fi
checked_out="$(git -C "$src" rev-parse HEAD)"
[ "$checked_out" = "$provider_commit" ] || { echo "error: $src is at $checked_out, want $provider_commit" >&2; exit 1; }
echo "==> render-oss/terraform-provider-render $provider_commit"

if [ "$mode" != packages ]; then
  # Terraform installs the release from the registry once, into one cache
  # every configuration reads. Without a lock file Terraform would otherwise
  # download it again for each and rewrite the cached binary in place, and
  # macOS kills a process started from a signed binary rewritten that way.
  export TF_PLUGIN_CACHE_DIR="$work/plugin-cache"
  export TF_PLUGIN_CACHE_MAY_BREAK_DEPENDENCY_LOCK_FILE=1
  mkdir -p "$TF_PLUGIN_CACHE_DIR"
  if [ "$mode" = examples ]; then root_dir="$src/examples/resources"; fi
  echo
  status=0
  python3 -I "$helper" "$mode" "$root_dir" "$work" "$terraform" "$provider_version" "${selected[@]}" || status=1
  echo
  echo "==> configurations, Terraform logs and sweeps: $work/$mode/<variant>/<name>"
  exit "$status"
fi

# The key `go test` runs with: RENDER_API_KEY, or one minted with exactly
# TF_VERIFY_KEY_GRANTS and revoked on exit, however the script ends. Only its
# id and name are printed.
test_key="$RENDER_API_KEY"
key_file=""
qa_mcp=(python3 -I "$repo_root/scripts/qa-mcp.py" --url "$api_origin/mcp")
# The workspace notification setting (w10/m1182). The QA workspace's is None,
# so the failures these tests cause on purpose email no one, but
# notifications/resource's TestNotificationResource starts by reading Render's
# default (email on, failure notifications). The harness sets that default for
# that test alone and then puts back the value it read, with RENDER_API_KEY,
# since a scoped key may not write the setting. The exit trap restores it too,
# however the run ends.
owner_notifications="$work/state/owner-notifications.json"
restore_owner_notifications() {
  [ -e "$owner_notifications" ] || return 0
  "${qa_mcp[@]}" --key-env RENDER_API_KEY restore-owner-notifications --file "$owner_notifications" >&2 ||
    { echo "error: the workspace notification setting saved in $owner_notifications was not restored; restore it by hand" >&2; return 1; }
}
on_exit() {
  local code=$?
  restore_owner_notifications || code=1
  if [ -n "$key_file" ] && [ -e "$key_file" ]; then
    "${qa_mcp[@]}" revoke-key --jar "$TF_VERIFY_SESSION_JAR" --key-file "$key_file" ||
      { echo "error: the scoped key in $key_file was not revoked; revoke it by hand" >&2; code=1; }
  fi
  exit "$code"
}
trap on_exit EXIT
trap 'exit 130' INT TERM
if [ -n "${TF_VERIFY_KEY_GRANTS:-}" ]; then
  key_name="tf-verify-$(date -u +%Y%m%d)-$$"
  key_file="$work/state/$key_name.json"
  echo "==> minting a key with $TF_VERIFY_KEY_GRANTS"
  "${qa_mcp[@]}" mint-key --jar "$TF_VERIFY_SESSION_JAR" --out "$key_file" \
    --owner-id "$RENDER_OWNER_ID" --name "$key_name" --permissions "$TF_VERIFY_KEY_GRANTS"
  test_key="$(python3 -I -c 'import json, sys; print(json.load(open(sys.argv[1]))["key"])' "$key_file")"
fi

# Rate limits (w22/077). The ledger holds one `<epoch> TAB <service creates>
# TAB <test>` line per test run against the API, in the work directory, so a
# later run there counts this one's creates too.
ledger="$work/state/creates.tsv"
paced=0
# pace N LABEL: before a test that creates N services (as Render's recording
# did), wait until they keep at most 20 creates in any rolling hour.
pace() {
  local delay
  [ "$1" -gt 0 ] || return 0
  delay="$(python3 -I "$helper" pace "$ledger" "$1")"
  [ "$delay" -gt 0 ] || return 0
  echo "==> $2 creates $1 service(s): waiting ${delay}s for Render's limit of 20 service creates an hour" >&2
  paced=$((paced + delay))
  sleep "$delay"
}

echo
echo "| package | test | target | result | seconds | first error |"
echo "| --- | --- | --- | --- | --- | --- |"
status=0
for pkg in "${selected[@]}"; do
  # Start from the provider's own cassettes, so the diff after the run is
  # exactly Render's recording against bex's.
  git -C "$src" checkout -q HEAD -- "internal/provider/$pkg"
  for f in json stderr sweep limited; do : >"$work/logs/$pkg.$f"; done
  # One test per `go test`, each followed by a sweep: a resource bex created
  # but the provider lost from its state (it failed reading it back) is
  # deleted before the next test reuses its name. A test a rate limit
  # stopped is run once more, after the wait its refusal names.
  while IFS=$'\t' read -r dir test target creates cassettes; do
    if [ -n "${TF_VERIFY_RUN:-}" ] && ! grep -Eq -- "$TF_VERIFY_RUN" <<<"$test"; then continue; fi
    # logstreams/resource has a TestNotificationResource too, so the
    # bracket keys on the directory.
    if [ "$pkg/$dir" = notifications/resource ] && [ "$target" != offline ]; then
      "${qa_mcp[@]}" --key-env RENDER_API_KEY save-owner-notifications --owner-id "$RENDER_OWNER_ID" \
        --file "$owner_notifications" --set '{"emailEnabled":true,"notificationsToSend":"failure"}' >&2
    fi
    attempt=1
    while :; do
      if [ "$target" != offline ]; then
        pace "$creates" "$pkg/$dir $test"
        python3 -I "$helper" snapshot "$work/state/before.json" 2>>"$work/logs/$pkg.sweep"
      fi
      touch "$work/state/attempt.start"
      GOWORK=off GOFLAGS=-mod=readonly CHECKPOINT_DISABLE=1 TF_IN_AUTOMATION=1 \
        TF_ACC=1 UPDATE_RECORDINGS=true TF_ACC_TERRAFORM_PATH="$terraform" \
        RENDER_HOST="$api_origin/v1" RENDER_API_KEY="$test_key" RENDER_OWNER_ID="$RENDER_OWNER_ID" \
        go -C "$src" test -count=1 -json -timeout "${TF_VERIFY_TIMEOUT:-60m}" -run "^$test\$" \
        "./internal/provider/$pkg/$dir" >"$work/state/attempt.json" 2>>"$work/logs/$pkg.stderr" || true
      cat "$work/state/attempt.json" >>"$work/logs/$pkg.json"
      [ "$target" != offline ] || break
      echo "== $pkg/$dir $test" >>"$work/logs/$pkg.sweep"
      python3 -I "$helper" sweep "$work/state/before.json" >>"$work/logs/$pkg.sweep" 2>&1 || {
        status=1
        echo "error: $pkg/$dir $test left resources the sweep could not delete (see $work/logs/$pkg.sweep)" >&2
      }
      verdict="$(python3 -I "$helper" attempt "$src/internal/provider/$pkg/$dir" "$test" "$creates" "$cassettes" \
        "$work/state/attempt.json" "$work/state/attempt.start")"
      IFS=$'\t' read -r spent stop delay <<<"$verdict"
      printf '%s\t%s\t%s\n' "$(date +%s)" "$spent" "$pkg/$dir $test" >>"$ledger"
      [ "$stop" != - ] || break
      printf '%s\t%s\t%s\t%s\t%s\n' "$dir" "$test" "$attempt" "$stop" "$delay" >>"$work/logs/$pkg.limited"
      [ "$attempt" = 1 ] || break
      echo "==> $pkg/$dir $test stopped on $stop: running it once more in ${delay}s" >&2
      sleep "$delay"
      attempt=2
    done
    restore_owner_notifications || status=1
  done < <(python3 -I "$helper" tests "$src" "$pkg")
  python3 -I "$helper" summarize "$src" "$pkg" "$work/logs/$pkg.json" "$work/logs/$pkg.limited" || status=1
done

echo
echo "==> resources a test left behind, deleted by the sweep:"
for pkg in "${selected[@]}"; do
  awk '/^== / { test = substr($0, 4) } /^  swept / { print "  " test ":" substr($0, 8) }' "$work/logs/$pkg.sweep"
done
echo "==> tests a rate limit stopped (each run once more):"
for pkg in "${selected[@]}"; do
  awk -F'\t' -v pkg="$pkg" '{ print "  " pkg "/" $1 " " $2 " (run " $3 "): " $4 (($3 == 1) ? ", rerun after " $5 "s" : ", not run again") }' \
    "$work/logs/$pkg.limited"
done
echo "==> paced: ${paced}s waited before service creates, for Render's limit of 20 an hour"

tarball="$work/recordings.tar.gz"
{
  git -C "$src" diff --name-only -z -- internal/provider
  git -C "$src" ls-files -z --others --exclude-standard -- internal/provider
} >"$work/state/recorded.list"
tar -czf "$tarball" -C "$src" --null -T "$work/state/recorded.list"
echo
echo "==> logs: $work/logs (sweeps in *.sweep)"
echo "==> recordings: $tarball sha256 $(shasum -a 256 "$tarball" | cut -d' ' -f1)"
echo "    compare with Render's: git -C $src diff -- internal/provider/<package>"
exit "$status"
