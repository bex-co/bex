#!/usr/bin/env bash
# One-shot: mint a real tenant-bound bex API key for the CLI-compat harness
# (t001) via a verified Kratos identity (admin API: a sign-up starts from an
# emailed code, docs/ADR012-auth.md §9e) -> native login -> first authenticated call
# (EnsureTenant) -> POST /v1/api-keys, then save id+secret + the tenant id to
# <dev-env>/.cli-key.env. Defaults to .pm/w9-routine/dev-9; set BEX_DEV_ENV_DIR to
# another sibling such as .pm/w6/dev-6. Idempotent-ish: registers a throwaway user
# each run (Kratos requires unique emails), so re-running mints a new tenant +
# key rather than reusing one.
set -euo pipefail
cd "$(dirname "$0")/../../.." # repo root
ENVDIR="${BEX_DEV_ENV_DIR:-.pm/w9-routine/dev-9}"
# shellcheck disable=SC1091
source "$ENVDIR/ports.env"
KRATOS="http://localhost:$KRATOS_PUBLIC_PORT"
KRATOS_ADMIN="http://localhost:$KRATOS_ADMIN_PORT"
BEXAPI="http://localhost:$BEX_API_PORT"

# jget FIELD-EXPR — pull one field from a JSON blob on stdin, e.g. jget '["id"]'.
jget() { python3 -c "import json,sys; print(json.load(sys.stdin)$1)"; }

EMAIL="cli-compat-$(date +%s)-$$@example.com"
PASSWORD='Sup3rSecret!9x'
curl -sf -o /dev/null -X POST "$KRATOS_ADMIN/admin/identities" -H 'Content-Type: application/json' \
  -d "{\"schema_id\":\"default\",\"traits\":{\"email\":\"$EMAIL\"},\"credentials\":{\"password\":{\"config\":{\"password\":\"$PASSWORD\"}}},\"verifiable_addresses\":[{\"value\":\"$EMAIL\",\"verified\":true,\"via\":\"email\",\"status\":\"completed\"}]}"
FLOW=$(curl -s "$KRATOS/self-service/login/api" | jget '["id"]')
RESP=$(curl -s -X POST "$KRATOS/self-service/login?flow=$FLOW" \
  -H 'Content-Type: application/json' \
  -d "{\"method\":\"password\",\"identifier\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")
TOK=$(echo "$RESP" | jget '["session_token"]')

curl -s -o /dev/null -H "X-Session-Token: $TOK" "$BEXAPI/v1/services"

KEY=$(curl -s -X POST -H "X-Session-Token: $TOK" -H 'Content-Type: application/json' \
  -d '{"name":"cli-compat-harness"}' "$BEXAPI/v1/api-keys")
read -r KEY_ID KEY_SECRET <<<"$(echo "$KEY" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["id"], d["secret"])')"

OWNER=$(curl -s -H "X-Session-Token: $TOK" "$BEXAPI/v1/owners")
TENANT_ID=$(echo "$OWNER" | jget '[0]["owner"]["id"]')

cat > "$ENVDIR/.cli-key.env" <<EOF
CLI_COMPAT_KEY_ID=$KEY_ID
CLI_COMPAT_KEY_SECRET=$KEY_SECRET
CLI_COMPAT_TENANT_ID=$TENANT_ID
CLI_COMPAT_EMAIL=$EMAIL
EOF
echo "minted key $KEY_ID bound to tenant $TENANT_ID (see $ENVDIR/.cli-key.env)"
