#!/usr/bin/env bash
# Self-test for onbex-default-tls-verify.sh, offline: s_client and curl are
# stubbed on PATH, every other openssl call runs the real one, and each leaf is
# self-signed here. The stub behaves as LibreSSL 3.3.6, macOS's /usr/bin/openssl:
#   * s_client given a device as stdin (</dev/null) prints "poll error" and
#     exits 1 after a good handshake, as macOS's poll() answers it POLLNVAL;
#   * its -verify_return_error aborts an untrusted chain only beside -verify;
#   * its x509 has no -checkhost and no -ext (OpenSSL 3.0's -checkhost exits 0
#     on a mismatch, so it checked nothing on the Ubuntu runners either).
# A good leaf passes in each zone, and each bad one fails in its own class of
# scripts/edge-probe.sh, the class the tracking issue's remedy follows.
set -euo pipefail
# shellcheck source=../edge-probe.sh
. "$(dirname "$0")/../edge-probe.sh"
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
real_openssl=$(command -v openssl)
mkdir -p "$work/bin"
# s_client prints $LEAF as the chain it was served; $UNTRUSTED makes that
# chain fail verification.
cat >"$work/bin/openssl" <<STUB
#!/usr/bin/env bash
case "\$1" in
  s_client)
    [ -c /dev/stdin ] && { echo "poll error" >&2; exit 1; }
    cat "\$LEAF"
    if [ -n "\${UNTRUSTED:-}" ]; then
      echo "verify error:num=18:self signed certificate" >&2
      case " \$* " in *" -verify "*) exit 1 ;; esac
    fi
    echo DONE >&2
    exit 0 ;;
  x509)
    case " \$* " in *" -checkhost "* | *" -ext "*) echo "unknown option" >&2; exit 1 ;; esac ;;
esac
exec "$real_openssl" "\$@"
STUB
cat >"$work/bin/curl" <<'STUB'
#!/usr/bin/env bash
printf %s "${HTTP_STATUS:-404}"
STUB
chmod +x "$work/bin/openssl" "$work/bin/curl"

leaf() { # leaf <name> <subjectAltName> <days>
  printf '[req]\ndistinguished_name=dn\n[dn]\n[ext]\nsubjectAltName=%s\n' "$2" >"$work/$1.cnf"
  "$real_openssl" req -x509 -newkey rsa:2048 -nodes -subj "/CN=$1" -days "$3" \
    -config "$work/$1.cnf" -extensions ext -keyout "$work/$1.key" -out "$work/$1.pem" 2>"$work/$1.err" || {
    echo "could not make the $1 leaf: $(cat "$work/$1.err")" >&2
    exit 1
  }
}
leaf co 'DNS:*.onbex.co' 30
leaf run 'DNS:*.onbex.run' 30
leaf other 'DNS:other.example.com' 30
leaf exact 'DNS:notfound.onbex.co' 30
leaf short 'DNS:*.onbex.co' 5

fails=0
expect() { # expect <host> <leaf> <"ok" or a class prefix> [VAR=VALUE ...]
  local host="$1" leaf="$2" want="$3" got
  shift 3
  if env PATH="$work/bin:$PATH" LEAF="$work/$leaf.pem" "$@" \
    bash scripts/ops/onbex-default-tls-verify.sh "$host" >"$work/out" 2>&1; then
    got=ok
  else
    got="$(classify_edge_failure tls "$work/out")"
  fi
  case "$got" in
    "$want"*) ;;
    *) echo "FAIL [$host, $leaf leaf $*] got '$got', want '$want': $(cat "$work/out")" >&2; fails=$((fails + 1)) ;;
  esac
}
expect notfound.onbex.co co ok
expect notfound.onbex.run run ok
expect notfound.onbex.co co "TLS handshake failed" UNTRUSTED=1
expect notfound.onbex.co other "certificate does not cover the host"
expect notfound.onbex.run co "certificate does not cover the host"
expect notfound.onbex.co exact "certificate lacks the exact wildcard SAN"
expect notfound.onbex.co short "certificate expires inside"
expect notfound.onbex.co co "unexpected HTTP status" HTTP_STATUS=200

if [ "$fails" -ne 0 ]; then
  echo "onbex-default-tls-verify.test: $fails failure(s)" >&2
  exit 1
fi
echo "onbex-default-tls-verify.test: ok"
