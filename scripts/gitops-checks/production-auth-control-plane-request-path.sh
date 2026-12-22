# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The platform databases can fail over only if the services above them remain
# reachable. Render the production layers and pin every synchronous request-path
# Deployment to two node-separated replicas plus a one-available PDB. This also
# proves the production-only bex-api overlay renders without making the one-node
# local CAPD cluster permanently Progressing.
echo "==> production auth/control-plane request path is drain-safe"
helm template hydra "${chart_archives[hydra]}" -n auth \
  -f deploy/gitops/base/values/hydra.values.yaml \
  -f deploy/gitops/overlays/prod/values/hydra.values.yaml >"$tmp/hydra-prod.yaml"
helm template kratos "${chart_archives[kratos]}" -n auth \
  -f deploy/gitops/base/values/kratos.values.yaml \
  -f deploy/gitops/overlays/prod/values/kratos.values.yaml >"$tmp/kratos-prod.yaml"
helm template openfga "${chart_archives[openfga]}" -n auth \
  -f deploy/gitops/base/values/openfga.values.yaml \
  -f deploy/gitops/overlays/prod/values/openfga.values.yaml >"$tmp/openfga-prod.yaml"
helm template traefik "${chart_archives[traefik]}" -n traefik \
  -f deploy/gitops/base/values/traefik.values.yaml >"$tmp/traefik-base.yaml"
helm template traefik "${chart_archives[traefik]}" -n traefik \
  -f deploy/gitops/base/values/traefik.values.yaml \
  -f deploy/gitops/overlays/prod/values/traefik.values.yaml >"$tmp/traefik-prod.yaml"
kubectl kustomize deploy/gitops/overlays/prod >"$tmp/prod-apps.yaml"
kubectl kustomize lego/operator/config/prod >"$tmp/bex-operator-prod.yaml"
kubectl kustomize dashboard/deploy >"$tmp/dashboard.yaml"
