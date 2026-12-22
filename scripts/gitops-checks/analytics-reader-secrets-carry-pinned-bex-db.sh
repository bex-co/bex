# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w2/m170: the analytics readers encrypt but do not pin bex-db's CNPG CA, which
# renews about every 90 days; a pinned copy silently broke both dashboards once.
echo "==> analytics reader Secrets carry no pinned bex-db CA"
for profile in product cli; do
  sealed=deploy/gitops/overlays/prod/grafana-$profile-analytics.sealedsecret.yaml
  if [ "$(yq -N '.spec.encryptedData | keys | join(",")' "$sealed")" != password ]; then
    echo "FAIL: $sealed must seal only 'password' — a pinned bex-db ca.crt breaks at the next CNPG CA renewal (w2/m170)" >&2
    fail=1
  fi
done
