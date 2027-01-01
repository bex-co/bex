#!/usr/bin/env bash
# Self-test for scripts/auth-verify.sh with stub kubectl and curl, no cluster:
# it sends nothing to a cluster that is not local unless told to, passes no
# secret as an argument, and deletes the identity and the client it made
# whether it passed, failed or was terminated.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
ok() { echo "ok: $1"; }
bad() { echo "FAIL: $1" >&2; fails=$((fails + 1)); }
# check DESCRIPTION COMMAND...: the command succeeds.
check() {
  local description="$1"
  shift
  if "$@"; then ok "$description"; else bad "$description"; sed 's/^/    /' "$state/out" >&2; fi
}

mkdir -p "$tmp/bin"
# Each stub logs its arguments to $STATE/<name>, one call a line.
# kubectl answers the apiserver lookup with $SERVER, holds a forward open, and
# fails or terminates the script at the restart when $BREAK says so.
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
echo "$*" >>"$STATE/kubectl"
case " $* " in
  *" config view "*) printf '%s' "$SERVER" ;;
  *" port-forward "*) echo "Forwarding from 127.0.0.1:40001 -> 80"; exec sleep 60 ;;
  *" rollout restart "*)
    [ "$BREAK" != restart ] || exit 1
    [ "$BREAK" != terminate ] || kill -TERM "$PPID"
    ;;
esac
STUB
# curl stands in for Kratos and Hydra, whose objects are files in $STATE. A body
# sent on stdin is logged to $STATE/stdin.
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
echo "$*" >>"$STATE/curl"
method=GET body="" url="" status=""
while [ $# -gt 0 ]; do
  case "$1" in
    -X) method="$2"; shift ;;
    -w) status=yes; shift ;;
    -d) body="$2"; shift ;;
    http://*) url="$1" ;;
  esac
  shift
done
if [ "$body" = @- ]; then body="$(cat)"; echo "$body" >>"$STATE/stdin"; fi
field() { sed -n "s/.*[&]\{0,1\}$1=\([^&]*\).*/\1/p" <<<"$body"; }
case "$method ${url#http://*/}" in
  "POST admin/identities") touch "$STATE/identity"; echo '{"id":"id-1"}' ;;
  "GET admin/identities/id-1") [ -e "$STATE/identity" ] || exit 22 ;;
  "POST admin/clients") jq -j .client_secret <<<"$body" >"$STATE/client"; [ "$BREAK" != client ] || exit 22 ;;
  "POST oauth2/token")
    if [ "$(field client_secret)" = "$(cat "$STATE/client")" ]; then echo '{"access_token":"ory_at_live"}'; else echo '{"error":"invalid_client"}'; fi ;;
  "POST admin/oauth2/introspect")
    [ "$BREAK" != introspect ] || exit 22
    if [ "$(field token)" = ory_at_live ]; then echo '{"active":true}'; else echo '{"active":false}'; fi ;;
  "DELETE admin/identities/id-1") rm -f "$STATE/identity"; [ -z "$status" ] || printf 204 ;;
  "DELETE admin/clients/bex-auth-verify")
    if [ "$BREAK" = delete ] && [ -e "$STATE/client" ]; then printf 500; exit 0; fi
    if [ -e "$STATE/client" ]; then rm "$STATE/client"; code=204; else code=404; fi
    [ -z "$status" ] || printf '%s' "$code" ;;
esac
STUB
# The two `yq '<path>' -` forms the script uses, whichever yq this host has.
printf '#!/usr/bin/env bash\nexec jq -r "$1"\n' >"$tmp/bin/yq"
chmod +x "$tmp/bin/"*

LOCAL=https://127.0.0.1:6443
REMOTE=https://203.0.113.10:6443
# run SERVER [BREAK] [VAR=value...]: one run of the script in a state of its own.
# Sets rc; the output is in $state/out.
run() {
  local server="$1" break="${2:-}"
  shift $(($# < 2 ? $# : 2))
  state="$(mktemp -d "$tmp/state-XXXXXX")"
  touch "$state/kubectl" "$state/curl" "$state/stdin"
  rc=0
  env -u BEX_AUTH_VERIFY_ALLOW_REMOTE PATH="$tmp/bin:$PATH" STATE="$state" SERVER="$server" BREAK="$break" "$@" \
    bash "$here/auth-verify.sh" >"$state/out" 2>&1 || rc=$?
}
passed() { [ "$rc" = 0 ] && grep -q '^PASS:' "$state/out"; }
failed() { [ "$rc" != 0 ] && ! grep -q '^PASS:' "$state/out"; }
made_both() { grep -q 'POST .*/admin/identities' "$state/curl" && grep -q 'POST .*/admin/clients' "$state/curl"; }
nothing_left() { made_both && [ ! -e "$state/identity" ] && [ ! -e "$state/client" ]; }
# No request: nothing but the kubeconfig lookup, which reads a file.
no_request() { [ ! -s "$state/curl" ] && ! grep -qv '^config view ' "$state/kubectl"; }
# The client secret and the access token were sent on stdin, and only there.
no_secret_in_arguments() {
  local secret
  secret="$(jq -rR 'fromjson? | .client_secret // empty' "$state/stdin")"
  [[ "$secret" =~ ^[0-9a-f]{64}$ ]] && grep -q 'token=ory_at_live' "$state/stdin" \
    && ! grep -qF -e "$secret" -e ory_at_live -e definitely-not-the-secret "$state/curl" "$state/kubectl"
}

run "$LOCAL"
check "a local cluster passes" passed
check "no secret is an argument of curl or kubectl" no_secret_in_arguments
check "a pass leaves no identity and no client" nothing_left

for break in client introspect restart terminate; do
  run "$LOCAL" "$break"
  check "a run that stops at '$break' fails" failed
  check "a run that stops at '$break' leaves no identity and no client" nothing_left
done

run "$LOCAL" delete
check "a client that cannot be deleted fails the run" failed
check "and the run names it" grep -q 'could not delete /admin/clients/bex-auth-verify' "$state/out"

for server in "$REMOTE" https://127.0.0.1.example.com:6443 ""; do
  run "$server"
  check "the cluster '$server' is refused" failed
  check "the cluster '$server' gets no request" no_request
  check "the refusal of '$server' names the variable" grep -q BEX_AUTH_VERIFY_ALLOW_REMOTE= "$state/out"
done
run "$REMOTE" "" BEX_AUTH_VERIFY_ALLOW_REMOTE=1
check "any other value of the variable is refused" no_request
run "$REMOTE" "" BEX_AUTH_VERIFY_ALLOW_REMOTE=I-understand-this-restarts-kratos-and-hydra
check "the variable allows a cluster that is not local" passed

[ "$fails" -eq 0 ] && echo "PASS: auth-verify.sh" || { echo "FAIL: $fails case(s)" >&2; exit 1; }
