#!/usr/bin/env bash
set -euo pipefail

# Hermetic test of control-plane-db-role.sh. kubectl is a stub that keeps the SQL
# and the Secret it is given: no cluster and no database.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="$root/scripts/ops/control-plane-db-role.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# CONNECTS is the Secret the program's Deployment connects with and HAS_ROLE the
# role the database holds; GRANTS_ONLY runs may reach nothing but the database.
cat >"$tmp/bin/kubectl" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$BEX_TEST_DIR/calls"
case "$*" in
  *" get pod "*) printf 'bex-db-1' ;;
  *" exec -i bex-db-1 -- psql "*)
    cat >"$BEX_TEST_DIR/sql"
    [ -z "${DB_DOWN:-}" ] || { echo "the database is away" >&2; exit 1; }
    if grep -q "FROM pg_roles WHERE rolname = '${HAS_ROLE:-}';" "$BEX_TEST_DIR/sql"; then echo provisioned; fi
    ;;
  *) [ "${GRANTS_ONLY:-0}" != 1 ] || { echo "unexpected kubectl call in grants-only mode: $*" >&2; exit 97; } ;;
esac
case "$*" in
  *" get secret bex-db-app "*) printf 'postgresql://bex:owner-pw@bex-db-rw.bex-system:5432/bex' | base64 ;;
  "apply -f -") cat >"$BEX_TEST_DIR/secret" ;;
  *" get deployment "*) printf '%s' "bex-openfga ${CONNECTS:-bex-db-app}" ;;
esac
SH
chmod +x "$tmp/bin/kubectl"

run() {
  : >"$tmp/calls"
  rm -f "$tmp/sql" "$tmp/secret"
  env PATH="$tmp/bin:$PATH" BEX_TEST_DIR="$tmp" "${@:2}" bash "$script" "$1" >"$tmp/output" 2>&1 || {
    cat "$tmp/output" >&2
    fail "$*"
  }
}

programs='ssh-gateway bex_ssh_gateway bex-db-ssh-gateway bex-ssh-gateway agent_session_turns
s3gw bex_s3gw bex-db-s3gw bex-s3gw object_storage_download_meter
log-forwarder bex_log_forwarder bex-db-log-forwarder bex-log-forwarder log_stream_settings'

while read -r program role secret deployment table; do
  # A routine deploy (w5/m72): the exact grants, and no credential, Secret or
  # Deployment touched.
  run "$program" GRANTS_ONLY=1 HAS_ROLE="$role"
  grep -q "^REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM $role;" "$tmp/sql" || fail "$program: old grants are not taken back"
  grep -q "^GRANT SELECT ON $table TO $role;" "$tmp/sql" || fail "$program: its own grants are not applied"
  if grep -Eq "ALTER ROLE|CREATE ROLE|PASSWORD|__ROLE__" "$tmp/sql"; then fail "$program: grants-only SQL changes a credential or was not filled in"; fi
  grep -q "credential unchanged" "$tmp/output" || fail "$program: grants-only does not say that the credential is unchanged"

  # The first run: the role and its Secret, and no restart of a Deployment that
  # still connects with bex-db-app.
  run "$program"
  grep -q "CREATE ROLE $role LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT" "$tmp/sql" || fail "$program: the role is not created without privileges of its own"
  grep -q "^GRANT SELECT ON $table TO $role;" "$tmp/sql" || fail "$program: a new role gets no grants"
  grep -qx "  name: $secret" "$tmp/secret" || fail "$program: its Secret is not $secret"
  uri="$(sed -n 's/^  uri: //p' "$tmp/secret" | base64 --decode)"
  password="$(sed -nE "s#^postgresql://$role:([A-Za-z0-9]{20,})@bex-db-rw\.bex-system:5432/bex\$#\1#p" <<<"$uri")"
  [ -n "$password" ] || fail "$program: the Secret is not bex-db-app's address under the role's own login"
  grep -qF "$password" "$tmp/sql" || fail "$program: the role's password is not the Secret's"
  if grep -qF "$password" "$tmp/output" "$tmp/calls"; then fail "$program: the password is printed or in a command line"; fi
  if grep -q "rollout" "$tmp/calls"; then fail "$program: a Deployment that does not use the Secret is restarted"; fi

  # A second run rotates the password, and restarts the Deployment that uses it.
  run "$program" CONNECTS="$secret"
  if sed -n 's/^  uri: //p' "$tmp/secret" | base64 --decode | grep -qF "$password"; then fail "$program: a second run keeps the password"; fi
  grep -q "rollout restart deployment/$deployment\$" "$tmp/calls" || fail "$program: the Deployment keeps the old password"
  run "$program" CONNECTS="$secret" SKIP_ROLLOUT=1
  if grep -q "rollout" "$tmp/calls"; then fail "$program: SKIP_ROLLOUT=1 restarts"; fi
done <<<"$programs"

# An install that runs a program on bex-db-app has no role to reconcile, which is
# no failed deploy; a database that does not answer is one.
run s3gw GRANTS_ONLY=1
grep -q "nothing to reconcile" "$tmp/output" || fail "an install without the role is not told so"
if grep -q "GRANT" "$tmp/sql"; then fail "grants are applied to a role that does not exist"; fi
if PATH="$tmp/bin:$PATH" BEX_TEST_DIR="$tmp" DB_DOWN=1 GRANTS_ONLY=1 bash "$script" s3gw >"$tmp/output" 2>&1; then fail "an unreachable database passes as an install without the role"; fi

if GRANTS_ONLY=1 BEX_DB_ROLE='bad;role' bash "$script" s3gw >"$tmp/bad.out" 2>&1; then fail "invalid role name was accepted"; fi
grep -q "invalid PostgreSQL role name" "$tmp/bad.out" || fail "an invalid role name is not named"
for bad in "" "bex-api"; do
  if bash "$script" $bad >"$tmp/bad.out" 2>&1; then fail "program '$bad' was accepted"; fi
  grep -q "usage: .*ssh-gateway|s3gw|log-forwarder" "$tmp/bad.out" || fail "program '$bad': no usage"
done

echo "PASS: control-plane-db-role.sh"
