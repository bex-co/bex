#!/usr/bin/env bash
# Tests for read_secret_key (scripts/ops/lib/secret-install.sh) and for the
# scripts that keep a value the cluster holds and mint one it does not:
# sandbox-exec-secret.sh, shell-ticket-secret.sh and obs-secrets.sh. Only a
# Secret that is not there is minted; a read that fails stops the script before
# it writes. auth-secrets.sh's own cases are in kratos-oidc-fragment.test.sh,
# registry-secrets.sh's in mock-cluster.test.sh. No cluster: kubectl is a stub
# on PATH that keeps each Secret's manifest in $STATE.
#
#   bash scripts/ops/secret-install.test.sh
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
export STATE="$tmp/state" WRITES="$tmp/writes" FAIL_READ=""
mkdir "$tmp/bin"
# FAIL_READ names a Secret whose read the API server does not answer. As
# kubectl does, a key with a dot that is not escaped reads as nothing.
cat >"$tmp/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
case "$*" in
  "-n "*" get secret ${FAIL_READ:-none} "*) echo "Unable to connect to the server: net/http: TLS handshake timeout" >&2; exit 7 ;;
  "-n "*" get secret "*" --ignore-not-found -o jsonpath={.data['"*"']}")
    key="${8#"jsonpath={.data['"}" key="${key%"']}"}"
    [[ ! "$key" =~ (^|[^\\])\. ]] || exit 0
    key="${key//\\./.}"
    [ ! -f "$STATE/$2.$5" ] || awk -v k="$key:" '$1 == k { printf "%s", $2 }' "$STATE/$2.$5" ;;
  "-n "*" get secret "*" -o json") cat "$STATE/$2.$5" 2>/dev/null ;;
  "create namespace "*" --dry-run=client -o yaml") printf 'kind: Namespace\nmetadata:\n  name: %s\n  namespace: none\n' "$3" ;;
  "apply -f -")
    manifest="$(cat)"
    field() { awk -v k="$1:" '$1 == k { print $2; exit }' <<<"$manifest"; }
    printf '%s\n' "$manifest" >"$STATE/$(field namespace).$(field name)"
    echo "$(field kind) $(field name)" >>"$WRITES" ;;
  "-n "*" get deployment/"*) exit 1 ;; # not deployed yet: nothing to restart
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_STUB
chmod +x "$tmp/bin/kubectl"
export PATH="$tmp/bin:$PATH"

FAILURES=0
check() { # DESCRIPTION COMMAND...
  local what="$1"
  shift
  if "$@"; then echo "ok   $what"; else
    echo "FAIL $what"
    FAILURES=$((FAILURES + 1))
  fi
}
reset() { rm -rf -- "$STATE" && mkdir "$STATE" && : >"$WRITES"; }

# shellcheck source=lib/secret-install.sh
. scripts/ops/lib/secret-install.sh
read_rc() { # SECRET KEY: sets $got, $err and $rc
  got="$(read_secret_key ns "$1" "$2" 2>"$tmp/err")"
  rc=$?
  err="$(cat "$tmp/err")"
}
echo "read_secret_key:"
reset
apply_secret ns held Opaque plain value-1 config.yaml 'a: "b c"'
read_rc held plain
check "prints a key's decoded value" test "$rc:$got" = "0:value-1"
read_rc held config.yaml
check "reads a key with a dot in its name" test "$rc:$got" = '0:a: "b c"'
read_rc held other
check "a key the Secret lacks is empty, not an error" test "$rc:$got:$err" = "0::"
read_rc absent plain
check "so is a Secret that does not exist" test "$rc:$got:$err" = "0::"
FAIL_READ=held read_rc held plain
check "a failed read returns kubectl's status and prints no value" test "$rc:$got" = "7:"
check "and shows kubectl's error" grep -q "TLS handshake timeout" <<<"$err"

run() { # ENV=VALUE...: $SCRIPT; sets $rc, and $out to all it printed
  : >"$WRITES"
  out="$(env -u BEX_SANDBOX_EXEC_SECRET -u BEX_SHELL_TICKET_SECRET -u BEX_OPS_ROLE_TOKEN -u GRAFANA_ADMIN_PASSWORD \
    -u ROTATE -u DRY_RUN BEX_OBS_ENV_FILE="$tmp/no-env-file" BEX_OPS_WORKSPACE=tea-example \
    BEX_OBS_OAUTH_CLIENT_SECRET=stub-client-secret "$@" bash "$SCRIPT" 2>&1)"
  rc=$?
}
# keeps_what_it_cannot_read SCRIPT NAMESPACE SECRET KEY: SCRIPT mints KEY once,
# and a failed read of it changes nothing.
keeps_what_it_cannot_read() {
  local SCRIPT="$1" first
  echo "$1, $2/$3 $4:"
  reset
  run
  first="$(read_secret_key "$2" "$3" "$4")"
  check "a first install mints it" test "$rc" = 0
  check "  as 32 random bytes in hex" grep -Eqx '[0-9a-f]{64}' <<<"$first"
  check "  and prints no value" bash -c '[[ "$1" != *"$2"* ]]' _ "$out" "$first"
  run
  check "the next run keeps it" test "$rc:$(read_secret_key "$2" "$3" "$4")" = "0:$first"
  run FAIL_READ="$3"
  check "a run that cannot read it fails" test "$rc" != 0
  check "  shows kubectl's error" grep -q "TLS handshake timeout" <<<"$out"
  check "  and writes nothing" test ! -s "$WRITES"
  run
  check "the run after that succeeds and keeps it" test "$rc:$(read_secret_key "$2" "$3" "$4")" = "0:$first"
  run ROTATE=1
  check "ROTATE=1 replaces it" test "$rc" = 0 -a "$(read_secret_key "$2" "$3" "$4")" != "$first"
}
keeps_what_it_cannot_read scripts/sandbox-exec-secret.sh bex-system bex-sandbox-exec secret
keeps_what_it_cannot_read scripts/shell-ticket-secret.sh bex-system bex-shell-ticket secret
keeps_what_it_cannot_read scripts/obs-secrets.sh bex-system bex-ops BEX_OPS_ROLE_TOKEN
keeps_what_it_cannot_read scripts/obs-secrets.sh monitoring grafana-admin admin-password

[ "$FAILURES" -eq 0 ] || { echo "$FAILURES failure(s)"; exit 1; }
echo "all secret-install tests passed"
