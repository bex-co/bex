#!/usr/bin/env bash
# Seal a platform/infra credential into a committable SealedSecret manifest
# (w1/m7 t003, docs/ADR016-sealed-secrets.md). Encrypts with the running sealed-secrets
# controller's public key, so the output is safe to commit to git — only this
# cluster's controller can decrypt it, and only into the namespace/name it was
# sealed for.
#
# Usage:
#   scripts/seal-secret.sh <namespace> <name> (--env KEY=VAR | KEY=VALUE)...
#   scripts/seal-secret.sh -f secret.yaml            # seal an existing Secret manifest
#
# Pass a credential as --env KEY=VAR, which reads it from the environment
# variable VAR: a KEY=VALUE argument sits on this script's command line, where
# every local user can read it with ps, so keep that form for values that are
# no secret. Writes the SealedSecret YAML to stdout — redirect it into
# deploy/gitops (e.g.
#   scripts/seal-secret.sh default hetzner --env hcloud=HCLOUD_TOKEN \
#     > deploy/gitops/base/sealed/hetzner.sealedsecret.yaml
# ). The Secret goes to kubeseal on stdin (scripts/ops/lib/secret-install.sh),
# so no value reaches a child's command line, disk or log.
#
# Requires: kubeseal, its kubeconfig pointed at the cluster whose controller
# will decrypt these. The controller is name `sealed-secrets` in kube-system
# (deploy/gitops/base/sealed-secrets.yaml).
set -euo pipefail

CONTROLLER_NS=kube-system
CONTROLLER_NAME=sealed-secrets

# shellcheck source=ops/lib/secret-install.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/ops/lib/secret-install.sh"
# shellcheck source=ops/lib/require-bash.sh
. "$(dirname "${BASH_SOURCE[0]}")/ops/lib/require-bash.sh"
require_bash 4

command -v kubeseal >/dev/null || { echo "error: kubeseal not found — https://github.com/bitnami-labs/sealed-secrets/releases" >&2; exit 1; }

seal() { kubeseal --controller-namespace "$CONTROLLER_NS" --controller-name "$CONTROLLER_NAME" --format yaml; }

if [ "${1:-}" = "-f" ]; then
  [ -n "${2:-}" ] || { echo "error: -f needs a Secret manifest path" >&2; exit 1; }
  seal <"$2"
  exit 0
fi

usage="usage: scripts/seal-secret.sh <namespace> <name> (--env KEY=VAR | KEY=VALUE)... | -f secret.yaml"
NS="${1:-}"
NAME="${2:-}"
shift 2 || { echo "$usage" >&2; exit 1; }
[ -n "$NS" ] && [ -n "$NAME" ] && [ "$#" -gt 0 ] || { echo "$usage" >&2; exit 1; }

# The errors below name keys and variable names, never a value: an argument
# here may be a credential typed in the wrong place.
pairs=()
declare -A seen=()
add() { # add KEY VALUE
  [[ "$1" =~ ^[-._a-zA-Z0-9]+$ ]] || { echo "error: '$1' is not a Secret key (letters, digits, -, _ and .)" >&2; exit 1; }
  [ -z "${seen[$1]:-}" ] || { echo "error: key $1 is given twice" >&2; exit 1; }
  seen[$1]=1
  pairs+=("$1" "$2")
}
while [ "$#" -gt 0 ]; do
  case "$1" in
    --env)
      [ "$#" -ge 2 ] || { echo "error: --env needs KEY=VAR" >&2; exit 1; }
      key="${2%%=*}" var="${2#*=}"
      [[ "$2" == *=* && "$var" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] ||
        { echo "error: --env takes KEY=VAR, where VAR names an environment variable" >&2; exit 1; }
      [ -n "${!var:-}" ] || { echo "error: --env $key=$var: \$$var is unset or empty" >&2; exit 1; }
      add "$key" "${!var}"
      shift 2
      ;;
    *=*)
      add "${1%%=*}" "${1#*=}"
      shift
      ;;
    *)
      echo "error: expected KEY=VALUE or --env KEY=VAR, got an argument with no '='" >&2
      exit 1
      ;;
  esac
done

secret_manifest "$NS" "$NAME" Opaque "${pairs[@]}" | seal
