#!/usr/bin/env bash
# shellcheck disable=SC2034 # the loops read each fragment by name
# Pins scripts/ops/lib/kratos-oidc-fragment.sh, the Kratos oidc.yaml config
# fragment scripts/ops/auth-secrets.sh writes (docs/ADR012-auth.md §10, §9b;
# w7/m465, w7/m468): each of the four social providers is enabled on its own
# pair of credentials, none leaves oidc disabled, a provider's sign-in refuses
# an unverified address and its sign-up asks bex-api whether the provider
# verified the email (ADR012 §9e) whenever a provider is on, and the settings guard
# hooks the profile and oidc settings methods with a parsed, authenticated
# web_hook, beside the profile method's after-save hook (w7/105). Bitbucket is a generic provider at Dex's issuer, and Dex's config
# (dex_bitbucket_config) is the other half of that bridge.
# Requires: bash, yq (mikefarah v4), base64.
set -euo pipefail
cd "$(dirname "$0")/../.."
. scripts/ops/lib/kratos-oidc-fragment.sh

fail=0
check() { # description, command...
  local what="$1"
  shift
  if "$@"; then echo "ok   $what"; else echo "FAIL $what" >&2; fail=1; fi
}

lib() { # FUNCTION, env assignments... → FUNCTION's output in a clean environment
  local fn="$1"
  shift
  env -i PATH="$PATH" "$@" bash -c '. scripts/ops/lib/kratos-oidc-fragment.sh; "$0"' "$fn"
}
fragment() { lib kratos_oidc_fragment "$@"; }

q() { yq -r "$2" <<<"$1"; }

GH=(BEX_GITHUB_OIDC_CLIENT_ID=gh-id BEX_GITHUB_OIDC_CLIENT_SECRET=gh-secret)
GOOGLE=(BEX_GOOGLE_OIDC_CLIENT_ID=google-id BEX_GOOGLE_OIDC_CLIENT_SECRET=google-secret)
GITLAB=(BEX_GITLAB_OIDC_CLIENT_ID=gitlab-id BEX_GITLAB_OIDC_CLIENT_SECRET=gitlab-secret)
# Bitbucket's pair is Dex's; Kratos signs in to Dex with the static client
# secret auth-secrets.sh mints.
BITBUCKET=(BEX_BITBUCKET_OIDC_CLIENT_ID=bb-id BEX_BITBUCKET_OIDC_CLIENT_SECRET=bb-secret DEX_KRATOS_CLIENT_SECRET=dex-kratos-secret)
GUARD=(KRATOS_SETTINGS_GUARD_URL=http://bex-api.bex-system.svc.cluster.local:8091/ KRATOS_SETTINGS_GUARD_TOKEN=guard-token)

none="$(fragment)"
github="$(fragment "${GH[@]}")"
google="$(fragment "${GOOGLE[@]}")"
gitlab="$(fragment "${GITLAB[@]}")"
bitbucket="$(fragment "${BITBUCKET[@]}")"
both="$(fragment "${GH[@]}" "${GOOGLE[@]}")"
all="$(fragment "${BITBUCKET[@]}" "${GITLAB[@]}" "${GOOGLE[@]}" "${GH[@]}")"
half="$(fragment BEX_GOOGLE_OIDC_CLIENT_ID=google-id)" # a client id without its secret enables nothing
gitlab_half="$(fragment BEX_GITLAB_OIDC_CLIENT_SECRET=gitlab-secret)"
bitbucket_half="$(fragment BEX_BITBUCKET_OIDC_CLIENT_ID=bb-id DEX_KRATOS_CLIENT_SECRET=dex-kratos-secret)"
# The Bitbucket pair without Dex's client secret: Kratos could not sign in to Dex.
bitbucket_no_dex="$(fragment BEX_BITBUCKET_OIDC_CLIENT_ID=bb-id BEX_BITBUCKET_OIDC_CLIENT_SECRET=bb-secret)"

for name in none github google gitlab bitbucket both all half gitlab_half bitbucket_half bitbucket_no_dex; do
  check "$name: parses as YAML" bash -c 'yq -e . >/dev/null <<<"$1"' _ "${!name}"
done

ids() { q "$1" '[.selfservice.methods.oidc.config.providers[].id] | join(",")'; }
provider() { # fragment, provider id → that provider's entry as YAML
  q "$1" ".selfservice.methods.oidc.config.providers[] | select(.id == \"$2\")"
}

check "no pair: oidc disabled, no flows" \
  test "$(q "$none" '.selfservice.methods.oidc.enabled')/$(q "$none" '.selfservice.flows')" = "false/null"
for name in half gitlab_half bitbucket_half bitbucket_no_dex; do
  check "$name: oidc disabled, no flows" \
    test "$(q "${!name}" '.selfservice.methods.oidc.enabled')/$(q "${!name}" '.selfservice.flows')" = "false/null"
done
check "GitHub pair only: only github" test "$(ids "$github")" = "github"
check "Google pair only: only google" test "$(ids "$google")" = "google"
check "GitLab pair only: only gitlab" test "$(ids "$gitlab")" = "gitlab"
check "Bitbucket pair only: only bitbucket" test "$(ids "$bitbucket")" = "bitbucket"
check "both pairs: github and google" test "$(ids "$both")" = "github,google"
check "every pair: all four, in a stable order" test "$(ids "$all")" = "github,google,gitlab,bitbucket"
check "google is a generic provider at Google's issuer with openid email profile" \
  test "$(q "$google" '.selfservice.methods.oidc.config.providers[0] | .id + " " + .provider + " " + .issuer_url + " " + (.scope | join(" ")) + " " + .client_id + " " + .client_secret')" \
  = "google generic https://accounts.google.com openid email profile google-id google-secret"
check "no provider is of a type that signs in from a posted ID token (google, apple, netid)" \
  test "$(q "$all" '[.selfservice.methods.oidc.config.providers[] | select(.provider == "google" or .provider == "apple" or .provider == "netid")] | length')" = "0"
check "gitlab is Kratos's built-in gitlab provider (gitlab.com) with userinfo's scopes" \
  test "$(provider "$gitlab" gitlab | yq -r '.provider + " " + (.issuer_url // "gitlab.com") + " " + (.scope | join(" ")) + " " + .client_id + " " + .client_secret')" \
  = "gitlab gitlab.com openid email profile gitlab-id gitlab-secret"
check "bitbucket is a generic provider at Dex's issuer, signing in as Dex's kratos client" \
  test "$(provider "$bitbucket" bitbucket | yq -r '.provider + " " + .issuer_url + " " + (.scope | join(" ")) + " " + .client_id + " " + .client_secret')" \
  = "generic https://auth.bex.co/dex openid email profile kratos dex-kratos-secret"
check "bitbucket's fragment never carries the Bitbucket pair (that is Dex's)" \
  bash -c '! grep -Eq "bb-id|bb-secret" <<<"$1"' _ "$bitbucket"
check "DEX_ISSUER_URL moves bitbucket's issuer (trailing slash dropped)" \
  test "$(provider "$(fragment "${BITBUCKET[@]}" DEX_ISSUER_URL=https://auth.example.com/dex/)" bitbucket | yq -r .issuer_url)" \
  = "https://auth.example.com/dex"
check "each provider names itself for the button" \
  test "$(q "$all" '[.selfservice.methods.oidc.config.providers[].label] | join(",")')" = "GitHub,Google,GitLab,Bitbucket"
check "github keeps its provider and scope" \
  test "$(q "$github" '.selfservice.methods.oidc.config.providers[0] | .provider + " " + (.scope | join(" "))')" = "github user:email"

for name in github google gitlab bitbucket both all; do
  check "$name: login hook mirrors the password flow" \
    test "$(q "${!name}" '[.selfservice.flows.login.after.oidc.hooks[].hook] | join(",")')" = "require_verified_address"
  check "$name: a sign-up asks bex-api, then signs in" \
    test "$(q "${!name}" '[.selfservice.flows.registration.after.oidc.hooks[].hook] | join(",")')" = "web_hook,session"
  hook=".selfservice.flows.registration.after.oidc.hooks[0].config"
  check "$name: the sign-up hook interrupts the flow, with no bearer" \
    test "$(q "${!name}" "$hook.method + \" \" + $hook.url + \" \" + ($hook.response.parse | tostring) + \" \" + ($hook.auth // \"no auth\")")" \
    = "POST http://bex-api.bex-system.svc.cluster.local:8091/internal/kratos/sign-up-guard?rule=provider-sign-up true no auth"
  check "$name: the sign-up hook sends the email and the addresses the provider verified" \
    grep -q '^function(ctx) { email: ctx.identity.traits.email, verified: .*\[a.value for a in ctx.identity.verifiable_addresses if a.verified\]' \
    <<<"$(q "${!name}" "$hook.body" | sed 's|^base64://||' | base64 --decode)"
done
# The other two sign-up rules carry nothing secret, so they are in the values
# file (ADR012 §9e): an account starts from the emailed code, never from a
# password, and a code never signs in.
VALUES=deploy/gitops/base/values/kratos.values.yaml
flows=".kratos.config.selfservice.flows"
check "sign-up starts from an emailed code, which creates the session" \
  test "$(yq -r ".kratos.config.selfservice.methods.code.passwordless_enabled, ([$flows.registration.after.code.hooks[].hook] | join(\",\")), (.kratos.identitySchemas[\"identity.schema.json\"] | from_json | .properties.traits.properties.email[\"ory.sh/kratos\"].credentials.code | (.identifier | tostring) + \" \" + .via)" "$VALUES" | paste -sd' ' -)" \
  = "true session true email"
for rule in registration.after.password:password-sign-up login.after.code:code-sign-in; do
  check "${rule%%:*} is refused by bex-api and nothing else runs" \
    test "$(yq -r "$flows.${rule%%:*}.hooks | (length | tostring) + \" \" + .[0].hook + \" \" + .[0].config.method + \" \" + .[0].config.url + \" \" + (.[0].config.response.parse | tostring)" "$VALUES")" \
    = "1 web_hook POST http://bex-api.bex-system.svc.cluster.local:8091/internal/kratos/sign-up-guard?rule=${rule##*:} true"
done

mapper() { # fragment, provider id → the decoded Jsonnet mapper
  provider "$1" "$2" | yq -r .mapper_url | sed 's|^base64://||' | base64 --decode
}
verified_mapper="local claims = std.extVar('claims'); { identity: { traits: { email: claims.email } + (if std.objectHas(claims, 'name') && claims.name != null then { name: claims.name } else {}) } + (if std.objectHas(claims, 'email_verified') && claims.email_verified == true then { verified_addresses: [{ via: 'email', value: claims.email }] } else {}) }"
for id in github google gitlab bitbucket; do
  check "$id's mapper marks a provider-verified email verified" test "$(mapper "$all" "$id")" = "$verified_mapper"
done

# The test-only issuer overrides register google and gitlab as generic providers.
stand_in="$(fragment "${GOOGLE[@]}" "${GITLAB[@]}" KRATOS_OIDC_GOOGLE_ISSUER=http://localhost:5556/dex KRATOS_OIDC_GITLAB_ISSUER=http://localhost:5556/dex)"
for id in google gitlab; do
  check "the e2e stand-in: $id is a generic provider at the issuer" \
    test "$(provider "$stand_in" "$id" | yq -r '.id + " " + .provider + " " + .issuer_url')" = "$id generic http://localhost:5556/dex"
done
check "the e2e stand-in keeps gitlab's label, scopes and mapper" \
  test "$(provider "$stand_in" gitlab | yq -r '.label + " " + (.scope | join(" ")) + " " + .mapper_url')" \
  = "$(provider "$gitlab" gitlab | yq -r '.label + " " + (.scope | join(" ")) + " " + .mapper_url')"

# Dex's config: the other half of the Bitbucket bridge.
dex="$(lib dex_bitbucket_config "${BITBUCKET[@]}")"
check "dex config parses as YAML" bash -c 'yq -e . >/dev/null <<<"$1"' _ "$dex"
check "dex: issuer is auth.bex.co/dex, memory storage, no approval screen" \
  test "$(q "$dex" '.issuer + " " + .storage.type + " " + (.oauth2.skipApprovalScreen | tostring) + " " + (.oauth2.responseTypes | join(","))')" \
  = "https://auth.bex.co/dex memory true code"
check "dex: one bitbucket-cloud connector on the Bitbucket pair, calling back to the issuer" \
  test "$(q "$dex" '[.connectors[] | .type + " " + .id + " " + .config.clientID + " " + .config.clientSecret + " " + .config.redirectURI] | join(";")')" \
  = "bitbucket-cloud bitbucket bb-id bb-secret https://auth.bex.co/dex/callback"
check "dex: one static client, Kratos's, redirecting to its bitbucket callback" \
  test "$(q "$dex" '[.staticClients[] | .id + " " + .secret + " " + (.redirectURIs | join(","))] | join(";")')" \
  = "kratos dex-kratos-secret https://auth.bex.co/self-service/methods/oidc/callback/bitbucket"
check "dex: no password database, no other connector" \
  test "$(q "$dex" '(.enablePasswordDB // false | tostring) + " " + (.connectors | length | tostring)')" = "false 1"
check "dex: the client the fragment signs in as is the one Dex serves" \
  test "$(q "$dex" '.staticClients[0].id + " " + .staticClients[0].secret + " " + .issuer')" \
  = "$(provider "$bitbucket" bitbucket | yq -r '.client_id + " " + .client_secret + " " + .issuer_url')"
dex_moved="$(lib dex_bitbucket_config "${BITBUCKET[@]}" DEX_ISSUER_URL=http://dex.auth.svc.cluster.local:5556/dex KRATOS_PUBLIC_URL=http://localhost:4433/)"
check "dex: DEX_ISSUER_URL and KRATOS_PUBLIC_URL move the issuer and both callbacks" \
  test "$(q "$dex_moved" '.issuer + " " + .connectors[0].config.redirectURI + " " + .staticClients[0].redirectURIs[0]')" \
  = "http://dex.auth.svc.cluster.local:5556/dex http://dex.auth.svc.cluster.local:5556/dex/callback http://localhost:4433/self-service/methods/oidc/callback/bitbucket"

# The settings guard.
guarded="$(fragment "${GOOGLE[@]}" "${GUARD[@]}")"
guard_only="$(fragment "${GUARD[@]}")"
check "no guard without its URL and token" test "$(q "$google" '.selfservice.flows.settings')" = "null"
check "a guard without providers leaves oidc disabled" \
  test "$(q "$guard_only" '.selfservice.methods.oidc.enabled')" = "false"
for name in guarded guard_only; do
  for method in profile oidc; do
    hook=".selfservice.flows.settings.after.$method.hooks[0]"
    check "$name: $method runs the settings guard" \
      test "$(q "${!name}" "$hook.hook + \" \" + $hook.config.method + \" \" + $hook.config.url")" \
      = "web_hook POST http://bex-api.bex-system.svc.cluster.local:8091/internal/kratos/settings-guard?method=$method"
    check "$name: $method's hook interrupts the flow and sends the bearer" \
      test "$(q "${!name}" "($hook.config.response.parse | tostring) + \" \" + $hook.config.auth.type + \" \" + $hook.config.auth.config.name + \" \" + $hook.config.auth.config.value + \" \" + $hook.config.auth.config.in")" \
      = "true api_key Authorization Bearer guard-token header"
    check "$name: $method sends the identity, its email, the request URL and the unlink the client names" \
      grep -q "identity_id: ctx.identity.id, email: .*request_url: ctx.request_url, unlink: .*ctx.flow.transient_payload.unlink else ''" \
      <<<"$(q "${!name}" "$hook.config.body" | sed 's|^base64://||' | base64 --decode)"
  done
  # w7/105: the profile method's second hook runs after the save, in the
  # background, its answer unread, so it can neither delay nor refuse the change.
  hook=".selfservice.flows.settings.after.profile.hooks[1]"
  check "$name: profile calls the after-save hook with the bearer" \
    test "$(q "${!name}" "$hook.hook + \" \" + $hook.config.method + \" \" + $hook.config.url + \" \" + $hook.config.auth.config.value")" \
    = "web_hook POST http://bex-api.bex-system.svc.cluster.local:8091/internal/kratos/settings-changed Bearer guard-token"
  check "$name: the after-save hook ignores its answer and cannot interrupt" \
    test "$(q "${!name}" "$hook.config | [(.response.ignore // \"unset\"), (.response.parse // \"unset\"), (.can_interrupt // \"unset\")] | join(\" \")")" = "true unset unset"
  check "$name: the after-save hook sends the identity alone" \
    test "$(q "${!name}" "$hook.config.body" | sed 's|^base64://||' | base64 --decode)" = 'function(ctx) { identity_id: ctx.identity.id }'
  check "$name: oidc has the guard alone" test "$(q "${!name}" '.selfservice.flows.settings.after.oidc.hooks | length')" = 1
  check "$name: the password method is not guarded" test "$(q "${!name}" '.selfservice.flows.settings.after.password')" = "null"
done

# Recovery's hooks live in the values file, not the fragment.
check "recovery signs out the account's other sessions" \
  test "$(yq -r '[.kratos.config.selfservice.flows.recovery.after.hooks[].hook] | join(",")' deploy/gitops/base/values/kratos.values.yaml)" = "revoke_active_sessions"

# auth-secrets.sh writes the fragment from this library, and its dry run names
# the providers and the guard without printing a secret. (It also reads a
# developer's .env when one exists, which may enable github too.)
# Placeholders of the lengths auth-secrets.sh requires, never credential-shaped.
long="$(printf 'x%.0s' {1..16})"
cipher="$(printf 'x%.0s' {1..32})"
dry_run() { # env assignments... → auth-secrets.sh's dry run
  env -i PATH="$PATH" HOME="$HOME" DRY_RUN=1 "$@" \
    KRATOS_SECRETS_DEFAULT="$long" KRATOS_SECRETS_COOKIE="$long" KRATOS_SECRETS_CIPHER="$cipher" \
    HYDRA_SECRETS_SYSTEM="$long" HYDRA_SECRETS_COOKIE="$long" HYDRA_OIDC_PAIRWISE_SALT="$long" \
    OPENFGA_PRESHARED_KEY="$long" KRATOS_COURIER_SMTP_URI=smtp://relay:587 bash scripts/ops/auth-secrets.sh
}
dry="$(dry_run "${GOOGLE[@]}" "${GITLAB[@]}" BEX_BITBUCKET_OIDC_CLIENT_ID=bb-id BEX_BITBUCKET_OIDC_CLIENT_SECRET=bb-secret)"
check "auth-secrets.sh dry run names the enabled providers" grep -Eq "providers ENABLED:( github)? google gitlab bitbucket$" <<<"$dry"
check "auth-secrets.sh dry run names the settings guard" grep -q "settings guard -> http://bex-api.bex-system.svc.cluster.local:8091/internal/kratos/settings-guard" <<<"$dry"
check "auth-secrets.sh dry run brings Bitbucket's Dex up" \
  bash -c 'grep -q "secret auth/dex (keys: config.yaml kratosClientSecret): Bitbucket.s bridge, issuer https://auth.bex.co/dex" <<<"$1" && grep -q "scale auth/deploy/dex to 1 replica" <<<"$1"' _ "$dry"
check "auth-secrets.sh dry run prints no secret" bash -c '! grep -Eq "google-secret|gitlab-secret|bb-secret" <<<"$1"' _ "$dry"
dry_off="$(dry_run "${GOOGLE[@]}")"
check "auth-secrets.sh dry run without the Bitbucket pair takes Dex down" \
  grep -q "scale auth/deploy/dex to 0 replicas and delete secret auth/dex" <<<"$dry_off"
check "auth-secrets.sh calls the library" grep -q 'oidc_yaml="$(kratos_oidc_fragment)"' scripts/ops/auth-secrets.sh
check "auth-secrets.sh writes Dex's config from the library" grep -q 'dex_config="$(dex_bitbucket_config)"' scripts/ops/auth-secrets.sh

# The credentials a fragment carries, and which of them another fragment changes.
guarded="$(fragment "${GH[@]}" "${GOOGLE[@]}" "${GITLAB[@]}" "${BITBUCKET[@]}" "${GUARD[@]}")"
changed() { kratos_oidc_changed_credentials "$1" "$2" | paste -sd, -; }
check "every credential: each provider's client id and secret, and the guard's bearer" \
  test "$(changed "$(sed -E 's/(client_(id|secret): )"[^"]*"/\1"rotated"/; s/Bearer guard-token/Bearer rotated/' <<<"$guarded")" "$guarded")" \
  = "bitbucket client_id,bitbucket client_secret,github client_id,github client_secret,gitlab client_id,gitlab client_secret,google client_id,google client_secret,settings-guard bearer"
old_shape="$(sed 's|provider: generic|provider: google|; /issuer_url: "https:\/\/accounts.google.com"/d' <<<"$guarded")"
check "a provider type or issuer changed on main changes no credential" test -z "$(changed "$old_shape" "$guarded")"
check "a provider added or removed changes no credential" \
  test -z "$(changed "$(fragment "${GOOGLE[@]}" "${GUARD[@]}")" "$guarded")$(changed "$guarded" "$(fragment "${GOOGLE[@]}" "${GUARD[@]}")")"
check "a held client secret CI would replace is named" \
  test "$(changed "$(sed 's|"google-secret"|"rotated-secret"|' <<<"$guarded")" "$guarded")" = "google client_secret"
check "a held bearer and client id CI would replace are named" \
  test "$(changed "$(sed 's|Bearer guard-token|Bearer rotated-token|; s|"gh-id"|"other-id"|' <<<"$guarded")" "$guarded")" = "github client_id,settings-guard bearer"

# auth-secrets.sh itself against a stub kubectl, from a copy of the scripts so a
# developer's .env is never read: it keeps the kratos Secret's credentials as
# the cluster holds them, oidc.yaml's included, and applies the rest of
# oidc.yaml as main renders it.
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/repo/scripts/ops/lib" "$work/bin" "$work/out"
cp scripts/ops/auth-secrets.sh "$work/repo/scripts/ops/"
cp scripts/ops/lib/env-file.sh scripts/ops/lib/secret-install.sh scripts/ops/lib/kratos-oidc-fragment.sh "$work/repo/scripts/ops/lib/"
# The stub's cluster is $HELD, one <name>.json a Secret, kept from run to run;
# $OUT gets a file for each write of this run. FAIL_READ names a Secret whose
# read the API server does not answer.
cat >"$work/bin/kubectl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  "-n "*" get secret ${FAIL_READ:-none} "*) echo "Unable to connect to the server: net/http: TLS handshake timeout" >&2; exit 1 ;;
  "get namespace auth" | "get namespace bex-system") ;;
  "-n "*" get secret "*" --ignore-not-found -o json") [ ! -f "$HELD/$5.json" ] || cat "$HELD/$5.json" ;;
  "-n "*" get secret "*" --ignore-not-found -o jsonpath={.data['"*"']}")
    key="${8#"jsonpath={.data['"}" key="${key%"']}"}"
    [ ! -f "$HELD/$5.json" ] || jq -j --arg k "${key//\\./.}" '.data[$k] // empty' "$HELD/$5.json" ;;
  "-n auth get deploy/dex secret/dex --ignore-not-found -o jsonpath="*) ;;
  "-n auth get deploy dex -o jsonpath={.spec.replicas}") printf 1 ;;
  "-n auth rollout restart deploy/dex") : >"$OUT/dex-restarted" ;;
  "-n auth rollout status deploy/dex --timeout="*) ;;
  "apply -f -")
    m="$(cat)" name="$(yq -r .metadata.name <<<"$m")"
    printf '%s\n' "$m" >"$OUT/$name.yaml"
    yq -o=json . <<<"$m" >"$HELD/$name.json" ;;
  *) echo "unexpected kubectl call: $*" >&2; exit 1 ;;
esac
MOCK
chmod +x "$work/bin/kubectl"
held_dir="$work/held"
empty_cluster() { # the databases' credentials, as CNPG leaves them, and no Secret of auth-secrets.sh's own
  rm -rf -- "$held_dir" && mkdir -p "$held_dir"
  local db
  for db in kratos-db hydra-db openfga-db; do
    jq -n '{data: {username: ("user" | @base64), password: ("pass" | @base64)}}' >"$held_dir/$db-app.json"
  done
}
empty_cluster
apply_run() { # env assignments... → auth-secrets.sh's exit status; its stderr in $work/err
  rm -f "$work/out"/*
  env -i PATH="$work/bin:$PATH" HOME="$HOME" HELD="$held_dir" OUT="$work/out" "$@" "${GOOGLE[@]}" \
    KRATOS_SECRETS_DEFAULT="$long" KRATOS_SECRETS_COOKIE="$long" KRATOS_SECRETS_CIPHER="$cipher" \
    HYDRA_SECRETS_SYSTEM="$long" HYDRA_SECRETS_COOKIE="$long" HYDRA_OIDC_PAIRWISE_SALT="$long" \
    OPENFGA_PRESHARED_KEY="$long" KRATOS_COURIER_SMTP_URI=smtp://relay:587 \
    bash "$work/repo/scripts/ops/auth-secrets.sh" >/dev/null 2>"$work/err"
}
run_status() { if apply_run "$@"; then echo 0; else echo $?; fi; }
applied_oidc() { sed -n 's/^  oidc.yaml: //p' "$work/out/kratos.yaml" | base64 --decode; }
held() { jq -r --arg k "$2" '.data[$k] // empty' "$held_dir/$1.json" | base64 --decode; } # SECRET KEY → its value
hold() { # SED-EXPR [KEY] — KEY (default oidc.yaml) of the kratos Secret the cluster holds, edited by SED-EXPR
  local key="${2:-oidc.yaml}" value
  value="$(held kratos "$key" | sed "$1" | base64 | tr -d '\n')"
  jq --arg k "$key" --arg v "$value" '.data[$k] = $v' "$held_dir/kratos.json" >"$work/edited.json"
  mv "$work/edited.json" "$held_dir/kratos.json"
}
check "a first run writes the kratos Secret" test "$(run_status)" = 0
check "  its oidc.yaml is the library's fragment" grep -q 'provider: generic' <(applied_oidc)
hold 's|provider: generic|provider: google|; /issuer_url: "https:\/\/accounts.google.com"/d'
check "a held fragment of another shape with the same credentials is replaced" \
  test "$(run_status)" = 0
check "  by main's fragment" grep -q 'issuer_url: "https://accounts.google.com"' <(applied_oidc)
hold 's|"google-secret"|"rotated-secret"|'
check "a held client secret CI's copy would replace stops the run (exit 3)" \
  test "$(run_status)" = 3
check "  nothing is applied to the kratos Secret" test ! -e "$work/out/kratos.yaml"
check "  the refusal names the credential, not its value" \
  bash -c 'grep -q "oidc.yaml already holds a different google client_secret" "$1" && ! grep -Eq "rotated-secret|google-secret" "$1"' _ "$work/err"
check "BEX_SECRET_CHANGE=1 replaces it on purpose" \
  test "$(run_status BEX_SECRET_CHANGE=1)" = 0
check "  with CI's client secret" grep -q '"google-secret"' <(applied_oidc)
hold 's|^.*$|rotated-cookie-secret-xxxxxxxx|' secretsCookie
check "a held Kratos secret CI's copy would replace still stops the run (exit 3)" \
  bash -c '[ "$1" = 3 ] && grep -q "already holds a different secretsCookie" "$2"' _ "$(run_status)" "$work/err"

# The credentials two sides share: the settings guard's bearer (Kratos and
# bex-api) and Kratos's Dex client secret (Kratos and Dex). A run writes both
# sides or neither.
PAIR=(BEX_BITBUCKET_OIDC_CLIENT_ID=bb-id BEX_BITBUCKET_OIDC_CLIENT_SECRET=bb-secret)
shared() { printf '%s %s' "$(held bex-kratos-settings-guard BEX_KRATOS_SETTINGS_GUARD_TOKEN)" "$(held dex kratosClientSecret)"; }
both_sides_agree() {
  local bearer client_secret kratos
  read -r bearer client_secret <<<"$(shared)"
  kratos="$(held kratos oidc.yaml)"
  [[ "$bearer" =~ ^[0-9a-f]{64}$ && "$client_secret" =~ ^[0-9a-f]{64}$ ]] \
    && [ "$(yq -r '.selfservice.flows.settings.after.profile.hooks[0].config.auth.config.value' <<<"$kratos")" = "Bearer $bearer" ] \
    && [ "$(provider "$kratos" bitbucket | yq -r .client_secret)" = "$client_secret" ] \
    && [ "$(held dex config.yaml | yq -r '.staticClients[0].secret')" = "$client_secret" ]
}
writes() { find "$work/out" -type f | wc -l | tr -d ' '; }

empty_cluster
check "a first install with Bitbucket's pair succeeds" test "$(run_status "${PAIR[@]}")" = 0
check "  Kratos, bex-api and Dex hold the same minted credentials" both_sides_agree
first="$(shared)"
check "the next run succeeds" test "$(run_status "${PAIR[@]}")" = 0
check "  keeps them" test "$(shared)" = "$first"
check "  and leaves Dex running, its config unchanged" test ! -e "$work/out/dex-restarted"
for secret in bex-kratos-settings-guard dex kratos kratos-db-app hydra-db-app openfga-db-app; do
  check "a run that cannot read $secret fails" test "$(run_status "${PAIR[@]}" FAIL_READ="$secret")" != 0
  check "  shows kubectl's error" grep -q "TLS handshake timeout" "$work/err"
  check "  writes nothing" test "$(writes)" = 0
  check "  and the next run succeeds" test "$(run_status "${PAIR[@]}")" = 0
  check "  with the credentials it had" test "$(shared)" = "$first"
done
check "ROTATE=1 alone is refused (exit 3)" test "$(run_status "${PAIR[@]}" ROTATE=1)" = 3
check "  names both credentials it would change" \
  grep -q "already holds a different bitbucket client_secret,settings-guard bearer" "$work/err"
check "  writes nothing" test "$(writes)" = 0
check "  and the next run succeeds" test "$(run_status "${PAIR[@]}")" = 0
check "ROTATE=1 BEX_SECRET_CHANGE=1 rotates them" test "$(run_status "${PAIR[@]}" ROTATE=1 BEX_SECRET_CHANGE=1)" = 0
check "  on every side" both_sides_agree
check "  to new values" bash -c '[ "${1% *}" != "${2% *}" ] && [ "${1#* }" != "${2#* }" ]' _ "$(shared)" "$first"
check "  and restarts Dex onto its new config" test -e "$work/out/dex-restarted"
check "  and the next run succeeds" test "$(run_status "${PAIR[@]}")" = 0

# No database address is saved without its credentials, even where no held
# value would refuse an empty one.
for db in kratos-db hydra-db openfga-db; do
  empty_cluster
  check "a first install that cannot read $db's credentials fails" test "$(run_status FAIL_READ="$db-app")" != 0
  check "  writes nothing" test "$(writes)" = 0
  rm -f "$held_dir/$db-app.json"
  check "one before $db has credentials fails" test "$(run_status BEX_SECRET_CHANGE=1)" != 0
  check "  says which Cluster to look at" grep -q "is the CNPG Cluster $db up?" "$work/err"
  check "  writes nothing" test "$(writes)" = 0
done

exit "$fail"
