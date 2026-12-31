# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w4/740: an apex custom domain's A-record fallback is the one committed edge
# address, BEX_EDGE_IPV4, as Render's is 216.24.57.1. Production must declare it
# on bex-api as a single dotted IPv4 (bex-api refuses startup on anything else,
# so a typo here is a crash loop, not a quiet wrong record), and a local render
# must not, since a mock cluster would hand tenants production's address.
# infra.yml compares the prod value with the load balancer's Terraform output.
#
# BEX_MCP_EGRESS_IPS, the entry that lets MCP query a database with inbound IP
# rules, is the same address: users add it to their databases for good, and the
# load balancer's IPv4 is the one address of bex's that no connection starts
# from (docs/ADR009-postgresql-management.md). A local render sets none.
echo "==> prod bex-api declares the committed edge address BEX_EDGE_IPV4, and MCP's allowlist entry is it"
bex_api_env_of() {
  NAME="$2" yq -N '
    select(.kind == "Deployment" and .metadata.name == "bex-api") |
    [.spec.template.spec.containers[].env[]? | select(.name == strenv(NAME)) | .value] | join(" ")' \
    - <<<"$1" | sed '/^$/d'
}
prod_edge_ipv4="$(bex_api_env_of "$prod_operator_render" BEX_EDGE_IPV4)"
# Octet-aware: [0-9]{1,3} would also pass 999.999.999.999, which bex-api
# refuses at startup (a crash loop, not a quiet wrong record) — fail here.
octet='(25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])'
if ! grep -Eqx "(${octet}\\.){3}${octet}" <<<"$prod_edge_ipv4"; then
  echo "FAIL: prod bex-api must declare BEX_EDGE_IPV4 once as one IPv4 address (the bex-traefik load balancer's), got: '$prod_edge_ipv4'" >&2
  fail=1
fi
prod_mcp_egress_ips="$(bex_api_env_of "$prod_operator_render" BEX_MCP_EGRESS_IPS)"
if [ "$prod_mcp_egress_ips" != "$prod_edge_ipv4" ]; then
  echo "FAIL: prod bex-api must declare BEX_MCP_EGRESS_IPS once as BEX_EDGE_IPV4's address ('$prod_edge_ipv4'), which nothing connects from, got: '$prod_mcp_egress_ips'" >&2
  fail=1
fi
for name in BEX_EDGE_IPV4 BEX_MCP_EGRESS_IPS; do
  if [ -n "$(bex_api_env_of "$default_operator_render" "$name")" ]; then
    echo "FAIL: config/default must not set $name: a local cluster would show tenants production's edge address" >&2
    fail=1
  fi
done

# w7/m58: universal platform-pod hardening. bex-system is deliberately
# privileged-PSS (egress-meter needs BPF/NET_ADMIN caps + hostNetwork), so there
# is NO namespace PodSecurity backstop — the per-pod securityContext is the only
# control. Assert EVERY platform Deployment/DaemonSet/StatefulSet carries the
# hardened baseline: pod-level runAsNonRoot:true + seccompProfile RuntimeDefault,
# and each container and init container allowPrivilegeEscalation:false +
# readOnlyRootFilesystem:true + capabilities.drop [ALL], adding no capability and
# overriding neither pod-level field. Enumerated over the rendered tree (not
# hand-picked), so a newly added component is covered automatically, and
# fail-closed on a MISSING field — exactly the static-server gap this milestone
# closed. The rule's own file names the exemptions with their reasons.
platform_hardening_guard="$(cat "scripts/lib/platform-pod-hardening-guard.yq")"
unhardened_pods="$(yq ea "$platform_hardening_guard" - <<<"$prod_operator_render" | sed '/^$/d' | sort -u | tr '\n' ' ')"
if [ -n "$unhardened_pods" ]; then
  echo "FAIL: platform workload(s) below the securityContext hardening baseline (w7/m58): ${unhardened_pods}" >&2
  echo "      each non-exempt Deployment/DaemonSet/StatefulSet needs pod runAsNonRoot:true + seccompProfile RuntimeDefault and" >&2
  echo "      per container and init container allowPrivilegeEscalation:false + readOnlyRootFilesystem:true + capabilities.drop:[ALL]," >&2
  echo "      with no capabilities.add and no runAsNonRoot:false or other seccompProfile of its own" >&2
  fail=1
fi
