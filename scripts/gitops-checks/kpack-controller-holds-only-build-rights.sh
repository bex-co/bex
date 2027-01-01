#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/kpack-controller-holds-only-build-rights.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# kpack's controller reads Secrets and writes Pods only where its builds need
# it (deploy/gitops/charts/kpack: controller-cluster-role.yaml replaces the
# upstream ClusterRole, controller-roles.yaml adds the rest by namespace).
# This lists every right production's renders give its ServiceAccount, by name
# or through a group it is in, beyond kpack's own resources. A kpack upgrade or
# setting that needs another one changes this list on purpose.
echo "==> kpack's controller reads Secrets and writes Pods only for its builds"
want="bex-build /pods/log: get
bex-build /pods: create,patch
bex-build /secrets: get
bex-build-kpack /pods/log: get
bex-build-kpack /pods: create,patch
bex-build-kpack /secrets: get
bex-system /secrets[bex-registry-push-kpack]: get
cluster-wide /namespaces: get
cluster-wide /nodes: list
cluster-wide /persistentvolumeclaims: get,list,watch
cluster-wide /pods: get,list,watch
cluster-wide /serviceaccounts: get,list
kpack /configmaps: get,list,watch"
got="$(account_rights kpack controller | grep -v '^[^ ]* kpack\.io/')"
if [ "$got" != "$want" ]; then
  echo "FAIL: beyond its own resources, kpack's controller must hold exactly the rights on the left (<), and holds those on the right (>):" >&2
  diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") >&2 || true
  fail=1
fi

# The Pods it may create there are held to the build-Pod shape
# (deploy/gitops/base/kpack-build-pod-admission.yaml), and production refuses
# any other rather than only recording it.
binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-kpack-build-pods")'
actions="$(yq -N "$binding | .spec.policyName + \" \" + (.spec.validationActions | join(\",\"))" "$(gitops_render prod-apps)")"
if [ "$actions" != "bex-kpack-build-pods Deny,Audit" ]; then
  echo "FAIL: production must bind bex-kpack-build-pods with Deny,Audit, not '$actions'" >&2
  fail=1
fi
