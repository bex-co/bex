# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> edge listeners and Traefik entrypoints agree on PROXY protocol (w1/m150)"
bash scripts/edge-proxyprotocol-validate.sh || fail=1
