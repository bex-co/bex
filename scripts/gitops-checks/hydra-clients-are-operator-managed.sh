# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# OAuth clients are created by the operator and by bex-api, over Hydra's admin
# API (docs/ADR012-auth.md §7), and Hydra's own HTTP calls reach public
# addresses only. Its cookies are SameSite=Lax, which an https issuer does not
# get by default (ADR012 §5). All are read from the config production's Hydra
# mounts, so an overlay cannot undo them.
echo "==> Hydra's public registration is off, its outgoing calls stay on public addresses and its cookies are SameSite=Lax"
hydra_prod_config="$(yq -N 'select(.kind == "ConfigMap" and .metadata.name == "hydra") | .data."hydra.yaml"' "$tmp/hydra-prod.yaml")"
hydra_registration="$(yq '.oidc.dynamic_client_registration.enabled' <<<"$hydra_prod_config")"
if [ "$hydra_registration" != false ]; then
  echo "FAIL: production Hydra renders oidc.dynamic_client_registration.enabled=$hydra_registration, want false" >&2
  fail=1
fi
hydra_public_only="$(yq '.clients.http.disallow_private_ip_ranges' <<<"$hydra_prod_config")"
if [ "$hydra_public_only" != true ]; then
  echo "FAIL: production Hydra renders clients.http.disallow_private_ip_ranges=$hydra_public_only, want true" >&2
  fail=1
fi
hydra_private_exceptions="$(yq '.clients.http.private_ip_exception_urls // [] | length' <<<"$hydra_prod_config")"
if [ "$hydra_private_exceptions" != 0 ]; then
  echo "FAIL: production Hydra renders $hydra_private_exceptions clients.http.private_ip_exception_urls; nothing in bex needs one" >&2
  fail=1
fi
hydra_same_site="$(yq '.serve.cookies.same_site_mode' <<<"$hydra_prod_config")"
if [ "$hydra_same_site" != Lax ]; then
  echo "FAIL: production Hydra renders serve.cookies.same_site_mode=$hydra_same_site, want Lax" >&2
  fail=1
fi
