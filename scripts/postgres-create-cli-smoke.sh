#!/usr/bin/env bash
# Prove Render's unmodified CLI custom databaseName/databaseUser create contract
# against one isolated dev-N CNPG stack. The script creates only disposable
# databases, never prints credentials/kubeconfig contents, and cleans up on exit.
set -Eeuo pipefail
cd "$(dirname "$0")/.."

DEV_NUMBER="${1:-6}"
if [[ ! "$DEV_NUMBER" =~ ^([1-9]|10)$ ]]; then
  echo "usage: scripts/postgres-create-cli-smoke.sh [1-10]" >&2
  exit 2
fi

# A renamed workstream keeps its number as the prefix (w8 -> w8-routine).
WS_DIR=".pm/w$DEV_NUMBER"
if [ ! -d "$WS_DIR" ]; then
  for d in "$WS_DIR"-*; do
    if [ -d "$d" ]; then WS_DIR="$d"; break; fi
  done
fi
ENV_DIR="$WS_DIR/dev-$DEV_NUMBER"
# shellcheck disable=SC1090
source "$ENV_DIR/ports.env"
KUBECONFIG_FILE="$PWD/$ENV_DIR/.kubeconfig"
RENDER_BIN="${RENDER_BIN:-$PWD/.pm/w9-routine/dev-9/bin/render}"
WORK_DIR="$(mktemp -d)"
DATABASE_ID=""
# The workspace's own namespace holds its databases (ADR043 D8); found per
# database (db_namespace), dev-N's namespace until then.
DB_NS=""
PHASE="preflight"

cleanup() {
  if [ -n "$DATABASE_ID" ]; then
    KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "${DB_NS:-$DEV_NS}" delete databases.app.bex.co "$DATABASE_ID" --ignore-not-found --wait=false >/dev/null 2>&1 || true
  fi
  rm -rf "$WORK_DIR"
}
trap cleanup EXIT

db_namespace() {
  KUBECONFIG="$KUBECONFIG_FILE" kubectl get databases.app.bex.co -A --field-selector "metadata.name=$1" -o jsonpath='{.items[0].metadata.namespace}'
}
trap 'echo "error: dev-$DEV_NUMBER postgres-create smoke failed during $PHASE" >&2' ERR

[ -f "$KUBECONFIG_FILE" ] || { echo "error: $ENV_DIR is not up (missing generated kubeconfig)" >&2; exit 1; }
[ -x "$RENDER_BIN" ] || { echo "error: render binary missing at $RENDER_BIN" >&2; exit 1; }
for command_name in curl jq kubectl openssl; do
  command -v "$command_name" >/dev/null || { echo "error: $command_name is required" >&2; exit 1; }
done

PHASE="Kratos and bex-api readiness"
for _ in $(seq 1 30); do
  if curl -sf "http://localhost:$KRATOS_PUBLIC_PORT/health/ready" >/dev/null 2>&1 &&
    curl -sf "http://localhost:$BEX_API_PORT/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -sf "http://localhost:$KRATOS_PUBLIC_PORT/health/ready" >/dev/null
curl -sf "http://localhost:$BEX_API_PORT/healthz" >/dev/null

# dev-N forwards Hydra's public issuer itself (dev-env.sh, HYDRA_PUBLIC_PORT).
PHASE="Hydra public readiness"
curl -sf "http://localhost:$HYDRA_PUBLIC_PORT/health/ready" >/dev/null

# bex-api refuses an unverified address, so the identity is created verified
# through Kratos' admin API, then signed in.
password="$(openssl rand -hex 18)"
email="postgres-create-dev-$DEV_NUMBER-$(date +%s)-$$@example.com"
PHASE="Kratos identity and sign-in"
curl -sf -X POST "http://localhost:$KRATOS_ADMIN_PORT/admin/identities" -H 'Content-Type: application/json' \
  -d "$(jq -nc --arg email "$email" --arg password "$password" \
    '{schema_id:"default",traits:{email:$email},credentials:{password:{config:{password:$password}}},verifiable_addresses:[{value:$email,verified:true,via:"email",status:"completed"}]}')" >/dev/null
flow="$(curl -sf "http://localhost:$KRATOS_PUBLIC_PORT/self-service/login/api" | jq -er '.id')"
login="$(curl -sf -X POST "http://localhost:$KRATOS_PUBLIC_PORT/self-service/login?flow=$flow" -H 'Content-Type: application/json' \
  -d "$(jq -nc --arg email "$email" --arg password "$password" '{method:"password",identifier:$email,password:$password}')")"
session_token="$(jq -er '.session_token' <<<"$login")"

PHASE="workspace and API-key bootstrap"
curl -sf -H "X-Session-Token: $session_token" "http://localhost:$BEX_API_PORT/v1/services" >/dev/null
key="$(curl -sf -X POST "http://localhost:$BEX_API_PORT/v1/api-keys" \
  -H "X-Session-Token: $session_token" -H 'Content-Type: application/json' \
  -d '{"name":"postgres-create-smoke"}')"
client_id="$(jq -er '.id' <<<"$key")"
client_secret="$(jq -er '.secret' <<<"$key")"
workspace_id="$(curl -sf -H "X-Session-Token: $session_token" "http://localhost:$BEX_API_PORT/v1/owners" | jq -er '.[0].owner.id')"
access_token="$(curl -sf -X POST "http://localhost:$HYDRA_PUBLIC_PORT/oauth2/token" \
  -d "grant_type=client_credentials&client_id=$client_id&client_secret=$client_secret" | jq -er '.access_token')"

export RENDER_HOST="http://localhost:$BEX_API_PORT/v1/"
export RENDER_API_KEY="$access_token"
export RENDER_WORKSPACE="$workspace_id"
export RENDER_CLI_CONFIG_PATH="$WORK_DIR/cli.yaml"

verify_case() {
  local suffix="$1"
  local requested_db="$2"
  local requested_user="$3"
  local display_name="m38-$DEV_NUMBER-$suffix-$$"
  local -a args=(postgres create --name "$display_name" --plan free --confirm --output json)
  [ -z "$requested_db" ] || args+=(--database-name "$requested_db")
  [ -z "$requested_user" ] || args+=(--database-user "$requested_user")

  PHASE="official CLI create ($suffix)"
  local created
  created="$($RENDER_BIN "${args[@]}")"
  DATABASE_ID="$(jq -er '.data.id' <<<"$created")"
  [[ "$DATABASE_ID" == dpg-* ]] || { echo "error: create returned non-dpg id" >&2; exit 1; }
  DB_NS="$(db_namespace "$DATABASE_ID")"

  local default_db="${DATABASE_ID//-/_}"
  local expected_db="${requested_db:-$default_db}"
  local expected_user="${requested_user:-${default_db}_user}"
  jq -e --arg db "$expected_db" --arg user "$expected_user" '.data.databaseName == $db and .data.databaseUser == $user' <<<"$created" >/dev/null

  PHASE="CR intent ($suffix)"
  local spec_db spec_user
  spec_db="$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.spec.databaseName}')"
  spec_user="$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.spec.databaseUser}')"
  [ "$spec_db" = "$requested_db" ] || { echo "error: spec.databaseName did not preserve create intent" >&2; exit 1; }
  [ "$spec_user" = "$requested_user" ] || { echo "error: spec.databaseUser did not preserve create intent" >&2; exit 1; }

  PHASE="CNPG readiness ($suffix)"
  for _ in $(seq 1 180); do
    phase="$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.status.phase}' 2>/dev/null || true)"
    if [ "$phase" = "Ready" ] && KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get "secret/$DATABASE_ID-app" >/dev/null 2>&1; then
      break
    fi
    sleep 2
  done
  [ "$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.status.phase}')" = "Ready" ]

  PHASE="SQL identity ($suffix)"
  local secret_json db_password primary_pod identity
  secret_json="$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get "secret/$DATABASE_ID-app" -o json)"
  [ "$(jq -er '.data.dbname | @base64d' <<<"$secret_json")" = "$expected_db" ]
  [ "$(jq -er '.data.username | @base64d' <<<"$secret_json")" = "$expected_user" ]
  db_password="$(jq -er '.data.password | @base64d' <<<"$secret_json")"
  primary_pod="$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get pods -l "cnpg.io/cluster=$DATABASE_ID,role=primary" -o jsonpath='{.items[0].metadata.name}')"
  identity="$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" exec -c postgres "$primary_pod" -- env PGPASSWORD="$db_password" \
    psql -h "$DATABASE_ID-rw" -U "$expected_user" -d "$expected_db" -Atqc "select current_database(), current_user")"
  [ "$identity" = "$expected_db|$expected_user" ] || { echo "error: SQL identity mismatch" >&2; exit 1; }

  if [ "$suffix" = "both" ]; then
    # Render's Postgres Datadog monitoring (w6/m1097): the CLI's flags set the
    # key and site, and an empty key removes it. No read returns the key.
    PHASE="Datadog update"
    "$RENDER_BIN" postgres update "$DATABASE_ID" --datadog-api-key not-a-real-key --datadog-site EU1 --output json >"$WORK_DIR/datadog-update.out"
    if grep -q "not-a-real-key" "$WORK_DIR/datadog-update.out"; then
      echo "error: the update's answer carries the Datadog API key" >&2
      exit 1
    fi
    [ "$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.spec.datadog.site}')" = "EU1" ]
    PHASE="Datadog removal"
    "$RENDER_BIN" postgres update "$DATABASE_ID" --datadog-api-key "" --output json >/dev/null
    [ -z "$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.spec.datadog}')" ]
  fi

  PHASE="case cleanup ($suffix)"
  "$RENDER_BIN" postgres delete "$DATABASE_ID" --confirm --output json >/dev/null
  DATABASE_ID=""
}

verify_case both "m38_${DEV_NUMBER}_data_$$" "m38_${DEV_NUMBER}_owner_$$"
verify_case database-only "m38_${DEV_NUMBER}_data_only_$$" ""
verify_case user-only "" "m38_${DEV_NUMBER}_owner_only_$$"

PHASE="Datadog create"
"$RENDER_BIN" postgres create --name "m38-$DEV_NUMBER-dd-$$" --plan free --datadog-api-key not-a-real-key --datadog-site US1 --confirm --output json >"$WORK_DIR/datadog-create.out"
if grep -q "not-a-real-key" "$WORK_DIR/datadog-create.out"; then
  echo "error: the create's answer carries the Datadog API key" >&2
  exit 1
fi
DATABASE_ID="$(jq -er '.id // .data.id' "$WORK_DIR/datadog-create.out")"
DB_NS="$(db_namespace "$DATABASE_ID")"
[ "$(KUBECONFIG="$KUBECONFIG_FILE" kubectl -n "$DB_NS" get databases.app.bex.co "$DATABASE_ID" -o jsonpath='{.spec.datadog.site}')" = "US1" ]
"$RENDER_BIN" postgres delete "$DATABASE_ID" --confirm --output json >/dev/null
DATABASE_ID=""

echo "PASS: official CLI custom/default database and owner names reached real CNPG SQL identity; Datadog flags set and removed the key"
