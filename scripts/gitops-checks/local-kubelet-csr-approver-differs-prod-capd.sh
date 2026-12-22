# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> local kubelet-csr-approver differs from prod only by its CAPD deviations"
deviations='del(.nodeSelector, .tolerations, .bypassDnsResolution, .skipDenyStep) | sort_keys(.)'
local_rest="$(approver_values local "$deviations")"
prod_rest="$(approver_values prod "$deviations")"
local_switches="$(approver_values local '[.bypassDnsResolution, .skipDenyStep]')"
prod_switches="$(approver_values prod '[.bypassDnsResolution, .skipDenyStep]')"
for captured in local_rest prod_rest local_switches prod_switches; do
  scalar "$captured" "${!captured}" || fail=1
done
if [ "$local_rest" != "$prod_rest" ] || [ "$local_rest" = null ] || [ "$local_switches" != '[true,false]' ] || [ "$prod_switches" != '[false,true]' ]; then
  echo "FAIL: kubelet-csr-approver: local $local_rest ([bypassDnsResolution, skipDenyStep] $local_switches) vs prod $prod_rest ($prod_switches); want equal checks, [true,false] locally and [false,true] in prod" >&2
  fail=1
fi
