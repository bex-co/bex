#!/usr/bin/env bash
# The Secret that build-cache-s3-credentials.sh and static-s3-credentials.sh
# install for an S3 key pair: apply_secret hands kubectl the whole manifest, and
# no command it runs carries the secret key in its arguments.
set -euo pipefail
cd "$(dirname "$0")/.."

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/bin"
real_jq="$(command -v jq)"
cat > "$work/bin/jq" << EOF_JQ
#!/usr/bin/env bash
printf '%s\n' "\$@" >> "$work/argv"
exec "$real_jq" "\$@"
EOF_JQ
cat > "$work/bin/kubectl" << EOF_KUBECTL
#!/usr/bin/env bash
printf '%s\n' "\$@" >> "$work/argv"
cat > "$work/manifest"
EOF_KUBECTL
chmod +x "$work/bin/jq" "$work/bin/kubectl"
PATH="$work/bin:$PATH"

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

ACCESS=FIXTUREACCESS
# The characters a Wasabi key may hold, and those a shell or jq could change.
SECRET='fixture/Secret+0=$x "q" \n'"'"
# The globals apply_secret reads in build-cache-s3-credentials.sh; the other
# script passes both as arguments.
# shellcheck disable=SC2034
NAMESPACE=fixture-ns SECRET_NAME=fixture-secret S3_REGION=eu-central-2

for script in build-cache-s3-credentials static-s3-credentials; do
  eval "$(sed -n '/^apply_secret()/,/^}/p' "scripts/$script.sh")"
  args=("$ACCESS" "$SECRET")
  [ "$script" = static-s3-credentials ] && args=("$NAMESPACE" "$SECRET_NAME" "${args[@]}")
  rm -f "$work/argv" "$work/manifest"
  apply_secret "${args[@]}"
  WANT_SECRET="$SECRET" "$real_jq" -n --arg by "$script" --arg access "$ACCESS" '{apiVersion: "v1", kind: "Secret", type: "Opaque",
    metadata: {namespace: "fixture-ns", name: "fixture-secret",
      labels: {"app.kubernetes.io/managed-by": $by, "app.bex.co/protected-from-tenant-mount": "true"}},
    stringData: {AWS_ACCESS_KEY_ID: $access, AWS_SECRET_ACCESS_KEY: env.WANT_SECRET, AWS_DEFAULT_REGION: "eu-central-2"}}' > "$work/want"
  if [ "$("$real_jq" -S . "$work/manifest")" = "$("$real_jq" -S . "$work/want")" ]; then
    pass "$script: the manifest holds the key pair unchanged"
  else
    fail "$script: the manifest is not the one wanted"
  fi
  if [ ! -s "$work/argv" ]; then
    fail "$script: no command was recorded"
  elif grep -qF -- "$SECRET" "$work/argv"; then
    fail "$script: the secret key is in a command's arguments"
  else
    pass "$script: no command carries the secret key in its arguments"
  fi
done

[ "$failures" -eq 0 ] || { echo "$failures check(s) failed" >&2; exit 1; }
echo "s3-credential-secrets: all passed"
