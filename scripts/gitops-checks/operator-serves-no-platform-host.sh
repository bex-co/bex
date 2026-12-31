#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/operator-serves-no-platform-host.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
apps="$(gitops_render prod-apps)"

# Production keeps the operator to customers' hosts and to Services inside the
# cluster (deploy/gitops/overlays/prod/operator-platform-hosts-admission.yaml and
# bex-operator-service-exposure in base/operator-workload-admission.yaml). Both
# record only, until the patch in overlays/prod/kustomization.yaml goes; then
# "Audit" becomes "Deny,Audit" here.
echo "==> production's operator serves none of the hosts GitOps routes"
binding='select(.kind == "ValidatingAdmissionPolicyBinding" and (.metadata.name | test("^bex-operator-(platform-hosts|service-exposure)$")))'
same "bex-operator-platform-hosts Audit
bex-operator-service-exposure Audit" \
  "$(yq -N "$binding | .spec.policyName + \" \" + (.spec.validationActions | join(\",\"))" "$apps" | sort)" \
  "production must bind bex-operator-platform-hosts and bex-operator-service-exposure, both with Audit"

# A host GitOps adds is the platform's, so the policy's platformHost names it,
# and under bex.co, where the ops workspace may serve any other name, its
# servedHost too.
pattern() {
  yq -N "select(.kind == \"ValidatingAdmissionPolicy\" and .metadata.name == \"bex-operator-platform-hosts\") | .spec.variables[] | select(.name == \"$1\").expression" "$apps" | sed "s/^'//; s/'\$//" |
    grep . || { echo "FAIL: bex-operator-platform-hosts has no $1" >&2; return 1; }
}
platform="$(pattern platformHost)"
served="$(pattern servedHost)"
yq -o=json -I=0 'select(.kind == "Ingress" or .kind == "IngressRoute" or .kind == "Certificate" or .kind == "ArgoChartValues")' \
  "$apps" "$(gitops_render argo-sources)" "$(gitops_render bex-operator-prod)" | jq -r '
  .. | strings | ., scan("Host(?:Regexp)?\\(`([^`]+)`\\)")[0] | sub("\\\\\\.\\?\\$$"; "$")
  | select(test("^\\^?([^ /@:]*\\.)?((on)?bex\\\\?\\.co|onbex\\\\?\\.run)\\$?$"))' | sort -u >"$check_tmp/hosts"
[ -s "$check_tmp/hosts" ] || { echo "FAIL: found no host that GitOps routes" >&2; fail=1; }
# leaves WHOM VARIABLE HOSTS: fail when there are HOSTS the policy leaves to WHOM.
leaves() {
  [ -n "$3" ] || return 0
  echo "FAIL: GitOps routes hosts that bex-operator-platform-hosts leaves to $1; add them to its $2:" >&2
  printf '%s\n' "$3" >&2
  fail=1
}
# A HostRegexp is compared as text, without the dot it takes at a host's end: its
# label is one of platformHost's, which writes a dot "[.]", or, under onbex.run,
# which GitOps serves whole (w22/059), platformHost takes it all.
missing="$(jq -Rr --arg platform "$platform" '
  . as $host | if startswith("^") and endswith("\\.onbex\\.run$") then select($platform | contains("^(.+[.])?onbex[.]run$") | not)
  elif startswith("^") then select($platform | contains($host | ltrimstr("^") | rtrimstr("\\.onbex\\.co$") | gsub("\\\\\\."; "[.]")) | not)
  else select(test($platform) | not) end' "$check_tmp/hosts")"
leaves "the operator" platformHost "$missing"
# Chart values hold two names under bex.co that are no host GitOps routes: bex.co,
# the domain of Kratos's cookie, and app.bex.co, the API group of bex's own kinds.
missing="$(jq -Rr --arg served "$served" '
  select(test("(^|\\.)bex\\.co$") and (IN("bex.co", "app.bex.co") | not) and (test($served) | not))' "$check_tmp/hosts")"
leaves "the ops workspace" servedHost "$missing"
