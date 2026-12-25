# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The single hostNetwork edge (base) owns its node's :80/:443, so a surge pod
# could never bind them and a rolling update would stall with the old pod
# still serving; it must Recreate. Behind the prod LB every new pod starts at
# once, beside the old one on its node, so no node is left without an edge pod
# (w38/002). The chart reads only the top-level updateStrategy (w4/338).
echo "==> Traefik update strategy: Recreate on the hostNetwork edge, rolling behind the LB"
for render in base=Recreate:: prod=RollingUpdate:0:100%; do
  strategy="$(yq -N 'select(.kind == "Deployment") | [.spec.strategy.type, .spec.strategy.rollingUpdate.maxUnavailable, .spec.strategy.rollingUpdate.maxSurge] | join(":")' "$tmp/traefik-${render%%=*}.yaml" | tr -d '\n')"
  if [ "$strategy" != "${render#*=}" ]; then
    echo "FAIL: ${render%%=*} Traefik Deployment strategy is '$strategy', want '${render#*=}' (set updateStrategy, not deployment.strategy)" >&2
    fail=1
  fi
done
