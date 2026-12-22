# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w4/740: an apex custom domain's A-record fallback is the one committed edge
# address, BEX_EDGE_IPV4, as Render's is 216.24.57.1. Production must declare it
# on bex-api as a single dotted IPv4 (bex-api refuses startup on anything else,
# so a typo here is a crash loop, not a quiet wrong record), and a local render
# must not, since a mock cluster would hand tenants production's address.
# infra.yml compares the prod value with the load balancer's Terraform output.
echo "==> prod bex-api declares the committed edge address BEX_EDGE_IPV4"
edge_ipv4_of() {
  yq -N '
    select(.kind == "Deployment" and .metadata.name == "bex-api") |
    [.spec.template.spec.containers[].env[]? | select(.name == "BEX_EDGE_IPV4") | .value] | join(" ")' \
    - <<<"$1" | sed '/^$/d'
}
prod_edge_ipv4="$(edge_ipv4_of "$prod_operator_render")"
# Octet-aware: [0-9]{1,3} would also pass 999.999.999.999, which bex-api
# refuses at startup (a crash loop, not a quiet wrong record) — fail here.
octet='(25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])'
if ! grep -Eqx "(${octet}\\.){3}${octet}" <<<"$prod_edge_ipv4"; then
  echo "FAIL: prod bex-api must declare BEX_EDGE_IPV4 once as one IPv4 address (the bex-traefik load balancer's), got: '$prod_edge_ipv4'" >&2
  fail=1
fi
if [ -n "$(edge_ipv4_of "$default_operator_render")" ]; then
  echo "FAIL: config/default must not set BEX_EDGE_IPV4: a local cluster would show tenants production's edge address" >&2
  fail=1
fi

# w7/m58: universal platform-pod hardening. bex-system is deliberately
# privileged-PSS (egress-meter needs BPF/NET_ADMIN caps + hostNetwork), so there
# is NO namespace PodSecurity backstop — the per-pod securityContext is the only
# control. Assert EVERY platform Deployment/DaemonSet carries the hardened
# baseline: pod-level runAsNonRoot:true + seccompProfile RuntimeDefault, and each
# container allowPrivilegeEscalation:false + readOnlyRootFilesystem:true +
# capabilities.drop [ALL]. Enumerated over the rendered tree (not hand-picked), so
# a newly added component is covered automatically, and fail-closed on a MISSING
# field — exactly the static-server gap this milestone closed. Sole exemption:
# bex-egress-meter (deliberately privileged for post-policy L3 metering, checked
# separately below).
platform_hardening_guard="$(cat "scripts/lib/platform-pod-hardening-guard.yq")"
unhardened_pods="$(yq ea "$platform_hardening_guard" - <<<"$prod_operator_render" | sed '/^$/d' | sort -u | tr '\n' ' ')"
if [ -n "$unhardened_pods" ]; then
  echo "FAIL: platform workload(s) below the securityContext hardening baseline (w7/m58): ${unhardened_pods}" >&2
  echo "      each non-exempt Deployment/DaemonSet needs pod runAsNonRoot:true + seccompProfile RuntimeDefault and" >&2
  echo "      per-container allowPrivilegeEscalation:false + readOnlyRootFilesystem:true + capabilities.drop:[ALL]" >&2
  fail=1
fi
