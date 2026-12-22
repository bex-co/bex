# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# bex's Hydra build (deploy/hydra, w4/m743): stock v26.2.0 never matches
# Claude Code's http://localhost:<random>/callback, so production's Hydra and
# its migration Job must both run the patched image, by digest.
echo "==> Hydra runs bex's build (localhost loopback redirects on any port)"
hydra_bex_image='ghcr.io/bex-co/bex-operator:hydra-26.2.0-bex.1-3acf471395cfadc0467932fbef47e9b326800fe5@sha256:1192c4716e185266d23065615cb0ffb65b347b00516bcf3746c0b93c1695bcee'
hydra_images="$(yq -N 'select(.kind == "Deployment" or .kind == "Job") | .spec.template.spec | [(.containers // [])[], (.initContainers // [])[]] | .[] | .image' "$tmp/hydra-prod.yaml" | sort -u)"
if [ "$hydra_images" != "$hydra_bex_image" ]; then
  echo "FAIL: production Hydra runs '$hydra_images', not bex's build $hydra_bex_image (w4/m743)" >&2
  fail=1
fi
