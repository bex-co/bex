#!/usr/bin/env bash
# End-to-end OAuth 2.1 provider check (docs/ADR012-auth.md, w4/m9 + m16 + m17 + m18):
# drives the full agent story against REAL components — real Hydra, real Kratos
# with the native `oauth2_provider` bridge (Kratos accepts the login challenge
# itself; the login page's server accepts it only for a browser already signed
# in, w7/079), the dashboard's real login, consent, device and Connected Agents
# routes, and the real bex-api resource server:
#
#   discovery (RFC 9728 on bex-api) -> a registered client -> authorize (PKCE S256)
#   -> Kratos login (browser flow + login_challenge, as the dashboard login page
#   drives it) -> consent (dashboard /auth/consent) -> code -> token
#   -> Authorization: Bearer -> bex-api (introspection + audience check)
#   -> revoke via Settings -> Security & Compliance's Connected Agents card
#   (dashboard /api/connected-agents) -> the same token 401s
#
# Both consent paths, since w4/m16:
#   * trusted client (operator-blessed `skip_consent`) -> headless auto-accept;
#   * a client with no blessing -> the signed-in human decides on
#     the consent page: approve (-> working token), deny (-> access_denied), and
#     a second authorization inside the remember window skips the page.
#
# Both login states, since w4/m17: legs 8-12 each drive a fresh browser (a clean
# cookie jar), which keeps them independent — but it also means none of them ever
# exercised the commonest path of all. Leg 13 reuses a jar that is already signed
# in, the state that used to dead-end on the login page (see kratos_login).
#
# Since w4/m18: leg 14 proves the revocation half of the agent-token story — the
# thing that made "revocable, scoped token" only half true after m16 shipped
# remembered consent with no way to undo it (docs/ADR018/bex-ahead-of-render.md).
# Reuses JAR_USER (its live Kratos session cookie is exactly what
# `/api/connected-agents` reads) and leg 13's still-live access token.
#
# Since w7/079: a browser signed in on the dashboard's own login page, which
# Hydra has never seen, connects an agent and approves an RFC 8628 device login
# (the official Render CLI's `bex login`) with no password form: the login
# page's server answers the challenge against the live session. The device page
# posts its code by itself, and the consent page is the one place that asks: leg
# extra/device checks that a device login is the account's that approves it
# there, and that a denied one gets no token. A client that
# asks for a fresh login (`prompt=login`) or a recent one (`max_age`) still gets
# Kratos's form. Leg extra/device-old: a code posted without a session, or while
# Kratos or Hydra does not answer, leads back to the device page and is paired
# from there.
#
# Since w4/m743: legs agent/claude and agent/codex sign in exactly as Claude
# Code 2.1.322 and Codex 0.163.0 do with Render's client ids (`--client-id
# claude`, `--oauth-client-id codex`): the clients seeded by
# scripts/ops/auth-bootstrap-client.sh, a loopback callback on a random port
# (`localhost` for Claude Code, which only bex's patched Hydra matches, and
# 127.0.0.1 plus a URL-derived path for Codex), RFC 8707 `resource` and no
# `audience`, each client's own scope request, the consent page, then
# introspection, /mcp, a refresh and /mcp again. Two refusals follow: a
# `resource` naming another server (invalid_target) and an unregistered path.
# bex-api runs production's audience rule (BEX_OAUTH_REQUIRE_AUDIENCE=1), so a
# token without the resource as its audience fails at /mcp.
#
# Since w4/m629: leg agent/vscode-zed signs in as VS Code 1.151.1 and Zed 1.33.0
# do with bex's own ids `vscode` and `zed`: VS Code on http://127.0.0.1:<port>/
# and on https://vscode.dev/redirect, which asks the member every time because it
# hands the code to a vscode:// URL; Zed on http://127.0.0.1:<port>/callback,
# asking for no offline_access and still refreshing.
#
# Leg extra/native: a public client whose callback is a loopback port or a
# private-use scheme is asked about on every authorization, the platform's own
# bex-desktop and bex-mobile and a remembered claude approval included, and
# prompt=none is answered consent_required (docs/ADR012-auth.md §7). Approving
# that claude page again is audited like the first approval.
#
# Leg extra/switch: a signed-in browser hands an authorization to another
# account. A client that asks (`screen_hint=select_account`, the mobile app's
# first sign-in after its Log out) gets a choice before Approve; the restarted request
# reaches an empty sign-in form and finishes at the client's own callback. A page
# whose browser has since signed in as somebody else answers its form with the
# wrong-account page, which has the same switch.
#
# Leg extra/left: Hydra still remembers an account that has signed out of the
# browser. Another one that signs in from an app, or that is signed in when an app
# or a device login asks, meets no second form; a client's prompt=login still
# gets one. The account that left keeps its app and its other browser.
#
# Leg extra/old: Approve or Deny on a consent page that is no longer current. A
# request this browser has answered, or one Hydra does not know, ends on
# "Authorization expired"; signed out, it leads to the sign-in and back to the
# page; signed out and in again as the same account, the page comes back and its
# next decision counts.
#
# Leg extra/unchecked: while bex-api does not say whether the person's email is
# verified, nothing is granted and the request stays open: the consent page, and
# Approve on it, end on a page to try again from. prompt=none, and a browser with
# no session, get their answer at the app.
#
# Leg extra/silent: while Hydra takes connections and never answers, the login
# page, the consent page, Approve on it and Connected Agents each say so within
# seconds, and the same request finishes once Hydra answers. An Approve that
# Hydra took without answering is given again on the page, and reaches the app.
# Kratos asks Hydra before it gives the login page a form. No answer, or a 5xx,
# is a request the page offers again; a 400 is one that is over. A form that was
# open already: a submit without an answer signs nobody in, and the same submit
# goes on once Hydra answers. While Hydra refuses connections, Kratos's 500 comes
# with a session, and the login page's address goes on without a form.
#
# Leg extra/wider: a remembered approval skips the page only on the callback it
# was given on and for what it covers; another callback of the same client, or
# anything wider, is asked again. An approval is listed under Connected Agents
# for as long as its tokens refresh (docs/ADR012-auth.md §7).
#
# Leg extra/all: "Disconnect all" under Connected Agents, and the operator's
# `revoke-oauth-grant --all-clients`, end an approval Hydra no longer lists as
# well as the listed ones, and leave browser sessions and API keys alone
# (docs/ADR012-auth.md §7).
#
# Leg extra/aal2: a client with no consent page waits for the second factor the
# browser's session owes.
#
# Hydra and Kratos run production's images. Hydra's settings are
# hydra.values.yaml's but for the URLs, the database and the secrets; Kratos's
# identity schema, sign-in methods, login hooks and session policy are
# kratos.values.yaml's. So a change to either file is tested here. Production's
# Hydra has the public registration endpoint off and reaches public addresses
# only. Leg 6 checks both, and the script's own test clients are created through
# the admin API, as the operator creates every OAuth client.
#
# Since w7/m426: a leg after the test user exists proves an API key is a bearer
# token against a real Hydra (docs/ADR012-auth.md §8e). A signed-in person mints
# a key through bex-api, and that one string authenticates REST, GraphQL and
# MCP; a wrong key gets the answer random text gets; the key's id and secret
# still exchange for a token; and the revoked key is refused within the
# documented five seconds. It signs in through Kratos' native flow, so it needs
# neither the dashboard nor the browser legs.
#
# The consent page is a server-rendered HTML form posting back to /auth/consent,
# so curl drives it exactly as a browser would — no Playwright, no framework-
# internal RPC serialization to reverse-engineer.
#
# Self-contained: Hydra + Kratos run as throwaway Docker containers (in-memory
# DSNs); a production build of the dashboard and bex-api are started if not
# already up. bex-api runs on a throwaway control-plane Postgres, as in
# production: leg 14's revoke records its marker there, and the dashboard refuses
# a revoke it cannot propagate (w7/065), so a DB-free bex-api can never pass it.
# Its Kubernetes API is an etcd and a kube-apiserver of the operator suite's
# envtest, which run no Pod: it needs the bex CRDs and a namespace for the test
# user's workspace.
# Requires: docker, curl, python3, openssl, make, yq (mikefarah v4), go, node
# with yarn. No cluster and no kubeconfig.
# Optional: BEX_KUBE_CONTEXT=<context> uses that cluster of your kubeconfig, with
# the bex CRDs on it, instead of the script's own; the workspace's namespace
# stays there. BEX_BIN=<path to a built bex CLI> adds the CLI to the API-key leg.
#
# Usage: scripts/auth-oauth21-e2e.sh        # exits 0 on pass
#
# .github/workflows/sign-in-acceptance.yml runs it when sign-in changes.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=scripts/lib/mcp-session.sh
source scripts/lib/mcp-session.sh
# Production's Kratos image and settings, and pulls that ask no credential store.
# shellcheck source=scripts/lib/kratos-e2e.sh
. scripts/lib/kratos-e2e.sh
# shellcheck source=scripts/lib/wait-server.sh
. scripts/lib/wait-server.sh

NET=bexoauth-e2e
# bex's patched Hydra build (deploy/hydra, w4/m743): production's image.
# HYDRA_IMAGE=oryd/hydra:v26.2.0 runs the stock release, whose loopback
# matching refuses Claude Code's localhost callback (agent/claude then fails at
# authorize).
HYDRA_VALUES=deploy/gitops/base/values/hydra.values.yaml
HYDRA_IMAGE=${HYDRA_IMAGE:-$(yq -e '.image | .registry + "/" + .repository + ":" + .tag' "$HYDRA_VALUES")}
HYDRA=bexoauth-e2e-hydra
KRATOS=bexoauth-e2e-kratos
DB=bexoauth-e2e-db
NO_HYDRA=bexoauth-e2e-no-hydra # answers to Hydra's name and refuses its port (extra/silent)
# The digest the backend CI suite runs (.github/workflows/backend-test.yml).
DB_IMAGE=postgres:17@sha256:00bac32e99d4924150fa2a55aa5ae7ef0cea493b04f9484af55219ca20152a57
DB_PORT=${DB_PORT:-25499}
CP_PORT=${CP_PORT:-8191} # bex-api's internal listener; 8091 is the dev stacks'
DASH_PORT=${DASH_PORT:-5199}
API_PORT=${API_PORT:-8090}
ISSUER=${ISSUER:-http://localhost:4444}
KRATOS_PUB=${KRATOS_PUBLIC_URL:-http://localhost:4433}
KRATOS_ADM=${KRATOS_ADMIN_URL:-http://localhost:4434}
HYDRA_ADM=${HYDRA_ADMIN_URL:-http://localhost:4445}
DASH=http://localhost:$DASH_PORT
# What a browser sends as Origin: production is https in front of an http
# server, and a production build takes no other scheme.
DASH_ORIGIN=https://localhost:$DASH_PORT
RESOURCE="http://localhost:$API_PORT/mcp"
# The registered agents' callback: https, so a remembered consent and the
# operator-blessed client are answered headless (a loopback or private-use
# callback always shows the consent page: leg extra/native). Never fetched.
CALLBACK=https://agent.example.test/cb
USER_EMAIL=agent-user@bex.co
USER_PASSWORD='e2e-password-123!'
TMP="$(mktemp -d)"
# Kratos and Hydra mount their config from here and run as their own non-root
# user, which cannot read mktemp's 0700 directory under a rootful Docker. Nothing
# in it is secret beyond this run's throwaway values.
chmod 755 "$TMP"
API_PGID="" # set once this run has started bex-api
# What the consent route shows bex-api when it asks whether an address is
# verified. Name a reused bex-api's own.
OPS_TOKEN=${BEX_OPS_ROLE_TOKEN:-$(openssl rand -hex 32)}

# Start a server as its own process group (job control on for the launch), so
# cleanup stops its whole tree and no stale bex-api is left for the next run to
# test (w7/065). Sets LAUNCHED to the group's id, its leader's PID.
launch() { # log dir command...
  local log="$1" dir="$2"
  shift 2
  set -m
  (cd "$dir" && exec "$@") </dev/null >"$log" 2>&1 9>&- &
  LAUNCHED=$!
  set +m
  echo "$LAUNCHED" >>"$TMP/launched"
}

# TERM the group, TERM it again (bex-api drains for ~15s on the first, still
# holding its port, and force-exits on the second), then KILL what is left.
stop_group() { # pgid
  local signal
  for signal in TERM TERM KILL; do
    kill -"$signal" -- "-$1" 2>/dev/null || return 0
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      kill -0 -- "-$1" 2>/dev/null || return 0
      sleep 0.5
    done
  done
}

server_logs() { # the end of each server's log: after a failure in CI, all there is to read
  local name
  for name in "$HYDRA" "$KRATOS"; do
    echo "--- $name"
    docker logs --tail 20 "$name" 2>&1 || true
  done
  for name in bex-api dashboard; do
    [ -f "$TMP/$name.log" ] || continue
    echo "--- $name"
    tail -n 20 "$TMP/$name.log"
  done
}

cleanup() {
  local pgid
  docker rm -f "$HYDRA" "$KRATOS" "$DB" "$NO_HYDRA" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  # The last started first: kube-apiserver does not stop without its etcd.
  for pgid in $(awk '{ all = $0 " " all } END { print all }' "$TMP/launched"); do stop_group "$pgid"; done
  rm -rf "$TMP"
}

# The cleanup is a process of its own, which waits for this script to end, by
# SIGKILL too: the pipe closes once the script and the command it was running
# (a `docker run`, say) are gone. Servers do not hold it (launch).
: >"$TMP/launched"
mkfifo "$TMP/alive"
set -m
(cat "$TMP/alive" && cleanup) </dev/null &
CLEANER=$!
set +m
exec 9>"$TMP/alive"
finish() {
  [ $? = 0 ] || server_logs >&2
  exec 9>&-
  wait "$CLEANER"
}
trap finish EXIT

# start_kube_api: a Kubernetes API holding the bex CRDs, for bex-api's client.
# Leaves its admin kubeconfig in $TMP/kube/config.
start_kube_api() {
  local bin etcd api token
  bin="$(ENVTEST_ASSETS_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/bex-envtest" make -s -C lego/operator setup-envtest | tail -n 1)"
  [ -x "$bin/kube-apiserver" ] || { echo "error: make setup-envtest named no envtest directory: '$bin'" >&2; return 1; }
  # Free ports, picked while both are held so that they differ.
  read -r etcd api < <(python3 -c '
import socket
held = [socket.create_server(("127.0.0.1", 0)) for _ in range(2)]
print(*(s.getsockname()[1] for s in held))')
  token="$(openssl rand -hex 16)"
  echo "$token,admin,admin,system:masters" >"$TMP/kube/tokens"
  openssl genrsa -out "$TMP/kube/sa.key" 2048 2>/dev/null
  launch "$TMP/etcd.log" "$TMP/kube" "$bin/etcd" --data-dir etcd --unsafe-no-fsync \
    --listen-client-urls "http://127.0.0.1:$etcd" --advertise-client-urls "http://127.0.0.1:$etcd" \
    --listen-peer-urls http://127.0.0.1:0
  wait_server "http://127.0.0.1:$etcd/health" 60 "$LAUNCHED" "$TMP/etcd.log"
  launch "$TMP/kube-apiserver.log" "$TMP/kube" "$bin/kube-apiserver" --etcd-servers "http://127.0.0.1:$etcd" \
    --bind-address 127.0.0.1 --secure-port "$api" --cert-dir certs \
    --service-cluster-ip-range 10.0.0.0/24 --authorization-mode RBAC --token-auth-file tokens \
    --service-account-issuer https://kubernetes.default.svc --service-account-key-file sa.key \
    --service-account-signing-key-file sa.key --disable-admission-plugins ServiceAccount
  cat >"$TMP/kube/config" <<YAML
apiVersion: v1
kind: Config
current-context: e2e
contexts: [{ name: e2e, context: { cluster: e2e, user: e2e } }]
clusters: [{ name: e2e, cluster: { server: "https://127.0.0.1:$api", certificate-authority: certs/apiserver.crt } }]
users: [{ name: e2e, user: { token: "$token" } }]
YAML
  CURL_CA_BUNDLE="$TMP/kube/certs/apiserver.crt" wait_server "https://127.0.0.1:$api/readyz" 90 "$LAUNCHED" "$TMP/kube-apiserver.log"
  "$bin/kubectl" --kubeconfig "$TMP/kube/config" create -f lego/operator/config/crd/bases >/dev/null
  "$bin/kubectl" --kubeconfig "$TMP/kube/config" wait --for condition=Established --timeout 60s crd --all >/dev/null
}

for image in "$HYDRA_IMAGE" "$KRATOS_IMAGE" "$DB_IMAGE"; do
  docker image inspect "$image" >/dev/null 2>&1 || pull_images "$image"
done

echo "-> 1/14 hydra (in-memory, production's client settings, login/consent -> dashboard :$DASH_PORT)..."
# Production's Hydra, bex's build of v26.2.0 (ADR012 §8d). Not v2.2.0, the earlier pin
# (w7/065): its in-memory store answers a read or write that overlaps another
# with 400 "Unable to serialize access due to a concurrent update", which
# reached bex-api's key list as a 500 in about one run in three.
mkdir "$TMP/hydra"
yq -e .hydra.config "$HYDRA_VALUES" >"$TMP/hydra/hydra.yaml"
docker network create "$NET" >/dev/null 2>&1 || true
docker rm -f "$HYDRA" >/dev/null 2>&1 || true
docker run -d --name "$HYDRA" --network "$NET" --network-alias hydra \
  -p 127.0.0.1:4444:4444 -p 127.0.0.1:4445:4445 \
  -v "$TMP/hydra:/etc/config/hydra" \
  -e DSN=memory \
  -e URLS_SELF_ISSUER=$ISSUER \
  -e URLS_LOGIN=$DASH/auth/login \
  -e URLS_CONSENT=$DASH/auth/consent \
  -e URLS_DEVICE_VERIFICATION=$DASH/auth/device \
  -e URLS_DEVICE_SUCCESS=$DASH/auth/device/success \
  -e SECRETS_SYSTEM=e2e-only-system-secret-32-chars-x \
  -e OIDC_SUBJECT_IDENTIFIERS_PAIRWISE_SALT=e2e-only-pairwise-salt \
  "$HYDRA_IMAGE" serve all --dev -c /etc/config/hydra/hydra.yaml >/dev/null
wait_http "$HYDRA_ADM/health/ready"

echo "-> 2/14 kratos (in-memory, native oauth2_provider -> hydra admin)..."
mkdir "$TMP/kratos"
yq -e '.kratos.identitySchemas["identity.schema.json"]' deploy/gitops/base/values/kratos.values.yaml \
  >"$TMP/kratos/identity.schema.json"
cat >"$TMP/kratos/kratos.yaml" <<YAML
dsn: memory
serve:
  public:
    base_url: $KRATOS_PUB/
    cors:
      enabled: true
      allowed_origins: [$DASH]
      allow_credentials: true
  admin:
    base_url: http://kratos:4434/
# The whole point of w4/m9: Kratos itself accepts Hydra login challenges.
oauth2_provider:
  url: http://hydra:4445
  override_return_to: $(production oauth2_provider.override_return_to)
selfservice:
  default_browser_return_url: $DASH/
  allowed_return_urls: [$DASH, $ISSUER]
  methods: $(production selfservice.methods)
  flows:
    login:
      ui_url: $DASH/auth/login
      after: $(production selfservice.flows.login.after)
    settings:
      ui_url: $DASH/settings
    registration:
      enabled: true
      ui_url: $DASH/auth/sign-up
    error:
      ui_url: $DASH/auth/error
identity:
  default_schema_id: default
  schemas: [{ id: default, url: file:///etc/config/kratos/identity.schema.json }]
# A session owes the second factor its account has.
session:
  whoami: $(production session.whoami)
secrets:
  cookie: [e2e-only-cookie-secret-32-chars-xx]
  cipher: [e2e-only-cipher-secret-32-chars!]
YAML
# Production's Kratos, v26.2.0. It answers leg 13's signed-in shortcut
# differently from v1.3.1, the earlier pin (see kratos_login, w7/073).
docker rm -f "$KRATOS" >/dev/null 2>&1 || true
docker run -d --name "$KRATOS" --network "$NET" --network-alias kratos \
  -p 127.0.0.1:4433:4433 -p 127.0.0.1:4434:4434 \
  -v "$TMP/kratos:/etc/config/kratos" \
  "$KRATOS_IMAGE" serve -c /etc/config/kratos/kratos.yaml --dev --watch-courier=false >/dev/null
wait_http "$KRATOS_PUB/health/ready"

echo "-> 3/14 bex-api (issuer + resource configured)..."
if curl -sf -o /dev/null "http://localhost:$API_PORT/healthz"; then
  # Deliberate: a bex-api already on the port (one with the control-plane store,
  # say) is the one under test. Say so, since nothing here configured it.
  echo "  ! reusing the bex-api already listening on :$API_PORT (not started by this run)"
else
  mkdir -m 700 "$TMP/kube"
  if [ -n "${BEX_KUBE_CONTEXT:-}" ]; then
    kubectl config view --raw --minify --flatten --context "$BEX_KUBE_CONTEXT" >"$TMP/kube/config"
    kubectl --kubeconfig "$TMP/kube/config" get crd apps.app.bex.co >/dev/null
  else
    start_kube_api
  fi
  docker rm -f "$DB" >/dev/null 2>&1 || true
  docker run -d --name "$DB" -e POSTGRES_PASSWORD=pw -p "127.0.0.1:$DB_PORT:5432" "$DB_IMAGE" >/dev/null
  # Built meanwhile, so the readiness wait below times the start, not a compile.
  (cd lego/backend && go build -o "$TMP/bex-api" ./cmd/api)
  for _ in $(seq 1 30); do docker exec "$DB" pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1 && break; sleep 1; done
  # BEX_ALLOW_INSECURE_AUTHZ=1: no OpenFGA here, and the store refuses to start
  # without it otherwise; the one test user is its workspace's only member.
  # BEX_OAUTH_REQUIRE_AUDIENCE=1 and the platform registry are production's
  # (lego/operator/config/api/deployment.yaml): a human token without the
  # resource as its audience passes only for the official Render CLI.
  # Kept for extra/all, which runs an operator command as in this pod.
  API_ENV=(KUBECONFIG="$TMP/kube/config" BEX_HYDRA_ADMIN_URL="$HYDRA_ADM" BEX_KRATOS_URL="$KRATOS_PUB"
    BEX_KRATOS_ADMIN_URL="$KRATOS_ADM" BEX_OAUTH_ISSUER="$ISSUER" BEX_OAUTH_RESOURCE="$RESOURCE"
    BEX_OAUTH_REQUIRE_AUDIENCE=1 BEX_OAUTH_PLATFORM_CLIENTS=429024F5E608930E2A65EF92591A25CC
    BEX_CP_DB_URI="postgres://postgres:pw@127.0.0.1:$DB_PORT/postgres?sslmode=disable"
    BEX_CP_ADDR="127.0.0.1:$CP_PORT" BEX_CP_TOKEN="e2e-cp-$(openssl rand -hex 16)" BEX_OPS_ROLE_TOKEN="$OPS_TOKEN"
    BEX_ALLOW_INSECURE_AUTHZ=1 BEX_API_ADDR="127.0.0.1:$API_PORT")
  launch "$TMP/bex-api.log" lego/backend env "${API_ENV[@]}" "$TMP/bex-api"
  API_PGID="$LAUNCHED"
  wait_http "http://localhost:$API_PORT/healthz" 60
fi

echo "-> 4/14 dashboard, a production build (consent route) on :$DASH_PORT..."
if curl -sf -o /dev/null "$DASH/"; then
  echo "  ! reusing the dashboard already serving $DASH (not started by this run)"
else
  # Not the dev server: production serves a build, which also needs none of the
  # host's inotify instances. Every VITE_ URL is set, so none comes from a
  # dashboard/.env.
  [ -d dashboard/node_modules ] || (cd dashboard && yarn install --immutable)
  (cd dashboard && env VITE_KRATOS_PUBLIC_URL="$KRATOS_PUB" VITE_KRATOS_SSR_URL="$KRATOS_PUB" \
    VITE_API_URL="http://localhost:$API_PORT/graphql" VITE_SSR_API_URL="http://localhost:$API_PORT/graphql" \
    VITE_OAUTH_ISSUER="$ISSUER" DASHBOARD_OUTPUT_DIR="$TMP/dashboard" yarn build) >"$TMP/build.log" 2>&1 ||
    { echo "error: the dashboard does not build:" >&2; tail -n 40 "$TMP/build.log" >&2; exit 1; }
  # As in production, the consent route asks bex-api whether the address is
  # verified before any accept, trusted clients included.
  # OAUTH_PLATFORM_CLIENTS names bex's own apps for the consent page, as in
  # dashboard/deploy/deployment.yaml.
  launch "$TMP/dashboard.log" "$TMP/dashboard" env NODE_ENV=production HOST=127.0.0.1 PORT="$DASH_PORT" \
    HYDRA_ADMIN_URL="$HYDRA_ADM" HYDRA_PUBLIC_URL="$ISSUER" \
    OAUTH_PLATFORM_CLIENTS=429024F5E608930E2A65EF92591A25CC,bex-mobile,bex-desktop \
    BEX_IDENTITY_CLAIMS_URL="http://localhost:$CP_PORT/internal/identity-claims" BEX_OPS_ROLE_TOKEN="$OPS_TOKEN" \
    node server/index.mjs
  wait_server "$DASH/auth/consent" 90 "$LAUNCHED" "$TMP/dashboard.log"
fi

echo "-> 5/14 RFC 9728 discovery on bex-api..."
meta="$(curl -sf "http://localhost:$API_PORT/.well-known/oauth-protected-resource")"
echo "$meta" | python3 -c "
import sys, json
m = json.load(sys.stdin)
assert m['resource'] == '$RESOURCE', m
assert '$ISSUER' in m['authorization_servers'], m
assert {'bex.read', 'bex.write', 'bex.sensitive'} <= set(m.get('scopes_supported', [])), m
print('  ✓ metadata advertises the issuer and granular scopes')
"
www="$(curl -s -o /dev/null -D - "http://localhost:$API_PORT/mcp" | grep -i '^www-authenticate' | tr -d '\r')"
grep -q 'resource_metadata=' <<<"$www" || { echo "error: 401 lacks resource_metadata: $www" >&2; exit 1; }
echo "  ✓ 401 WWW-Authenticate carries resource_metadata"

# --- the browser, in shell -----------------------------------------------------
VERIFIER="dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
CHALLENGE="E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

create_client() { # client_name [scope] -> client_id on stdout (public, PKCE, consent shown)
  local name="$1" scope="${2:-openid offline_access bex.read}" code
  code="$(curl -s -o "$TMP/client.json" -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{
    "client_name": "'"$name"'",
    "redirect_uris": ["'"$CALLBACK"'"],
    "grant_types": ["authorization_code", "refresh_token"],
    "response_types": ["code"],
    "token_endpoint_auth_method": "none",
    "scope": "'"$scope"'",
    "audience": ["'"$RESOURCE"'"]
  }' "$HYDRA_ADM/admin/clients")"
  [ "$code" = "201" ] || { echo "error: creating client '$name' returned $code: $(cat "$TMP/client.json")" >&2; return 1; }
  python3 -c "import json;print(json.load(open('$TMP/client.json'))['client_id'])"
}

client_ids() { # every client id Hydra holds, sorted
  curl -sf "$HYDRA_ADM/admin/clients?page_size=500" |
    python3 -c "import sys,json; print('\n'.join(sorted(c['client_id'] for c in json.load(sys.stdin))))"
}

# The public registration endpoint is off: a well-formed registration is
# refused and leaves Hydra's clients as they were.
assert_registration_closed() {
  local before code
  before="$(client_ids)"
  code="$(curl -s -o "$TMP/register.json" -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{
    "client_name": "registration check (e2e)",
    "redirect_uris": ["'"$CALLBACK"'"],
    "grant_types": ["authorization_code", "refresh_token"],
    "response_types": ["code"],
    "token_endpoint_auth_method": "none"
  }' "$ISSUER/oauth2/register")"
  [ "$code" = "404" ] || { echo "error: the registration endpoint answered $code, want 404: $(cat "$TMP/register.json")" >&2; return 1; }
  [ "$(client_ids)" = "$before" ] || { echo "error: a refused registration changed Hydra's clients" >&2; return 1; }
}

# A client URL that Hydra would fetch must name a public address, whoever
# creates the client. Hydra itself listens on the address used here.
assert_private_client_url_refused() {
  local code
  code="$(curl -s -o "$TMP/private-url.json" -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{
    "client_name": "private address check (e2e)",
    "redirect_uris": ["'"$CALLBACK"'"],
    "token_endpoint_auth_method": "none",
    "request_uris": ["http://127.0.0.1:4445/health/ready"]
  }' "$HYDRA_ADM/admin/clients")"
  [ "$code" = "400" ] && python3 -c "import json; r=json.load(open('$TMP/private-url.json')); assert r.get('error') == 'invalid_client_metadata', r" ||
    { echo "error: a client URL on a private address answered $code: $(cat "$TMP/private-url.json")" >&2; return 1; }
}

qparam() { # url param -> value on stdout ("" when absent)
  python3 -c "
from urllib.parse import urlparse, parse_qs
print(parse_qs(urlparse('$1').query).get('$2', [''])[0])
"
}

# The dashboard's own redirects name a path, which a browser resolves.
resolve() { # url location -> absolute url on stdout
  python3 -c 'import sys, urllib.parse as u; print(u.urljoin(*sys.argv[1:]))' "$1" "$2"
}

# Walk redirects like a browser would, with a cookie jar, stopping at the agent's
# callback (a refused loopback — never actually fetched) or at any page that
# renders (login page, consent page). The final URL lands on stdout; the last
# fetched body in $TMP/page.html. Every URL fetched is appended to
# $TMP/follow.chain, so a leg can assert a hop the browser passed through.
follow() { # url jar [callback] -> final url on stdout
  local url="$1" jar="$2" callback="${3:-$CALLBACK}" loc
  for _ in $(seq 1 8); do
    case "$url" in "$callback"*) break ;; esac
    echo "$url" >>"$TMP/follow.chain"
    curl -s -o "$TMP/page.html" -D "$TMP/page.head" -c "$jar" -b "$jar" "$url"
    loc="$(grep -i '^location:' "$TMP/page.head" | tr -d '\r' | cut -d' ' -f2 | tail -1)"
    [ -z "$loc" ] && break
    url="$(resolve "$url" "$loc")"
  done
  echo "$url"
}

# The dashboard login page's exact call (use-ory-flow.ts): create a browser login
# flow bound to the challenge — return_to and all — then submit the password form.
# Success answers 422 browser_location_change_required -> Hydra's continue URL
# (Kratos accepted the login challenge natively — the w4/m9 crux).
#
# A browser that already holds a Kratos session, and that Hydra remembers (Hydra's
# login request says `skip`), never sees a form: Kratos accepts the challenge
# outright against that session before it answers. v26.2.0 then answers this
# AJAX call with HTTP 400 `session_already_available` (v1.3.1 answered 200 and a
# body of literally `null`). No flow, no redirect, nothing to render. The page
# must hand the challenge back to Kratos as a *browser* request (no `Accept:
# application/json`), which 303s straight to Hydra's continue URL; that is what
# use-ory-flow.ts does with both answers (`bootstrapViaKratos`), and what leg 13
# exercises. Before w4/m17 the page rendered the null and sat on its skeleton
# forever, so an already-signed-in user could not connect an agent at all.
#
# Hydra remembers a browser from its first login challenge on: Kratos accepts
# every challenge with `remember` for the session's lifespan. A browser with a
# live session Hydra does not remember never gets here: the login page's server
# accepts its challenge first (w7/079). Kratos's re-authentication form
# (`refresh`) is left for a client that asked for a fresh login (`prompt=login`)
# or a recent one (`max_age`).
#
# Records which shape Kratos answered with in $TMP/login_mode, so a leg can assert
# the path it took rather than just its outcome.
kratos_login() { # login_challenge jar -> continue url on stdout
  local challenge="$1" jar="$2" flow mode submit cont url
  url="$KRATOS_PUB/self-service/login/browser?login_challenge=$challenge&return_to=$DASH/"
  flow="$(curl -s -c "$jar" -b "$jar" -H 'Accept: application/json' "$url")"
  mode="$(echo "$flow" | python3 -c '
import sys, json
f = json.load(sys.stdin)
if (f.get("error") or {}).get("id") == "session_already_available":
    print("signed-in-shortcircuit")
else:
    print("reauth-form" if f.get("refresh") else "password-form")
')"
  echo "$mode" >"$TMP/login_mode"

  if [ "$mode" = signed-in-shortcircuit ]; then
    cont="$(curl -s -o /dev/null -D - -c "$jar" -b "$jar" "$url" \
      | grep -i '^location:' | tr -d '\r' | cut -d' ' -f2 | tail -1)"
    [ -n "$cont" ] || { echo "error: Kratos did not redirect the browser-shaped login: $url" >&2; return 1; }
    echo "$cont"; return 0
  fi

  submit="$(password_submit "$flow" "$jar")"
  cont="$(echo "$submit" | python3 -c "import sys,json;print(json.load(sys.stdin).get('redirect_browser_to',''))")"
  [ -n "$cont" ] || { echo "error: login did not yield a continue URL: $submit" >&2; return 1; }
  echo "$cont"
}

# Submit a Kratos login flow's password form with the test user's credentials,
# as Ory Elements does. The response body lands on stdout.
password_submit() { # flow_json jar [curl option...]
  local action csrf
  action="$(echo "$1" | python3 -c "import sys,json;print(json.load(sys.stdin)['ui']['action'])")"
  csrf="$(echo "$1" | python3 -c "
import sys, json
f = json.load(sys.stdin)
print(next(n['attributes']['value'] for n in f['ui']['nodes'] if n['attributes'].get('name') == 'csrf_token'))
")"
  curl -s "${@:3}" -c "$2" -b "$2" -H 'Accept: application/json' -H 'Content-Type: application/json' \
    -d "{\"method\":\"password\",\"identifier\":\"$USER_EMAIL\",\"password\":\"$USER_PASSWORD\",\"csrf_token\":\"$csrf\"}" \
    "$action"
}

# Sign a browser in at the dashboard's own login page: no login challenge.
session_sign_in() { # jar
  local flow submit
  flow="$(curl -s -c "$1" -b "$1" -H 'Accept: application/json' "$KRATOS_PUB/self-service/login/browser?return_to=$DASH/")"
  submit="$(password_submit "$flow" "$1")"
  echo "$submit" | python3 -c "import sys,json; assert json.load(sys.stdin)['session']['active']" ||
    { echo "error: the dashboard sign-in did not yield a session: $(echo "$submit" | head -c 300)" >&2; return 1; }
}

# The same for a fresh browser, which Hydra has then never seen (w7/079).
dashboard_sign_in() { # jar
  session_sign_in "$1" || return 1
  grep -q ory_hydra_session "$1" && { echo "error: a dashboard sign-in left a Hydra login cookie" >&2; return 1; }
  return 0
}

# One authorization, driven as a browser: authorize -> (login if Hydra asks) ->
# wherever the consent route sends us. Final URL on stdout: either the agent's
# callback (consent was headless) or the consent page (a human must decide).
# `extra` is appended to the authorize query as given (`&prompt=login`).
authorize() { # client_id state jar [scope] [extra] -> final url on stdout
  local client="$1" state="$2" jar="$3" scope="${4:-openid+offline_access+bex.read}" extra="${5:-}" final
  final="$(follow "$ISSUER/oauth2/auth?client_id=$client&response_type=code&scope=$scope&redirect_uri=$CALLBACK&state=$state&code_challenge=$CHALLENGE&code_challenge_method=S256&audience=$RESOURCE$extra" "$jar")"
  login_if_asked "$final" "$jar"
}

# When Hydra sent the browser to the dashboard's login page, sign in through
# Kratos and follow on from there (to `callback`, default $CALLBACK).
login_if_asked() { # url jar [callback] -> final url on stdout
  local final="$1" jar="$2" callback="${3:-}" challenge cont
  case "$final" in
    "$DASH/auth/login"*)
      challenge="$(qparam "$final" login_challenge)"
      [ -n "$challenge" ] || { echo "error: login page without a login_challenge: $final" >&2; return 1; }
      cont="$(kratos_login "$challenge" "$jar")"
      final="$(follow "$cont" "$jar" "$callback")"
      ;;
  esac
  echo "$final"
}

# Post the consent page's own form back to it, exactly as the browser does:
# same-origin POST carrying the challenge-bound CSRF token the page embedded.
form_field() { # name -> the value of that hidden input in $TMP/page.html
  python3 -c "
import re, sys
html = open('$TMP/page.html').read()
m = re.search(r'name=\"$1\"[^>]*value=\"([^\"]+)\"', html)
print(m.group(1) if m else '')
"
}

form_url() { # -> where the form in $TMP/page.html posts to, absolute
  resolve "$DASH/auth/consent" "$(python3 -c "
import html, re
m = re.search(r'<form[^>]* action=\"([^\"]*)\"', open('$TMP/page.html').read())
print(html.unescape(m.group(1)) if m else '')
")"
}

consent_decide() { # decision jar [callback] -> final url on stdout (page.html must hold the consent page)
  local decision="$1" jar="$2" callback="${3:-$CALLBACK}" challenge csrf loc
  challenge="$(form_field consent_challenge)"
  csrf="$(form_field csrf_token)"
  [ -n "$challenge" ] && [ -n "$csrf" ] || { echo "error: consent page carried no challenge/csrf form fields" >&2; return 1; }
  curl -s -o /dev/null -D "$TMP/decide.head" -c "$jar" -b "$jar" -X POST \
    -H "Origin: $DASH_ORIGIN" \
    --data-urlencode "consent_challenge=$challenge" \
    --data-urlencode "csrf_token=$csrf" \
    --data-urlencode "decision=$decision" \
    "$(form_url)"
  loc="$(grep -i '^location:' "$TMP/decide.head" | tr -d '\r' | cut -d' ' -f2 | tail -1)"
  [ -n "$loc" ] || { echo "error: consent decision did not redirect: $(head -1 "$TMP/decide.head")" >&2; return 1; }
  follow "$(resolve "$DASH/auth/consent" "$loc")" "$jar" "$callback"
}

expect_at() { # expected-url-prefix actual-url what-went-wrong
  case "$2" in "$1"*) return 0 ;; esac
  echo "error: $3: $2" >&2
  exit 1
}

# Hydra answers a refused consent on the same callback (error=access_denied), so
# a callback without a code fails here with its reason, not at Hydra as
# invalid_grant for an empty code (w7/065).
exchange() { # callback_url client_id -> access token on stdout
  local code
  code="$(qparam "$1" code)"
  [ -n "$code" ] || {
    echo "error: the callback carries no code: error=$(qparam "$1" error) ($(qparam "$1" error_description))" >&2
    return 1
  }
  curl -s -X POST -d "grant_type=authorization_code&code=$code&redirect_uri=$CALLBACK&client_id=$2&code_verifier=$VERIFIER" \
    "$ISSUER/oauth2/token" | python3 -c "
import sys, json
t = json.loads(sys.stdin.read() or '{}')
if 'access_token' not in t:
    sys.exit('token exchange failed: ' + json.dumps(t))
print(t['access_token'])
"
}

assert_bearer_works() { # access_token
  local status
  status="$(curl -s -o "$TMP/api.out" -w '%{http_code}' -H "Authorization: Bearer $1" "http://localhost:$API_PORT/v1/services")"
  [ "$status" = "200" ] || { echo "error: bex-api with Bearer returned $status: $(cat "$TMP/api.out")" >&2; return 1; }
  # The MCP endpoint is the token's audience — it must no longer answer 401.
  # An authorized GET holds Render's server-to-client event stream open
  # (w37/m990), so read the status and hang up.
  status="$(curl -s -m 5 -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $1" "$RESOURCE" || true)"
  [ "$status" != "401" ] || { echo "error: /mcp still 401s with the granted token" >&2; return 1; }
}

echo "-> 6/14 registration is closed; the operator creates three public PKCE clients..."
assert_registration_closed
assert_private_client_url_refused
TRUSTED_CLIENT="$(create_client 'claude-code-shaped agent (e2e)')"
CONSENT_CLIENT="$(create_client 'unblessed agent (e2e)')"
DENIED_CLIENT="$(create_client 'unwelcome agent (e2e)')"
echo "  ✓ POST /oauth2/register answers 404 and creates no client; a client URL on a private address is refused"
echo "  ✓ created 3 clients through the admin API (none blessed yet)"

echo "-> 7/14 operator blesses ONE client (skip_consent) + creates the test user..."
# An operator marking an agent trusted is an admin action — the headless path.
# The other two clients stay unblessed: since w4/m16 that is no longer a dead
# end, it is the self-serve consent path.
curl -sf -X PATCH -H 'Content-Type: application/json' \
  -d '[{"op":"replace","path":"/skip_consent","value":true}]' \
  "$HYDRA_ADM/admin/clients/$TRUSTED_CLIENT" >/dev/null
create_identity() { # email -> the id of a person with $USER_PASSWORD, whose address is verified
  curl -sf -X POST -H 'Content-Type: application/json' -d '{
    "schema_id": "default",
    "traits": { "email": "'"$1"'" },
    "credentials": { "password": { "config": { "password": "'"$USER_PASSWORD"'" } } },
    "verifiable_addresses": [{ "value": "'"$1"'", "verified": true, "via": "email", "status": "completed" }]
  }' "$KRATOS_ADM/admin/identities" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])'
}
create_identity "$USER_EMAIL" >/dev/null
echo "  ✓ $TRUSTED_CLIENT trusted, identity created"

echo "-> agent/seed the agents' client ids via scripts/ops/auth-bootstrap-client.sh (w4/m743 t002, w4/m629)..."
# Every secret is set, so the script never reads .env.
HYDRA_ADMIN_URL=$HYDRA_ADM BEX_OAUTH_RESOURCE="$RESOURCE" \
  BEX_BOOTSTRAP_CLIENT_SECRET=e2e-only-bootstrap-secret \
  BEX_OBS_OAUTH_CLIENT_SECRET=e2e-only-obs-secret \
  BEX_OPENSTATUS_OAUTH_CLIENT_SECRET=e2e-only-openstatus-secret \
  BEX_FORUM_OAUTH_CLIENT_SECRET=e2e-only-forum-secret \
  bash scripts/ops/auth-bootstrap-client.sh >"$TMP/bootstrap.log" 2>&1 ||
  { echo "error: seeding the platform clients failed: $(tail -3 "$TMP/bootstrap.log")" >&2; exit 1; }
for client in claude codex cursor pi vscode zed; do
  curl -sf "$HYDRA_ADM/admin/clients/$client" | python3 -c "
import sys, json
c = json.load(sys.stdin)
assert c['audience'] == ['$RESOURCE'], c['audience']
assert c['token_endpoint_auth_method'] == 'none', c
assert c['skip_consent'] is False, c
" || { echo "error: $client is not a public, consented client of $RESOURCE" >&2; exit 1; }
done
echo "  ✓ claude, codex, cursor, pi, vscode and zed are public PKCE clients of $RESOURCE, with consent shown"

# agent_authorize <client> <redirect> <scope> <state> <jar> [extra] -> final url
# on stdout: the authorize request a Render-id client builds (no `audience`),
# then login if Hydra asks, then wherever consent sends the browser.
agent_authorize() {
  local client="$1" redirect="$2" scope="$3" state="$4" jar="$5" extra="${6:-}" url final
  url="$ISSUER/oauth2/auth?response_type=code&client_id=$client&code_challenge=$CHALLENGE&code_challenge_method=S256"
  url+="&redirect_uri=$(python3 -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.argv[1], safe=""))' "$redirect")"
  url+="&state=$state&scope=$scope$extra"
  final="$(login_if_asked "$(follow "$url" "$jar" "$redirect")" "$jar" "$redirect")" || return 1
  # An authorization the consent route restarts passes the login page again.
  login_if_asked "$final" "$jar" "$redirect"
}

# agent_token <callback url> <client> <redirect> -> the token response's JSON in
# $TMP/agent-token.json; the code exchange carries `resource` as the clients do.
agent_token() {
  local code
  code="$(qparam "$1" code)"
  [ -n "$code" ] || { echo "error: the callback carries no code: error=$(qparam "$1" error) ($(qparam "$1" error_description))" >&2; return 1; }
  curl -s -X POST --data-urlencode grant_type=authorization_code --data-urlencode "code=$code" \
    --data-urlencode "redirect_uri=$3" --data-urlencode "client_id=$2" \
    --data-urlencode "code_verifier=$VERIFIER" --data-urlencode "resource=$RESOURCE" \
    "$ISSUER/oauth2/token" >"$TMP/agent-token.json"
  python3 -c "import json,sys; t=json.load(open('$TMP/agent-token.json')); sys.exit(0 if t.get('access_token') and t.get('refresh_token') else 'token response: '+json.dumps(t))"
}
token_field() { python3 -c "import json; print(json.load(open('$TMP/agent-token.json'))['$1'])"; }

# assert_agent_token <access token> <what> [mcp url]: Hydra introspects it as bound to
# the resource with every bex.* capability, and an MCP list_workspaces call
# answers 200 with a result (no 401, no insufficient_token_scope).
assert_agent_token() {
  local status url="${3:-$RESOURCE}"
  curl -sf -X POST --data-urlencode "token=$1" "$HYDRA_ADM/admin/oauth2/introspect" | python3 -c "
import sys, json
t = json.load(sys.stdin)
assert t.get('active'), t
assert '$RESOURCE' in (t.get('aud') or []), 'aud: %r' % t.get('aud')
assert {'bex.read', 'bex.write', 'bex.sensitive', 'bex.cloud_agents'} <= set(t.get('scope', '').split()), t.get('scope')
" || { echo "error: $2: the token is not bound to $RESOURCE with every bex.* capability" >&2; return 1; }
  status="$(curl -s -o "$TMP/agent-mcp.out" -w '%{http_code}' -H "Authorization: Bearer $1" \
    -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -H "Mcp-Session-Id: $(bex_mcp_session curl -H "Authorization: Bearer $1" "$url")" \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}' "$url")"
  [ "$status" = "200" ] && ! grep -q '"isError":true' "$TMP/agent-mcp.out" ||
    { echo "error: $2: $url list_workspaces answered $status: $(head -c 300 "$TMP/agent-mcp.out")" >&2; return 1; }
}

# agent_refresh <client> -> a new access token in $TMP/agent-token.json, after
# Hydra re-checks the granted audience against the client's list.
agent_refresh() {
  curl -s -X POST --data-urlencode grant_type=refresh_token --data-urlencode "refresh_token=$(token_field refresh_token)" \
    --data-urlencode "client_id=$1" --data-urlencode "resource=$RESOURCE" \
    "$ISSUER/oauth2/token" >"$TMP/agent-refresh.json"
  python3 -c "import json,sys; t=json.load(open('$TMP/agent-refresh.json')); sys.exit(0 if t.get('access_token') else 'refresh response: '+json.dumps(t))" ||
    { echo "error: $1's refresh failed" >&2; return 1; }
  mv "$TMP/agent-refresh.json" "$TMP/agent-token.json"
}

refresh_stopped() { # client what
  agent_refresh "$1" 2>/dev/null && { echo "error: $2 still refreshes" >&2; return 1; }
  return 0
}

assert_active() { # access_token what
  curl -sf -X POST --data-urlencode "token=$1" "$HYDRA_ADM/admin/oauth2/introspect" |
    python3 -c "import sys,json; assert json.load(sys.stdin).get('active')" ||
    { echo "error: $2 is not active" >&2; return 1; }
}

claude_grants() { # scope -> how many approvals of claude with it the audit log holds
  docker exec "$DB" psql -U postgres -At -c "SELECT count(*) FROM audit_events WHERE verb = 'oauth.GrantAccess' AND target = 'oauth-client:claude' AND '$1' = ANY (oauth_grant_scopes)"
}

# approve_audited <jar> <callback> <scope> -> final url on stdout: approve
# claude's consent page, and see one more approval with that scope audited.
# Hydra lists a consent only once the browser is back there, after the approval
# was reported, so the row can follow it by a few seconds. A bex-api this run did
# not start keeps its rows elsewhere.
approve_audited() {
  local before final
  [ -z "$API_PGID" ] || before="$(claude_grants "$3")"
  final="$(consent_decide approve "$1" "$2")" || return 1
  echo "$final"
  [ -n "$API_PGID" ] || return 0
  for _ in $(seq 1 20); do
    [ "$(claude_grants "$3")" -gt "$before" ] && return 0
    sleep 1
  done
  echo "error: claude's approval on $2 is not in the audit log" >&2
  return 1
}

# A random port each, as each client listens on one.
loopback_port() { python3 -c 'import random; print(random.randint(49152, 65535))'; }

echo "-> agent/claude as Claude Code: --client-id claude, http://localhost:<random>/callback..."
CLAUDE_REDIRECT="http://localhost:$(loopback_port)/callback"
JAR_CLAUDE="$TMP/claude.jar"
final="$(agent_authorize claude "$CLAUDE_REDIRECT" "bex.read+bex.write+bex.sensitive+bex.cloud_agents+offline_access" \
  state-claude-code "$JAR_CLAUDE" "&prompt=consent&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "Claude Code's authorize did not reach the consent page (a stock Hydra refuses its localhost callback)"
grep -q 'Claude is not owned or operated by bex' "$TMP/page.html" || { echo "error: the consent page does not say Claude is not bex's" >&2; exit 1; }
final="$(consent_decide approve "$JAR_CLAUDE" "$CLAUDE_REDIRECT")"
expect_at "$CLAUDE_REDIRECT" "$final" "approve did not reach Claude Code's callback"
agent_token "$final" claude "$CLAUDE_REDIRECT"
assert_agent_token "$(token_field access_token)" "claude"
agent_refresh claude
assert_agent_token "$(token_field access_token)" "claude after a refresh"
echo "  ✓ consent -> token bound to $RESOURCE -> /mcp 200 -> refresh -> /mcp 200"

echo "-> agent/codex as Codex: --oauth-client-id codex, http://127.0.0.1:<random>/callback/<id>..."
CODEX_ID="$(printf '%s' "$RESOURCE" | openssl dgst -sha256 -binary | head -c 9 | openssl base64 -A | tr '+/' '-_' | tr -d '=')"
CODEX_REDIRECT="http://127.0.0.1:$(loopback_port)/callback/$CODEX_ID"
JAR_CODEX="$TMP/codex.jar"
# Codex 0.163.0 asks for the authorization server's scopes_supported, which
# names no bex.* capability; the consent page lists the four it is granted.
final="$(agent_authorize codex "$CODEX_REDIRECT" "offline_access+offline+openid" state-codex "$JAR_CODEX" "&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "Codex's authorize did not reach the consent page"
grep -q 'bex.sensitive' "$TMP/page.html" || { echo "error: Codex's consent page does not list the capabilities it is granted" >&2; exit 1; }
final="$(consent_decide approve "$JAR_CODEX" "$CODEX_REDIRECT")"
expect_at "$CODEX_REDIRECT" "$final" "approve did not reach Codex's callback"
agent_token "$final" codex "$CODEX_REDIRECT"
assert_agent_token "$(token_field access_token)" "codex"
agent_refresh codex
assert_agent_token "$(token_field access_token)" "codex after a refresh"
echo "  ✓ consent lists bex.* -> token bound to $RESOURCE -> /mcp 200 -> refresh -> /mcp 200"

echo "-> agent/cursor, agent/pi and agent/vscode-zed with each client's own callback and scopes..."
CAPABILITIES="bex.read+bex.write+bex.sensitive+bex.cloud_agents"
JAR_FIXED="$TMP/fixed.jar"
VSCODE_WEB=https://vscode.dev/redirect # never fetched: follow stops at the callback
# Zed asks for no offline_access; the consent page lists it all the same.
for target in "cursor cursor://anysphere.cursor-mcp/oauth/callback $CAPABILITIES+offline_access Cursor" \
  "pi http://127.0.0.1:$(loopback_port)/callback $CAPABILITIES+offline_access Pi" \
  "vscode http://127.0.0.1:$(loopback_port)/ $CAPABILITIES+offline_access VS.Code" \
  "vscode $VSCODE_WEB $CAPABILITIES+offline_access VS.Code" \
  "zed http://127.0.0.1:$(loopback_port)/callback $CAPABILITIES Zed"; do
  read -r client redirect scope name <<<"$target"
  final="$(agent_authorize "$client" "$redirect" "$scope" "state-fixed-$client" "$JAR_FIXED" "&resource=$RESOURCE")"
  expect_at "$DASH/auth/consent" "$final" "$client's authorize to $redirect did not reach the consent page"
  grep -q "$name" "$TMP/page.html" || { echo "error: the consent page does not name $name" >&2; exit 1; }
  grep -q 'offline_access' "$TMP/page.html" || { echo "error: $client's consent page does not list offline_access" >&2; exit 1; }
  final="$(consent_decide approve "$JAR_FIXED" "$redirect")"
  expect_at "$redirect" "$final" "approve did not reach $client's callback"
  agent_token "$final" "$client" "$redirect"
  assert_agent_token "$(token_field access_token)" "$client"
  agent_refresh "$client"
  assert_agent_token "$(token_field access_token)" "$client after a refresh"
  assert_agent_token "$(token_field access_token)" "$client" "$RESOURCE/cloud-agents"
done
final="$(agent_authorize vscode "$VSCODE_WEB" "$CAPABILITIES+offline_access" state-vscode-again "$JAR_FIXED" "&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "a remembered approval on $VSCODE_WEB was accepted without the member"
echo "  ✓ cursor, pi, vscode (loopback and vscode.dev) and zed: consent -> token -> /mcp 200 -> refresh -> /mcp and /mcp/cloud-agents 200; vscode.dev asks again"

echo "-> agent/refusals: another server's resource, an unregistered callback path..."
# The browser is signed in and claude's consent is not remembered for this
# resource request: the consent route answers it at the callback.
final="$(agent_authorize claude "$CLAUDE_REDIRECT" "bex.read+offline_access" state-wrong-resource "$JAR_CLAUDE" \
  "&prompt=consent&resource=https://mcp.render.com/mcp")"
expect_at "$CLAUDE_REDIRECT" "$final" "a foreign resource did not come back to the callback"
[ "$(qparam "$final" error)" = "invalid_target" ] && [ -z "$(qparam "$final" code)" ] ||
  { echo "error: a foreign resource was not refused with invalid_target: $final" >&2; exit 1; }
WRONG_PATH="http://localhost:$(loopback_port)/elsewhere"
final="$(agent_authorize claude "$WRONG_PATH" "bex.read+offline_access" state-wrong-path "$TMP/wrong-path.jar" "&resource=$RESOURCE")"
case "$final" in
  "$ISSUER/oauth2/fallbacks/error"*) ;;
  *) echo "error: an unregistered callback path was not refused at authorize: $final" >&2; exit 1 ;;
esac
[ "$(qparam "$final" error)" = "invalid_request" ] || { echo "error: an unregistered path was refused for another reason: $final" >&2; exit 1; }
echo "  ✓ invalid_target for another server's resource; Hydra refuses /elsewhere before any login"

echo "-> extra/native a public client's loopback or private-use callback asks the member every time..."
# A loopback port or a private-use scheme does not identify the client that
# receives the code (RFC 8252 §8.6), so the consent route accepts no such
# consent headless: not the platform's own bex-desktop and bex-mobile
# (skip_consent), and not claude's approval above, which Hydra remembers.
# prompt=none, which allows no page, is answered consent_required.
JAR_NATIVE="$TMP/native.jar"
dashboard_sign_in "$JAR_NATIVE"
DESKTOP_REDIRECT="http://127.0.0.1:$(loopback_port)/callback"
MOBILE_REDIRECT=co.bex.mobile:/oauth2redirect
# What the app asks for, from the file its own request is built from
# (expo-oauth-transport.ts): a parameter Hydra refuses fails here.
MOBILE_REQUEST=mobile/src/features/auth/authorize-request.json
read -r MOBILE_SCOPE MOBILE_CHOOSE < <(python3 -c '
import json, sys, urllib.parse
r = json.load(open(sys.argv[1]))
print("+".join(r["scopes"]), "&" + urllib.parse.urlencode(r["chooseAccount"]))' "$MOBILE_REQUEST")
DESKTOP_SCOPE=openid+offline_access+bex.read
for target in "bex-desktop $DESKTOP_REDIRECT $DESKTOP_SCOPE" \
  "bex-desktop http://localhost:$(loopback_port)/callback $DESKTOP_SCOPE" \
  "bex-mobile $MOBILE_REDIRECT $MOBILE_SCOPE &audience=$RESOURCE"; do
  read -r client redirect scope extra <<<"$target"
  final="$(agent_authorize "$client" "$redirect" "$scope" state-native "$JAR_NATIVE" "${extra:-}")"
  expect_at "$DASH/auth/consent" "$final" "$client's authorization to $redirect did not stop at the consent page"
  grep -q 'only if you just started signing in' "$TMP/page.html" && ! grep -q 'not owned or operated' "$TMP/page.html" ||
    { echo "error: the consent page does not present $client as bex's own app" >&2; exit 1; }
done
for target in "bex-desktop $DESKTOP_REDIRECT $DESKTOP_SCOPE" "bex-mobile $MOBILE_REDIRECT $MOBILE_SCOPE &audience=$RESOURCE"; do
  read -r client redirect scope extra <<<"$target"
  final="$(agent_authorize "$client" "$redirect" "$scope" state-native "$JAR_NATIVE" "${extra:-}")"
  final="$(consent_decide approve "$JAR_NATIVE" "$redirect")"
  expect_at "$redirect" "$final" "approve did not reach $client's callback"
  agent_token "$final" "$client" "$redirect"
  assert_active "$(token_field access_token)" "$client's approved token"
  # The app refuses a sign-in whose ID token and UserInfo name two people.
  curl -sf -H "Authorization: Bearer $(token_field access_token)" "$ISSUER/userinfo" | python3 -c '
import base64, json, sys
claims = json.loads(base64.urlsafe_b64decode(sys.argv[1].split(".")[1] + "=="))
sub = json.load(sys.stdin)["sub"]
sys.exit(0 if sub and claims["sub"] == sub else "ID token: %r, UserInfo: %r" % (claims["sub"], sub))' "$(token_field id_token)" ||
    { echo "error: $client's ID token and UserInfo do not name the same subject" >&2; exit 1; }
  agent_refresh "$client"
  assert_active "$(token_field access_token)" "$client's refreshed token"
done
# bex-mobile's grant, which the app ends with the refresh token alone once its
# access token has expired (expo-oauth-transport.ts).
curl -sf -o /dev/null -X POST --data-urlencode "token=$(token_field refresh_token)" -d token_type_hint=refresh_token \
  -d client_id=bex-mobile "$ISSUER/oauth2/revoke" || { echo "error: Hydra refused the app's revocation" >&2; exit 1; }
refresh_stopped bex-mobile "a signed-out bex-mobile"
REMEMBERED_REDIRECT="http://localhost:$(loopback_port)/callback"
final="$(agent_authorize claude "$REMEMBERED_REDIRECT" "bex.read+offline_access" state-remembered "$JAR_CLAUDE" "&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "claude's remembered approval on a loopback callback was accepted without the member"
final="$(approve_audited "$JAR_CLAUDE" "$REMEMBERED_REDIRECT" bex.read)"
expect_at "$REMEMBERED_REDIRECT" "$final" "approving claude again did not reach its callback"
final="$(agent_authorize claude "$REMEMBERED_REDIRECT" "bex.read+offline_access" state-none "$JAR_CLAUDE" "&resource=$RESOURCE&prompt=none")"
expect_at "$REMEMBERED_REDIRECT" "$final" "prompt=none did not come back to the callback"
[ "$(qparam "$final" error)" = "consent_required" ] && [ -z "$(qparam "$final" code)" ] ||
  { echo "error: prompt=none was not answered consent_required: $final" >&2; exit 1; }
echo "  ✓ bex-desktop (127.0.0.1, localhost), bex-mobile and a remembered claude show the consent page; approve -> token, whose ID token and UserInfo name one subject -> refresh; bex-mobile's refresh token ends its grant; claude's second approval is audited; prompt=none -> consent_required"

echo "-> extra/switch another account takes over an authorization..."
# The page signs the browser out and restarts the request at the URL it was
# given, with prompt=login: Hydra remembers the browser apart from Kratos and
# would go on as the first account. Signing out first is what makes it a plain
# sign-in: over a live session Kratos asks that person to confirm it is them.
OTHER_EMAIL=other-user@bex.co
OTHER_ID="$(create_identity "$OTHER_EMAIL")"
switch_url() { # the consent page's restart URL, from its loader data in $TMP/page.html
  python3 -c "
import json, re
m = re.search(r'switchAccountUrl:(\"(?:[^\"\\\\]|\\\\.)*\")', open('$TMP/page.html').read())
print(json.loads(m.group(1).replace('\\\\x', '\\\\u00')) if m else '')
"
}
login_form() { # url jar -> whether the form re-authenticates (True or False), its email field's type and value
  curl -s -c "$2" -b "$2" -H 'Accept: application/json' \
    "$KRATOS_PUB/self-service/login/browser?login_challenge=$(qparam "$1" login_challenge)&return_to=$DASH/" | python3 -c '
import sys, json
f = json.load(sys.stdin)
a = next(n["attributes"] for n in f["ui"]["nodes"] if n["attributes"].get("name") == "identifier")
print(bool(f.get("refresh")), a["type"], a.get("value") or "")
'
}
sign_out() { # jar: end the browser's session, as the page's buttons do
  local url
  url="$(curl -sf -b "$1" -c "$1" -H 'Accept: application/json' "$KRATOS_PUB/self-service/logout/browser" | python3 -c 'import sys,json; print(json.load(sys.stdin)["logout_url"])')"
  curl -s -o /dev/null -b "$1" -c "$1" "$url"
}
JAR_SWITCH="$TMP/switch.jar"
dashboard_sign_in "$JAR_SWITCH"
final="$(agent_authorize bex-mobile "$MOBILE_REDIRECT" "$MOBILE_SCOPE" state-switch "$JAR_SWITCH" "&audience=$RESOURCE$MOBILE_CHOOSE")"
expect_at "$DASH/auth/consent" "$final" "the app's first sign-in after a Log out ($MOBILE_CHOOSE) did not stop at the consent page"
grep -q "Continue as $USER_EMAIL" "$TMP/page.html" && [ -z "$(form_field csrf_token)" ] ||
  { echo "error: the app's $MOBILE_CHOOSE did not ask which account goes on" >&2; exit 1; }
SWITCH_URL="$(switch_url)"
[ "$(qparam "$SWITCH_URL" prompt)" = "login" ] || { echo "error: no restart URL on the consent page: '$SWITCH_URL'" >&2; exit 1; }
final="$(follow "$SWITCH_URL" "$JAR_SWITCH" "$MOBILE_REDIRECT")"
form="$(login_form "$final" "$JAR_SWITCH")"
[ "${form%% *}" = "True" ] ||
  { echo "error: over a live session the sign-in form is '$form', want one that re-authenticates: the page may no longer need to sign out first" >&2; exit 1; }
sign_out "$JAR_SWITCH"
final="$(follow "$SWITCH_URL" "$JAR_SWITCH" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/login" "$final" "the restarted authorization did not ask for a sign-in"
form="$(login_form "$final" "$JAR_SWITCH")"
[ "$form" = "False text " ] || { echo "error: signed out, the sign-in form is '$form', want a plain one with an empty email" >&2; exit 1; }
final="$(USER_EMAIL="$OTHER_EMAIL" login_if_asked "$final" "$JAR_SWITCH" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "the second account did not reach the consent page"
grep -q "$OTHER_EMAIL" "$TMP/page.html" && ! grep -q "$USER_EMAIL" "$TMP/page.html" ||
  { echo "error: the consent page does not name the second account alone" >&2; exit 1; }
final="$(consent_decide approve "$JAR_SWITCH" "$MOBILE_REDIRECT")"
expect_at "$MOBILE_REDIRECT" "$final" "approve did not reach the app's callback"
[ "$(qparam "$final" state)" = "state-switch" ] || { echo "error: the callback lost the app's state: $final" >&2; exit 1; }
agent_token "$final" bex-mobile "$MOBILE_REDIRECT"
curl -sf -X POST --data-urlencode "token=$(token_field access_token)" "$HYDRA_ADM/admin/oauth2/introspect" |
  python3 -c "import sys,json; t=json.load(sys.stdin); assert t['active'] and t['sub'] == '$OTHER_ID', t" ||
  { echo "error: the token is not the second account's" >&2; exit 1; }
# The second account's page, and the first account signed in from another tab
# before its Approve.
final="$(agent_authorize bex-mobile "$MOBILE_REDIRECT" "$MOBILE_SCOPE" state-wrong "$JAR_SWITCH" "&audience=$RESOURCE&login_hint=$OTHER_EMAIL")"
expect_at "$DASH/auth/consent" "$final" "the second account's authorization did not stop at the consent page"
sign_out "$JAR_SWITCH"
session_sign_in "$JAR_SWITCH"
final="$(consent_decide approve "$JAR_SWITCH" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "an Approve under another account's session did not come back to the consent page"
grep -q "Signed in as the wrong account" "$TMP/page.html" && grep -q "Use another account" "$TMP/page.html" &&
  ! grep -q "${OTHER_EMAIL%@*}" "$TMP/page.html" ||
  { echo "error: that page is not the wrong-account page with its switch, or it names the account that asked" >&2; exit 1; }
SWITCH_URL="$(switch_url)"
sign_out "$JAR_SWITCH"
final="$(follow "$SWITCH_URL" "$JAR_SWITCH" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/login" "$final" "the wrong-account page's switch did not ask for a sign-in"
final="$(USER_EMAIL="$OTHER_EMAIL" login_if_asked "$final" "$JAR_SWITCH" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "the account that asked did not get its consent page back"
final="$(consent_decide approve "$JAR_SWITCH" "$MOBILE_REDIRECT")"
[ "$(qparam "$final" state)" = "state-wrong" ] && [ -n "$(qparam "$final" code)" ] ||
  { echo "error: approve did not reach the app's callback with its state: $final" >&2; exit 1; }
echo "  ✓ a choice before Approve; signed out, an empty form; the second account's token at the app's callback with its state; the wrong-account page switches back"

echo "-> extra/old Approve or Deny on a consent page that is no longer current..."
# Hydra goes on answering for a used request until it expires, 30 minutes, and
# only the app would hear that the second decision was refused.
JAR_OLD="$TMP/old.jar"
dashboard_sign_in "$JAR_OLD"
expect_expired() { # url what
  expect_at "$DASH/auth/consent" "$1" "$2 did not end on the consent page"
  grep -q "Authorization expired" "$TMP/page.html" && grep -q "Start the connection again from the app" "$TMP/page.html" &&
    [ -z "$(form_field csrf_token)" ] || { echo "error: $2 did not end on the page that says to start again" >&2; exit 1; }
}
# The second round is one Hydra marks skippable, and never lists once approved.
for decision in approve deny; do
  final="$(agent_authorize bex-mobile "$MOBILE_REDIRECT" "$MOBILE_SCOPE" state-old "$JAR_OLD" "&audience=$RESOURCE")"
  expect_at "$DASH/auth/consent" "$final" "the authorization did not stop at the consent page"
  cp "$TMP/page.html" "$TMP/old-page.html"
  sign_out "$JAR_OLD"
  final="$(consent_decide "$decision" "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_at "$DASH/auth/login" "$final" "$decision, signed out, did not lead to the sign-in"
  session_sign_in "$JAR_OLD"
  final="$(follow "$(resolve "$DASH" "$(qparam "$final" next)")" "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_at "$DASH/auth/consent" "$final" "the sign-in after $decision did not lead back to the consent page"
  [ -n "$(form_field csrf_token)" ] ||
    { echo "error: the consent page after that sign-in has no form" >&2; exit 1; }
  cp "$TMP/old-page.html" "$TMP/page.html" # the page from before it, in another tab
  final="$(consent_decide "$decision" "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_at "$DASH/auth/consent" "$final" "$decision, after signing out and in again, did not come back to the consent page"
  grep -q "Something went wrong completing that" "$TMP/page.html" && [ -n "$(form_field csrf_token)" ] ||
    { echo "error: that page does not say the decision did not count, or has no form" >&2; exit 1; }
  cp "$TMP/page.html" "$TMP/old-page.html"
  answered="$(consent_decide "$decision" "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_at "$MOBILE_REDIRECT" "$answered" "the second $decision did not reach the app's callback"
  case "$decision" in
    approve) [ -n "$(qparam "$answered" code)" ] ;;
    deny) [ "$(qparam "$answered" error)" = "access_denied" ] ;;
  esac || { echo "error: the app did not get the $decision: $answered" >&2; exit 1; }
  for again in approve deny; do
    cp "$TMP/old-page.html" "$TMP/page.html" # Back
    final="$(consent_decide "$again" "$JAR_OLD" "$MOBILE_REDIRECT")"
    expect_expired "$final" "$again on a page already answered with $decision"
  done
done
expect_expired "$(follow "$DASH/auth/consent?consent_challenge=unknown" "$JAR_OLD")" "a request Hydra does not know"
echo "  ✓ a used page and an unknown request say to start again from the app; signed out, the sign-in leads back to the page; after a new sign-in the page comes back and counts"

echo "-> extra/unchecked bex-api does not say whether the email is verified..."
# Stopped, it takes the connection and never answers.
api_signal() { kill -"$1" -- "-$API_PGID"; }
expect_unavailable() { # url what
  expect_at "$DASH/auth/consent" "$1" "$2 did not end on the consent page"
  grep -q "Authorization unavailable" "$TMP/page.html" && grep -q "Try again" "$TMP/page.html" &&
    [ -z "$(form_field csrf_token)" ] || { echo "error: $2 did not end on a page that offers to try again" >&2; exit 1; }
}
if [ -z "$API_PGID" ]; then
  echo "  ! skipped: this run did not start the bex-api in use, so it does not stop it"
else
  mobile_authorize() { # state -> final url on stdout
    agent_authorize bex-mobile "$MOBILE_REDIRECT" "$MOBILE_SCOPE" "$1" "$JAR_OLD" "&audience=$RESOURCE"
  }
  expect_told() { # callback url what
    expect_at "$1" "$2" "$3 was not answered at the app's callback"
    [ "$(qparam "$2" error)" = "temporarily_unavailable" ] && [ -z "$(qparam "$2" code)" ] ||
      { echo "error: $3 was not answered temporarily_unavailable: $2" >&2; exit 1; }
  }
  api_signal STOP
  opened="$(mobile_authorize state-unchecked)"
  expect_unavailable "$opened" "an authorization without bex-api"
  api_signal CONT
  final="$(follow "$opened" "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_at "$DASH/auth/consent" "$final" "Try again did not lead to the consent page"
  [ -n "$(form_field csrf_token)" ] || { echo "error: the consent page after Try again has no form" >&2; exit 1; }
  api_signal STOP
  final="$(consent_decide approve "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_unavailable "$final" "Approve without bex-api"
  api_signal CONT
  final="$(follow "$final" "$JAR_OLD" "$MOBILE_REDIRECT")"
  grep -q "Something went wrong completing that" "$TMP/page.html" ||
    { echo "error: the page after that does not say the Approve did not count: $final" >&2; exit 1; }
  final="$(consent_decide approve "$JAR_OLD" "$MOBILE_REDIRECT")"
  expect_at "$MOBILE_REDIRECT" "$final" "the second Approve did not reach the app's callback"
  [ -n "$(qparam "$final" code)" ] || { echo "error: the app did not get the second Approve: $final" >&2; exit 1; }
  api_signal STOP
  # Hydra answers prompt=none itself for a private-use callback, so not bex-mobile.
  final="$(agent_authorize claude "$REMEMBERED_REDIRECT" "bex.read+offline_access" state-unchecked-none "$JAR_OLD" "&resource=$RESOURCE&prompt=none")"
  expect_told "$REMEMBERED_REDIRECT" "$final" "prompt=none without bex-api"
  opened="$(mobile_authorize state-unchecked-out)"
  expect_unavailable "$opened" "the next authorization without bex-api"
  sign_out "$JAR_OLD"
  expect_told "$MOBILE_REDIRECT" "$(follow "$opened" "$JAR_OLD" "$MOBILE_REDIRECT")" "that request, signed out,"
  api_signal CONT
  echo "  ✓ a page to try again from, before and after Approve, and the same request finishes; prompt=none and a signed-out browser -> temporarily_unavailable"
fi

echo "-> extra/silent Hydra takes the connection and never answers..."
JAR_SILENT="$TMP/silent.jar"
hydra_silent() { docker pause "$HYDRA" >/dev/null; SECONDS=0; }
hydra_answers() { # what: Hydra answers again, and what ran without it had ended in time
  docker unpause "$HYDRA" >/dev/null
  [ "$SECONDS" -lt 60 ] || { echo "error: without Hydra $1 took $SECONDS seconds" >&2; exit 1; }
}
expect_form() { # status login_challenge what: Kratos's answer to the login page (000: none in the page's 10 s)
  local status
  status="$(curl -s -m 10 -o /dev/null -w '%{http_code}' -H 'Accept: application/json' \
    "$KRATOS_PUB/self-service/login/browser?login_challenge=$2&return_to=$DASH/" || true)"
  [[ "$status" =~ ^($1)$ ]] || { echo "error: Kratos answered $status for $3, want $1" >&2; exit 1; }
}
asked_to_log_in() { # jar -> the login page Hydra sends an app's sign-in to
  local login
  login="$(curl -s -o /dev/null -w '%{redirect_url}' -c "$1" -b "$1" \
    "$ISSUER/oauth2/auth?response_type=code&client_id=bex-mobile&code_challenge=$CHALLENGE&code_challenge_method=S256&redirect_uri=$MOBILE_REDIRECT&state=state-silent&scope=$MOBILE_SCOPE&audience=$RESOURCE")"
  expect_at "$DASH/auth/login?login_challenge=" "$login" "Hydra did not ask the browser to log in"
  echo "$login"
}
dashboard_sign_in "$JAR_SILENT"
login="$(asked_to_log_in "$JAR_SILENT")"
challenge="$(qparam "$login" login_challenge)"
hydra_silent
final="$(follow "$login" "$JAR_SILENT")"
expect_form '000|5..' "$challenge" "a challenge while Hydra is silent"
hydra_answers "the login page"
[ "$final" = "$login" ] || { echo "error: without Hydra the login page did not render: $final" >&2; exit 1; }
expect_form 200 "$challenge" "the same challenge once Hydra answered"
expect_form 400 no-such-challenge "a challenge Hydra does not know"
final="$(follow "$login" "$JAR_SILENT" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "the login did not go on to the consent page once Hydra answered"
hydra_silent
final="$(consent_decide approve "$JAR_SILENT" "$MOBILE_REDIRECT")"
agents="$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SILENT" "$DASH/api/connected-agents")"
hydra_answers "Approve"
expect_unavailable "$final" "Approve without Hydra"
[ "$agents" = "502" ] || { echo "error: without Hydra, Connected Agents answered $agents, want 502" >&2; exit 1; }
final="$(follow "$final" "$JAR_SILENT" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "Try again did not lead to the consent page"
if [ -n "$API_PGID" ]; then
  # Approve asks bex-api between its two calls to Hydra, so the pause meets the
  # second one, the accept. Hydra then takes it when nobody waits any more.
  api_signal STOP
  (set +e; consent_decide approve "$JAR_SILENT" "$MOBILE_REDIRECT") >"$TMP/silent.url" & # +e, as in $(...)
  sleep 2
  hydra_silent
  api_signal CONT
  wait $!
  hydra_answers "the accept"
  final="$(cat "$TMP/silent.url")"
  expect_unavailable "$final" "an Approve that Hydra did not answer"
  final="$(follow "$final" "$JAR_SILENT" "$MOBILE_REDIRECT")"
  grep -q "Something went wrong completing that" "$TMP/page.html" ||
    { echo "error: the page after that does not say the Approve did not complete: $final" >&2; exit 1; }
fi
final="$(consent_decide approve "$JAR_SILENT" "$MOBILE_REDIRECT")"
expect_at "$MOBILE_REDIRECT" "$final" "the last Approve did not reach the app's callback"
[ -n "$(qparam "$final" code)" ] || { echo "error: the app did not get the last Approve: $final" >&2; exit 1; }
echo "  ✓ the login page, a page to try again from and a 502 within seconds; then the same request finishes, also after an Approve that Hydra took and did not answer"
JAR_FORM="$TMP/form.jar"
open_form() { # login page -> its form
  curl -s -c "$JAR_FORM" -b "$JAR_FORM" -H 'Accept: application/json' \
    "$KRATOS_PUB/self-service/login/browser?login_challenge=$(qparam "$1" login_challenge)&return_to=$DASH/"
}
form="$(open_form "$(asked_to_log_in "$JAR_FORM")")"
hydra_silent
submit="$(password_submit "$form" "$JAR_FORM" -m 20 || true)" # the form's own limit
hydra_answers "a submitted sign-in"
[ -z "$submit" ] && ! grep -q ory_kratos_session "$JAR_FORM" ||
  { echo "error: Kratos answered a sign-in without Hydra: $(head -c 300 <<<"$submit")" >&2; exit 1; }
submit="$(password_submit "$form" "$JAR_FORM")"
final="$(follow "$(python3 -c 'import sys,json; print(json.load(sys.stdin)["redirect_browser_to"])' <<<"$submit")" "$JAR_FORM" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "the same sign-in sent again did not go on to the consent page"
rm "$JAR_FORM"
login="$(asked_to_log_in "$JAR_FORM")"
form="$(open_form "$login")"
docker network disconnect "$NET" "$HYDRA"
docker run -d --rm --name "$NO_HYDRA" --network "$NET" --network-alias hydra "$DB_IMAGE" sleep 60 >/dev/null
submit="$(password_submit "$form" "$JAR_FORM" -m 20 -w '\n%{http_code}' || true)"
docker rm -f "$NO_HYDRA" >/dev/null
docker network connect --alias hydra "$NET" "$HYDRA"
wait_http "$HYDRA_ADM/health/ready"
whoami="$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_FORM" "$KRATOS_PUB/sessions/whoami")"
[ "${submit##*$'\n'} $whoami" = "500 200" ] ||
  { echo "error: with Hydra refusing connections a sign-in answered '${submit##*$'\n'}' and whoami $whoami, want 500 and 200" >&2; exit 1; }
final="$(follow "$login" "$JAR_FORM" "$MOBILE_REDIRECT")"
expect_at "$DASH/auth/consent" "$final" "the browser that 500 signed in was asked for its password again"
echo "  ✓ a submitted sign-in without an answer is taken when it is sent again; one answered 500 signed the browser in, and its page goes on without a form"

echo "-> extra/wider a remembered approval answers only for what it covers..."
JAR_WIDER="$TMP/wider.jar"
CLAUDE_WEB=https://claude.ai/api/mcp/auth_callback # never fetched: follow stops at the callback
connected_scopes() { # client_id -> its scopes under Connected Agents, sorted ("" when not listed)
  curl -sf -b "$JAR_WIDER" "$DASH/api/connected-agents" |
    python3 -c "import sys,json; print(' '.join(sorted(s for a in json.load(sys.stdin) if a['clientId'] == '$1' for s in a['scopes'])))"
}
revoke_access() { # jar body: a revoke under Connected Agents, as the page posts it
  local status
  status="$(curl -s -o "$TMP/revoke.out" -w '%{http_code}' -X POST -H "Origin: $DASH_ORIGIN" -H 'Content-Type: application/json' \
    -b "$1" -d "$2" "$DASH/api/connected-agents")"
  [ "$status" = "204" ] || { echo "error: revoking $2 returned $status: $(cat "$TMP/revoke.out")" >&2; return 1; }
}
dashboard_sign_in "$JAR_WIDER"
revoke_access "$JAR_WIDER" '{"clientId":"claude"}'
final="$(agent_authorize claude "$CLAUDE_REDIRECT" "bex.read" state-narrow "$JAR_WIDER" "&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "claude's first authorization did not reach the consent page"
final="$(consent_decide approve "$JAR_WIDER" "$CLAUDE_REDIRECT")"
expect_at "$CLAUDE_REDIRECT" "$final" "approve did not reach claude's callback"
[ "$(connected_scopes claude)" = "bex.read" ] || { echo "error: claude is listed with '$(connected_scopes claude)', want bex.read" >&2; exit 1; }
final="$(agent_authorize claude "$CLAUDE_WEB" "bex.read" state-callback "$JAR_WIDER" "&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "an approval on claude's loopback callback answered for its web callback"
final="$(consent_decide approve "$JAR_WIDER" "$CLAUDE_WEB")"
expect_at "$CLAUDE_WEB" "$final" "approve did not reach claude's web callback"
final="$(agent_authorize claude "$CLAUDE_WEB" "bex.read" state-same "$JAR_WIDER" "&resource=$RESOURCE")"
expect_at "$CLAUDE_WEB" "$final" "the scope just approved on this callback was asked about again"
# No scope at all is granted every capability: more than the approval.
: >"$TMP/follow.chain"
final="$(agent_authorize claude "$CLAUDE_WEB" "" state-wider "$JAR_WIDER" "&resource=$RESOURCE")"
expect_at "$DASH/auth/consent" "$final" "a wider grant was accepted without the member"
[ "$(grep -c "^$ISSUER/oauth2/auth?response_type=" "$TMP/follow.chain")" = "2" ] ||
  { echo "error: the wider grant was not restarted exactly once: $(cat "$TMP/follow.chain")" >&2; exit 1; }
grep -q 'bex.sensitive' "$TMP/page.html" || { echo "error: the consent page does not list the wider grant" >&2; exit 1; }
final="$(approve_audited "$JAR_WIDER" "$CLAUDE_WEB" bex.sensitive)"
expect_at "$CLAUDE_WEB" "$final" "approve did not reach claude's web callback"
[ "$(qparam "$final" state)" = "state-wider" ] || { echo "error: state mismatch: $final" >&2; exit 1; }
agent_token "$final" claude "$CLAUDE_WEB"
assert_agent_token "$(token_field access_token)" "claude's wider approval"
case " $(connected_scopes claude) " in *" bex.sensitive "*) ;; *) echo "error: the wider approval is not listed: $(connected_scopes claude)" >&2; exit 1 ;; esac
final="$(agent_authorize claude "$CLAUDE_WEB" "" state-covered "$JAR_WIDER" "&resource=$RESOURCE")"
expect_at "$CLAUDE_WEB" "$final" "a grant approved a moment ago was asked about again"
# Hydra stops listing a consent once a positive remember_for passes.
subject="$(curl -sf -b "$JAR_WIDER" "$KRATOS_PUB/sessions/whoami" | python3 -c "import sys,json; print(json.load(sys.stdin)['identity']['id'])")"
curl -sf "$HYDRA_ADM/admin/oauth2/auth/sessions/consent?subject=$subject&page_size=500" | python3 -c "
import sys, json
s = json.load(sys.stdin)
assert s and all(c.get('remember') and not c.get('remember_for') for c in s), s
" || { echo "error: a consent would drop off Connected Agents while its tokens still refresh" >&2; exit 1; }
revoke_access "$JAR_WIDER" '{"clientId":"claude"}'
refresh_stopped claude "a revoked claude"
[ -z "$(connected_scopes claude)" ] || { echo "error: a revoked claude is still listed" >&2; exit 1; }
echo "  ✓ the same scope skips the page on the callback it was approved on, and no other; a wider grant is asked once, listed, audited and then remembered; revoking it stops its refresh token"

echo "-> extra/all ending every client's access reaches an approval Hydra does not list..."
disconnect_all() { revoke_access "$1" '{"allClients":true}'; } # jar
# Approve claude at Hydra with a remember_for of one second and wait it out: the
# approval leaves Hydra's list and its refresh token keeps working. Leaves the
# token in $TMP/agent-token.json.
unlisted_approval() {
  local final
  final="$(agent_authorize claude "$CLAUDE_WEB" "bex.read+offline_access" state-unlisted "$JAR_WIDER" "&resource=$RESOURCE")"
  expect_at "$DASH/auth/consent" "$final" "claude's authorization did not reach the consent page"
  final="$(python3 - "$HYDRA_ADM/admin/oauth2/auth/requests/consent" "$(qparam "$final" consent_challenge)" <<'PY'
import json, sys, urllib.parse, urllib.request
base, challenge = sys.argv[1:]
query = "?" + urllib.parse.urlencode({"consent_challenge": challenge})
asked = json.load(urllib.request.urlopen(base + query))
body = {"grant_scope": asked["requested_scope"], "grant_access_token_audience": asked["requested_access_token_audience"],
        "remember": True, "remember_for": 1}
accept = urllib.request.Request(base + "/accept" + query, json.dumps(body).encode(), {"Content-Type": "application/json"}, method="PUT")
print(json.load(urllib.request.urlopen(accept))["redirect_to"])
PY
)"
  final="$(follow "$final" "$JAR_WIDER" "$CLAUDE_WEB")"
  expect_at "$CLAUDE_WEB" "$final" "the approval did not reach claude's callback"
  agent_token "$final" claude "$CLAUDE_WEB"
  sleep 2
  [ -z "$(connected_scopes claude)" ] || { echo "error: Hydra still lists the approval, so the leg proves nothing" >&2; return 1; }
  agent_refresh claude
  assert_active "$(token_field access_token)" "the unlisted approval's refreshed token"
}
unlisted_approval
cp "$TMP/agent-token.json" "$TMP/unlisted-token.json"
# One the page does list, beside it.
final="$(agent_authorize codex "$CODEX_REDIRECT" "offline_access+openid" state-listed "$JAR_WIDER" "&resource=$RESOURCE")"
final="$(consent_decide approve "$JAR_WIDER" "$CODEX_REDIRECT")"
expect_at "$CODEX_REDIRECT" "$final" "approve did not reach Codex's callback"
agent_token "$final" codex "$CODEX_REDIRECT"
[ -n "$(connected_scopes codex)" ] || { echo "error: codex is not listed under Connected Agents" >&2; exit 1; }
disconnect_all "$JAR_WIDER"
refresh_stopped codex "a listed approval, after Disconnect all,"
cp "$TMP/unlisted-token.json" "$TMP/agent-token.json"
refresh_stopped claude "an unlisted approval, after Disconnect all,"
[ "$(curl -sf -b "$JAR_WIDER" "$DASH/api/connected-agents")" = "[]" ] || { echo "error: Connected Agents still lists a client" >&2; exit 1; }
echo "  ✓ Disconnect all ends the listed and the unlisted approval; the browser stays signed in"
if [ -n "$API_PGID" ]; then
  audit_targets() { # caller -> the revocation targets it recorded, one line each
    docker exec "$DB" psql -U postgres -At -c "SELECT DISTINCT target FROM audit_events WHERE verb = 'oauth.RevokeAccess' AND caller = '$1' ORDER BY target"
  }
  audited="$(audit_targets "$subject")"
  for target in oauth-client:codex oauth-clients:all; do
    grep -qx "$target" <<<"$audited" || { echo "error: Disconnect all left $target out of the audit log: $audited" >&2; exit 1; }
  done
  # The operator's command, on an approval the listing is empty of.
  revoke_grants() { # the command's arguments after the subject -> its JSON in $TMP/revoke.json
    env "${API_ENV[@]}" "$TMP/bex-api" revoke-oauth-grant "$subject" "$@" >"$TMP/revoke.json" 2>"$TMP/revoke.log" ||
      { echo "error: revoke-oauth-grant $* failed: $(tail -3 "$TMP/revoke.log")" >&2; return 1; }
  }
  unlisted_approval
  revoke_grants --all-clients
  agent_refresh claude || { echo "error: a dry run ended the approval" >&2; exit 1; }
  revoke_grants --all-clients --apply
  python3 -c "
import json
r = json.load(open('$TMP/revoke.json'))
assert r['grants'] == [] and not r.get('revoked') and r['all'] == {'hydra': 'deleted', 'marker': True, 'audited': True}, r
"
  refresh_stopped claude "an unlisted approval, after revoke-oauth-grant --all-clients,"
  [ "$(audit_targets operator)" = "oauth-clients:all" ] || { echo "error: the operator's audit rows name a client nobody listed: $(audit_targets operator)" >&2; exit 1; }
  echo "  ✓ revoke-oauth-grant --all-clients ends an unlisted approval; its dry run ends nothing"
  unlisted_approval
  revoke_grants claude --apply
  refresh_stopped claude "an unlisted approval, after revoke-oauth-grant claude,"
  echo "  ✓ naming its client ends an unlisted approval too"
fi

echo "-> extra/w7-m426 an API key is a bearer token: mint -> REST, GraphQL, MCP -> wrong key -> exchange -> revoke..."
API="http://localhost:$API_PORT"
# with_bearer <name> <bearer> <curl args...> -> the status code; the body lands in $TMP/key.<name>
with_bearer() {
  local name="$1" bearer="$2"
  shift 2
  curl -s -o "$TMP/key.$name" -w '%{http_code}' -H "Authorization: Bearer $bearer" "$@"
}
# surfaces <bearer> -> "REST=<status> GraphQL=<status> MCP=<status>", each reading
# the caller's own key list. A key owns no key, so its list is empty.
surfaces() {
  local rest gql mcp
  rest="$(with_bearer rest "$1" "$API/v1/api-keys")"
  gql="$(with_bearer gql "$1" -H 'Content-Type: application/json' -d '{"query":"{ apiKeys { id } }"}' "$API/graphql")"
  mcp="$(with_bearer mcp "$1" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -H "Mcp-Session-Id: $(bex_mcp_session curl -H "Authorization: Bearer $1" "$API/mcp")" \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_api_keys","arguments":{}}}' "$API/mcp")"
  echo "REST=$rest GraphQL=$gql MCP=$mcp"
}
# A person mints the key (a machine credential cannot). Their session comes
# from Kratos' native login flow, so this leg needs no browser and no leg below.
login_flow="$(curl -sf "$KRATOS_PUB/self-service/login/api" | python3 -c 'import sys,json; print(json.load(sys.stdin)["ui"]["action"])')"
SESSION_TOKEN="$(curl -sf -X POST -H 'Content-Type: application/json' \
  -d '{"method":"password","identifier":"'"$USER_EMAIL"'","password":"'"$USER_PASSWORD"'"}' "$login_flow" |
  python3 -c 'import sys,json; print(json.load(sys.stdin)["session_token"])')" ||
  { echo "error: the native Kratos login for the key's owner failed" >&2; exit 1; }
minted="$(curl -sf -H "X-Session-Token: $SESSION_TOKEN" -H 'Content-Type: application/json' -d '{"name":"e2e bearer key"}' "$API/v1/api-keys")" ||
  { echo "error: minting an API key with the signed-in session failed" >&2; exit 1; }
read -r KEY_ID KEY_SECRET API_KEY < <(echo "$minted" |
  python3 -c 'import sys,json; m = json.load(sys.stdin); print(m["id"], m["secret"], m.get("key", ""))')
[ -n "$API_KEY" ] && [ "$API_KEY" = "bex_${KEY_ID}_${KEY_SECRET}" ] ||
  { echo "error: create did not answer the key as bex_<id>_<secret>" >&2; exit 1; }
echo "  ✓ create answers one key string made of the id and the secret"

got="$(surfaces "$API_KEY")"
[ "$got" = "REST=200 GraphQL=200 MCP=200" ] || { echo "error: the key as a bearer: $got" >&2; exit 1; }
for surface in rest gql mcp; do
  ! grep -q "$KEY_ID" "$TMP/key.$surface" || { echo "error: $surface listed a key to a key, which owns none: $(head -c 300 "$TMP/key.$surface")" >&2; exit 1; }
done
curl -sf -H "X-Session-Token: $SESSION_TOKEN" "$API/v1/api-keys" | grep "$KEY_ID" >/dev/null ||
  { echo "error: the key is not in its owner's list" >&2; exit 1; }
if grep -q '"errors"' "$TMP/key.gql" || grep -q '"isError":true' "$TMP/key.mcp"; then
  echo "error: GraphQL or MCP answered an error for the key: $(head -c 300 "$TMP/key.gql") $(head -c 300 "$TMP/key.mcp")" >&2
  exit 1
fi
assert_bearer_works "$API_KEY"
echo "  ✓ the key alone authenticates REST, GraphQL and MCP as its own client (real Hydra exchange + introspection)"

# The bex CLI with BEX_BIN set: one variable holding the key, no login and no
# exchange. A stack with the control-plane store lists the key's workspace's
# services; without it the CLI still authenticates and stops at the store.
if [ -n "${BEX_BIN:-}" ]; then
  workspace="$(with_bearer owners "$API_KEY" "$API/v1/owners" >/dev/null && python3 -c 'import sys,json
owners = json.load(open(sys.argv[1]))
print(owners[0]["owner"]["id"] if isinstance(owners, list) and owners else "")' "$TMP/key.owners" 2>/dev/null || true)"
  cli_out="$(env -u RENDER_API_KEY -u BEX_ACCESS_TOKEN -u RENDER_HOST -u RENDER_WORKSPACE HOME="$TMP/clihome" \
    BEX_HOST="$API/v1/" BEX_WORKSPACE="${workspace:-none}" BEX_CLI_DISABLE_ANALYTICS=1 BEX_API_KEY="$API_KEY" \
    "$BEX_BIN" services -o json 2>&1)" && cli_status=0 || cli_status=$?
  if [ -n "$workspace" ]; then
    [ "$cli_status" = "0" ] && echo "$cli_out" | python3 -c 'import sys,json; assert isinstance(json.load(sys.stdin), list)' ||
      { echo "error: BEX_API_KEY=<key> bex services -o json failed ($cli_status): $cli_out" >&2; exit 1; }
    echo "  ✓ BEX_API_KEY=<key> bex services -o json lists workspace $workspace with no login and no exchange"
  else
    grep -q 'store not configured' <<<"$cli_out" ||
      { echo "error: the bex CLI did not authenticate with BEX_API_KEY ($cli_status): $cli_out" >&2; exit 1; }
    echo "  ✓ the bex CLI authenticates with BEX_API_KEY alone (this stack has no control-plane store to list from)"
  fi
fi

# A wrong secret, an unknown id, a malformed key and random text: one answer.
refusal=""
for bad in "${API_KEY}x" "bex_00000000-0000-4000-8000-000000000000_${KEY_SECRET}" "bex_not-a-key" "not-a-key-at-all"; do
  status="$(with_bearer bad "$bad" "$API/v1/api-keys")"
  [ "$status" = "401" ] || { echo "error: a bad key answered $status, want 401" >&2; exit 1; }
  [ -z "$refusal" ] && refusal="$(cat "$TMP/key.bad")"
  [ "$(cat "$TMP/key.bad")" = "$refusal" ] || { echo "error: bad keys are refused with different bodies" >&2; exit 1; }
done
echo "  ✓ a wrong secret, an unknown id, a malformed key and random text get the same 401"

# The exchange a caller does for themselves still works with the same key.
EXCHANGED="$(curl -s -X POST -d grant_type=client_credentials --data-urlencode "client_id=$KEY_ID" \
  --data-urlencode "client_secret=$KEY_SECRET" "$ISSUER/oauth2/token" |
  python3 -c 'import sys,json; print(json.load(sys.stdin).get("access_token",""))')"
[ -n "$EXCHANGED" ] && [ "$(with_bearer exchanged "$EXCHANGED" "$API/v1/api-keys")" = "200" ] ||
  { echo "error: the client_credentials exchange with the key's id and secret no longer works" >&2; exit 1; }
echo "  ✓ the key's id and secret still exchange for a working access token"

disconnect_all "$JAR_WIDER"
got="$(surfaces "$API_KEY")"
[ "$got" = "REST=200 GraphQL=200 MCP=200" ] || { echo "error: Disconnect all reached an API key: $got" >&2; exit 1; }
echo "  ✓ Disconnect all under Connected Agents leaves the key working"

# Revoked, the key is refused on every surface within the latency ADR012 §8d
# states. With the control-plane store the shared tombstone refuses it at the
# next request; a reused DB-free bex-api has none, so the bound is the 5 s
# introspection window, plus the poll.
[ "$(curl -s -o /dev/null -w '%{http_code}' -H "X-Session-Token: $SESSION_TOKEN" -X DELETE "$API/v1/api-keys/$KEY_ID")" = "204" ] ||
  { echo "error: revoking the key failed" >&2; exit 1; }
revoked_at="$(python3 -c 'import time; print(time.time())')"
refused=""
for _ in $(seq 1 16); do
  got="$(surfaces "$API_KEY")"
  if [ "$got" = "REST=401 GraphQL=401 MCP=401" ]; then
    refused="$(python3 -c "import time; print(round(time.time() - $revoked_at, 1))")"
    break
  fi
  sleep 0.5
done
[ -n "$refused" ] || { echo "error: the revoked key still works after 8 s: $got" >&2; exit 1; }
python3 -c "import sys; sys.exit(0 if $refused <= 6.0 else 1)" ||
  { echo "error: the revoked key was refused after ${refused}s, want within 5 s (plus the poll)" >&2; exit 1; }
[ "$(with_bearer exchanged "$EXCHANGED" "$API/v1/api-keys")" = "401" ] || { echo "error: the revoked key's exchanged token still works" >&2; exit 1; }
echo "  ✓ the revoked key answers 401 on REST, GraphQL and MCP ${refused}s after the revocation"

echo "-> 8/14 trusted client: PKCE authorize -> login -> HEADLESS consent -> token -> Bearer..."
JAR_TRUSTED="$TMP/trusted.jar"
final="$(authorize "$TRUSTED_CLIENT" "state-trusted" "$JAR_TRUSTED")"
expect_at "$CALLBACK" "$final" "trusted flow did not reach the agent callback (consent was not headless)"
[ "$(qparam "$final" state)" = "state-trusted" ] || { echo "error: state mismatch: $final" >&2; exit 1; }
ACCESS="$(exchange "$final" "$TRUSTED_CLIENT")"
assert_bearer_works "$ACCESS"
echo "  ✓ consent auto-accepted headlessly -> token -> bex-api 200 (unchanged by m16)"

echo "-> 9/14 unblessed client: authorize -> login -> the CONSENT PAGE renders..."
JAR_USER="$TMP/user.jar"
final="$(authorize "$CONSENT_CLIENT" "state-consent" "$JAR_USER")"
expect_at "$DASH/auth/consent" "$final" "unblessed client did not reach the consent page"
grep -q 'unblessed agent (e2e)' "$TMP/page.html" || { echo "error: consent page does not name the client" >&2; exit 1; }
grep -q 'offline_access' "$TMP/page.html" || { echo "error: consent page does not list the requested scopes" >&2; exit 1; }
grep -q 'bex.read' "$TMP/page.html" || { echo "error: consent page does not list bex.read" >&2; exit 1; }
echo "  ✓ the human sees a consent page naming the client and its scopes (no 403, no operator action)"

echo "-> 10/14 the human approves -> code -> token -> bex-api..."
final="$(consent_decide approve "$JAR_USER")"
expect_at "$CALLBACK" "$final" "approve did not reach the agent callback"
[ "$(qparam "$final" state)" = "state-consent" ] || { echo "error: state mismatch: $final" >&2; exit 1; }
ACCESS="$(exchange "$final" "$CONSENT_CLIENT")"
assert_bearer_works "$ACCESS"
echo "  ✓ user-consented token passes bex-api introspection + audience check, exactly like a blessed client's"

echo "-> 11/14 a second agent asks; the human denies -> access_denied, no code..."
# A fresh browser (jar) per authorization, deliberately: a clean browser holds no
# Kratos session and no remembered Hydra login, so it signs in with the password,
# and driving each leg from one keeps the legs independent (leg 12 proves the
# *consent* remember window on its own).
JAR_DENY="$TMP/deny.jar"
final="$(authorize "$DENIED_CLIENT" "state-deny" "$JAR_DENY")"
expect_at "$DASH/auth/consent" "$final" "the denied client did not reach the consent page"
final="$(consent_decide deny "$JAR_DENY")"
expect_at "$CALLBACK" "$final" "deny did not bounce the agent back to its redirect_uri"
[ "$(qparam "$final" error)" = "access_denied" ] || { echo "error: deny did not yield error=access_denied: $final" >&2; exit 1; }
[ -z "$(qparam "$final" code)" ] || { echo "error: a denied flow still delivered an authorization code: $final" >&2; exit 1; }
echo "  ✓ Hydra rejected the request; the agent gets error=access_denied and no code"

echo "-> 12/14 remembered consent: a fresh browser, same user+client -> no consent page..."
JAR_AGAIN="$TMP/again.jar"
final="$(authorize "$CONSENT_CLIENT" "state-again" "$JAR_AGAIN")"
expect_at "$CALLBACK" "$final" "the remembered grant re-prompted for consent"
ACCESS="$(exchange "$final" "$CONSENT_CLIENT")"
assert_bearer_works "$ACCESS"
echo "  ✓ inside the remember window the consent page is skipped -> token straight through"

echo "-> 13/14 SIGNED-IN browser (reused jar): authorize again with no re-login..."
# The most common connect-an-agent path (docs/ADR025-connect-an-agent.md) and the one
# every leg above deliberately avoids: the user is *already signed into the
# dashboard* when the agent asks. JAR_USER has held a live Kratos session since
# leg 9, so this is the real thing, not a simulation of it.
#
# Hydra sends every authorization to the login page, even one it can skip, so the
# browser lands back there holding a session — the state that dead-ended before
# w4/m17. Leg 9's sign-in went through a login challenge, which Kratos accepted
# with `remember`, so Hydra remembers this browser and Kratos accepts the new
# challenge against the session. Assert the *path*, not just the outcome: no
# password form may be submitted. (A browser signed in at the dashboard only,
# which Hydra does not remember yet, is answered by the login page's server
# instead: leg extra/w7-079 below.)
: >"$TMP/login_mode" # a stale marker from an earlier leg must not pass this
final="$(authorize "$CONSENT_CLIENT" "state-signedin" "$JAR_USER")"
mode="$(cat "$TMP/login_mode")"
[ "$mode" = "signed-in-shortcircuit" ] || {
  echo "error: a signed-in browser should never re-authenticate; login took the '$mode' path" >&2
  exit 1
}
expect_at "$CALLBACK" "$final" "the signed-in authorization did not reach the agent callback"
[ "$(qparam "$final" state)" = "state-signedin" ] || { echo "error: state mismatch: $final" >&2; exit 1; }
ACCESS="$(exchange "$final" "$CONSENT_CLIENT")"
assert_bearer_works "$ACCESS"
echo "  ✓ already signed in -> no login form, no consent page -> token (this used to dead-end)"

echo "-> extra/w8-m27 read-only token cannot mutate..."
# ACCESS is the consented bex.read token from leg 13. A write verb must fail
# closed with insufficient_token_scope before OpenFGA or resource lookup.
status="$(curl -s -o "$TMP/write.out" -w '%{http_code}' -X POST \
  -H "Authorization: Bearer $ACCESS" \
  "http://localhost:$API_PORT/v1/services/does-not-exist/suspend")"
[ "$status" = "403" ] || { echo "error: read-only suspend returned $status: $(cat "$TMP/write.out")" >&2; exit 1; }
python3 -c "
import json
body = json.load(open('$TMP/write.out'))
assert body.get('code') == 'insufficient_token_scope', body
assert body.get('params', {}).get('required') == 'bex.write', body
print('  ✓ bex.read token refused RelCanOperate with insufficient_token_scope')
"

echo "-> 14/14 Settings -> Security & Compliance 'Connected agents': list -> revoke -> token dead..."
# w4/m18: the revocation surface m16's remembered consent shipped without.
# JAR_USER already carries a live Kratos session (since leg 9) — exactly the
# cookie the dashboard's /api/connected-agents route reads — and $ACCESS is
# the token leg 13 just minted for $CONSENT_CLIENT, still live.
list="$(curl -sf -b "$JAR_USER" "$DASH/api/connected-agents")"
echo "$list" | python3 -c "
import sys, json
agents = json.load(sys.stdin)
assert any(a['clientId'] == '$CONSENT_CLIENT' for a in agents), agents
print('  ✓ the authorized client is listed under Connected Agents')
"

revoke_access "$JAR_USER" "{\"clientId\":\"$CONSENT_CLIENT\"}"
echo "  ✓ revoke succeeded"

status="$(curl -s -m 5 -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $ACCESS" "$RESOURCE" || true)"
[ "$status" = "401" ] || { echo "error: /mcp still accepts the revoked client's token (status $status)" >&2; exit 1; }
echo "  ✓ the revoked client's access token is now rejected at /mcp (introspection inactive -> 401)"

list="$(curl -sf -b "$JAR_USER" "$DASH/api/connected-agents")"
echo "$list" | python3 -c "
import sys, json
agents = json.load(sys.stdin)
assert not any(a['clientId'] == '$CONSENT_CLIENT' for a in agents), agents
print('  ✓ the revoked client no longer appears in the list')
"

echo "-> extra/w8-m27 third-party bex.api umbrella is refused at consent..."
LEGACY_CLIENT="$(create_client 'legacy umbrella (e2e)' 'openid offline_access bex.api')"
JAR_LEGACY="$TMP/legacy.jar"
final="$(authorize "$LEGACY_CLIENT" "state-legacy" "$JAR_LEGACY" "openid+offline_access+bex.api")"
expect_at "$DASH/auth/consent" "$final" "legacy bex.api client did not stop at consent"
# The page renders the refusal in the reader's language since 10ded69c8; the
# route's own verdict, `scope_required`, rides its loader data in every one.
grep -q '"scope_required"' "$TMP/page.html" || { echo "error: bex.api umbrella was not refused: $(head -c 400 "$TMP/page.html")" >&2; exit 1; }
grep -q 'bex.read' "$TMP/page.html" || { echo "error: refusal did not name bex.read: $(head -c 400 "$TMP/page.html")" >&2; exit 1; }
[ -z "$(qparam "$final" code)" ] || { echo "error: refused bex.api flow still delivered a code: $final" >&2; exit 1; }
echo "  ✓ third-party bex.api is refused at consent as scope_required (no code)"

echo "-> extra/w7-079 signed in at the dashboard only: the first agent asks for no password..."
# The commonest first step of all: a person signed in on the dashboard's own
# login page, which never goes through Hydra, connects their first agent. Hydra
# does not remember this browser, so its login request is not skippable, and
# Kratos alone would answer it with a re-authentication form. The login page's
# server accepts the challenge against the live session instead
# (hydra-login.ts); the consent page still decides the grant.
JAR_DASH="$TMP/dashboard.jar"
dashboard_sign_in "$JAR_DASH"
FIRST_CLIENT="$(create_client 'first agent from a signed-in browser (e2e)')"
: >"$TMP/login_mode"
: >"$TMP/follow.chain"
final="$(authorize "$FIRST_CLIENT" "state-first" "$JAR_DASH")"
[ ! -s "$TMP/login_mode" ] || { echo "error: the signed-in browser was handed to Kratos's login ($(cat "$TMP/login_mode"))" >&2; exit 1; }
grep -q "^$DASH/auth/login?login_challenge=" "$TMP/follow.chain" ||
  { echo "error: Hydra never asked this browser to log in, so the leg proves nothing: $(cat "$TMP/follow.chain")" >&2; exit 1; }
expect_at "$DASH/auth/consent" "$final" "the first agent from a signed-in browser did not reach the consent page"
grep -q 'first agent from a signed-in browser (e2e)' "$TMP/page.html" || { echo "error: consent page does not name the client" >&2; exit 1; }
final="$(consent_decide approve "$JAR_DASH")"
expect_at "$CALLBACK" "$final" "approve did not reach the agent callback"
assert_bearer_works "$(exchange "$final" "$FIRST_CLIENT")"
grep -q ory_hydra_session "$JAR_DASH" || { echo "error: Hydra was not asked to remember the login" >&2; exit 1; }
echo "  ✓ the login page answered Hydra with the dashboard session: no password, then the consent page -> token"

# A client that asks for a fresh login, or for one newer than max_age, still
# gets Kratos's form even though the browser is signed in.
: >"$TMP/login_mode"
final="$(authorize "$FIRST_CLIENT" "state-prompt" "$JAR_DASH" "" "&prompt=login")"
[ "$(cat "$TMP/login_mode")" = "reauth-form" ] || { echo "error: prompt=login took the '$(cat "$TMP/login_mode")' path, want Kratos's re-authentication form" >&2; exit 1; }
expect_at "$CALLBACK" "$final" "the prompt=login authorization did not finish after the password"
sleep 2
: >"$TMP/login_mode"
final="$(authorize "$FIRST_CLIENT" "state-maxage" "$JAR_DASH" "" "&max_age=1")"
[ "$(cat "$TMP/login_mode")" = "reauth-form" ] || { echo "error: max_age=1 took the '$(cat "$TMP/login_mode")' path, want Kratos's re-authentication form" >&2; exit 1; }
expect_at "$CALLBACK" "$final" "the max_age authorization did not finish after the password"
echo "  ✓ prompt=login and an exceeded max_age still ask for the password"

echo "-> extra/w7-079 signed in at the dashboard only: bex login (RFC 8628) asks for no password..."
# The official Render CLI's `bex login`: the consent page's Approve is the only
# click, and the login before it must not ask again.
DEVICE_GRANT=urn:ietf:params:oauth:grant-type:device_code
# Seeded with production's registration by agent/seed (auth-bootstrap-client.sh).
CLI_CLIENT=429024F5E608930E2A65EF92591A25CC # hydra-device.ts RENDER_CLI_CLIENT_ID
expect_device_page() { # url what-went-wrong: the device page, with a code to post
  expect_at "$DASH/auth/device?" "$1" "$2"
  [ -n "$(form_field device_challenge)" ] || { echo "error: the device page has no form to post: $1" >&2; exit 1; }
}
# device_open <jar>: start a device login as the CLI does ($DEVICE_CODE) and open
# its link, which leads to the device page.
device_open() {
  local jar="$1" verify
  curl -sf -X POST -d "client_id=$CLI_CLIENT&scope=openid+offline_access+bex.read" "$ISSUER/oauth2/device/auth" >"$TMP/device.json"
  read -r DEVICE_CODE verify < <(python3 -c "import json; d = json.load(open('$TMP/device.json')); print(d['device_code'], d['verification_uri_complete'])")
  expect_device_page "$(follow "$verify" "$jar")" "the verification link did not reach the device page"
}
# device_post <jar>: post that page's form, as the page does once it loads.
# $PAIRED is where the browser goes next: Hydra's login for that code, or back to
# the page when it could not be paired.
device_post() {
  local jar="$1" loc
  curl -s -o /dev/null -D "$TMP/device.head" -c "$jar" -b "$jar" -X POST -H "Origin: $DASH_ORIGIN" \
    --data-urlencode "user_code=$(form_field user_code)" \
    --data-urlencode "device_challenge=$(form_field device_challenge)" "$(form_url)"
  loc="$(grep -i '^location:' "$TMP/device.head" | tr -d '\r' | cut -d' ' -f2 | tail -1)"
  [ -n "$loc" ] || { echo "error: the device page's form did not redirect: $(head -1 "$TMP/device.head")" >&2; return 1; }
  PAIRED="$(resolve "$DASH" "$loc")"
}
device_pair() { # jar
  device_open "$1"
  device_post "$1"
}
# The CLI's poll: "token", with the response in $TMP/agent-token.json, or the
# error. Hydra wants 5 seconds between two polls of one code.
device_poll() {
  curl -s -X POST -d "grant_type=$DEVICE_GRANT&device_code=$DEVICE_CODE&client_id=$CLI_CLIENT" "$ISSUER/oauth2/token" >"$TMP/agent-token.json"
  python3 -c "import json; t = json.load(open('$TMP/agent-token.json')); print('token' if t.get('access_token') and t.get('refresh_token') else t.get('error'))"
}
expect_poll() { # expected what
  local got
  got="$(device_poll)"
  [ "$got" = "$1" ] || { echo "error: $2: the device's poll answers '$got', want '$1'" >&2; return 1; }
}
expect_device_consent() { # url email: the consent page of a device login, naming that account alone
  local other="$USER_EMAIL"
  [ "$2" = "$USER_EMAIL" ] && other="$OTHER_EMAIL"
  expect_at "$DASH/auth/consent" "$1" "the device login did not stop at the consent page"
  # The code itself is in the tab only: scripts/ops/render-cli-auth-browser.cjs
  # checks that the page shows it.
  grep -q "bex CLI" "$TMP/page.html" && grep -q "Code of this sign-in" "$TMP/page.html" &&
    grep -q "$2" "$TMP/page.html" && ! grep -q "$other" "$TMP/page.html" ||
    { echo "error: the consent page does not name the CLI, the code and $2 alone" >&2; return 1; }
}
JAR_CLI="$TMP/cli.jar"
dashboard_sign_in "$JAR_CLI"
device_pair "$JAR_CLI"
: >"$TMP/follow.chain"
final="$(follow "$PAIRED" "$JAR_CLI")"
grep -q "^$DASH/auth/login?login_challenge=" "$TMP/follow.chain" ||
  { echo "error: Hydra never asked the device browser to log in: $(cat "$TMP/follow.chain")" >&2; exit 1; }
expect_device_consent "$final" "$USER_EMAIL"
expect_poll authorization_pending "before Approve"
final="$(consent_decide approve "$JAR_CLI")"
expect_at "$DASH/auth/device/success" "$final" "Approve did not reach the success page"
sleep 5
expect_poll token "after Approve"
assert_bearer_works "$(token_field access_token)"
agent_refresh "$CLI_CLIENT"
assert_bearer_works "$(token_field access_token)"
cp "$TMP/agent-token.json" "$TMP/cli-token.json"
echo "  ✓ device page -> no password -> consent page -> Approve -> success page -> the CLI's token works, before and after a refresh"

echo "-> extra/device a device login is the account's that approves it on the consent page..."
# One browser: the first account pairs the code and signs out, and the second
# signs in where Hydra asks. Only the second one's own Approve ends the poll.
JAR_DEVICE="$TMP/device.jar"
for decision in approve deny; do
  rm -f "$JAR_DEVICE"
  dashboard_sign_in "$JAR_DEVICE"
  device_pair "$JAR_DEVICE"
  login="$(curl -s -o /dev/null -w '%{redirect_url}' -c "$JAR_DEVICE" -b "$JAR_DEVICE" "$PAIRED")"
  expect_at "$DASH/auth/login?login_challenge=" "$login" "Hydra did not ask the device browser to log in"
  sign_out "$JAR_DEVICE"
  final="$(follow "$login" "$JAR_DEVICE")"
  expect_at "$DASH/auth/login?" "$final" "the signed-out browser was not asked to sign in"
  final="$(USER_EMAIL="$OTHER_EMAIL" login_if_asked "$final" "$JAR_DEVICE")"
  expect_device_consent "$final" "$OTHER_EMAIL"
  expect_poll authorization_pending "before the second account's decision"
  final="$(consent_decide "$decision" "$JAR_DEVICE")"
  sleep 5
  if [ "$decision" = approve ]; then
    expect_at "$DASH/auth/device/success" "$final" "the second account's Approve did not reach the success page"
    expect_poll token "after the second account's Approve"
    curl -sf -X POST --data-urlencode "token=$(token_field access_token)" "$HYDRA_ADM/admin/oauth2/introspect" |
      python3 -c "import sys,json; t=json.load(sys.stdin); assert t['active'] and t['sub'] == '$OTHER_ID', t" ||
      { echo "error: the device's token is not the second account's" >&2; exit 1; }
  else
    # Hydra v26.2.0 tells the poll nothing about a refusal: it waits until the
    # code expires.
    expect_at "$DASH/auth/device?device_error=denied" "$final" "Deny did not come back to the device page"
    grep -q "Sign-in not approved" "$TMP/page.html" || { echo "error: the device page does not say the sign-in was refused" >&2; exit 1; }
    expect_poll authorization_pending "after the second account's Deny"
  fi
done
echo "  ✓ the consent page names the second account; no token before its Approve, that account's token after it, none after Deny"

echo "-> extra/left the account Hydra remembers has signed out of this browser..."
# Hydra remembers a browser's last account apart from Kratos, and a request it
# made for that account takes no other. It answered the second account's password
# with the same request and prompt=login, so with a second form, and a device
# login lost its code on that way (w42-routine/111).
JAR_LEFT="$TMP/left.jar"
JAR_STAYED="$TMP/stayed.jar" # the first account's other browser
app_authorize() { # state jar [extra]: $TMP/login_mode is the last form, empty for none
  : >"$TMP/login_mode"
  agent_authorize bex-mobile "$MOBILE_REDIRECT" "$MOBILE_SCOPE" "$1" "$2" "&audience=$RESOURCE${3:-}"
}
expect_app_consent() { # url email login-mode what
  local other="$USER_EMAIL"
  [ "$2" = "$USER_EMAIL" ] && other="$OTHER_EMAIL"
  expect_at "$DASH/auth/consent" "$1" "$4 did not reach the consent page"
  [ "$(cat "$TMP/login_mode")" = "$3" ] ||
    { echo "error: $4 met the form '$(cat "$TMP/login_mode")' last, want '$3'" >&2; exit 1; }
  grep -q "$2" "$TMP/page.html" && ! grep -q "$other" "$TMP/page.html" ||
    { echo "error: $4: the consent page does not name $2 alone" >&2; exit 1; }
}
for jar in "$JAR_LEFT" "$JAR_STAYED"; do
  final="$(app_authorize state-first "$jar")"
  expect_app_consent "$final" "$USER_EMAIL" password-form "the first account's sign-in"
  final="$(consent_decide approve "$jar" "$MOBILE_REDIRECT")"
done
agent_token "$final" bex-mobile "$MOBILE_REDIRECT"
sign_out "$JAR_LEFT"
final="$(USER_EMAIL="$OTHER_EMAIL" app_authorize state-second "$JAR_LEFT")"
expect_app_consent "$final" "$OTHER_EMAIL" password-form "the second account's sign-in"
final="$(USER_EMAIL="$OTHER_EMAIL" app_authorize state-prompt "$JAR_LEFT" "&prompt=login")"
expect_app_consent "$final" "$OTHER_EMAIL" reauth-form "a client's own prompt=login"
sign_out "$JAR_LEFT"
final="$(follow "$ISSUER/oauth2/auth?response_type=code&client_id=bex-mobile&code_challenge=$CHALLENGE&code_challenge_method=S256&redirect_uri=$MOBILE_REDIRECT&state=state-none&scope=$MOBILE_SCOPE&audience=$RESOURCE&prompt=none" "$JAR_LEFT" "$MOBILE_REDIRECT")"
[ "$(qparam "$final" error)" = login_required ] ||
  { echo "error: prompt=none in a signed-out browser ended at $final, want login_required at the app" >&2; exit 1; }
session_sign_in "$JAR_LEFT"
final="$(app_authorize state-dashboard "$JAR_LEFT")"
expect_app_consent "$final" "$USER_EMAIL" "" "the first account, signed in at the dashboard again,"
sign_out "$JAR_LEFT"
USER_EMAIL="$OTHER_EMAIL" session_sign_in "$JAR_LEFT"
final="$(app_authorize state-again "$JAR_LEFT")"
expect_app_consent "$final" "$OTHER_EMAIL" "" "the second account, signed in at the dashboard,"
sign_out "$JAR_LEFT"
session_sign_in "$JAR_LEFT"
device_pair "$JAR_LEFT"
expect_device_page "$(follow "$PAIRED" "$JAR_LEFT")" "a device login where Hydra remembers another account did not start over with its code"
device_post "$JAR_LEFT"
expect_device_consent "$(follow "$PAIRED" "$JAR_LEFT")" "$USER_EMAIL"
agent_refresh bex-mobile
assert_bearer_works "$(token_field access_token)"
final="$(app_authorize state-stayed "$JAR_STAYED")"
expect_app_consent "$final" "$USER_EMAIL" signed-in-shortcircuit "the first account's other browser"
echo "  ✓ one form for the second account, none for whoever is signed in, a device login included; prompt=login and prompt=none are the client's; the first account's app and other browser go on"

echo "-> extra/device-old the device page posts a code that cannot be paired yet..."
# Every answer leads back to the page, which pairs that same code in the end.
JAR_LATE="$TMP/late.jar"
dashboard_sign_in "$JAR_LATE"
device_open "$JAR_LATE"
sign_out "$JAR_LATE"
device_post "$JAR_LATE"
final="$(follow "$PAIRED" "$JAR_LATE")"
expect_at "$DASH/auth/login" "$final" "the post, signed out, did not lead to the sign-in"
session_sign_in "$JAR_LATE"
back="$(resolve "$DASH" "$(qparam "$final" next)")"
# Paused, a server takes the connection and never answers.
for paused in "$KRATOS session_unavailable" "$HYDRA provider_unavailable"; do
  expect_device_page "$(follow "$back" "$JAR_LATE")" "the way back did not lead to the device page"
  docker pause "${paused% *}" >/dev/null
  device_post "$JAR_LATE"
  final="$(follow "$PAIRED" "$JAR_LATE")"
  docker unpause "${paused% *}" >/dev/null
  expect_at "$DASH/auth/device?device_error=${paused#* }&" "$final" "the post without ${paused% *} did not come back to the device page"
  back="$(resolve "$DASH" "$(python3 -c "
import html, re
m = re.search(r'<a[^>]* href=\"([^\"]*)\"[^>]*>Try again</a>', open('$TMP/page.html').read())
print(html.unescape(m.group(1)) if m else '')
")")"
  grep -q "Device authorization unavailable" "$TMP/page.html" && [ "$back" != "$DASH" ] ||
    { echo "error: without ${paused% *} the device page does not offer to try again" >&2; exit 1; }
done
expect_device_page "$(follow "$back" "$JAR_LATE")" "Try again did not lead to the device page"
device_post "$JAR_LATE"
expect_device_consent "$(follow "$PAIRED" "$JAR_LATE")" "$USER_EMAIL"
final="$(consent_decide approve "$JAR_LATE")"
expect_at "$DASH/auth/device/success" "$final" "Approve did not reach the success page"
expect_poll token "after a post that had to be repeated"
echo "  ✓ signed out, the sign-in and back; without Kratos or Hydra, a page to try again from; then the same code signs the CLI in"

echo "-> extra/aal2 a client with no consent page still waits for the second factor the session owes..."
# Last: from here on the test user has a second factor. JAR_DASH signed in
# before it existed, and Hydra still remembers that browser.
totp_code() { # base32 secret -> the current code
  python3 -c "
import base64, hashlib, hmac, struct, sys, time
s = sys.argv[1]
key = base64.b32decode(s + '=' * (-len(s) % 8))
d = hmac.new(key, struct.pack('>Q', int(time.time()) // 30), hashlib.sha1).digest()
o = d[-1] & 15
print('%06d' % ((struct.unpack('>I', d[o:o + 4])[0] & 0x7FFFFFFF) % 10**6))" "$1"
}
kratos_field() { # flow_json python-expression over the flow f and its nodes n(id or name)
  echo "$1" | python3 -c "
import sys, json
f = json.load(sys.stdin)
n = lambda k: next(x['attributes'] for x in f['ui']['nodes'] if k in (x['attributes'].get('id'), x['attributes'].get('name')))
print($2)"
}
totp_submit() { # flow_json jar secret
  curl -s -c "$2" -b "$2" -H 'Accept: application/json' -H 'Content-Type: application/json' \
    -d "{\"method\":\"totp\",\"totp_code\":\"$(totp_code "$3")\",\"csrf_token\":\"$(kratos_field "$1" "n('csrf_token')['value']")\"}" \
    "$(kratos_field "$1" "f['ui']['action']")"
}
flow="$(curl -s -c "$JAR_CLI" -b "$JAR_CLI" -H 'Accept: application/json' "$KRATOS_PUB/self-service/settings/browser")"
TOTP_SECRET="$(kratos_field "$flow" "n('totp_secret_key')['text']['text']")"
totp_submit "$flow" "$JAR_CLI" "$TOTP_SECRET" | python3 -c "import sys,json; assert json.load(sys.stdin)['state'] == 'success'" ||
  { echo "error: enrolling the second factor failed" >&2; exit 1; }
[ "$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_DASH" "$KRATOS_PUB/sessions/whoami")" = "403" ] ||
  { echo "error: the older session owes no second factor, so the leg proves nothing" >&2; exit 1; }
# First, since a browser finishes only the last authorization it started.
final="$(authorize "$TRUSTED_CLIENT" "state-aal2-none" "$JAR_DASH" "" "&prompt=none")"
expect_at "$CALLBACK" "$final" "prompt=none did not come back to the callback"
[ "$(qparam "$final" error)" = "login_required" ] || { echo "error: prompt=none was not answered login_required: $final" >&2; exit 1; }
final="$(authorize "$TRUSTED_CLIENT" "state-aal2" "$JAR_DASH")"
expect_at "$DASH/auth/login?" "$final" "a session owing a second factor was accepted"
[ "$(qparam "$final" aal)" = "aal2" ] || { echo "error: the login page was not asked for the second factor: $final" >&2; exit 1; }
next="$(qparam "$final" next)"
flow="$(curl -s -c "$JAR_DASH" -b "$JAR_DASH" -H 'Accept: application/json' "$KRATOS_PUB/self-service/login/browser?aal=aal2")"
totp_submit "$flow" "$JAR_DASH" "$TOTP_SECRET" >/dev/null
final="$(follow "$DASH$next" "$JAR_DASH")"
expect_at "$CALLBACK" "$final" "the second factor did not finish the sign-in"
assert_bearer_works "$(exchange "$final" "$TRUSTED_CLIENT")"
echo "  ✓ step-up first, then the sign-in finishes with no page; prompt=none -> login_required"

# After extra/aal2, whose prompt=none needs the consents this ends.
echo "-> extra/all Disconnect all signs bex login out too..."
cp "$TMP/cli-token.json" "$TMP/agent-token.json"
agent_refresh "$CLI_CLIENT"
disconnect_all "$JAR_DASH"
refresh_stopped "$CLI_CLIENT" "the CLI, after Disconnect all,"
echo "  ✓ the CLI's refresh token stops working"

if [ -n "${HOLD:-}" ]; then
  echo
  echo "HOLD=1: stack left up — dashboard :$DASH_PORT, hydra $ISSUER, kratos $KRATOS_PUB"
  echo "  consent-page client_id=$DENIED_CLIENT  user=$USER_EMAIL / $USER_PASSWORD"
  sleep "${HOLD_SECONDS:-900}"
fi

echo
echo "✓ w4/m9 + m16 + m17 + m18 end-to-end: registered client -> PKCE -> dashboard-driven Kratos login"
echo "  (native challenge accept, from a signed-out AND an already-signed-in browser)"
echo "  -> consent (headless for blessed clients, a real user decision for everyone"
echo "  else: approve / deny / remembered) -> token -> Bearer-authorized bex-api"
echo "  -> Connected Agents list -> revoke -> the same token 401s at /mcp"
echo "✓ w7/m426: an API key is a bearer on REST, GraphQL and MCP, and revocable"
echo "✓ w7/079: signed in at the dashboard only, the first agent and bex login ask"
echo "  for no password; prompt=login and max_age still do"
