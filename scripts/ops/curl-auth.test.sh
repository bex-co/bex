#!/usr/bin/env bash
# shellcheck disable=SC2034 # the helpers read their variables by name
# Self-test for scripts/ops/lib/curl-auth.sh (w3/m472). Each helper hands its
# secret to curl on stdin, never in curl's argv, and refuses a value it cannot
# pass unchanged before curl runs. With the real curl, the token request's body
# is byte for byte the form body the verify scripts used to put on curl's
# command line (`-d "grant_type=...&client_secret=$X"`).
set -euo pipefail
cd "$(dirname "$0")/../.."
# shellcheck source=scripts/ops/lib/curl-auth.sh
source scripts/ops/lib/curl-auth.sh

work="$(mktemp -d)"
server_pid=""
trap '[ -z "$server_pid" ] || kill "$server_pid" 2>/dev/null || true; rm -rf -- "$work"' EXIT
fails=0
ok() { echo "    ok: $1"; }
bad() {
  echo "FAIL: $1" >&2
  fails=$((fails + 1))
}

# The stub curl: its arguments to one file, its stdin to another, and a token
# response on stdout.
curl() {
  printf '%s\n' "$@" > "$work/argv"
  cat > "$work/stdin"
  printf '{"access_token":"minted"}\n'
}
reset() { rm -f "$work/argv" "$work/stdin" "$work/err"; }
argv() { paste -sd' ' "$work/argv"; }

CLIENT_FIXTURE="client-fixture-$$-not-a-credential"
BEARER_FIXTURE="bearer-fixture-$$-not-a-credential"
url=https://hydra.example.invalid/oauth2/token

echo "curl-auth.sh"

# --- bex_hydra_token_request -------------------------------------------------
reset
out="$(bex_hydra_token_request CLIENT_FIXTURE bex-bootstrap "$url" -f)" || bad "the token request failed"
[ "$out" = '{"access_token":"minted"}' ] && ok "the token request prints the response body" \
  || bad "the token request printed: $out"
[ "$(cat "$work/stdin")" = "grant_type=client_credentials&client_id=bex-bootstrap&client_secret=$CLIENT_FIXTURE" ] \
  && ok "the client-credentials body reaches curl on stdin" || bad "curl's stdin was: $(cat "$work/stdin")"
if grep -qF -- "$CLIENT_FIXTURE" "$work/argv"; then
  bad "the client secret is in curl's argv"
else
  ok "the client secret is not in curl's argv"
fi
[ "$(argv)" = "-sS -X POST -d @- -f $url" ] && ok "curl reads the body from stdin; extra arguments pass through" \
  || bad "curl's argv was: $(argv)"

# refuse <description> <helper call...>: the call fails, says why on stderr,
# and never runs curl.
refuse() {
  local description="$1" rc=0
  shift
  reset
  "$@" > /dev/null 2> "$work/err" || rc=$?
  if [ "$rc" = 0 ]; then
    bad "$description: not refused"
  elif [ -e "$work/argv" ]; then
    bad "$description: refused after running curl"
  elif [ ! -s "$work/err" ]; then
    bad "$description: refused without saying why"
  else
    ok "$description"
  fi
}

CLIENT_EMPTY=""
unset CLIENT_UNSET
refuse "an empty client secret is refused" bex_hydra_token_request CLIENT_EMPTY bex-bootstrap "$url"
grep -qF "CLIENT_EMPTY is empty" "$work/err" || bad "the refusal does not name the empty variable"
refuse "an unset client secret is refused" bex_hydra_token_request CLIENT_UNSET bex-bootstrap "$url"
CLIENT_BAD='a"b'
refuse "a client secret with a quote is refused" bex_hydra_token_request CLIENT_BAD bex-bootstrap "$url"
CLIENT_BAD='a\b'
refuse "a client secret with a backslash is refused" bex_hydra_token_request CLIENT_BAD bex-bootstrap "$url"
CLIENT_BAD=$'a\nb'
refuse "a client secret with a line feed is refused" bex_hydra_token_request CLIENT_BAD bex-bootstrap "$url"
CLIENT_BAD=$'a\rb'
refuse "a client secret with a carriage return is refused" bex_hydra_token_request CLIENT_BAD bex-bootstrap "$url"
refuse "a call without a token URL is refused" bex_hydra_token_request CLIENT_FIXTURE bex-bootstrap

# --- bex_curl_bearer ---------------------------------------------------------
reset
bex_curl_bearer BEARER_FIXTURE -sf https://api.example.invalid/v1 > /dev/null || bad "the bearer call failed"
[ "$(cat "$work/stdin")" = "header = \"Authorization: Bearer $BEARER_FIXTURE\"" ] \
  && ok "the bearer reaches curl as a config header on stdin" || bad "curl's stdin was: $(cat "$work/stdin")"
if grep -qF -- "$BEARER_FIXTURE" "$work/argv"; then
  bad "the bearer is in curl's argv"
else
  ok "the bearer is not in curl's argv"
fi
[ "$(argv)" = "--config - -sf https://api.example.invalid/v1" ] && ok "curl reads its config from stdin" \
  || bad "curl's argv was: $(argv)"
BEARER_EMPTY=""
refuse "an empty bearer is refused" bex_curl_bearer BEARER_EMPTY -sf https://api.example.invalid/v1
BEARER_BAD='a"b'
refuse "a bearer with a quote is refused" bex_curl_bearer BEARER_BAD -sf https://api.example.invalid/v1

# --- bex_curl_bao ------------------------------------------------------------
reset
bex_curl_bao BEARER_FIXTURE -sf https://bao.example.invalid/v1 > /dev/null || bad "the OpenBao call failed"
[ "$(cat "$work/stdin")" = "header = \"X-Vault-Token: $BEARER_FIXTURE\"" ] \
  && ok "the OpenBao token reaches curl as a config header on stdin" || bad "curl's stdin was: $(cat "$work/stdin")"
[ "$(argv)" = "--config - -sf https://bao.example.invalid/v1" ] && ok "the OpenBao token is not in curl's argv" \
  || bad "curl's argv was: $(argv)"
refuse "an empty OpenBao token is refused" bex_curl_bao BEARER_EMPTY -sf https://bao.example.invalid/v1
refuse "an OpenBao call whose body reads stdin is refused" bex_curl_bao BEARER_FIXTURE -d @- https://bao.example.invalid/v1

# stdin carries the secret, so a body or upload read from stdin would be lost
# (w22/146): every way to ask curl for stdin is refused, in both helpers.
refuse "a bearer call whose body reads stdin is refused" \
  bex_curl_bearer BEARER_FIXTURE -X POST --data-binary @- https://api.example.invalid/v1
grep -qF -- "'@-' reads stdin" "$work/err" || bad "the refusal does not name the stdin argument"
refuse "a joined -d@- body is refused" bex_curl_bearer BEARER_FIXTURE -d@- https://api.example.invalid/v1
refuse "a form field read from stdin is refused" bex_curl_bearer BEARER_FIXTURE -F 'file=@-' https://api.example.invalid/v1
refuse "an upload from stdin is refused" bex_curl_bearer BEARER_FIXTURE -T - https://api.example.invalid/v1
refuse "a second config from stdin is refused" bex_curl_bearer BEARER_FIXTURE -K - https://api.example.invalid/v1
refuse "a token request reading stdin is refused" bex_hydra_token_request CLIENT_FIXTURE bex-bootstrap "$url" --data-urlencode 'scope@-'
reset
bex_curl_bearer BEARER_FIXTURE -sf -o - -d '{"a":1}' https://api.example.invalid/v1 > /dev/null \
  && [ "$(argv)" = "--config - -sf -o - -d {\"a\":1} https://api.example.invalid/v1" ] \
  && ok "an inline body and output to stdout still pass through" || bad "an inline body was refused or changed: $(argv)"

# --- the real curl: the bytes on the wire ------------------------------------
# A one-shot local server records the request body and Content-Type. curl's
# `-d @-` strips the here-string's trailing newline, so the body is exactly
# the string `-d "<body>"` sent from the command line, with the same
# application/x-www-form-urlencoded type.
unset -f curl
python3 -I -c '
import http.server, sys

class Handler(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers["Content-Length"]))
        with open(sys.argv[1], "wb") as f:
            f.write(body)
        with open(sys.argv[2], "w") as f:
            f.write(self.headers.get("Content-Type", ""))
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"{\"access_token\":\"minted\"}")

    def log_message(self, *args):
        pass

server = http.server.HTTPServer(("127.0.0.1", 0), Handler)
server.timeout = 30
print(server.server_port, flush=True)
server.handle_request()
' "$work/body" "$work/type" > "$work/port" &
server_pid=$!
for _ in $(seq 1 100); do
  [ -s "$work/port" ] && break
  sleep 0.1
done
port="$(cat "$work/port")"
if [ -z "$port" ]; then
  bad "the local token endpoint did not start"
else
  out="$(bex_hydra_token_request CLIENT_FIXTURE bex-bootstrap "http://127.0.0.1:$port/oauth2/token" -f --noproxy '*')" \
    || bad "the token request to the local endpoint failed"
  wait "$server_pid" || true
  server_pid=""
  printf '%s' "grant_type=client_credentials&client_id=bex-bootstrap&client_secret=$CLIENT_FIXTURE" > "$work/want"
  if cmp -s "$work/want" "$work/body"; then
    ok "the body on the wire is byte for byte the old command-line form"
  else
    bad "the body on the wire was: $(od -c "$work/body" | head -5)"
  fi
  [ "$(cat "$work/type")" = "application/x-www-form-urlencoded" ] && ok "the body is sent form-encoded, as -d sends it" \
    || bad "the Content-Type was: $(cat "$work/type")"
  [ "$out" = '{"access_token":"minted"}' ] && ok "the response body comes back unchanged" || bad "the response was: $out"
fi

if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed" >&2
  exit 1
fi
echo "PASS: curl-auth.sh keeps bearers and client secrets off curl's argv, and the token request body is unchanged on the wire"
