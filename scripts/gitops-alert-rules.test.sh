#!/usr/bin/env bash
# Regression tests for scripts/gitops-alert-rules.sh with stub tools: a broken
# rule pack and a failing rule test each fail it, and gitops.yml still runs it
# once its render job leaves the rules to another job.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/ops/lib/require-bash.sh
require_bash 5

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fail() {
  echo "FAIL: $*"
  exit 1
}
mkdir "$tmp/bin"
cat >"$tmp/bin/promtool" <<'STUB'
#!/usr/bin/env bash
# promtool check rules FILE… | test rules FILE: fails for the file BROKEN names.
echo "$*" >>"$CALLS"
shift 2
for file in "$@"; do
  [ -s "$file" ] || { echo "stub promtool: no $file beside the rules" >&2; exit 2; }
  [ "$file" != "${BROKEN:-}" ] || exit 1
done
STUB
printf '#!/usr/bin/env bash\necho "groups: []"\n' >"$tmp/bin/yq"
chmod +x "$tmp/bin/promtool" "$tmp/bin/yq"
export CALLS="$tmp/calls"

run() { # run [VAR=value…]: the script under the stubs
  : >"$CALLS"
  env PATH="$tmp/bin:$PATH" "$@" bash scripts/gitops-alert-rules.sh >"$tmp/out" 2>&1
}

run || fail "a clean pack failed: $(cat "$tmp/out")"
grep -qx 'check rules alerting_rules.yml platform_gitops_expected.yml' "$CALLS" || fail "the pack and the inline rules were not checked"
for file in deploy/gitops/base/rules/*_test.yml; do
  grep -qx "test rules ${file##*/}" "$CALLS" || fail "${file##*/} did not run"
done
if run BROKEN=platform_gitops_expected.yml; then fail "inline rules promtool refuses passed"; fi
grep -q '^test rules ' "$CALLS" || fail "a refused pack hid the tests' verdict"
if run BROKEN=gitops_alerts_test.yml; then fail "a failing rule test passed"; fi
grep -q 'gitops_alerts_test.yml' "$tmp/out" || fail "the failing file was not named"

workflow=.github/workflows/gitops.yml
if grep -q 'GITOPS_RULES_JOB:' "$workflow"; then
  grep -qE '^ +run: bash scripts/gitops-alert-rules\.sh$' "$workflow" || fail "gitops.yml's render leaves the alert rules to a job that does not run them"
fi
echo "PASS: gitops-alert-rules.sh fails on a broken pack or rule test, and gitops.yml runs it"
