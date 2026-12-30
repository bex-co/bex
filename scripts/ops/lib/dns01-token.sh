# shellcheck shell=bash
# Shared by the installers of cert-manager's Cloudflare DNS-01 tokens, one per
# zone (onbex-dns01-token-secret.sh, onbex-run-dns01-token-secret.sh,
# acme-delegation-token-secret.sh). A token reaches the cluster only over
# stdin, never argv or logs.

# shellcheck source=secret-install.sh
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/secret-install.sh"

# install_dns01_token VARIABLE NAMESPACE SECRET ISSUER [--validate-only] —
# check the token in VARIABLE, then install it as NAMESPACE/SECRET's api-token
# for ISSUER. --validate-only checks it without touching the cluster.
install_dns01_token() {
  local variable="$1" namespace="$2" secret="$3" issuer="$4" validate_only=false token
  case "${5:-}" in
    --validate-only) validate_only=true ;;
    '') ;;
    *)
      echo "usage: $0 [--validate-only]" >&2
      return 2
      ;;
  esac

  token="${!variable:-}"
  [ -n "$token" ] || {
    echo "error: $variable is required in the production-deploy environment" >&2
    return 1
  }
  # Cloudflare tokens are URL-safe base64-ish strings. Refuse anything with
  # whitespace or quoting so a pasted line break cannot silently break renewal.
  [[ "$token" =~ ^[A-Za-z0-9_-]{32,}$ ]] || {
    echo "error: $variable is not a well-formed Cloudflare API token" >&2
    return 1
  }
  if "$validate_only"; then
    echo "$variable is present and well-formed"
    return 0
  fi
  command -v kubectl >/dev/null || {
    echo "error: missing required command: kubectl" >&2
    return 1
  }

  kubectl create namespace "$namespace" --dry-run=client -o yaml | kubectl apply -f - >/dev/null || return
  apply_secret_unchanged "$namespace" "$secret" Opaque api-token "$token" || return
  echo "installed $namespace/$secret for the $issuer issuer"
}
