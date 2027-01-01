#!/usr/bin/env bash
# Self-test for scripts/secret-argv-validate.sh (w3/m472), against throwaway
# fixture repositories. Every planted line is assembled from pieces at run
# time, so this file never matches the gate itself.
set -euo pipefail
cd "$(dirname "$0")/.."
validator="$PWD/scripts/secret-argv-validate.sh"

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
fails=0
ok() { echo "    ok: $1"; }
bad() {
  echo "FAIL: $1" >&2
  fails=$((fails + 1))
}

# The names, built so no line here expands one.
hc='HCLOUD''_TOKEN'
cf='CLOUDFLARE_API''_TOKEN'
bao='BAO_ROOT''_TOKEN'
s3='TF_STATE_SECRET''_KEY'
boot='BEX_BOOTSTRAP_CLIENT''_SECRET'
mint='bex_hydra_token''_request'
fl='--from-''literal'
pki='/etc/kubernetes/''pki/ca.key'

repo="$work/repo"
mkdir -p "$repo/scripts/lib" "$repo/scripts/ops/lib"
git -C "$repo" init -q
git -C "$repo" config user.email test@example.invalid
git -C "$repo" config user.name test
# Listed names that are not secrets, and user and local-stack tokens.
public_names=(BEX_GITHUB_OIDC_CLIENT_ID EXPO_ASC_KEY_ID EXPO_ASC_ISSUER_ID BEX_SSH_PUBLIC_KEY
  BEX_SSH_KNOWN_HOSTS TF_STATE_BUCKET TF_STATE_ENDPOINT TF_STATE_REGION)
user_names=(RENDER_API_KEY BEX_API_TOKEN CP_TOKEN)
# A list without the operator-held names: the gate covers them whether or not
# they are listed.
{
  printf '# fixture\n%s production-restore\n%s production-infra # comment\n%s production-deploy\n' "$bao" "$s3" "$boot"
  printf '%s production-deploy\n' "${public_names[@]}"
} > "$repo/scripts/production-secrets.txt"
# Clean forms: the helpers, a header built elsewhere, the token on stdin, a
# request body on stdin, a bearer minted through the helper and sent through
# it, a commented-out example, an unlisted name (a user token, which w3/m472
# t003 keeps out of scope), a longer name sharing the prefix, and a listed
# name that is a separate argument, not the flag's.
{
  printf 'source scripts/ops/lib/curl-auth.sh\n'
  printf 'bex_curl_bearer %s -sf "https://api.hetzner.cloud/v1/servers"\n' "$hc"
  printf 'bex_curl_bearer %s -sf "https://api.cloudflare.com/client/v4/zones"\n' "$cf"
  printf 'curl -sf -H "$auth" "https://example.invalid"\n'
  printf 'curl --config - <<< "header = \\"X-Vault-Token: $%s\\""\n' "$bao"
  printf 'curl -s -X POST "$url" -d @- <<< "grant_type=client_credentials&client_id=x&client_secret=$%s"\n' "$boot"
  printf 'boot_bearer="$(%s %s bex-bootstrap "$url" | jq -r .access_token)"\n' "$mint" "$boot"
  printf 'bex_curl_bearer boot_bearer -sf "https://example.invalid"\n'
  # A command substitution in a flag's argument, in the file that mints:
  # secrets-verify.sh's login body.
  printf 'curl -sf -X POST "$url" -d "{\\"jwt\\":\\"$(cat "$jwt_file")\\"}"\n'
  printf '# curl -H "Authorization: Bearer $%s" (the old form)\n' "$hc"
  printf 'curl -H "Authorization: Bearer $DEV_ONLY_TOKEN" http://localhost\n'
  printf 'curl -H "Authorization: Bearer $RENDER_API_KEY" https://api.render.com/v1/services\n'
  printf 'curl -H "Authorization: Bearer ${%s_OTHER}" http://localhost\n' "$hc"
  printf 'curl -u user https://x/$%s\n' "$hc"
} > "$repo/scripts/clean.sh"
# The same secrets handed to the other commands off their command lines: a line
# of input, the environment, an assignment ahead of the command, an export in a
# subshell, and the text of ${NAME:+text}.
{
  printf 'secret="${%s:?}"\n' "$s3"
  printf 'jq -Rn "{password: input}" <<< "$secret"\n'
  printf 'PW="$secret" jq -n "{password: env.PW}"\n'
  printf 'PGPASSWORD="$secret" psql -h "$host" -c "select 1"\n'
  printf 'VALUE="$secret" awk %s "$file"\n' "'{ print ENVIRON[\"VALUE\"] }'"
  printf '(export TOKEN="$secret"; exec ./server)\n'
  printf 'env ${%s:+--with-token} ./server\n' "$s3"
  printf 'store() { jq -Rn "{name: \\$n, value: input}" --arg n "$1" <<< "$2"; }\n'
  printf 'store password "$secret"\n'
  printf 'curl --config <(printf "header = \\"X: %%%%s\\"" "$secret") "$url"\n'
  printf 'init_file="$dir/%s.json"\njq -r .token "$init_file"\n' 'root''_token'
} > "$repo/scripts/sinks-clean.sh"
# A file beside the one a minted token was written to holds something else.
{
  printf 'kubectl %s api > "$DIR/api.jwt"\n' 'create token'
  printf 'curl -H "Authorization: Bearer $(cat "$DIR/local.key")" http://localhost\n'
} > "$repo/scripts/files-clean.sh"
# A minted bearer is a listed name only in the file that mints it: another
# file's variable of the same name is not one.
printf 'curl -H "Authorization: Bearer $boot_bearer" http://localhost\n' > "$repo/scripts/other.sh"
# The helper is the one place allowed to build the header, whatever it names.
printf 'curl -H "Authorization: Bearer $%s" "$@"\n' "$hc" > "$repo/scripts/ops/lib/curl-auth.sh"
# A Secret value as a file, a ConfigMap's --from-literal, and the two local-cluster
# harnesses' random development Secrets all pass.
{
  printf 'kubectl create secret generic s --from-file=private="$dir/private" --dry-run=client -o yaml\n'
  printf 'kubectl create secret generic s --from-env-file="$env_file" --dry-run=client -o yaml\n'
  printf 'kubectl -n "$ns" create configmap bex-ssh %s=host="$host" --dry-run=client -o yaml\n' "$fl"
  printf 'kubectl create cm bex-ssh %s host="$(a | b; c)" \\\n  %s=port="$port"\n' "$fl" "$fl"
} > "$repo/scripts/kube-clean.sh"
printf 'kubectl create secret generic kratos %s=dsn="$(dsn)" \\\n  %s=cookie="$(openssl rand -hex 16)"\n' "$fl" "$fl" \
  > "$repo/scripts/dev-env.sh"
printf 'kubectl create secret generic bex %s=token="$token"\n' "$fl" > "$repo/scripts/mock-cluster.sh"
# kubectl exec with a secret that is not one of its arguments: on its stdin
# from a pipe or a here-string, the pod's own variable in single quotes or
# escaped, an environment assignment ahead of kubectl, a commented-out line, an
# unlisted user token, and a wrapper called with no secret.
{
  printf 'printf "%%s" "$%s" | kubectl exec -i "$pod" -- sh -c %s\n' "$boot" "'read -r s'"
  printf 'kubectl -n "$ns" exec -i "$pod" -- sh -c %s <<< "$%s"\n' "'read -r s'" "$boot"
  printf 'kubectl exec "$pod" -- sh -c %s\n' "'bao login \$$bao'"
  printf 'kubectl exec "$pod" -- sh -c "echo \\$%s"\n' "$bao"
  printf 'pod_token="$%s" kubectl exec "$pod" -- true\n' "$hc"
  printf '# kubectl exec "$pod" -- bao login "$%s" (the old form)\n' "$bao"
  printf 'kubectl exec "$pod" -- env TOKEN="$RENDER_API_KEY" true\n'
  printf 'in_pod() { kubectl -n "$ns" exec "$pod" -- "$@"; }\n'
  printf 'in_pod bao status\n'
  printf 'kubectl exec "$pod" -- sh -c %s\n' "'curl -H \"X-Vault-Token: \$$bao\" u; psql \"\$$bao\"'"
  printf 'put() { kubectl exec -i "$pod" -- sh -c "cat > /x" <<< "$1"; }\nput "$%s"\n' "$bao"
} > "$repo/scripts/exec-clean.sh"
# A document whose shell blocks are clean, and one that spells the refused forms
# where nobody runs them: in a sentence, in a block of another language, in the
# shell block a longer fence quotes, and on the board.
mkdir -p "$repo/docs" "$repo/.pm"
{
  printf 'Send it with the helper:\n\n```sh\nbex_curl_bearer %s "$url"\n```\n' "$hc"
  printf '\n```bash title="read two files"\njq -n --rawfile key <(ssh "$host" cat %s) "{}"\n```\n' "$pki"
} > "$repo/docs/clean.md"
{
  printf 'Never `curl -H "X: $%s"`, nor ```curl -H "X: $%s"``` in a sentence.\n' "$hc" "$hc"
  printf 'curl -H "X: $%s"\n%s=x=y\n' "$hc" "$fl"
  printf '```text\ncurl -H "X: $%s"\n```\n~~~ yaml\ncurl -H "X: $%s"\n~~~\n' "$hc" "$hc"
  printf '````markdown\n```sh\ncurl -H "X: $%s"\n```\n````\n' "$hc"
} > "$repo/docs/prose.md"
printf '```sh\ncurl -H "X: $%s"\nkubectl create secret generic s %s=x="$x"\n```\n' "$hc" "$fl" > "$repo/.pm/note.md"
git -C "$repo" add -A
git -C "$repo" commit -qm clean

run() { SECRET_ARGV_ROOT="$repo" bash "$validator" "$@" > "$work/out" 2>&1; }

echo "secret-argv-validate.sh"
if run; then ok "the clean forms pass"; else bad "the clean forms failed: $(cat "$work/out")"; fi
if run HEAD; then ok "the clean forms pass at HEAD"; else bad "the clean forms failed at HEAD"; fi
# Stock Ubuntu's awk is mawk, which evaluates some expressions in another order
# than gawk or macOS's awk; where it is installed, the clean forms pass under
# it too, whatever awk the host runs by default.
if mawk_bin="$(command -v mawk)"; then
  mkdir -p "$work/mawk"
  ln -s "$mawk_bin" "$work/mawk/awk"
  if PATH="$work/mawk:$PATH" run HEAD; then ok "the clean forms pass under mawk"; else bad "the clean forms failed under mawk: $(cat "$work/out")"; fi
fi

# expect_pass <description> <lines>: planting the lines passes.
expect_pass() {
  printf '%s\n' "$2" > "$repo/scripts/planted.sh"
  git -C "$repo" add scripts/planted.sh
  if run; then ok "$1"; else bad "$1: refused: $(cat "$work/out")"; fi
  git -C "$repo" rm -qf scripts/planted.sh
}

# expect_hit <description> <lines> [<line number>] [<file>]: planting the lines as
# line 3 on fails the gate, which names the file and the line (3 unless given);
# removing them passes again. The file is a script, or the document given.
expect_hit() {
  local description="$1" line="$2" want="${3:-3}" file="${4:-scripts/planted.sh}"
  case "$file" in
    *.md) printf '# Runbook\n\n%s\n' "$line" > "$repo/$file" ;;
    *) printf '#!/usr/bin/env bash\nset -e\n%s\n' "$line" > "$repo/$file" ;;
  esac
  git -C "$repo" add "$file"
  if run; then
    bad "$description: not refused"
  elif grep -q "^  $file:$want:" "$work/out"; then
    ok "$description"
  else
    bad "$description: refused without naming $file:$want"
  fi
  git -C "$repo" rm -qf "$file"
}

# The pre-w3/m472 fetch-app-kubeconfig.sh:77 form, continued on the next line.
expect_hit "the old fetch-app-kubeconfig.sh form" \
  "$(printf 'curl -sf -H "Authorization: Bearer $%s" \\\n  "https://api.hetzner.cloud/v1/servers"' "$hc")"
expect_hit "a braced expansion in an argument array" \
  "$(printf 'auth=(-H "Authorization: Bearer ${%s}")' "$hc")"
expect_hit "a listed name in --header=" \
  "$(printf 'curl --header="X-Vault-Token: $%s" http://127.0.0.1:8200' "$bao")"
# The flag is passed separately so the planted line is not a credential shape
# to the secret scanner (gitleaks curl-auth-user).
expect_hit "a listed name in -u user:password" \
  "$(printf 'curl %s "admin:$%s" https://example.invalid' -u "$s3")"
expect_hit "--oauth2-bearer" \
  "$(printf 'curl --oauth2-bearer "$%s" https://example.invalid' "$hc")"
expect_hit "-H at the end of a short-option cluster" \
  "$(printf 'curl -sfH "Authorization: Bearer $%s" https://example.invalid' "$hc")"
expect_hit "an unquoted expansion" \
  "$(printf 'curl -H Authorization:Bearer$%s https://example.invalid' "$hc")"
# Request bodies: the pre-fix logs-verify.sh token request, and the other
# data and form flags.
expect_hit "a listed name in a -d request body" \
  "$(printf 'curl -sf -X POST "$url" \\\n  -d "grant_type=client_credentials&client_id=bex-bootstrap&client_secret=$%s"' "$boot")" 4
expect_hit "a listed name in --data-urlencode" \
  "$(printf 'curl --data-urlencode "client_secret=$%s" https://example.invalid' "$boot")"
expect_hit "a listed name in -F" \
  "$(printf 'curl -F "secret=${%s}" https://example.invalid' "$s3")"
expect_hit "CLOUDFLARE_API_TOKEN in --header, though no table lists it" \
  "$(printf 'args=(--header "Authorization: Bearer $%s")' "$cf")"
# A bearer minted from a listed client secret through the helper is listed in
# its file, in either order and in the brace-group form the verify scripts use.
expect_hit "a minted bearer sent in -H" \
  "$(printf 'T="$(%s %s bex-bootstrap "$url" | jq -r .access_token)"\ncurl -H "Authorization: Bearer $T" "$api"' "$mint" "$boot")" 4
expect_hit "a minted bearer sent in -H above the mint" \
  "$(printf 'curl -H "Authorization: Bearer ${T}" "$api"\nT="$({ %s %s bex-bootstrap "$url" || true; } | jq -r .access_token)"' "$mint" "$boot")"

# Any Secret value as --from-literal, whatever its name: the pre-2026-12-22
# disk-snapshot-secret.sh age key (continued lines), seal-secret.sh's argument
# array, and the space-separated form.
expect_hit "a Secret value as a literal flag on a continued line" \
  "$(printf '"${KUBE[@]}" -n "$ns" create secret generic disk-age \\\n  %s=private="$private" \\\n  --dry-run=client -o yaml' "$fl")" 4
expect_hit "a Secret value as a literal flag in an argument array" \
  "$(printf 'args+=(%s="$kv")' "$fl")"
expect_hit "a Secret value as a literal flag and a separate argument" \
  "$(printf 'kubectl create secret generic s %s key="$value"' "$fl")"
expect_hit "a literal flag whose argument is in single quotes" \
  "$(printf "kubectl create secret generic s %s 'key=value'" "$fl")"
expect_hit "a literal flag whose argument is on the next line" \
  "$(printf 'kubectl create secret generic s %s \\\n  key="$value"' "$fl")"
expect_hit "a literal flag in quotes" \
  "$(printf 'args=("%s" "key=$value")' "$fl")"
expect_hit "a literal flag at the end of an array's line" \
  "$(printf 'args=(%s\n  "key=$value")' "$fl")"
# Only the command that creates the ConfigMap passes, not a line that says so.
expect_hit "a Secret whose name says configmap" \
  "$(printf 'kubectl -n configmap create secret generic my-configmap %s=key="$value"' "$fl")"
expect_hit "a Secret beside a comment about a ConfigMap" \
  "$(printf 'kubectl create secret generic s %s=key="$value" # not create configmap x' "$fl")"
expect_hit "a Secret after a ConfigMap on one line" \
  "$(printf 'kubectl create configmap c %s=a=b; kubectl create secret generic s %s=key="$value"' "$fl" "$fl")"

# A secret in a kubectl exec command line: the pre-fix auth-bootstrap-client.sh
# form (a variable assigned from the listed name, a one-line wrapper around
# kubectl exec, the call continued over lines), a listed name passed directly,
# through a function around kubectl, inside a command substitution, and to a
# multi-line wrapper.
expect_hit "the old auth-bootstrap-client.sh form" \
  "$(printf 'secret="${env_bootstrap_secret:-${%s:-}}"\nexec_hydra() { kubectl -n "$NS" exec "$HYDRA_POD" -- hydra "$@"; }\nif exec_hydra update client "$CLIENT_ID" \\\n    --secret "$secret" \\\n    --name "bex bootstrap" > /dev/null 2>&1; then\n  echo updated\nfi' "$boot")" 4
expect_hit "a listed name in a kubectl exec argument" \
  "$(printf 'kubectl -n "$ns" exec "$pod" -- env TOKEN="$%s" bao status' "$bao")"
expect_hit "a listed name through a function around kubectl" \
  "$(printf 'k() { kubectl --context x "$@"; }\nk exec "$pod" -- x "${%s}"' "$hc")" 4
expect_hit "a listed name in a command substitution argument" \
  "$(printf 'kubectl exec "$pod" -- x "$(printf %%s "$%s" | base64)"' "$s3")"
expect_hit "a listed name passed to a multi-line wrapper" \
  "$(printf 'in_pod() {\n  kubectl -n "$ns" exec "$pod" -- sh -c "$1"\n}\nin_pod "bao login $%s"' "$bao")" 4

# Every sink, by a listed name and by what carries one on.
expect_hit "a listed name in a jq argument" \
  "$(printf 'jq -n --arg password "$%s" "{password: \\$password}"' "$bao")"
expect_hit "a listed name in a psql argument" \
  "$(printf 'psql "$%s" -c "select 1"' "$bao")"
expect_hit "a listed name in an awk argument" \
  "$(printf 'awk -v value="$%s" "{ print value }" file' "$bao")"
expect_hit "a listed name in an env argument" \
  "$(printf 'env TOKEN="$%s" ./server' "$bao")"
expect_hit "a variable assigned from a listed name, in a header" \
  "$(printf 'token="${%s:-}"\ncurl -H "X-Vault-Token: $token" "$url"' "$bao")" 4
expect_hit "a header built in a variable" \
  "$(printf 'auth="X-Vault-Token: $%s"\ncurl -H "$auth" "$url"' "$bao")" 4
expect_hit "an argument array that carries a secret" \
  "$(printf 'vars+=(TOKEN="$%s")\nenv "${vars[@]}" ./server' "$bao")" 4
expect_hit "a loop variable that walks a secret" \
  "$(printf 'for key in "$%s" "$other"; do\n  curl -H "X-Vault-Token: $key" "$url"\ndone' "$bao")" 4
expect_hit "a function's parameter" \
  "$(printf 'store() {\n  jq -n --arg name "$1" \\\n    --arg value "$2" "{}"\n}\nstore password "$%s"' "$bao")" 5
expect_hit "a function's parameter after a shift" \
  "$(printf 'store() {\n  local name="$1"; shift\n  jq -n --arg value "$1" "{}"\n}\nstore password "$%s"' "$bao")" 5
expect_hit "a function's parameters as a whole, in a body in parentheses" \
  "$(printf 'store() (\n  awk "$@"\n)\nstore -v value="$%s" "{ print value }"' "$bao")" 4

expect_hit "an argument after a redirection" \
  "$(printf 'psql 2> /dev/null "$%s" -c "select 1"' "$bao")"
expect_hit "an argument after a process substitution" \
  "$(printf 'jq -n --slurpfile a <(kubectl get x -o json) --arg p "$%s" "{}"' "$bao")"
expect_hit "a flag given only when the name is set" \
  "$(printf 'curl ${%s:+-H "X-Vault-Token: $%s"} "$url"' "$bao" "$bao")"
expect_hit "a flag in quotes" \
  "$(printf 'args=("-H" "X-Vault-Token: $%s")' "$bao")"
expect_hit "a flag and its argument in one quoted word" \
  "$(printf 'curl "--header=X-Vault-Token: $%s" "$url"' "$bao")"

# A value the script mints or reads is a secret from there on.
expect_hit "a minted S3 secret key" \
  "$(printf 'read -r access secret <<< "$minted"\nsecret="$(jq -r .AccessKey.%s <<< "$minted")"\njq -n --arg s "$secret" "{}"' 'SecretAccess''Key')" 5
expect_hit "an OpenBao login's token" \
  "$(printf 't="$(jq -r .auth.%s <<< "$login")"\ncurl -H "X-Vault-Token: $t" "$url"' 'client''_token')" 4
expect_hit "an OpenBao root token read from an init result" \
  "$(printf 't="$(jq -r .%s <<< "$init")"\nkubectl exec "$pod" -- bao login "$t"' 'root''_token')" 4
expect_hit "an OpenBao unseal key read from an init result" \
  "$(printf 'k="$(jq -r .%s[0] <<< "$init")"\nkubectl exec "$pod" -- bao operator unseal "$k"' 'keys''_base64')" 4
expect_hit "a Kubernetes service account's token" \
  "$(printf 'jwt="$(kubectl -n auth %s api)"\ncurl "$url" -d "{\\"jwt\\":\\"$jwt\\"}"' 'create'' token')" 4
expect_hit "a Kubernetes service account's token read back from its file" \
  "$(printf 'kubectl -n auth %s api > "$jwt_file"\ncurl "$url" -d "{\\"jwt\\":\\"$(cat "$jwt_file")\\"}"' 'create'' token')" 4

expect_hit "a minted token used where it is minted" \
  "$(printf 'curl -H "Authorization: Bearer $(kubectl %s api)" "$url"' 'create'' token')"
expect_hit "a loop over minted keys" \
  "$(printf 'for k in $(jq -r ".%s[]" <<< "$init"); do\n  kubectl exec "$pod" -- bao operator unseal "$k"\ndone' 'unseal_keys''_b64')" 4
expect_hit "a token read back from a file in a directory, whatever else was redirected" \
  "$(printf 'kubectl %s api > "$DIR/api.jwt" 2> "$err"\ncurl -H "Authorization: Bearer $(< "${DIR}/api.jwt")" "$url"' 'create'' token')" 4

expect_hit "a private key read from a node's pki directory" \
  "$(printf 'jq -n --arg crt "$(ssh "$host" cat /etc/kubernetes/pki/ca.crt)" \\\n  --arg key "$(ssh "$host" cat %s | base64)" "{}"' "$pki")" 4

# A document's shell blocks, whatever marks them or nothing does, by the document's
# own lines.
expect_doc_hit() { expect_hit "$1" "$2" "$3" docs/planted.md; }
for mark in '```sh' '```bash' '```shell' '``` zsh' '~~~sh' '````bash title="x"' '```' '~~~'; do
  expect_doc_hit "a document's block opened by $mark" "$(printf '%s\ncurl -H "X: $%s" "$url"' "$mark" "$hc")" 4
done
expect_doc_hit "a block inside a list" "$(printf -- '- Run it:\n\n  ```sh\n  curl -H "X: $%s" "$url"\n  ```' "$hc")" 6
expect_doc_hit "a block after one of another language" \
  "$(printf '```yaml\na: 1\n```\n\n```sh\ncurl -H "X: $%s" "$url"\n```' "$hc")" 8
expect_doc_hit "a value an earlier block read" \
  "$(printf '```sh\nt="$%s"\n```\n\nThen:\n\n```sh\npsql "$t"\n```' "$bao")" 10
expect_doc_hit "a Secret value as a literal flag in a document" \
  "$(printf '```sh\nkubectl create secret generic s %s=k="$v"\n```' "$fl")" 4

# The operator-held names no table lists, and the names that are not secrets.
for name in HCLOUD CLOUDFLARE_API BEX_CP BAO BEX_GITHUB; do
  expect_hit "${name}_TOKEN, though no table lists it" "$(printf 'curl -H "Authorization: Bearer $%s_TOKEN" "$url"' "$name")"
done
for name in BEX_STRIPE_SECRET_KEY BEX_STRIPE_WEBHOOK_SECRET BEX_CP_DB_URI BEX_CP_ADMIN_URI \
  WASABI_ROOT_SECRET_KEY BEX_REGISTRY_BUILDER_PASSWORD BEX_WS_A_OWNER_CLIENT_SECRET; do
  expect_hit "$name, though no table lists it" "$(printf 'psql "$%s"' "$name")"
done
for name in "${public_names[@]}" "${user_names[@]}"; do
  expect_pass "$name may be an argument" "$(
    printf 'curl -H "X: $%s" "$url"\njq -n --arg x "$%s" "{}"\npsql "$%s"\n' "$name" "$name" "$name"
    printf 'awk -v x="$%s" "{ print x }" file\nenv X="$%s" ./server\nkubectl exec "$pod" -- x "$%s"\n' "$name" "$name" "$name"
  )"
done

# macOS's awk splits a UTF-8 character when it walks a line, and died on one.
utf8_locale="$(locale -a 2> /dev/null | grep -iE '^(C|en_US)\.utf-?8$' | head -1 || true)"
LC_ALL="${utf8_locale:-C}" expect_hit "a listed name after a message that is not ASCII, in a UTF-8 locale" \
  "$(printf 'echo "error: no kubectl context — set one"\nkubectl exec "$pod" -- bao login "$%s"' "$bao")" 4

# With a tree-ish, only that commit decides: an uncommitted violation does not
# fail HEAD, a committed one does even after the working tree is fixed.
printf 'curl -H "Authorization: Bearer $%s" x\n' "$hc" > "$repo/scripts/late.sh"
git -C "$repo" add scripts/late.sh
if run HEAD; then ok "an uncommitted violation does not decide HEAD"; else bad "an uncommitted violation failed HEAD"; fi
if run; then bad "the working-tree scan missed an added violation"; else ok "the working-tree scan sees an added violation"; fi
git -C "$repo" commit -qm late
printf 'bex_curl_bearer %s x\n' "$hc" > "$repo/scripts/late.sh"
if run HEAD; then bad "a committed violation passed at HEAD"; else ok "a committed violation fails at HEAD"; fi
grep -q "^  scripts/late.sh:1:" "$work/out" && ok "the HEAD report drops the tree-ish prefix" || bad "the HEAD report kept the tree-ish prefix: $(cat "$work/out")"
if run; then ok "the fixed working tree passes"; else bad "the fixed working tree failed"; fi

# A name list the gate cannot turn into a pattern is an error, not a pass.
printf 'BAD-NAME production-deploy\n' > "$repo/scripts/production-secrets.txt"
rc=0
run || rc=$?
[ "$rc" = 2 ] && ok "a malformed name list is an error (exit 2)" || bad "a malformed name list gave exit $rc"
# So is one that names no secret, a tree-ish that does not exist, and a
# directory git knows nothing of.
printf '# nothing\n%s production-infra\n' "${public_names[0]}" > "$repo/scripts/production-secrets.txt"
rc=0
run || rc=$?
[ "$rc" = 2 ] && ok "a list that names no secret is an error (exit 2)" || bad "a list that names no secret gave exit $rc"
rc=0
run no-such-revision || rc=$?
[ "$rc" = 2 ] && ok "an unknown revision is an error (exit 2)" || bad "an unknown revision gave exit $rc"
mkdir -p "$work/plain/scripts"
printf '%s production-restore\n' "$bao" > "$work/plain/scripts/production-secrets.txt"
rc=0
GIT_CEILING_DIRECTORIES="$work" SECRET_ARGV_ROOT="$work/plain" bash "$validator" > "$work/out" 2>&1 || rc=$?
[ "$rc" = 2 ] && ok "a directory that is not a checkout is an error (exit 2)" || bad "a directory that is not a checkout gave exit $rc"

if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed" >&2
  exit 1
fi
echo "PASS: secret-argv-validate refuses a production secret in a curl header, user or request body, an argument of jq, psql, awk or env, or a kubectl exec command line, and a Secret value as kubectl --from-literal, in scripts and in the shell and unmarked blocks of documents"
