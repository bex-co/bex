#!/usr/bin/env bash
# Create the Kubernetes Secrets Ory Kratos + Hydra + OpenFGA consume, out-of-band
# of GitOps (no secret material in git or Argo-managed manifests — repo rule;
# prod-grade committed secrets are w1/m7 SOPS/sealed-secrets territory).
#
# Reads the repo-local .env (gitignored — never commit or print it). Required keys
# (names only; values are never echoed):
#   KRATOS_SECRETS_DEFAULT    kratos "default" secret        (>= 16 chars)
#   KRATOS_SECRETS_COOKIE     kratos cookie secret           (>= 16 chars)
#   KRATOS_SECRETS_CIPHER     kratos cipher secret           (exactly 32 chars)
#   (the five KRATOS_SECRETS_* / HYDRA_SECRETS_* may each be a comma-separated
#    rotation list NEW,OLD; every element must meet the length rule)
#   HYDRA_SECRETS_SYSTEM      hydra system secret            (>= 16 chars)
#   HYDRA_SECRETS_COOKIE      hydra cookie secret            (>= 16 chars)
#   HYDRA_OIDC_PAIRWISE_SALT  hydra pairwise subject salt    (>= 8 chars)
#   OPENFGA_PRESHARED_KEY     openfga API preshared key      (>= 16 chars)
#   KRATOS_COURIER_SMTP_URI   kratos courier SMTP relay URI  (smtp:// or smtps://)
#     Prod (SendGrid): smtp://apikey:<sendgrid-api-key>@smtp.sendgrid.net:587
#       Port 587 + STARTTLS, NOT 465 — Hetzner blocks outbound 25/465; 587/2525 are
#       open. With :465 the courier loops on `dial tcp: i/o timeout` and mail never
#       lands, while the flow still reports "sent_email" (docs/ADR012-auth.md §11).
#     Local (Mailpit): smtp://mailpit.auth.svc:1025/?disable_starttls=true  (no TLS)
#     Written into the kratos Secret under the chart key `smtpConnectionURI`; the
#     courier is enabled in the values, so the key must exist (docs/ADR012-auth.md §11).
#
# Optional (social sign-in via Kratos oidc — docs/ADR012-auth.md §10). Each pair
# enables its provider in the kratos Secret's `oidc.yaml` fragment on its own;
# none set ⇒ the fragment is written disabled (a valid no-op). Turning one on
# takes its client id in infra/ops.conf, its secret in .env (and GitHub) and a
# re-run:
#   BEX_GITHUB_OIDC_CLIENT_ID     GitHub OAuth app client id
#   BEX_GITHUB_OIDC_CLIENT_SECRET GitHub OAuth app client secret
#   BEX_GOOGLE_OIDC_CLIENT_ID     Google OAuth client id (w7/m465)
#   BEX_GOOGLE_OIDC_CLIENT_SECRET Google OAuth client secret
#   BEX_GITLAB_OIDC_CLIENT_ID     GitLab application id (w7/m468)
#   BEX_GITLAB_OIDC_CLIENT_SECRET GitLab application secret
#   BEX_BITBUCKET_OIDC_CLIENT_ID     Bitbucket OAuth consumer key (w7/m468)
#   BEX_BITBUCKET_OIDC_CLIENT_SECRET Bitbucket OAuth consumer secret
#
# Bitbucket is not OpenID Connect, so Kratos reaches it through Dex (the `dex`
# Application, deploy/gitops/charts/dex; docs/ADR012-auth.md §10). With the
# Bitbucket pair set, this writes Dex's whole config into auth/dex (key
# config.yaml: the bitbucket-cloud connector and Kratos's static client),
# scales deploy/dex to one replica (restarting it when the config changed) and
# waits for it before Kratos gets the `bitbucket` button. Kratos's Dex client
# secret is minted once and kept in auth/dex (key kratosClientSecret). With the
# pair unset, deploy/dex is scaled to zero and auth/dex deleted, so nothing of
# Bitbucket runs. DEX_ISSUER_URL (default https://auth.bex.co/dex, the path the
# dex Ingress routes) and KRATOS_PUBLIC_URL (default https://auth.bex.co)
# override where Dex and Kratos answer.
#
# The workspace Google-login settings guard (w7/m465, docs/ADR012-auth.md §9b):
# the fragment also wires Kratos's settings flow to bex-api's internal settings
# guard. Its bearer is minted here once and kept in bex-system/
# bex-kratos-settings-guard (BEX_KRATOS_SETTINGS_GUARD_TOKEN, read back on every
# run), which bex-api's Deployment reads. Nothing to set in .env.
# KRATOS_SETTINGS_GUARD_URL overrides where Kratos calls bex-api (default: the
# in-cluster bex-api internal listener).
#
# ROTATE=1 BEX_SECRET_CHANGE=1 mints a new bearer and a new Dex client secret.
# It takes both: auth/kratos holds these two as well, and without
# BEX_SECRET_CHANGE=1 a run that would change a credential there is refused
# before it writes any Secret.
#
# The DSNs are composed from the CNPG-generated DB credentials (Secrets
# kratos-db-app / hydra-db-app / openfga-db-app, created by the Clusters in
# deploy/gitops/charts/auth-dbs/) — DB passwords never live in .env.
#
# Usage: scripts/ops/auth-secrets.sh             # create/update the Secrets (idempotent)
#        DRY_RUN=1 scripts/ops/auth-secrets.sh   # print what would be applied (names only)
# Requires: kubectl (respects $KUBECONFIG).
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$(dirname "$0")/../.."
# shellcheck source=lib/secret-install.sh
. "$script_dir/lib/secret-install.sh"
# shellcheck source=lib/kratos-oidc-fragment.sh
. "$script_dir/lib/kratos-oidc-fragment.sh"

NS=auth

# Load .env when present (local use); in CI the keys arrive as environment
# variables instead (deploy.yml exports them from GitHub Actions secrets). The
# client ids below are no secret and come from infra/ops.conf.
. scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1

# require NAME LEN [exact] — assert the .env key exists and is at least (or,
# with "exact", exactly) LEN characters. Never prints the value.
require() {
  local name="$1" len="$2" val="${!1:-}"
  [ -n "$val" ] || { echo "error: $name is missing or empty (.env or environment)" >&2; exit 1; }
  if [ "${3:-}" = "exact" ]; then
    [ "${#val}" -eq "$len" ] || { echo "error: $name must be exactly $len characters (got ${#val})" >&2; exit 1; }
  else
    [ "${#val}" -ge "$len" ] || { echo "error: $name must be at least $len characters (got ${#val})" >&2; exit 1; }
  fi
}

# require_list NAME LEN [exact] — like require, for Ory's rotatable secrets: the
# value may be a comma-separated list "NEW,OLD[,...]" (Ory signs/encrypts with the
# first and still accepts the rest), and EVERY element must pass the length rule.
# incident rebuild 2026-12-18: lets a restored database keep reading data written
# under the old secrets while new data uses the new one. Never prints a value.
require_list() {
  local name="$1" len="$2" val="${!1:-}" elem i=0
  [ -n "$val" ] || { echo "error: $name is missing or empty (.env or environment)" >&2; exit 1; }
  case "$val" in
    *[[:space:]]* | *\"* | ,* | *, | *,,*) echo "error: $name must be a comma-separated list without spaces, quotes or empty elements" >&2; exit 1 ;;
  esac
  local IFS=,
  for elem in $val; do
    i=$((i + 1))
    if [ "${3:-}" = "exact" ]; then
      [ "${#elem}" -eq "$len" ] || { echo "error: $name element $i must be exactly $len characters (got ${#elem})" >&2; exit 1; }
    else
      [ "${#elem}" -ge "$len" ] || { echo "error: $name element $i must be at least $len characters (got ${#elem})" >&2; exit 1; }
    fi
  done
}

# ory_list VALUE — render a rotation list the way the Ory charts render
# kratos/hydra.config.secrets.* lists into their own Secret ("a","b"), which the
# Ory env loader reads back as an array; a single value passes through as is.
ory_list() {
  case "$1" in
    *,*) printf '"%s"' "${1//,/\",\"}" ;;
    *) printf '%s' "$1" ;;
  esac
}

require_list KRATOS_SECRETS_DEFAULT 16
require_list KRATOS_SECRETS_COOKIE 16
require_list KRATOS_SECRETS_CIPHER 32 exact
require_list HYDRA_SECRETS_SYSTEM 16
require_list HYDRA_SECRETS_COOKIE 16
require HYDRA_OIDC_PAIRWISE_SALT 8
require OPENFGA_PRESHARED_KEY 16

# The courier is enabled in the values (docs/ADR012-auth.md §11), so the Kratos chart
# injects COURIER_SMTP_CONNECTION_URI from this key as a NON-optional secretKeyRef
# — the pod won't start without it. Require presence + an smtp(s):// shape (never
# echo the value; it carries the SendGrid API key in prod).
require KRATOS_COURIER_SMTP_URI 1
case "$KRATOS_COURIER_SMTP_URI" in
  smtp://* | smtps://*) : ;;
  *) echo "error: KRATOS_COURIER_SMTP_URI must be an smtp:// or smtps:// URI" >&2; exit 1 ;;
esac

# The Kratos OIDC fragment (a SECOND `--config` file the kratos Deployment loads
# via deployment.extraArgs; its client secrets and bearer must not live in git,
# so it rides this out-of-band Secret) is scripts/ops/lib/kratos-oidc-fragment.sh's
# kratos_oidc_fragment, pinned by scripts/ops/kratos-oidc-fragment.test.sh.
KRATOS_SETTINGS_GUARD_URL="${KRATOS_SETTINGS_GUARD_URL:-http://bex-api.bex-system.svc.cluster.local:8091}"

if [ "${DRY_RUN:-}" = "1" ]; then
  providers=""
  for provider in github google gitlab bitbucket; do
    kratos_oidc_pair "$(tr '[:lower:]' '[:upper:]' <<<"$provider")" && providers="$providers $provider"
  done
  if [ -n "$providers" ]; then
    echo "would apply secret $NS/kratos oidc.yaml key: providers ENABLED:$providers"
  else
    echo "would apply secret $NS/kratos oidc.yaml key: oidc disabled (no BEX_*_OIDC_* pair set)"
  fi
  echo "would apply secret $NS/kratos oidc.yaml key: settings guard -> $KRATOS_SETTINGS_GUARD_URL/internal/kratos/settings-guard"
  if kratos_oidc_pair BITBUCKET; then
    echo "would apply secret $NS/dex (keys: config.yaml kratosClientSecret): Bitbucket's bridge, issuer $(dex_issuer_url)"
    echo "would scale $NS/deploy/dex to 1 replica (restarted when its config changed)"
  else
    echo "would scale $NS/deploy/dex to 0 replicas and delete secret $NS/dex (BEX_BITBUCKET_OIDC_* unset)"
  fi
  echo "would ensure namespace $NS"
  echo "would apply secret $NS/kratos (keys: dsn secretsDefault secretsCookie secretsCipher smtpConnectionURI oidc.yaml)"
  echo "would apply secret bex-system/bex-kratos-settings-guard (keys: BEX_KRATOS_SETTINGS_GUARD_TOKEN)"
  echo "would apply secret $NS/hydra (keys: dsn secretsSystem secretsCookie oidcPairwiseSalt)"
  echo "would apply secret $NS/openfga (keys: uri keys)"
  exit 0
fi

# dsn CLUSTER DB — postgres:// DSN for a CNPG cluster's app user, from the
# credentials Secret CNPG generated (<cluster>-app). Fails without one.
dsn() {
  local cluster="$1" db="$2" user pass
  user="$(read_secret_key "$NS" "$cluster-app" username)" || return
  pass="$(read_secret_key "$NS" "$cluster-app" password)" || return
  [ -n "$user" ] && [ -n "$pass" ] || { echo "error: Secret $NS/$cluster-app has no username/password — is the CNPG Cluster $cluster up?" >&2; return 1; }
  printf 'postgres://%s:%s@%s-rw.%s.svc.cluster.local:5432/%s?sslmode=require' \
    "$user" "$pass" "$cluster" "$NS" "$db"
}

kubectl get namespace "$NS" >/dev/null 2>&1 || kubectl create namespace "$NS" >/dev/null

# Every value the Secrets below need is read or minted first, and compared with
# what auth/kratos holds, before any of them is written: a run that stops on the
# way leaves Kratos, Dex and bex-api agreeing on the credentials they share.
# Each DSN is an assignment of its own, since a failure inside an argument list
# would not stop the script.
kratos_dsn="$(dsn kratos-db kratos)"
hydra_dsn="$(dsn hydra-db hydra)"
openfga_dsn="$(dsn openfga-db openfga)"

# The settings guard's bearer: kept once minted, so Kratos and bex-api agree
# across runs. Never printed.
KRATOS_SETTINGS_GUARD_TOKEN=""
if [ "${ROTATE:-0}" != "1" ]; then
  KRATOS_SETTINGS_GUARD_TOKEN="$(read_secret_key bex-system bex-kratos-settings-guard BEX_KRATOS_SETTINGS_GUARD_TOKEN)"
fi
if [ -z "$KRATOS_SETTINGS_GUARD_TOKEN" ]; then
  command -v openssl >/dev/null || { echo "error: openssl is required to mint the settings guard bearer" >&2; exit 1; }
  KRATOS_SETTINGS_GUARD_TOKEN="$(openssl rand -hex 32)"
  echo "minted a new Kratos settings guard bearer"
fi
export KRATOS_SETTINGS_GUARD_URL KRATOS_SETTINGS_GUARD_TOKEN

# Kratos's client secret at Dex, Bitbucket's bridge, kept the same way, and the
# config Dex runs. Without the pair the fragment must not see a stale one.
unset DEX_KRATOS_CLIENT_SECRET
if kratos_oidc_pair BITBUCKET; then
  DEX_KRATOS_CLIENT_SECRET=""
  if [ "${ROTATE:-0}" != "1" ]; then
    DEX_KRATOS_CLIENT_SECRET="$(read_secret_key "$NS" dex kratosClientSecret)"
  fi
  dex_old="$(read_secret_key "$NS" dex config.yaml)"
  if [ -z "$DEX_KRATOS_CLIENT_SECRET" ]; then
    command -v openssl >/dev/null || { echo "error: openssl is required to mint Kratos's Dex client secret" >&2; exit 1; }
    DEX_KRATOS_CLIENT_SECRET="$(openssl rand -hex 32)"
    echo "minted a new Dex client secret for Kratos"
  fi
  export DEX_KRATOS_CLIENT_SECRET
fi

# The kratos Secret's credentials are kept as the cluster holds them
# (apply_secret_unchanged's rule), oidc.yaml's included: the client ids and
# secrets and the guard's bearer inside it. The rest of oidc.yaml is config
# main renders, so a provider, hook or provider type changed on main applies.
kratos_keys=(dsn "$kratos_dsn" secretsDefault "$(ory_list "$KRATOS_SECRETS_DEFAULT")"
  secretsCookie "$(ory_list "$KRATOS_SECRETS_COOKIE")" secretsCipher "$(ory_list "$KRATOS_SECRETS_CIPHER")"
  smtpConnectionURI "$KRATOS_COURIER_SMTP_URI")
oidc_yaml="$(kratos_oidc_fragment)"
secret_values_unchanged "$NS" kratos "${kratos_keys[@]}"
held_oidc_yaml="$(read_secret_key "$NS" kratos oidc.yaml)"
# shellcheck disable=SC2178 # a string here; a sourced function has a local array so named
changed="$(kratos_oidc_changed_credentials "$held_oidc_yaml" "$oidc_yaml" | paste -sd, -)"
# shellcheck disable=SC2128 # as above
if [ -n "$changed" ] && [ "${BEX_SECRET_CHANGE:-0}" != "1" ]; then
  echo "auth-secrets: $NS/kratos oidc.yaml already holds a different $changed; refusing to replace it (BEX_SECRET_CHANGE=1 rotates on purpose)" >&2
  exit 3
fi

# Bitbucket's bridge (docs/ADR012-auth.md §10): Dex comes up before Kratos
# offers the button, and goes away after it. Argo ignores deploy/dex's replica
# count (deploy/gitops/charts/dex/deployment.yaml), so this scale holds.
dex_scale() { # REPLICAS
  kubectl -n "$NS" scale deploy/dex --replicas="$1" >/dev/null
}
if kratos_oidc_pair BITBUCKET; then
  dex_config="$(dex_bitbucket_config)"
  apply_secret "$NS" dex Opaque \
    config.yaml "$dex_config" \
    kratosClientSecret "$DEX_KRATOS_CLIENT_SECRET"
  # A first install can run before Argo has synced the dex Application:
  # give it about five minutes.
  dex_replicas=""
  for _ in $(seq 1 60); do
    dex_replicas="$(kubectl -n "$NS" get deploy dex -o jsonpath='{.spec.replicas}' 2>/dev/null)" && break
    sleep 5
  done
  [ -n "$dex_replicas" ] \
    || { echo "error: deploy/dex never appeared in $NS — is the dex Argo Application synced? (kubectl -n argocd get application dex)" >&2; exit 1; }
  if [ "$dex_replicas" = 0 ]; then
    dex_scale 1
  elif [ "$dex_old" != "$dex_config" ]; then
    kubectl -n "$NS" rollout restart deploy/dex >/dev/null # Dex reads its config only at start
  fi
  kubectl -n "$NS" rollout status deploy/dex --timeout=180s >/dev/null \
    || { echo "error: deploy/dex did not become ready — kubectl -n $NS logs deploy/dex" >&2; exit 1; }
  echo "Bitbucket's bridge is up: Dex at $(dex_issuer_url)"
fi

# bex-api's copy of the bearer, then Kratos's, one right after the other.
kubectl get namespace bex-system >/dev/null 2>&1 || kubectl create namespace bex-system >/dev/null
apply_secret bex-system bex-kratos-settings-guard Opaque \
  BEX_KRATOS_SETTINGS_GUARD_TOKEN "$KRATOS_SETTINGS_GUARD_TOKEN"
apply_secret "$NS" kratos Opaque "${kratos_keys[@]}" oidc.yaml "$oidc_yaml"

# Without the pair, Dex goes away once Kratos no longer offers the button.
# One read on the usual deploy, where Dex is already off and its Secret gone.
if ! kratos_oidc_pair BITBUCKET; then
  dex_left="$(kubectl -n "$NS" get deploy/dex secret/dex --ignore-not-found \
    -o jsonpath='{range .items[*]}{.kind}:{.spec.replicas}{"\n"}{end}')"
  if grep -Eq '^Deployment:[1-9]' <<<"$dex_left"; then dex_scale 0; fi
  if grep -q '^Secret:' <<<"$dex_left"; then kubectl -n "$NS" delete secret dex >/dev/null; fi
fi

apply_secret_unchanged "$NS" hydra Opaque \
  dsn "$hydra_dsn" \
  secretsSystem "$(ory_list "$HYDRA_SECRETS_SYSTEM")" \
  secretsCookie "$(ory_list "$HYDRA_SECRETS_COOKIE")" \
  oidcPairwiseSalt "$HYDRA_OIDC_PAIRWISE_SALT"

# Key names `uri`/`keys` are what the openfga chart's templates hardcode
# (datastore.uriSecret / authn.preshared.keysSecret).
apply_secret_unchanged "$NS" openfga Opaque \
  uri "$openfga_dsn" \
  keys "$OPENFGA_PRESHARED_KEY"

# bex-api (ns bex-system) presents the same preshared key to OpenFGA — it can't
# mount the auth-namespace Secret, so it gets its own copy.
apply_secret_unchanged bex-system bex-openfga Opaque token "$OPENFGA_PRESHARED_KEY"

# bex-api's invite mailer (docs/ADR012-auth.md §11, w4/m12) shares the courier's relay.
# ADDR/FROM are non-secret and baked into the bex-api Deployment; only the
# credentials ride a Secret (referenced optional:true, so absent ⇒ mailer nil ⇒
# invites recorded but not emailed). Create bex-smtp only when a credential is set.
if [ -n "${BEX_SMTP_USERNAME:-}" ] || [ -n "${BEX_SMTP_PASSWORD:-}" ]; then
  apply_secret bex-system bex-smtp Opaque \
    username "${BEX_SMTP_USERNAME:-}" password "${BEX_SMTP_PASSWORD:-}"
fi
