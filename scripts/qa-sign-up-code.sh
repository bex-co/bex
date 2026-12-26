#!/usr/bin/env bash
# What a walk of production's sign-up needs from the databases, for QA sign-up
# addresses only (.claude/skills/qa-find-bugs-sign-up/SKILL.md).
#
#   bash scripts/qa-sign-up-code.sh ADDRESS     print the newest code emailed to it
#   bash scripts/qa-sign-up-code.sh --accounts  list the QA accounts and workspaces
#                                               that exist, or "none"
#
# ADDRESS is qa-signup-<yyyymmdd>-<8 hex>@bex.co. Any other is refused before a
# database is asked, so this never prints another person's code. Kratos's admin
# API redacts message bodies, so the code is read from kratos-db: on a replica,
# in read-only transactions, and only the code leaves the database.
#
# The code goes to stdout and the email's state to stderr. It is a sign-up or a
# recovery code of the last hour, after which Kratos refuses it.
#
# Exit: 0  the email was sent, and its subject and text show the same code
#       2  refused address, or wrong usage
#       3  no email within QA_SIGN_UP_CODE_WAIT seconds (60)
#       4  no access to the cluster or its databases
#       5  the email has a problem, named on stderr: it was not sent in that
#          time, or does not show its code. The code is printed when it has one.
#
# KUBECONFIG names the app cluster's kubeconfig. Unset, one is fetched and
# deleted again (scripts/ops/fetch-app-kubeconfig.sh).
set -euo pipefail
export LC_ALL=C # [a-f] is six letters
cd "$(dirname "$0")/.."

NAME='qa-signup-[0-9]{8}-[0-9a-f]{8}'
WAIT="${QA_SIGN_UP_CODE_WAIT:-60}"

address="${1:-}"
form="^$NAME@bex\\.co\$"
if [ $# -ne 1 ] || { [ "$address" != --accounts ] && ! [[ "$address" =~ $form ]]; }; then
  echo "error: takes --accounts or one address of the form qa-signup-<yyyymmdd>-<8 hex>@bex.co" >&2
  exit 2
fi

no_access() {
  echo "error: $1" >&2
  exit 4
}

. scripts/lib/toolchains-path.sh
toolchains_path kubectl
command -v kubectl >/dev/null || no_access "kubectl is not installed"
if [ -z "${KUBECONFIG:-}" ]; then
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  export KUBECONFIG="$tmp/kubeconfig"
  bash scripts/ops/fetch-app-kubeconfig.sh "$KUBECONFIG" >"$tmp/log" 2>&1 ||
    no_access "no kubeconfig: $(tail -n 1 "$tmp/log")"
fi

# query NAMESPACE CLUSTER DATABASE: runs the SQL on stdin on a replica.
query() {
  local replica
  replica="$(kubectl -n "$1" get pods -l "cnpg.io/cluster=$2,cnpg.io/instanceRole=replica" \
    -o jsonpath='{.items[0].metadata.name}')" || return
  kubectl -n "$1" exec -i "$replica" -c postgres -- \
    env PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10s' \
    psql -X -qAt -F ' ' -v ON_ERROR_STOP=1 -v address="$address" -v name="$NAME" -d "$3"
}

if [ "$address" = --accounts ]; then
  accounts="$(query auth kratos-db kratos <<'SQL'
SELECT 'account', traits->>'email', 'created', to_char(created_at, 'YYYY-MM-DD"T"HH24:MI"Z"')
FROM identities WHERE traits->>'email' ~ ('^' || :'name' || '@bex\.co$') ORDER BY created_at;
SQL
  )" || no_access "kratos-db did not answer"
  # A new account's workspace is named after its address (signupWorkspaceName).
  workspaces="$(query bex-system bex-db bex <<'SQL'
SELECT 'workspace', id, split_part(display_name, '''', 1), 'created', to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI"Z"')
FROM tenants WHERE display_name ~ ('^' || :'name' || '''s Workspace$') ORDER BY created_at;
SQL
  )" || no_access "bex-db did not answer"
  found="$(printf '%s\n%s\n' "$accounts" "$workspaces" | sed '/^$/d')"
  echo "${found:-none}"
  exit 0
fi

deadline=$((SECONDS + WAIT))
while :; do
  # Kratos keeps the text it sent in body, each attempt to send in dispatches,
  # and its times in UTC.
  row="$(query auth kratos-db kratos <<'SQL'
SELECT coalesce((ARRAY['queued', 'sent', 'processing', 'abandoned'])[status], 'unknown'),
       CASE template_type WHEN 'recovery_code_valid' THEN 'recovery' ELSE 'sign-up' END,
       extract(epoch FROM coalesce(
         (SELECT max(d.created_at) FROM courier_message_dispatches d WHERE d.message_id = m.id AND d.status = 'success'),
         now() AT TIME ZONE 'UTC') - created_at)::int,
       coalesce(substring(body FROM '(?:Sign-up|Recovery) code: ([0-9]{6})\M'), '-'),
       coalesce(substring(subject FROM '^([0-9]{6}) is your bex (?:sign-up|recovery) code$'), '-')
FROM courier_messages m
WHERE recipient = :'address'
  AND template_type IN ('registration_code_valid', 'recovery_code_valid')
  AND created_at > now() AT TIME ZONE 'UTC' - interval '1 hour'
ORDER BY created_at DESC LIMIT 1;
SQL
  )" || no_access "kratos-db did not answer"
  read -r status kind age code subject <<<"$row" || true
  case "${status:-}" in sent | abandoned) break ;; esac
  [ "$SECONDS" -lt "$deadline" ] || break
  sleep 2
done

if [ -z "${status:-}" ]; then
  echo "no sign-up or recovery email for $address within $WAIT s" >&2
  exit 3
fi
problem=""
[ "$status" = sent ] || problem="; it was not sent"
[ "$subject" = "$code" ] || problem="$problem; its subject does not show the text's code"
[ "$code" != - ] || problem="$problem; its text shows no code"
echo "$kind email: $status after $age s$problem" >&2
[ "$code" = - ] || echo "$code"
[ -z "$problem" ] || exit 5
