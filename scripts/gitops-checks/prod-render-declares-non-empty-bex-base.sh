# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Agreement alone is not enough: three EMPTY values agree perfectly, and that is
# exactly how platform hosting has been deleted twice (e0468cf2 2026-08-08,
# 815e003b 2026-08-16 — the second took production down for hours, since every
# App that reconciled afterwards silently lost its "<slug>.<domain>" Ingress
# while the already-created ones lingered, so nothing looked broken at first).
# Both removals were security passes acting on the onbex.co Public Suffix List
# finding. That gap is an ACCEPTED risk (`.pm/DO_NOT_DO.md` #PSL) — unsetting the
# domain does not narrow it, it just removes the hosting product. So prod must
# additionally carry a NON-EMPTY value.
#
# Deliberately domain-agnostic: this asserts the property "this installation
# declares a platform suffix", never the literal onbex.co. A downstream operator
# renders their own overlay with their own domain and this still holds. Local
# (config/default) may stay empty — no wildcard DNS, no platform hosts.
echo "==> prod render declares a non-empty BEX_BASE_DOMAIN"
prod_base_domain="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  [.spec.template.spec.containers[].env[]? | select(.name == "BEX_BASE_DOMAIN") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render")"
if [ -z "$prod_base_domain" ]; then
  echo "FAIL: prod BEX_BASE_DOMAIN is empty/absent — platform hosting is off, every App loses its <slug>.<domain> address" >&2
  echo "      This is almost certainly an attempt to remediate the onbex.co PSL finding. Don't: it is an accepted" >&2
  echo "      risk (.pm/DO_NOT_DO.md #PSL), and removing the suffix deletes the hosting product instead of securing it." >&2
  fail=1
fi
