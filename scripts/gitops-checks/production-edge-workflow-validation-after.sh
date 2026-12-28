# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# After the apply the edge has one target, the edge selector: no explicit
# server and no selector a cutover left behind (w37/m1150).
echo "==> production edge workflow is validation-only after target migration"
if grep -qF '/actions/remove_target' .github/workflows/infra.yml ||
  grep -qF 'remove legacy per-server edge targets' .github/workflows/infra.yml; then
  echo "FAIL: infra workflow must not retain the completed per-server target deletion loop" >&2
  fail=1
fi
for required in \
  'name: verify canonical edge target shape' \
  'select(.type != "label_selector"' \
  'or .label_selector.selector != $selector) ] | length) as $others' \
  '[ "${others}" -ne 0 ]' \
  '.label_selector.selector == $selector' \
  '.use_private_ip == true' \
  "'22,80,443,5432,6379'" \
  'missing_healthy'; do
  grep -qF "$required" .github/workflows/infra.yml || {
    echo "FAIL: infra workflow lost canonical edge validation: $required" >&2
    fail=1
  }
done
