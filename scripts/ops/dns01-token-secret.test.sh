#!/usr/bin/env bash
# Self-test for the installers of cert-manager's Cloudflare DNS-01 tokens
# (scripts/ops/lib/dns01-token.sh): each must fail closed on a missing or
# malformed token, and install a valid one as its own Secret without the token
# reaching argv or output.
set -euo pipefail
cd "$(dirname "$0")/../.."

tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
mock_bin="$tmp/bin"
trace="$tmp/kubectl.trace"
kind_trace="$tmp/kind.trace"
mkdir -p "$mock_bin"
token="cfat_$(printf 'a%.0s' {1..40})-B_9"

cat >"$mock_bin/kubectl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$TEST_KUBECTL_TRACE"
if [[ "$*" == "-n $TEST_NAMESPACE get secret $TEST_SECRET --ignore-not-found -o json" ]]; then
  if [ -n "${TEST_EXISTING_TOKEN:-}" ]; then
    printf '{"data":{"api-token":"%s"}}\n' "$(printf '%s' "$TEST_EXISTING_TOKEN" | base64 | tr -d '\n')"
  fi
elif [[ "$*" == "create namespace $TEST_NAMESPACE --dry-run=client -o yaml" ]]; then
  printf '%s\n' 'apiVersion: v1' 'kind: Namespace' 'metadata:' "  name: $TEST_NAMESPACE"
elif [[ "$*" == "apply -f -" ]]; then
  input="$(cat)"
  kind="$(sed -n 's/^kind: //p' <<<"$input")"
  printf '%s\n' "$kind" >>"$TEST_KIND_TRACE"
  if [ "$kind" = Secret ]; then
    grep -qxF "  name: $TEST_SECRET" <<<"$input"
    grep -qxF "  namespace: $TEST_NAMESPACE" <<<"$input"
    grep -qF 'type: Opaque' <<<"$input"
    encoded="$(sed -n 's/^  api-token: //p' <<<"$input")"
    [ "$(printf '%s' "$encoded" | base64 --decode)" = "$TEST_EXPECTED_TOKEN" ]
  fi
else
  echo "unexpected kubectl call: $*" >&2
  exit 1
fi
MOCK
chmod +x "$mock_bin/kubectl"

# test_installer SCRIPT VARIABLE NAMESPACE SECRET OTHER_VARIABLE: SCRIPT installs
# VARIABLE's token as NAMESPACE/SECRET, and never falls back to OTHER_VARIABLE's,
# whose token is scoped to another zone.
test_installer() {
  local script="scripts/ops/$1" variable="$2" namespace="$3" secret="$4" other_variable="$5"
  run_installer() { # <token> <label> [--validate-only]
    : >"$trace"
    : >"$kind_trace"
    env -u BEX_SECRET_CHANGE PATH="$mock_bin:$PATH" TEST_KUBECTL_TRACE="$trace" TEST_KIND_TRACE="$kind_trace" \
      TEST_NAMESPACE="$namespace" TEST_SECRET="$secret" TEST_EXPECTED_TOKEN="$token" \
      "$other_variable=$token" "$variable=$1" \
      bash "$script" ${3:+"$3"} >"$tmp/$2.out" 2>"$tmp/$2.err"
  }

  local case label
  for case in "missing|" "short|cfat_abc" "whitespace|${token} " "newline|${token}
extra"; do
    label="${case%%|*}"
    if run_installer "${case#*|}" "$label-preflight" --validate-only; then
      echo "FAIL: $script: preflight accepted a $label token" >&2
      exit 1
    fi
    if run_installer "${case#*|}" "$label"; then
      echo "FAIL: $script accepted a $label token" >&2
      exit 1
    fi
    [ ! -s "$trace" ] || {
      echo "FAIL: $script touched the cluster for a $label token" >&2
      exit 1
    }
    grep -qF "$variable" "$tmp/$label.err" || {
      echo "FAIL: $script refused a $label token without naming $variable" >&2
      exit 1
    }
  done
  echo "ok: $script: a missing or malformed token is refused before any cluster write"

  run_installer "$token" preflight --validate-only
  [ ! -s "$trace" ] || {
    echo "FAIL: $script --validate-only called kubectl" >&2
    exit 1
  }
  echo "ok: $script: preflight accepts a valid token without touching the cluster"

  run_installer "$token" valid
  local output
  for output in "$trace" "$tmp"/*.out "$tmp"/*.err; do
    if grep -qF -- "$token" "$output"; then
      echo "FAIL: $script: token leaked through $output" >&2
      exit 1
    fi
  done
  [ "$(paste -sd, "$kind_trace")" = 'Namespace,Secret' ] || {
    echo "FAIL: $script did not apply the expected Namespace then Secret" >&2
    exit 1
  }
  echo "ok: $script: valid token installed over stdin only"

  # A token rotated out of band must not be replaced by a stale CI copy.
  local other
  other="cfat_$(printf 'b%.0s' {1..40})-C_7"
  TEST_EXISTING_TOKEN="$other" run_installer "$token" stale && {
    echo "FAIL: $script replaced a different in-cluster token" >&2
    exit 1
  }
  grep -q "refusing to replace" "$tmp/stale.err" || {
    echo "FAIL: $script: stale-token refusal did not say why" >&2
    exit 1
  }
  if grep -qF 'Secret' "$kind_trace" || grep -qF -- "$other" "$tmp/stale.err" || grep -qF -- "$token" "$tmp/stale.err"; then
    echo "FAIL: $script: stale-token run wrote the Secret or printed a token" >&2
    exit 1
  fi
  echo "ok: $script: a different in-cluster token is kept, not replaced"

  TEST_EXISTING_TOKEN="$token" run_installer "$token" same
  [ "$(paste -sd, "$kind_trace")" = 'Namespace,Secret' ] || {
    echo "FAIL: $script did not re-apply an unchanged token" >&2
    exit 1
  }
  echo "ok: $script: an unchanged in-cluster token is re-applied"
}

test_installer onbex-dns01-token-secret.sh BEX_CLOUDFLARE_DNS_TOKEN traefik cloudflare-dns-token \
  BEX_ACME_DELEGATION_DNS_TOKEN
test_installer onbex-run-dns01-token-secret.sh BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN traefik cloudflare-sandbox-dns-token \
  BEX_CLOUDFLARE_DNS_TOKEN
test_installer acme-delegation-token-secret.sh BEX_ACME_DELEGATION_DNS_TOKEN cert-manager acme-delegation-dns-token \
  BEX_CLOUDFLARE_DNS_TOKEN

echo "PASS: DNS-01 token installation is fail-closed and stdin-only"
