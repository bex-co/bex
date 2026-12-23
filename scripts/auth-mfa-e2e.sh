#!/usr/bin/env bash
# E2E for second-factor MFA (w4/m11, docs/ADR012-auth.md § MFA) on a throwaway
# Kratos with production's version, methods, login hooks and assurance levels
# (scripts/lib/kratos-e2e.sh): the whole TOTP + recovery-code lifecycle, no
# browser (a WebAuthn ceremony can't be scripted over curl). Everything here is
# Kratos-native self-service; there is no custom auth code to exercise.
#
#   1. A person whose address is verified signs in with a password → aal1.
#      (An unverified one gets no session: scripts/auth-mail-e2e.sh.)
#   2. Enroll TOTP + lookup_secret recovery codes via the settings flow — the
#      just-made session stays privileged, so both enroll at aal1 (Kratos gates
#      privileged submits by session recency, not by an aal2 flow; a *fresh*
#      login below is what the AAL policy forces up to aal2).
#   3. Password-only login yields an aal1 token whose whoami 403s
#      (`highest_available` policy) — the second factor is owed.
#   4. aal2 step-up: a wrong TOTP code is rejected; the right one upgrades the
#      session (whoami → aal2).
#   5. Recovery: a burned lookup_secret code logs in "without the device"; the
#      same code a second time is rejected (single-use).
#
# Usage: scripts/auth-mfa-e2e.sh        # exits 0 on pass
# Requires: docker, curl, python3, yq (mikefarah v4).
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=lib/kratos-e2e.sh
. scripts/lib/kratos-e2e.sh
trap kratos_e2e_stop EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }

# totp SECRET [SKEW]: the RFC 6238 code (SHA1, 30 s, 6 digits: Kratos's
# defaults); SKEW moves the time window by that many steps.
totp() {
  python3 -c '
import base64, hmac, struct, sys, time
secret = sys.argv[1].replace(" ", "").upper().rstrip("=")
key = base64.b32decode(secret + "=" * (-len(secret) % 8))
mac = hmac.digest(key, struct.pack(">Q", int(time.time()) // 30 + int(sys.argv[2])), "sha1")
at = mac[-1] & 15
print("%06d" % ((struct.unpack(">I", mac[at:at + 4])[0] & 0x7FFFFFFF) % 1_000_000))
' "$1" "${2:-0}"
}

echo "==> kratos (in-memory) with production's methods, hooks and assurance levels"
kratos_e2e_start bexmfa-e2e

# kratos METHOD PATH_OR_URL [SESSION_TOKEN] [JSON_BODY] — sets LAST_CODE + LAST_BODY.
kratos() {
  local url="$2"
  case "$url" in /*) url="$KRATOS_PUB$url" ;; esac
  local args=(curl -s -w '\n%{http_code}' -X "$1" "$url")
  [ -n "${3:-}" ] && args+=(-H "X-Session-Token: $3")
  [ -n "${4:-}" ] && args+=(-H 'Content-Type: application/json' -d "$4")
  local out
  out="$("${args[@]}")"
  LAST_CODE="${out##*$'\n'}"
  LAST_BODY="${out%$'\n'*}"
}

jqf() { printf '%s' "$LAST_BODY" | yq "$1" -; } # read a field off LAST_BODY

# Password (first-factor) login; leaves the session response in
# LAST_CODE/LAST_BODY. Call directly, then read the token via jqf.
login_password() {
  kratos GET /self-service/login/api
  kratos POST "$(jqf '.ui.action')" "" \
    "{\"method\":\"password\",\"identifier\":\"$EMAIL\",\"password\":\"$PASSWORD\"}"
}

# --- 1. a verified person signs in --------------------------------------------
EMAIL=mfa-e2e@bex.co
PASSWORD="bex-Mfa-e2e-$RANDOM-Zq9!"
kratos POST "$KRATOS_ADM/admin/identities" "" "{\"schema_id\":\"default\",\"traits\":{\"email\":\"$EMAIL\"},
  \"credentials\":{\"password\":{\"config\":{\"password\":\"$PASSWORD\"}}},
  \"verifiable_addresses\":[{\"value\":\"$EMAIL\",\"verified\":true,\"via\":\"email\",\"status\":\"completed\"}]}"
[ "$LAST_CODE" = "201" ] || fail "creating the identity failed ($LAST_CODE): $LAST_BODY"
login_password
tok="$(jqf '.session_token')"
[ -n "$tok" ] && [ "$tok" != "null" ] || fail "first login returned no session token ($LAST_CODE): $LAST_BODY"
echo "    ok: signed in, aal1 session token issued"

# whoami helper: prints the AAL, or the HTTP code (e.g. "403") when the session
# is below required_aal. Always called in a $(...) so its kratos() call sets
# LAST_* only in the subshell, never clobbering the caller's.
whoami_aal() { # session_token -> aal string | HTTP code
  kratos GET /sessions/whoami "$1"
  [ "$LAST_CODE" = "200" ] || { echo "$LAST_CODE"; return; }
  jqf '.authenticator_assurance_level'
}

[ "$(whoami_aal "$tok")" = "aal1" ] || fail "fresh session should be aal1"

# --- 2a. enroll TOTP via the settings flow ------------------------------------
echo "==> enrolling TOTP"
kratos GET /self-service/settings/api "$tok"
[ "$LAST_CODE" = "200" ] || fail "settings flow (aal1) failed ($LAST_CODE): $LAST_BODY"
set_action="$(jqf '.ui.action')"
secret="$(jqf '.ui.nodes[] | select(.attributes.id == "totp_secret_key") | .attributes.text.text')"
[ -n "$secret" ] && [ "$secret" != "null" ] || fail "settings flow did not expose a TOTP secret"
kratos POST "$set_action" "$tok" "{\"method\":\"totp\",\"totp_code\":\"$(totp "$secret")\"}"
[ "$LAST_CODE" = "200" ] || fail "TOTP enrollment rejected ($LAST_CODE): $LAST_BODY"
[ "$(jqf '.state')" = "success" ] || fail "settings flow did not report success after TOTP confirm: $LAST_BODY"
echo "    ok: TOTP enrolled"

# Define the aal2 step-up helper used by the login-challenge tests below. Opens
# an aal2 login flow bound to the session and submits one second factor; leaves
# the login response in LAST_CODE/LAST_BODY (200 + upgraded token on success).
# Call directly (not in $()) so the caller can read LAST_*.
step_up() { # session_token  method  extra-json (e.g. '"totp_code":"123456"')
  kratos GET "/self-service/login/api?aal=aal2&refresh=false" "$1"
  kratos POST "$(jqf '.ui.action')" "$1" "{\"method\":\"$2\",$3}"
}

# --- 2b. enroll lookup_secret recovery codes (same privileged aal1 session) ---
# The just-registered session is still privileged, so it enrolls a second
# credential without stepping up — Kratos gates privileged submits by session
# recency, not by demanding an aal2 flow to open settings.
echo "==> enrolling recovery codes"
kratos GET /self-service/settings/api "$tok"
[ "$LAST_CODE" = "200" ] || fail "settings flow failed ($LAST_CODE): $LAST_BODY"
kratos POST "$(jqf '.ui.action')" "$tok" '{"method":"lookup_secret","lookup_secret_regenerate":true}'
[ "$LAST_CODE" = "200" ] || fail "recovery-code generation failed ($LAST_CODE): $LAST_BODY"
# Codes come back structured on the lookup_secret_codes node — one per secret.
# (while-read, not mapfile: stay compatible with macOS's stock bash 3.2.)
CODES=()
while IFS= read -r _code; do [ -n "$_code" ] && CODES+=("$_code"); done < <(
  jqf '.ui.nodes[] | select(.attributes.id == "lookup_secret_codes") | .attributes.text.context.secrets[].context.secret'
)
kratos POST "$(jqf '.ui.action')" "$tok" '{"method":"lookup_secret","lookup_secret_confirm":true}'
[ "$LAST_CODE" = "200" ] || fail "recovery-code confirm failed ($LAST_CODE): $LAST_BODY"
[ "${#CODES[@]}" -ge 2 ] || fail "expected >=2 recovery codes, parsed ${#CODES[@]}"
echo "    ok: recovery codes enrolled (${#CODES[@]} codes)"

# --- 3 + 4. password login is aal1; TOTP challenge gates aal2 -----------------
echo "==> login challenge: password → aal2"
login_password
p_tok="$(jqf '.session_token')"
[ -n "$p_tok" ] && [ "$p_tok" != "null" ] || fail "password login returned no token"
[ "$(whoami_aal "$p_tok")" = "403" ] || fail "aal1 session must fail whoami under highest_available"
echo "    ok: password-only login is aal1; whoami 403 (second factor owed)"

# Wrong code rejected.
wrong="$(totp "$secret" -3)" # a code from 90s ago — outside the accept window
[ "$wrong" != "$(totp "$secret")" ] || wrong="000000"
step_up "$p_tok" totp "\"totp_code\":\"$wrong\""
[ "$LAST_CODE" != "200" ] || fail "a wrong TOTP code was accepted"
[ "$(whoami_aal "$p_tok")" = "403" ] || fail "session must stay aal1 after a wrong code"
echo "    ok: wrong TOTP code rejected, session unchanged"

# Right code upgrades to aal2.
step_up "$p_tok" totp "\"totp_code\":\"$(totp "$secret")\""
[ "$LAST_CODE" = "200" ] || fail "a valid TOTP code was rejected ($LAST_CODE): $LAST_BODY"
up_tok="$(jqf '.session_token')"
[ "$(whoami_aal "$up_tok")" = "aal2" ] || fail "valid TOTP code must produce an aal2 session"
echo "    ok: valid TOTP code upgrades the session to aal2"

# --- 5. recovery code logs in without the device; single-use ------------------
echo "==> recovery code: burn once, reject reuse"
login_password
r_tok="$(jqf '.session_token')"
[ "$(whoami_aal "$r_tok")" = "403" ] || fail "recovery-path login should start at aal1/403"
step_up "$r_tok" lookup_secret "\"lookup_secret\":\"${CODES[0]}\""
[ "$LAST_CODE" = "200" ] || fail "a valid recovery code was rejected ($LAST_CODE): $LAST_BODY"
rec_tok="$(jqf '.session_token')"
[ "$(whoami_aal "$rec_tok")" = "aal2" ] || fail "recovery code must produce an aal2 session"
echo "    ok: recovery code unlocks the account (aal2)"

# Reuse of the SAME code must fail (single-use).
login_password
r_tok2="$(jqf '.session_token')"
step_up "$r_tok2" lookup_secret "\"lookup_secret\":\"${CODES[0]}\""
[ "$LAST_CODE" != "200" ] || fail "a used recovery code was accepted a second time"
echo "    ok: used recovery code is rejected on reuse"

echo "PASS: TOTP enroll → aal2 challenge (wrong rejected) → single-use recovery codes verified end-to-end"
