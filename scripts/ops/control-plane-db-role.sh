#!/usr/bin/env bash
set -euo pipefail

# control-plane-db-role.sh PROGRAM — provision (idempotently) the least-privilege
# control-plane Postgres role that PROGRAM connects as, and publish its credential
# to a Kubernetes Secret separate from bex-api's full-privilege bex-db-app.
# PROGRAM is ssh-gateway (w7/m56, docs/ADR035-ssh.md §116), s3gw
# (docs/ADR112-object-storage.md D3) or log-forwarder
# (docs/ADR129-telemetry-streams.md D1). The role's privilege surface is
# single-sourced from lego/backend/internal/dbrole/PROGRAM.sql, the SAME grants
# the tests there apply, so the shipped and tested boundaries cannot drift. The
# generated password is never printed or written to disk.
#
# Two admin-connection modes (pick by env):
#   - BEX_CP_ADMIN_URI set  -> psql connects with that URI directly (local/dev,
#     or any operator with a superuser/CREATEROLE connection string).
#   - otherwise             -> kubectl exec into the CNPG primary and run psql as
#     the local `postgres` superuser (production; no superuser password needed).
#
# The scoped connection string is derived from bex-db-app's own URI with only the
# userinfo swapped, so the program keeps byte-identical host/db/TLS parameters and
# only its identity narrows. Set GRANTS_ONLY=1 on routine deploys to reconcile the
# existing role's privilege surface WITHOUT rotating its password, rewriting its
# Secret, or restarting the program. Set SKIP_SECRET=1 only for isolated role-
# creation tests whose scoped credential is not consumed by Kubernetes.
#
# bex-api runs the same grants after its migrations, so a new pod does not wait
# for this script (w33/m1199). Creating a role, and taking back what a release
# dropped, are this script's alone: bex-api's own role may not do the first, and
# must not do the second.
#
# docs/runbooks/control-plane-db-logins.md: turning a login on, rotating it, and
# going back.

program="${1:-}"
case "$program" in
  ssh-gateway) role=bex_ssh_gateway secret=bex-db-ssh-gateway deploy=bex-ssh-gateway ;;
  s3gw) role=bex_s3gw secret=bex-db-s3gw deploy=bex-s3gw ;;
  log-forwarder) role=bex_log_forwarder secret=bex-db-log-forwarder deploy=bex-log-forwarder ;;
  *)
    echo "usage: $0 ssh-gateway|s3gw|log-forwarder" >&2
    exit 2
    ;;
esac
role="${BEX_DB_ROLE:-$role}"
namespace="${BEX_SYSTEM_NAMESPACE:-bex-system}"
cluster="${BEX_CP_DB_CLUSTER:-bex-db}"
database="${BEX_CP_DB_NAME:-bex}"
app_secret="${BEX_CP_DB_APP_SECRET:-bex-db-app}"
grants_only="${GRANTS_ONLY:-0}"

[[ "$role" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] \
  || { echo "invalid PostgreSQL role name: $role" >&2; exit 1; }

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/secret-install.sh
# shellcheck disable=SC1091
. "$script_dir/lib/secret-install.sh"
grants_sql="$script_dir/../../lego/backend/internal/dbrole/$program.sql"
[[ -f "$grants_sql" ]] || { echo "missing grants DDL: $grants_sql" >&2; exit 1; }

if [[ -n "${BEX_CP_ADMIN_URI:-}" ]]; then
  for command in psql python3; do
    command -v "$command" >/dev/null || { echo "missing required command: $command" >&2; exit 1; }
  done
fi
if [[ -z "${BEX_CP_ADMIN_URI:-}" || ( "$grants_only" != "1" && "${SKIP_SECRET:-}" != "1" ) ]]; then
  command -v kubectl >/dev/null || { echo "missing required command: kubectl" >&2; exit 1; }
fi

apply_sql() {
  if [[ -n "${BEX_CP_ADMIN_URI:-}" ]]; then
    python3 "$script_dir/lib/psql_uri.py" BEX_CP_ADMIN_URI -v ON_ERROR_STOP=1 -q
  else
    local primary
    primary="$(kubectl -n "$namespace" get pod \
      -l "cnpg.io/cluster=${cluster},cnpg.io/instanceRole=primary" \
      -o jsonpath='{.items[0].metadata.name}')"
    [[ -n "$primary" ]] || { echo "no CNPG primary found for cluster $cluster in $namespace" >&2; exit 1; }
    kubectl -n "$namespace" exec -i "$primary" -- psql -U postgres -d "$database" -v ON_ERROR_STOP=1 -q
  fi
}

# Revoke the old table/schema surface before applying the release's exact grant
# list. GRANT-only accumulation is not convergence: a privilege removed from
# PROGRAM.sql would otherwise survive forever. Revoking a table's privileges
# revokes its columns' too. The role owns no objects, so this is safe and keeps
# least privilege symmetric in both directions.
grants_ddl="$(cat <<SQL
BEGIN;
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM ${role};
REVOKE ALL PRIVILEGES ON SCHEMA public FROM ${role};
$(sed "s/__ROLE__/${role}/g" "$grants_sql")
COMMIT;
SQL
)"

if [[ "$grants_only" == "1" ]]; then
  # The SSH gateway always connects with its own login. An install may run the
  # other programs on bex-db-app and never make theirs.
  if [[ "$program" != "ssh-gateway" ]]; then
    found="$(printf "SELECT 'provisioned' FROM pg_roles WHERE rolname = '%s';\n" "$role" | apply_sql)"
    if [[ "$found" != *provisioned* ]]; then
      echo "no role '${role}' in ${database}, so ${program} connects with ${app_secret}; nothing to reconcile"
      exit 0
    fi
  fi
  printf '%s\n' "$grants_ddl" | apply_sql
  echo "reconciled least-privilege grants for existing role '${role}' (credential unchanged)"
  exit 0
fi

command -v openssl >/dev/null || { echo "missing required command: openssl" >&2; exit 1; }
if [[ "${SKIP_SECRET:-}" != "1" ]]; then
  for command in base64 python3; do
    command -v "$command" >/dev/null || { echo "missing required command: $command" >&2; exit 1; }
  done
fi

# A strong URL-safe password (no shell/URI-hostile characters).
password="$(openssl rand -base64 30 | tr -dc 'A-Za-z0-9' | head -c 32)"

# Role creation/rotation is explicit provisioning, never the routine deploy path.
role_ddl="$(cat <<SQL
DO \$\$ BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = '${role}') THEN
    EXECUTE format('ALTER ROLE ${role} LOGIN PASSWORD %L', '${password}');
  ELSE
    EXECUTE format('CREATE ROLE ${role} LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', '${password}');
  END IF;
END \$\$;
${grants_ddl}
SQL
)"

printf '%s\n' "$role_ddl" | apply_sql
echo "provisioned least-privilege role '${role}' (credential rotated + grants reconciled)"

if [[ "${SKIP_SECRET:-}" == "1" ]]; then
  echo "SKIP_SECRET=1 — role DDL applied; Kubernetes Secret not written"
  exit 0
fi

# Derive the scoped connection string from bex-db-app's own URI (same host/db/TLS,
# only the identity narrows), then publish it as the program's own Secret.
app_uri="$(kubectl -n "$namespace" get secret "$app_secret" -o jsonpath='{.data.uri}' | base64 --decode)"
[[ -n "$app_uri" ]] || { echo "could not read ${app_secret}.uri" >&2; exit 1; }
scoped_uri="$(BEX_ROLE="$role" BEX_PW="$password" APP_URI="$app_uri" python3 - <<'PY'
import os, urllib.parse
u = urllib.parse.urlsplit(os.environ["APP_URI"])
netloc = f'{os.environ["BEX_ROLE"]}:{urllib.parse.quote(os.environ["BEX_PW"], safe="")}@{u.hostname}'
if u.port:
    netloc += f":{u.port}"
print(urllib.parse.urlunsplit((u.scheme, netloc, u.path, u.query, u.fragment)))
PY
)"

apply_secret "$namespace" "$secret" Opaque uri "$scoped_uri"
echo "wrote the credential to Secret ${namespace}/${secret}"

# Roll a deployment that connects with this Secret, so that it reads the new
# password. One that does not name it yet is left alone: the role and the Secret
# exist BEFORE a GitOps sync names them, and a restart then would only end open
# sessions and streams for nothing. SKIP_ROLLOUT=1 never restarts.
[[ "${SKIP_ROLLOUT:-}" != "1" ]] || exit 0
used="$(kubectl -n "$namespace" get deployment "$deploy" --ignore-not-found \
  -o jsonpath='{.spec.template.spec.containers[*].env[*].valueFrom.secretKeyRef.name}')"
if [[ " $used " == *" $secret "* ]]; then
  kubectl -n "$namespace" rollout restart deployment/"$deploy" >/dev/null
  kubectl -n "$namespace" rollout status deployment/"$deploy" --timeout=180s >/dev/null
  echo "rolled deployment/${deploy} onto the new credential"
else
  echo "deployment/${deploy} does not connect with Secret ${secret} yet; not restarted"
fi
