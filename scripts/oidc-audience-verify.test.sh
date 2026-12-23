#!/usr/bin/env bash
# Tests for scripts/oidc-audience-verify.sh with kubectl, docker and curl
# stubbed: a service with two or three providers passes, AWS beside GCP's
# credential configuration or MongoDB Atlas's chosen audience included, and
# each failure the script exists to catch (an STS taking another audience's
# token, a token with another provider's audience, a file variable without
# its trigger, a writable file, fewer than two providers, a GCP configuration
# naming another token file, an Atlas token for another audience, a refused
# Atlas audience that mounts a file) fails it. Its provider table must be the
# operator's (ManagedOIDCProviders).
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/oidc-audience-verify.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

ws="tea-d98210cbbpdc73dcrkvg"
srv="srv-c0000000000000000000"
export TEST_DIR=$tmp

# jwt <aud> [environment] prints an unsigned token with Render's claims.
jwt() {
  local payload
  payload=$(jq -cn --arg iss "$OIDC_ISSUER_BASE/$ws" --arg aud "$1" \
    --arg sub "workspace:$ws:environment:${2:-default}:service:$srv" '{iss: $iss, sub: $sub, aud: $aud, iat: 1000, exp: 4600}' |
    base64 | tr -d '\n=' | tr '/+' '_-')
  echo "eyJhbGciOiJFUzI1NiJ9.$payload.c2ln"
}
export -f jwt
export ws srv

mkdir -p "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'EOF'
#!/usr/bin/env bash
# The triggers set: all three, or the mode's subset.
set_triggers="AWS_ROLE_ARN ANTHROPIC_FEDERATION_RULE_ID OPENAI_IDENTITY_PROVIDER_ID"
case "$TEST_MODE" in
  two | stray) set_triggers="AWS_ROLE_ARN ANTHROPIC_FEDERATION_RULE_ID" ;;
  one) set_triggers="AWS_ROLE_ARN" ;;
  gcp | gcpcfg) set_triggers="AWS_ROLE_ARN GCP_WORKLOAD_IDENTITY_PROVIDER" ;;
  atlas | atlasaud) set_triggers="AWS_ROLE_ARN MONGODB_ATLAS_OIDC_AUDIENCE" ;;
  atlasreserved | atlasmounted) set_triggers="AWS_ROLE_ARN ANTHROPIC_FEDERATION_RULE_ID MONGODB_ATLAS_OIDC_AUDIENCE" ;;
esac
# The service's MONGODB_ATLAS_OIDC_AUDIENCE, with Render's surrounding
# whitespace, or a reserved one; the token's audience is the trimmed value,
# or a stale one.
atlas_value="  mongodb-atlas-prod  " atlas_token_aud=mongodb-atlas-prod
case "$TEST_MODE" in
  atlasreserved | atlasmounted) atlas_value="HTTPS://API.OpenAI.com/" ;;
  atlasaud) atlas_token_aud=mongodb-atlas-staging ;;
esac
gcp_resource=projects/123456789012/locations/global/workloadIdentityPools/bex-pool/providers/bex-provider
gcp_token_file=/var/lib/render/oidc/gcp.jwt
[ "$TEST_MODE" != gcpcfg ] || gcp_token_file=/var/lib/render/oidc/aws.jwt
file_of() {
  case "$1" in
    AWS_WEB_IDENTITY_TOKEN_FILE) echo "AWS_ROLE_ARN aws.jwt sts.amazonaws.com" ;;
    ANTHROPIC_IDENTITY_TOKEN_FILE) echo "ANTHROPIC_FEDERATION_RULE_ID anthropic.jwt api.anthropic.com" ;;
    OPENAI_IDENTITY_TOKEN_FILE) echo "OPENAI_IDENTITY_PROVIDER_ID openai.jwt api.openai.com" ;;
    MONGODB_ATLAS_IDENTITY_TOKEN_FILE) echo "MONGODB_ATLAS_OIDC_AUDIENCE mongodb-atlas.jwt $atlas_token_aud" ;;
  esac
}
case "$*" in
  "-n $ws get pods -l bex.co/app-id=$srv -o json")
    echo '{"items":[{"metadata":{"name":"web-old","deletionTimestamp":"2026-11-18T00:00:00Z"},"status":{"phase":"Running"}},{"metadata":{"name":"web-abc"},"status":{"phase":"Running"}}]}' ;;
  "-n $ws exec web-old "*) echo "exec into the terminating instance" >&2; exit 1 ;;
  "-n $ws exec web-abc -c app -- sh -c "*)
    all="$*"
    snippet=${all#*sh -c }
    var=$(grep -o '[A-Z_]*_\(ARN\|ID\|FILE\|PROVIDER\|CREDENTIALS\|AUDIENCE\)' <<<"$snippet" | head -1)
    case "$snippet" in
      'printf %s "${GOOGLE_APPLICATION_CREDENTIALS:-}"')
        [[ " $set_triggers " != *" GCP_WORKLOAD_IDENTITY_PROVIDER "* ]] || printf %s /var/lib/render/oidc/gcp-credentials.json ;;
      'cat "$GOOGLE_APPLICATION_CREDENTIALS"')
        jq -n --arg aud "//iam.googleapis.com/$gcp_resource" --arg file "$gcp_token_file" \
          '{universe_domain: "googleapis.com", type: "external_account", audience: $aud, subject_token_type: "urn:ietf:params:oauth:token-type:jwt", token_url: "https://sts.googleapis.com/v1/token", credential_source: {file: $file, format: {type: "text"}}, token_info_url: "https://sts.googleapis.com/v1/introspect"}' ;;
      'cat "/var/lib/render/oidc/gcp.jwt"') jwt "https://iam.googleapis.com/$gcp_resource" ;;
      'printf %s "${'*'_FILE:-}"')
        read -r trigger file _ <<<"$(file_of "$var")"
        # A refused Atlas audience mounts nothing, unless the mode says it did.
        if [ "$var" = MONGODB_ATLAS_IDENTITY_TOKEN_FILE ] && [ "$TEST_MODE" = atlasreserved ]; then
          :
        elif [[ " $set_triggers " == *" $trigger "* ]] || { [ "$TEST_MODE" = stray ] && [ "$var" = OPENAI_IDENTITY_TOKEN_FILE ]; }; then
          printf %s "/var/lib/render/oidc/$file"
        fi ;;
      'printf %s "${MONGODB_ATLAS_OIDC_AUDIENCE:-}"')
        [[ " $set_triggers " != *" MONGODB_ATLAS_OIDC_AUDIENCE "* ]] || printf %s "$atlas_value" ;;
      'printf %s "${'*)
        [[ " $set_triggers " != *" $var "* ]] || printf %s value ;;
      ': >>'*) [ "$TEST_MODE" = writable ] || { echo "Read-only file system" >&2; exit 1; } ;;
      'cat '*)
        read -r _ _ aud <<<"$(file_of "$var")"
        [ "$TEST_MODE" != sameaud ] || [ "$var" != ANTHROPIC_IDENTITY_TOKEN_FILE ] || aud=sts.amazonaws.com
        # A token minted before the service moved environment.
        if [ "$TEST_MODE" = othersub ] && [ "$var" = OPENAI_IDENTITY_TOKEN_FILE ]; then
          jwt "$aud" evm-c0000000000000000000
        else
          jwt "$aud"
        fi ;;
      *) echo "unexpected snippet $snippet" >&2; exit 1 ;;
    esac ;;
  *) echo "unexpected kubectl $*" >&2; exit 1 ;;
esac
EOF
cat >"$tmp/bin/docker" <<'EOF'
#!/usr/bin/env bash
case "$1" in
  run)
    echo "$*" >>"$TEST_DIR/docker-runs"
    for a in "$@"; do
      case "$a" in MINIO_IDENTITY_OPENID_CLIENT_ID=*) echo "${a#*=}" >"$TEST_DIR/audience-$(wc -l <"$TEST_DIR/docker-runs" | tr -d ' ')" ;; esac
    done
    echo container ;;
  logs) echo "INFO: IAM Roles: arn:minio:iam:::role/abc" ;;
  port) echo "127.0.0.1:900$(wc -l <"$TEST_DIR/docker-runs" | tr -d ' ')" ;;
  rm) ;;
  *) echo "unexpected docker $*" >&2; exit 1 ;;
esac
EOF
cat >"$tmp/bin/curl" <<'EOF'
#!/usr/bin/env bash
url="" token=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --data-urlencode) case "$2" in WebIdentityToken@*) token=$(cat "${2#WebIdentityToken@}") ;; esac; shift 2 ;;
    -d | -X) shift 2 ;;
    -sS) shift ;;
    *) url=$1; shift ;;
  esac
done
n=${url#http://127.0.0.1:900}; n=${n%/}
echo "$n" >>"$TEST_DIR/exchanges"
audience=$(cat "$TEST_DIR/audience-$n")
claimed=$(cut -d. -f2 <<<"$token" | tr '_-' '/+')
while [ $((${#claimed} % 4)) -ne 0 ]; do claimed="$claimed="; done
claimed=$(base64 -d <<<"$claimed" | jq -r .aud)
if [ "$audience" = "$claimed" ] || [ "$TEST_MODE" = cross ]; then
  echo "<Credentials><AccessKeyId>AKIA1</AccessKeyId><SecretAccessKey>s3cret</SecretAccessKey></Credentials>"
else
  echo "<Error><Code>InvalidParameterValue</Code><Message>Token audience mismatch</Message></Error>"
fi
EOF
chmod +x "$tmp/bin/"*

run() { # run <mode>
  rm -f "$tmp/docker-runs" "$tmp"/audience-* "$tmp/exchanges"
  TEST_MODE=$1 PATH="$tmp/bin:$PATH" bash "$script" "$ws" "$srv" >"$tmp/out" 2>&1
}

failures=0
check() { # check <name> <command…>
  local name=$1
  shift
  if "$@"; then
    echo "ok   $name"
  else
    echo "FAIL $name"
    sed 's/^/     /' "$tmp/out"
    failures=$((failures + 1))
  fi
}
fails_with() { ! run "$1" && grep -q "$2" "$tmp/out"; }
lines() { [ "$(wc -l <"$1" | tr -d ' ')" = "$2" ]; }
nine_exchanges() { lines "$tmp/docker-runs" 3 && lines "$tmp/exchanges" 9; }
six_refusals() { [ "$(grep -c '^PASS: an STS for .* refuses' "$tmp/out")" = 6 ]; }
two_pass() { run two && grep -q 'OPENAI_IDENTITY_PROVIDER_ID is not set, and neither is OPENAI_IDENTITY_TOKEN_FILE' "$tmp/out"; }
no_secret() { ! grep -q s3cret "$tmp/out"; }

export OIDC_ISSUER_BASE=https://oidc.bex.test
check "three providers pass" run healthy
check "three relying parties, nine exchanges" nine_exchanges
check "each token is refused for the two other audiences" six_refusals
check "the Anthropic token is refused where AWS's audience is expected" grep -q 'STS for sts.amazonaws.com refuses the anthropic token' "$tmp/out"
check "the AWS token is refused where Anthropic's audience is expected" grep -q 'STS for api.anthropic.com refuses the aws token' "$tmp/out"
check "credentials never reach the output" no_secret
check "two providers pass, and the third is reported unset" two_pass
check "an STS accepting another audience's token fails" fails_with cross "accepted the"
check "a token with another provider's audience fails" fails_with sameaud "anthropic: the token's claims are not Render's for aud api.anthropic.com"
check "tokens for two environments fail" fails_with othersub "different subjects"
check "a file variable without its trigger fails" fails_with stray "OPENAI_IDENTITY_PROVIDER_ID is not set, but OPENAI_IDENTITY_TOKEN_FILE"
check "a writable token file fails" fails_with writable "can write its token file"
gcp_rp="https://iam.googleapis.com/projects/123456789012/locations/global/workloadIdentityPools/bex-pool/providers/bex-provider"
gcp_pass() {
  run gcp && grep -q "PASS: gcp: GOOGLE_APPLICATION_CREDENTIALS is an external_account configuration for /var/lib/render/oidc/gcp.jwt" "$tmp/out" &&
    grep -q "PASS: gcp: the token is Render's for aud $gcp_rp" "$tmp/out" &&
    grep -q "STS for $gcp_rp refuses the aws token" "$tmp/out" && grep -q "STS for sts.amazonaws.com refuses the gcp token" "$tmp/out" &&
    lines "$tmp/docker-runs" 2 && lines "$tmp/exchanges" 4
}
check "GCP's token beside AWS's passes, for the audience its credential configuration names" gcp_pass
check "a GCP configuration naming another token file fails" fails_with gcpcfg "gcp: GOOGLE_APPLICATION_CREDENTIALS is not an external_account configuration for /var/lib/render/oidc/gcp.jwt"
# w41/m6: MongoDB Atlas's token is for the service's own trimmed
# MONGODB_ATLAS_OIDC_AUDIENCE, and an STS trusting the issuer for that
# audience takes it and refuses AWS's, each way round.
atlas_pass() {
  run atlas && grep -q "PASS: mongodb-atlas: MONGODB_ATLAS_OIDC_AUDIENCE is set and MONGODB_ATLAS_IDENTITY_TOKEN_FILE=/var/lib/render/oidc/mongodb-atlas.jwt" "$tmp/out" &&
    grep -q "PASS: mongodb-atlas: the token is Render's for aud mongodb-atlas-prod$" "$tmp/out" &&
    grep -q "STS for mongodb-atlas-prod refuses the aws token" "$tmp/out" && grep -q "STS for sts.amazonaws.com refuses the mongodb-atlas token" "$tmp/out" &&
    grep -q "an STS for mongodb-atlas-prod issued credentials for the mongodb-atlas token" "$tmp/out" &&
    lines "$tmp/docker-runs" 2 && lines "$tmp/exchanges" 4
}
check "MongoDB Atlas's token beside AWS's passes, for the audience the service chose" atlas_pass
check "an Atlas token for another audience than the variable's fails" fails_with atlasaud "mongodb-atlas: the token's claims are not Render's for aud mongodb-atlas-prod"
atlas_reserved_pass() {
  run atlasreserved && grep -q "PASS: mongodb-atlas: MONGODB_ATLAS_OIDC_AUDIENCE is reserved (api.openai.com), and MONGODB_ATLAS_IDENTITY_TOKEN_FILE is not set" "$tmp/out" &&
    lines "$tmp/docker-runs" 2
}
check "a reserved Atlas audience that mounts nothing passes, and has no relying party" atlas_reserved_pass
check "a reserved Atlas audience that mounts a file fails" fails_with atlasmounted "mongodb-atlas: MONGODB_ATLAS_OIDC_AUDIENCE is reserved (api.openai.com), but MONGODB_ATLAS_IDENTITY_TOKEN_FILE"
check "one provider is not enough" fails_with one "1 provider token(s) mounted"
check "a malformed workspace id is a usage error" bash -c "! bash '$script' tea-abc '$srv' 2>/dev/null"

# The script's provider table is the operator's: name, trigger, file
# variable, file and audience, in ManagedOIDCProviders order.
go_table=$(grep -o '{Name: "[^}]*}' "$repo_root/lego/types/v1alpha1/managed_oidc.go" |
  sed -E -e 's/\{Name: "([^"]*)", Trigger: "([^"]*)", FileEnv: "([^"]*)", File: "([^"]*)", Audience: "([^"]*)"\}/\1 \2 \3 \4 \5/' \
    -e 's/\{Name: "([^"]*)", Trigger: "([^"]*)", FileEnv: "([^"]*)", File: "([^"]*)", Config: "([^"]*)"\}/\1 \2 \3 \4 - \5/' \
    -e 's/\{Name: "([^"]*)", Trigger: "([^"]*)", FileEnv: "([^"]*)", File: "([^"]*)"\}/\1 \2 \3 \4 =/')
script_table=$(sed -n '/^providers="/,/"$/p' "$script" | sed -e 's/^providers="//' -e 's/"$//')
same_table() { [ -n "$go_table" ] && [ "$go_table" = "$script_table" ]; }
check "the provider table matches lego/types/v1alpha1/managed_oidc.go" same_table

if [ "$failures" -gt 0 ]; then
  echo "oidc-audience-verify.test: $failures failure(s)" >&2
  exit 1
fi
echo "oidc-audience-verify.test: all checks passed"
