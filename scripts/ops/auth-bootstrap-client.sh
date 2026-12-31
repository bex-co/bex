#!/usr/bin/env bash
# Seed the permanent platform OAuth2 clients: confidential `bex-bootstrap`, the
# secretless public client hard-coded by the official Render CLI, the secretless
# first-party `bex-desktop` editor client (Zed), the secretless first-party
# `bex-mobile` native client, Render's public agent client ids `claude`,
# `codex`, `cursor` and `pi` (w4/m743), bex's own ids `vscode` and `zed` for two
# more agent clients (w4/m629), the confidential `bex-obs` Grafana client
# (docs/ADR088-platform-observability-ui.md §3), the confidential
# `bex-openstatus` client (self-hosted openstatus at openstatus.blockeden.xyz), and
# the confidential `bex-forum` client (the blockeden forum's Discourse at
# forum.blockeden.xyz). None is a tenant-created API key. Idempotent: re-running
# resets every client to its intended grants without minting a public-client
# secret.
#
# Every client is upserted through the admin REST API (curl), never the in-pod
# `hydra` CLI: curl reads each body on stdin, so no client secret is ever on a
# command line, and the public clients carry fields the CLI cannot express,
# which `hydra update client`, a full replacement, would silently wipe.
#
# Secrets come from .env (gitignored) or the environment (CI: GitHub Actions
# secrets): BEX_BOOTSTRAP_CLIENT_SECRET is required, while
# BEX_OBS_OAUTH_CLIENT_SECRET, BEX_OPENSTATUS_OAUTH_CLIENT_SECRET and
# BEX_FORUM_OAUTH_CLIENT_SECRET each belong to one client. Without its secret a
# client Hydra holds is updated and keeps the secret it has; one Hydra does not
# hold is refused with a warning, and the rest are seeded normally. Values are
# never printed.
#
# Usage: scripts/ops/auth-bootstrap-client.sh          # port-forward to service/hydra-admin
#        HYDRA_ADMIN_URL=http://... scripts/...    # use an already-reachable admin URL
#        BEX_AUTH_NAMESPACE=dev-3-auth scripts/...  # non-default auth namespace
# Requires: curl, openssl, and kubectl unless HYDRA_ADMIN_URL is set.
set -euo pipefail
cd "$(dirname "$0")/../.."

CLIENT_ID=bex-bootstrap
RENDER_CLI_CLIENT_ID=429024F5E608930E2A65EF92591A25CC
DESKTOP_CLIENT_ID=bex-desktop
MOBILE_CLIENT_ID=bex-mobile
# ACCEPTED-RISK: private-use custom-scheme callback (RFC 8252, single slash), not
# an https universal link. See mobile/src/features/auth/config.ts and ADR012 §
# "Mobile OAuth redirect (accepted risk)". Do not switch back to https without
# completing AASA/assetlinks + a dashboard /oauth2redirect bridge, or fresh
# logins 404 (regression from commit 9081fbdb).
MOBILE_REDIRECT_URI=co.bex.mobile:/oauth2redirect
MOBILE_AUDIENCE="${BEX_OAUTH_RESOURCE:-https://api.bex.co/mcp}"
OBS_CLIENT_ID=bex-obs
# Byte-exact Grafana generic_oauth callback (ADR088 §3) — the single entry.
OBS_REDIRECT_URI=https://obs.bex.co/login/generic_oauth
OPENSTATUS_CLIENT_ID=bex-openstatus
# Auth.js callback of openstatus's generic OIDC provider (id `oidc`). An ops
# tool's host is on a domain that serves no tenant content (ADR088 §2).
OPENSTATUS_REDIRECT_URI=https://openstatus.blockeden.xyz/api/auth/callback/oidc
FORUM_CLIENT_ID=bex-forum
# Discourse's openid_connect callback on the forum's canonical host (its first
# multisite host name), under the forum's /forum path.
FORUM_REDIRECT_URI=https://forum.blockeden.xyz/forum/auth/oidc/callback
DEVICE_GRANT=urn:ietf:params:oauth:grant-type:device_code
NS="${BEX_AUTH_NAMESPACE:-auth}"
# shellcheck source=scripts/ops/lib/port-forward.sh
. scripts/ops/lib/port-forward.sh

# An explicitly-set env var wins; .env is only consulted as the local fallback
# (CI passes the secrets directly and has no .env). Pre-source values are
# captured so sourcing .env for one missing secret never clobbers the other.
env_bootstrap_secret="${BEX_BOOTSTRAP_CLIENT_SECRET:-}"
env_obs_secret="${BEX_OBS_OAUTH_CLIENT_SECRET:-}"
env_openstatus_secret="${BEX_OPENSTATUS_OAUTH_CLIENT_SECRET:-}"
env_forum_secret="${BEX_FORUM_OAUTH_CLIENT_SECRET:-}"
if { [ -z "$env_bootstrap_secret" ] || [ -z "$env_obs_secret" ] || [ -z "$env_openstatus_secret" ] || [ -z "$env_forum_secret" ]; } && [ -f .env ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
fi
secret="${env_bootstrap_secret:-${BEX_BOOTSTRAP_CLIENT_SECRET:-}}"
obs_secret="${env_obs_secret:-${BEX_OBS_OAUTH_CLIENT_SECRET:-}}"
openstatus_secret="${env_openstatus_secret:-${BEX_OPENSTATUS_OAUTH_CLIENT_SECRET:-}}"
forum_secret="${env_forum_secret:-${BEX_FORUM_OAUTH_CLIENT_SECRET:-}}"
[ -n "$secret" ] || { echo "error: BEX_BOOTSTRAP_CLIENT_SECRET is missing or empty (.env or environment)" >&2; exit 1; }
[ "${#secret}" -ge 16 ] || { echo "error: BEX_BOOTSTRAP_CLIENT_SECRET must be at least 16 characters (got ${#secret})" >&2; exit 1; }

trap pf_stop_all EXIT

REST_ADMIN="${HYDRA_ADMIN_URL:-}"

# hydra_diagnostics: why the admin API could not be reached, on stderr.
hydra_diagnostics() {
  echo "--- hydra-admin service endpoints ---" >&2
  kubectl -n "$NS" get endpoints hydra-admin >&2 || true
  echo "--- hydra pod status ---" >&2
  kubectl -n "$NS" get pods -l "app.kubernetes.io/name=hydra" >&2 || true
}

# start_port_forward: make the admin API REST-reachable at $REST_ADMIN through
# a port-forward. No-op when REST_ADMIN is already set (HYDRA_ADMIN_URL given).
start_port_forward() {
  [ -n "$REST_ADMIN" ] && return 0
  pf_start kubectl -n "$NS" -- service/hydra-admin 4445 || { hydra_diagnostics; exit 1; }
  REST_ADMIN="http://$pf_addr"
  ready=0
  for _ in $(seq 1 45); do
    curl -sf -o /dev/null "$REST_ADMIN/health/ready" && ready=1 && break
    sleep 2
  done
  if [ "$ready" != "1" ]; then
    echo "error: hydra admin not ready after 90s through its port-forward — diagnostics:" >&2
    hydra_diagnostics
    exit 1
  fi
}

start_port_forward

# One upsert + read-back vocabulary for every REST-admin client below. PUT is a
# full replace (resets drifted fields; the secret too, but a body without one
# keeps it); 404 => create.
put_client() {
  printf '%s' "$2" | curl -s -o /dev/null -w '%{http_code}' -X PUT \
    -H 'Content-Type: application/json' -d @- "$REST_ADMIN/admin/clients/$1"
}

upsert_client() {
  local id="$1" body="$2" code
  code="$(put_client "$id" "$body")"
  if [ "$code" = "404" ]; then
    code="$(printf '%s' "$body" | curl -s -o /dev/null -w '%{http_code}' -X POST \
      -H 'Content-Type: application/json' -d @- "$REST_ADMIN/admin/clients")"
    [ "$code" = "201" ] || { echo "error: creating $id failed (HTTP $code)" >&2; exit 1; }
    echo "created OAuth2 client $id"
  elif [ "$code" = "200" ]; then
    echo "updated OAuth2 client $id"
  else
    echo "error: upserting $id failed (HTTP $code)" >&2
    exit 1
  fi
}

# Hydra ignores unknown JSON fields, so every client's load-bearing fields are
# asserted on the stored read-back instead of trusting the PUT status alone
# (a typo'd key would be ignored, not rejected).
read_client() {
  curl -sf "$REST_ADMIN/admin/clients/$1" || {
    echo "error: reading back $1 failed" >&2
    exit 1
  }
}

assert_stored() {
  local stored="$1" needle="$2" msg="$3"
  grep -Fq "$needle" <<<"$stored" || { echo "error: $msg" >&2; exit 1; }
}

# ---- bex-bootstrap: the confidential platform operator + CI client ----------
# The secret is JSON-escaped (backslash, double quote) through sed's stdin, and
# reaches Hydra only in the body upsert_client hands curl on stdin.
secret_json="$(printf '%s' "$secret" | sed 's/[\\"]/\\&/g')"
upsert_client "$CLIENT_ID" "$(printf '{"client_id":"%s","client_name":"bex bootstrap (platform operator + CI)","client_secret":"%s","grant_types":["client_credentials"],"token_endpoint_auth_method":"client_secret_post"}' \
  "$CLIENT_ID" "$secret_json")"
stored_bootstrap_client="$(read_client "$CLIENT_ID")"
assert_stored "$stored_bootstrap_client" '"grant_types":["client_credentials"]' \
  "$CLIENT_ID does not hold exactly the client_credentials grant"
assert_stored "$stored_bootstrap_client" '"token_endpoint_auth_method":"client_secret_post"' \
  "$CLIENT_ID is not a client_secret_post confidential client"

# ---- Render CLI client ----------------------------------------------------
# Per-client access-token lifespan for BOTH grants that mint CLI tokens (device
# code = first login, refresh_token = every rotation). The unmodified CLI
# refreshes whenever a token is within 24h of expiry. Seven days matches
# Render's standing posture, while bex-api's replica-shared refresh
# idempotency store makes the TUI's concurrent refresh safe at any TTL instead
# of letting one rotation revoke the sibling access token. Hydra accepts Go
# duration syntax, so seven days is written as 168h.
CLI_TOKEN_LIFESPAN=168h

# skip_consent must ride every upsert (PUT is a full replace): it marks the
# platform's own client, whose approval is a sign-in rather than an agent grant.
# It skips no page: every device login is approved on the consent page
# (docs/ADR012-auth.md §8a).
#
# The public client id is not an authority boundary; bex-api still requires
# granular capabilities for every human OAuth token.
render_body="$(printf '{"client_id":"%s","client_name":"bex CLI","grant_types":["%s","refresh_token"],"scope":"openid offline_access bex.read bex.write bex.sensitive","token_endpoint_auth_method":"none","subject_type":"public","skip_consent":true,"device_authorization_grant_access_token_lifespan":"%s","refresh_token_grant_access_token_lifespan":"%s"}' \
  "$RENDER_CLI_CLIENT_ID" "$DEVICE_GRANT" "$CLI_TOKEN_LIFESPAN" "$CLI_TOKEN_LIFESPAN")"
upsert_client "$RENDER_CLI_CLIENT_ID" "$render_body"

# Assert BOTH grant lifespans round-trip on the stored client. Prefix match,
# not exact — Hydra may normalize the duration (168h vs 168h0m0s).
stored_render_client="$(read_client "$RENDER_CLI_CLIENT_ID")"
for lifespan_field in \
  device_authorization_grant_access_token_lifespan \
  refresh_token_grant_access_token_lifespan; do
  assert_stored "$stored_render_client" "\"$lifespan_field\":\"$CLI_TOKEN_LIFESPAN" \
    "$RENDER_CLI_CLIENT_ID $lifespan_field did not round-trip (hydra too old for per-client lifespans?)"
done

# ---- First-party desktop / editor client (bex Desktop, Zed) ----------------
# The editor is a desktop GUI app, so it uses the standard native-app flow —
# OAuth 2.0 Authorization Code + PKCE with an RFC 8252 loopback redirect — NOT
# the device grant (that is for input-constrained/browserless surfaces like the
# CLI). Its own client so token audience, telemetry, revocation, and lifespans
# are decoupled from the CLI; the client id is not an authority boundary
# (bex-api still enforces per-token granular capabilities, docs/ADR012-auth.md),
# so this grants no more than the CLI. skip_consent rides every upsert: it marks
# the platform's own client, whose approval is a sign-in rather than an agent
# grant. The consent page still shows on every authorization, because a
# loopback redirect does not identify the client (docs/ADR012-auth.md §7).
# Loopback redirects are registered path-only: Hydra accepts any port on
# a registered loopback redirect (RFC 8252 §7.3), so the editor's ephemeral
# callback port always matches. Stock Hydra v26.2.0 skips the port only for the
# IP literals 127.0.0.1 and ::1; `localhost` matches on any port only in bex's
# patched build (deploy/hydra, w4/m743), and only against a registered
# `http://localhost/<path>`, never a 127.0.0.1 one.
desktop_body="$(printf '{"client_id":"%s","client_name":"bex Desktop","grant_types":["authorization_code","refresh_token"],"response_types":["code"],"redirect_uris":["http://127.0.0.1/callback","http://localhost/callback"],"scope":"openid offline_access bex.read bex.write bex.sensitive","token_endpoint_auth_method":"none","subject_type":"public","skip_consent":true,"authorization_code_grant_access_token_lifespan":"%s","refresh_token_grant_access_token_lifespan":"%s"}' \
  "$DESKTOP_CLIENT_ID" "$CLI_TOKEN_LIFESPAN" "$CLI_TOKEN_LIFESPAN")"
upsert_client "$DESKTOP_CLIENT_ID" "$desktop_body"

stored_desktop_client="$(read_client "$DESKTOP_CLIENT_ID")"
assert_stored "$stored_desktop_client" '"http://127.0.0.1/callback"' \
  "$DESKTOP_CLIENT_ID loopback redirect did not round-trip"
assert_stored "$stored_desktop_client" '"token_endpoint_auth_method":"none"' \
  "$DESKTOP_CLIENT_ID is not a public client"

# ---- First-party native mobile client (ADR012 §8b) -------------------------
# A store-distributed app cannot keep a client secret. The reverse-domain
# private-use redirect is exact and single-slash per RFC 8252 (ACCEPTED-RISK:
# not an https universal link — see MOBILE_REDIRECT_URI note above); PKCE S256
# is required on every authorization. skip_consent=true marks it as the
# platform's own app; as for the desktop client, its private-use redirect does
# not identify it, so the consent page shows on every authorization (ADR012
# §7), and the token still requires granular capabilities at bex-api.
mobile_body="$(printf '{"client_id":"%s","client_name":"bex mobile","grant_types":["authorization_code","refresh_token"],"response_types":["code"],"redirect_uris":["%s"],"audience":["%s"],"scope":"openid offline_access bex.read bex.write","token_endpoint_auth_method":"none","subject_type":"public","skip_consent":true}' \
  "$MOBILE_CLIENT_ID" "$MOBILE_REDIRECT_URI" "$MOBILE_AUDIENCE")"
upsert_client "$MOBILE_CLIENT_ID" "$mobile_body"

mobile_stored="$(read_client "$MOBILE_CLIENT_ID")"
assert_stored "$mobile_stored" "\"$MOBILE_REDIRECT_URI\"" \
  "$MOBILE_CLIENT_ID redirect URI did not round-trip"
assert_stored "$mobile_stored" '"token_endpoint_auth_method":"none"' \
  "$MOBILE_CLIENT_ID is not a public client"
assert_stored "$mobile_stored" "\"$MOBILE_AUDIENCE\"" \
  "$MOBILE_CLIENT_ID audience did not round-trip"

# ---- Render's client ids for coding agents (w4/m743, ADR012 §7) ----------
# Render's MCP server offers no registration: Claude Code (and a claude.ai or
# Claude Desktop custom connector), Codex, Cursor and Pi sign in with a fixed
# public client id their Render docs and plugins name. These are the same ids
# with the redirect URIs Render accepts, so each Render command works with
# bex's URL. Every one is a public PKCE client (token_endpoint_auth_method
# none). None carries skip_consent, and none belongs in BEX_OAUTH_PLATFORM_CLIENTS
# or OAUTH_TRUSTED_CLIENTS: the consent page is shown, as Render shows its own
# approval page, and the w1/m67 F1 empty-audience exemption never reaches them.
#
# `audience` lists the MCP resource because Hydra re-checks a granted audience
# against the client's list at refresh (fosite/handler/oauth2/flow_refresh.go);
# the dashboard's consent grants exactly that resource for these ids, from
# RFC 8707 `resource` (hydra-consent.ts). Codex's callback path ends in an id
# derived from the MCP URL, base64url(sha256(url)[:9]) (Codex's
# rmcp-client/src/oauth_callback.rs), so each environment computes its own from
# BEX_OAUTH_RESOURCE for /mcp and /mcp/cloud-agents.
AGENT_RESOURCE="${BEX_OAUTH_RESOURCE:-https://api.bex.co/mcp}"
AGENT_SCOPE="openid offline_access offline bex.read bex.write bex.sensitive bex.cloud_agents"

codex_callback_id() {
  printf '%s' "$1" | openssl dgst -sha256 -binary | head -c 9 | openssl base64 -A | tr '+/' '-_' | tr -d '='
}
codex_mcp_id="$(codex_callback_id "$AGENT_RESOURCE")"
codex_cloud_agents_id="$(codex_callback_id "$AGENT_RESOURCE/cloud-agents")"
# 9 bytes are always 12 base64url characters: anything else is a broken
# openssl pipeline, and a wrong id would refuse every Codex sign-in.
for id in "$codex_mcp_id" "$codex_cloud_agents_id"; do
  [[ "$id" =~ ^[A-Za-z0-9_-]{12}$ ]] || { echo "error: computing Codex's callback id failed (got '$id')" >&2; exit 1; }
done

# provision_agent_client <id> <name> <redirect uri>...
provision_agent_client() {
  local id="$1" name="$2" redirects stored uri
  shift 2
  redirects="$(printf '"%s",' "$@")"
  upsert_client "$id" "$(printf '{"client_id":"%s","client_name":"%s","grant_types":["authorization_code","refresh_token"],"response_types":["code"],"redirect_uris":[%s],"audience":["%s"],"scope":"%s","token_endpoint_auth_method":"none","subject_type":"public","skip_consent":false}' \
    "$id" "$name" "${redirects%,}" "$AGENT_RESOURCE" "$AGENT_SCOPE")"

  stored="$(read_client "$id")"
  for uri in "$@"; do
    assert_stored "$stored" "\"$uri\"" "$id redirect URI $uri did not round-trip"
  done
  assert_stored "$stored" "\"audience\":[\"$AGENT_RESOURCE\"]" \
    "$id audience is not exactly [$AGENT_RESOURCE] — its first refresh would fail"
  assert_stored "$stored" '"token_endpoint_auth_method":"none"' \
    "$id is not a public client"
  assert_stored "$stored" '"skip_consent":false' \
    "$id skips consent — Render shows its approval page to this client"
}

provision_agent_client claude "Claude" \
  http://localhost/callback http://127.0.0.1/callback \
  https://claude.ai/api/mcp/auth_callback
provision_agent_client codex "Codex" \
  "http://127.0.0.1/callback/$codex_mcp_id" "http://localhost/callback/$codex_mcp_id" \
  "http://127.0.0.1/callback/$codex_cloud_agents_id" "http://localhost/callback/$codex_cloud_agents_id" \
  https://chatgpt.com/connector_platform_oauth_redirect
provision_agent_client cursor "Cursor" \
  http://localhost:8787/callback https://www.cursor.com/agents/mcp/oauth/callback \
  cursor://anysphere.cursor-mcp/oauth/callback
provision_agent_client pi "Pi" \
  http://127.0.0.1/callback http://localhost/callback

# ---- bex's own ids for clients Render gives none (w4/m629) ----
# VS Code and Zed each take a configured client id, and Render has no id for
# them. The redirects are the ones their sources build (VS Code 1.151.1, Zed
# 1.33.0): VS Code listens on http://127.0.0.1:<port>/ (33418 when free) and
# falls back to https://vscode.dev/redirect, which a remote window always uses;
# Zed listens on http://127.0.0.1:<random>/callback.
provision_agent_client vscode "VS Code" \
  http://127.0.0.1/ https://vscode.dev/redirect
provision_agent_client zed "Zed" \
  http://127.0.0.1/callback

# ---- First-party sign-in clients (relying parties bex runs itself) ----
# Each signs in against the platform issuer as one more first-party client
# (docs/ADR088-platform-observability-ui.md): confidential, client_secret_basic
# (Grafana generic_oauth, Auth.js and Discourse's openid_connect authenticate
# with HTTP basic by default), its exact callback, and skip_consent=true riding
# every upsert (the headless trusted path through the consent acceptor). The
# id_token claims each app creates its users from are stamped there: for the
# ops-gated portals by the ops-workspace gate (dashboard OAUTH_OPS_CLIENTS),
# which runs before any accept; for the forum, which any verified bex account
# may join, by the profile-claims registry (dashboard
# OAUTH_PROFILE_CLAIMS_CLIENTS). Scope is identity-only (openid profile email)
# and there is deliberately NO audience — unlike bex-mobile above — so their
# tokens carry zero bex-api authority. A secret is never generated or defaulted
# here. Production's deploy has none of these secrets, so a missing one updates
# the client Hydra holds without it. A client Hydra does not hold is refused,
# because Hydra would create it with a secret nobody knows.
provision_signin_client() {
  local id="$1" name="$2" redirect="$3" secret_var="$4" client_secret="$5" secret_field="" body stored code
  [ -z "$client_secret" ] || secret_field="$(printf '"client_secret":"%s",' "$client_secret")"
  body="$(printf '{"client_id":"%s","client_name":"%s",%s"grant_types":["authorization_code","refresh_token"],"response_types":["code"],"redirect_uris":["%s"],"scope":"openid profile email","token_endpoint_auth_method":"client_secret_basic","subject_type":"public","skip_consent":true}' \
    "$id" "$name" "$secret_field" "$redirect")"
  if [ -n "$client_secret" ]; then
    upsert_client "$id" "$body"
  else
    code="$(put_client "$id" "$body")"
    case "$code" in
      200) echo "updated OAuth2 client $id, which keeps its secret ($secret_var is not set)" ;;
      404)
        # A workflow command, so the run's page shows it; elsewhere, plain text.
        echo "::warning::refusing to provision OAuth2 client $id: Hydra has no such client and $secret_var is missing or empty (.env or environment), so nobody can sign in through it; other clients were provisioned normally" >&2
        return 0
        ;;
      *) echo "error: updating $id without its secret failed (HTTP $code)" >&2; exit 1 ;;
    esac
  fi

  # The identity-only posture is load-bearing: empty audience (Hydra always
  # stores the key) means the token carries zero bex-api authority.
  stored="$(read_client "$id")"
  assert_stored "$stored" "\"$redirect\"" \
    "$id redirect URI did not round-trip"
  assert_stored "$stored" '"token_endpoint_auth_method":"client_secret_basic"' \
    "$id is not a client_secret_basic confidential client"
  assert_stored "$stored" '"audience":[]' \
    "$id audience is not empty — its token must carry zero bex-api authority"
}

# Grafana at obs.bex.co (ADR088 §3).
provision_signin_client "$OBS_CLIENT_ID" "bex observability (Grafana)" \
  "$OBS_REDIRECT_URI" BEX_OBS_OAUTH_CLIENT_SECRET "$obs_secret"
# Self-hosted openstatus at openstatus.blockeden.xyz (ADR088 §2). Its host does
# not answer at that name yet, and the callback would end the sign-in that works
# at the old one. So a run without the secret, as every deploy is, leaves this
# client alone until the host has moved. Then drop the condition.
if [ -n "$openstatus_secret" ]; then
  provision_signin_client "$OPENSTATUS_CLIENT_ID" "bex status (openstatus)" \
    "$OPENSTATUS_REDIRECT_URI" BEX_OPENSTATUS_OAUTH_CLIENT_SECRET "$openstatus_secret"
else
  echo "leaving OAuth2 client $OPENSTATUS_CLIENT_ID as it is: its host is still moving, and BEX_OPENSTATUS_OAUTH_CLIENT_SECRET is not set" >&2
fi
# The blockeden forum (Discourse) at forum.blockeden.xyz/forum.
provision_signin_client "$FORUM_CLIENT_ID" "bex forum" \
  "$FORUM_REDIRECT_URI" BEX_FORUM_OAUTH_CLIENT_SECRET "$forum_secret"

echo "token: POST <hydra-public>/oauth2/token  grant_type=client_credentials&client_id=$CLIENT_ID&client_secret=***"
