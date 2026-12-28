#!/usr/bin/env bash
# Regression tests for scripts/gitops-alert-rules.sh with stub tools: a broken
# rule pack and a failing rule test each fail it, --changed runs the tests a
# push can break, and gitops.yml still runs it once its render job leaves the
# rules to another job.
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

# --changed runs the tests a push can break, here in a throwaway repository
# with the real yq.
repo="$tmp/repo" rules=deploy/gitops/base/rules
mkdir -p "$repo/$rules" "$repo/scripts/lib" "$repo/scripts/ops/lib"
for file in gitops-alert-rules.sh promtool-test-rules.sh lib/toolchains-path.sh ops/lib/require-bash.sh; do
  cp "scripts/$file" "$repo/scripts/$file"
done
rm "$tmp/bin/yq"
cd "$repo"
git init -q -b main
commit() { git add -A && git -c user.name=t -c user.email=t@t -c core.hooksPath=/dev/null -c commit.gpgsign=false commit -qm c; }
prometheus() { # EXPECTED-APPS SCRAPE-INTERVAL
  cat >deploy/gitops/base/prometheus.yaml <<YAML
spec:
  source:
    helm:
      values: |
        scrape: $2
        serverFiles:
          platform_gitops_expected.yml:
            groups:
              - {name: expected, rules: [{record: "bex:expected", expr: "vector($1)"}]}
YAML
}
prometheus 3 30s
cat >$rules/alerting_rules.yml <<'YAML'
groups:
  - name: disks
    rules:
      - {alert: DiskFull, expr: "bex:disk_ratio > 0.9"}
      - {record: "bex:disk_ratio", expr: used / size}
  - name: queue
    rules:
      - {alert: QueueDeep, expr: depth > 5}
      - {alert: QueueDeeper, expr: depth > 9}
YAML
test_file() { # NAME RULE-FILE ALERT
  printf 'rule_files:\n  - %s\ntests:\n  - alert_rule_test: [{alertname: %s}]\n' "$2" "$3" >"$rules/$1_test.yml"
}
test_file disk alerting_rules.yml DiskFull
test_file queue alerting_rules.yml QueueDeep
test_file apps platform_gitops_expected.yml AppMissing
commit
base=$(git rev-parse HEAD)
selects() { # WHAT WANTED...: the change on disk since $base runs exactly these tests, then is undone
  local what="$1" got want
  shift
  commit
  : >"$CALLS"
  PATH="$tmp/bin:$PATH" bash scripts/gitops-alert-rules.sh --changed "$base" >"$tmp/out" 2>&1 || fail "$what: $(cat "$tmp/out")"
  got=$(sed -n 's/^test rules \(.*\)_test.yml$/\1/p' "$CALLS" | sort | xargs)
  want="$*"
  [ "$got" = "$want" ] || fail "$what ran the tests '$got', not '$want'"
  grep -q '^check rules ' "$CALLS" || fail "$what: the rules were not checked"
  git reset -q --hard "$base"
}
edit() { sed "$1" "$2" >"$tmp/edited" && ! cmp -s "$tmp/edited" "$2" && cp "$tmp/edited" "$2"; }
edit 's/depth > 5/depth > 6/' $rules/alerting_rules.yml
selects "a changed alert" queue
edit 's/used/usage/' $rules/alerting_rules.yml
selects "a changed series an alert reads" disk
edit 's/depth > 9/depth > 8/' $rules/alerting_rules.yml
selects "an alert no test names"
edit '/DiskFull/d' $rules/alerting_rules.yml
selects "a removed alert" disk
edit 's/name: queue/&\n    interval: 5m/' $rules/alerting_rules.yml
selects "a group's new interval" queue
# 016fc7a73a: an Application more in prometheus.yaml's inline rules.
prometheus 4 30s
selects "a change to the inline rules" apps
prometheus 3 15s
selects "a change elsewhere in prometheus.yaml"
echo '# more' >>$rules/apps_test.yml
selects "a changed test" apps
git rm -q $rules/apps_test.yml
selects "a deleted test"
echo 'groups: []' >$rules/more_rules.yml
selects "a file in rules/ that maps to nothing known" apps disk queue
cd "$OLDPWD"

echo "PASS: gitops-alert-rules.sh fails on a broken pack or rule test, and gitops.yml runs it"
