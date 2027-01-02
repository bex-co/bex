#!/usr/bin/env bash
# Self-test for scripts/ops/lib/wasabi-root.sh (w22/147): which pair is
# Wasabi's root key, and that every script that makes buckets, IAM users,
# policies or keys asks for that pair by name, never runs as the TF_STATE_* key,
# finds a dev host's kubectl, and stops before any change when Wasabi IAM
# refuses the pair. Offline: docker and kubectl are stubs that log and fail, and the scripts
# run from a copy, so none reads this checkout's .env.
set -euo pipefail
cd "$(dirname "$0")/../../.."

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

# root <ENV=VALUE ...>: what bex_wasabi_root picks, as "access/secret".
root() {
  env -i PATH="$PATH" "$@" bash -c '. scripts/ops/lib/wasabi-root.sh; bex_wasabi_root; printf "%s/%s" "$ROOT_ACCESS" "$ROOT_SECRET"'
}
state=(TF_STATE_ACCESS_KEY=state-id TF_STATE_SECRET_KEY=state-value)

[ "$(root "${state[@]}" WASABI_ROOT_ACCESS_KEY=root-id WASABI_ROOT_SECRET_KEY=root-value \
  AWS_ACCESS_KEY_ID=aws-id AWS_SECRET_ACCESS_KEY=aws-value)" = root-id/root-value ] \
  && pass "the WASABI_ROOT_* pair wins over AWS_* and TF_STATE_*" || fail "the WASABI_ROOT_* pair should be the root key"
[ "$(root "${state[@]}" AWS_ACCESS_KEY_ID=aws-id AWS_SECRET_ACCESS_KEY=aws-value)" = aws-id/aws-value ] \
  && pass "an exported AWS_* pair stands in when WASABI_ROOT_* is unset" || fail "AWS_* should be the root key without WASABI_ROOT_*"
[ "$(root "${state[@]}")" = / ] \
  && pass "the TF_STATE_* key is never taken for the root key" || fail "TF_STATE_* must not be the root key"
[ "$(root WASABI_ROOT_ACCESS_KEY=root-id AWS_ACCESS_KEY_ID=aws-id AWS_SECRET_ACCESS_KEY=aws-value)" = root-id/ ] \
  && pass "half a WASABI_ROOT_* pair is not completed from AWS_*" || fail "the two pairs must not be mixed"

out="$(env -i PATH="$PATH" "${state[@]}" bash -c \
  '. scripts/ops/lib/wasabi-root.sh; bex_wasabi_root; bex_require_wasabi_root; echo went-on' 2>&1)" && rc=0 || rc=$?
[ "$rc" = 1 ] && ! grep -q went-on <<<"$out" \
  && grep -q 'WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY) is missing or empty' <<<"$out" \
  && pass "a missing root key stops the script, naming the pair" || fail "bex_require_wasabi_root (exit $rc): $out"
grep -q 'state-' <<<"$out" && fail "the refusal printed a credential" || pass "the refusal prints no credential"

form() { bash -c '. scripts/ops/lib/wasabi-root.sh; bex_policy_form' <<<"$1"; }
[ "$(form '{"Statement":[{"Resource":["a"],"Action":["x","y"]}]}')" = "$(form '{"Statement":{"Action":["x","y"],"Resource":"a"}}')" ] \
  && pass "a policy has one form, with its lists of one item or as Wasabi returns it" || fail "bex_policy_form tells a list of one item from the item"
[ "$(form '{"Action":["x","y"],"Resource":["a","b"],"Condition":{"StringLike":{"s3:prefix":["p","q"]}}}')" = \
  "$(form '{"Action":["y","x"],"Resource":["b","a"],"Condition":{"StringLike":{"s3:prefix":["q","p"]}}}')" ] \
  && pass "a policy has one form, whatever the order of its actions, resources and condition values" || fail "bex_policy_form tells two orders of a list apart"
[ "$(form '{"Action":["x","y"]}')" != "$(form '{"Action":["x"]}')" ] \
  && pass "policies that differ have different forms" || fail "bex_policy_form hides a difference"

# Every script that needs the root key, from a copy with no .env.
REPO="$(mktemp -d)"
trap 'rm -rf "$REPO"' EXIT
mkdir -p "$REPO/scripts/ops" "$REPO/infra" "$REPO/bin"
scripts=(agent-attachments-s3-credentials backup-s3-credentials build-cache-s3-credentials
  disk-snapshot-secret object-storage-s3-credentials static-s3-credentials)
for s in "${scripts[@]}"; do cp "scripts/$s.sh" "$REPO/scripts/"; done
cp -R scripts/ops/lib "$REPO/scripts/ops/"
cp -R scripts/lib "$REPO/scripts/"
cp -R infra/wasabi "$REPO/infra/"
for tool in docker kubectl; do
  printf '#!/usr/bin/env bash\necho "%s as ${AWS_ACCESS_KEY_ID:-}: $*" >>"$STUB_CALLS"\nexit 1\n' "$tool" >"$REPO/bin/$tool"
done
chmod +x "$REPO"/bin/*

# run <script> <args...>: sets $rc, $out and $calls, with only the TF_STATE_*
# key (and its endpoint and region) in the environment.
run() {
  local script="$1"
  shift
  : >"$REPO/calls"
  rc=0
  out="$(cd "$REPO" && env -i PATH="$REPO/bin:$PATH" HOME="$HOME" STUB_CALLS="$REPO/calls" "${state[@]}" \
    TF_STATE_ENDPOINT=https://s3.example.test TF_STATE_REGION=eu-central-2 \
    bash "scripts/$script.sh" "$@" 2>&1)" || rc=$?
  calls="$(cat "$REPO/calls")"
}
for command in \
  "agent-attachments-s3-credentials provision" \
  "backup-s3-credentials provision" "backup-s3-credentials provision keyvalue" \
  "backup-s3-credentials provision tenant-policy" "backup-s3-credentials provision tenant-minter" \
  "backup-s3-credentials verify tenant-policy" \
  "build-cache-s3-credentials provision" "build-cache-s3-credentials verify" \
  "build-cache-s3-credentials provision minter" "build-cache-s3-credentials verify minter" \
  "disk-snapshot-secret provision" "disk-snapshot-secret rotate-s3" \
  "object-storage-s3-credentials provision" "object-storage-s3-credentials access-logs" \
  "object-storage-s3-credentials access-logs off" \
  "static-s3-credentials provision" "static-s3-credentials verify" "static-s3-credentials revoke-legacy" \
  "static-s3-credentials provision minter"; do
  # shellcheck disable=SC2086 # the script, then its arguments
  run $command
  if [ "$rc" = 1 ] && grep -q 'WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY) is missing or empty' <<<"$out" &&
     [ -z "$calls" ]; then
    pass "$command asks for the WASABI_ROOT_* pair and calls nothing with TF_STATE_* alone"
  else
    fail "$command with TF_STATE_* alone (exit $rc) called '$calls': $out"
  fi
done

# The root key reaches Wasabi; the TF_STATE_* key beside it does not.
state+=(WASABI_ROOT_ACCESS_KEY=root-id WASABI_ROOT_SECRET_KEY=root-value)
run agent-attachments-s3-credentials provision
if grep -q '^docker as root-id: ' <<<"$calls" && ! grep -q 'as state-id' <<<"$calls"; then
  pass "provision calls Wasabi as the root key, not the TF_STATE_* key"
else
  fail "provision with both keys (exit $rc) called '$calls': $out"
fi

# A pair that Wasabi IAM refuses, on a dev host: kubectl is in the toolchains
# directory alone. A PATH directory that holds one is replaced by links to the
# rest of it.
mkdir -p "$REPO/home/.local/toolchains/bin" "$REPO/docker-bin"
cat >"$REPO/home/.local/toolchains/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
echo "kubectl: $*" >>"$STUB_CALLS"
case "$*" in
  *" create secret generic "*) echo '{"metadata":{}}' ;;
  "apply -f -") cat >/dev/null ;;
  *" get secret bex-disk-snapshot-age "*) echo '{"data":{"private":"'"$(printf AGE-SECRET-KEY-1STUB | base64)"'"}}' ;;
esac
EOF_STUB
printf '#!/usr/bin/env bash\necho age1stub\n' >"$REPO/docker-bin/age-keygen"
cat >"$REPO/docker-bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
echo "docker as $AWS_ACCESS_KEY_ID: ${*#*@sha256:}" >>"$STUB_CALLS"
[ -z "${STUB_ROOT:-}" ] || [[ "$*" != *" iam list-policies "* ]] || exit 0
echo "$STUB_ANSWER" >&2
exit 254
EOF_STUB
chmod +x "$REPO/home/.local/toolchains/bin/kubectl" "$REPO/docker-bin/docker" "$REPO/docker-bin/age-keygen"
path="$REPO/docker-bin"
IFS=: read -ra dirs <<<"$PATH"
for i in "${!dirs[@]}"; do
  dir="${dirs[$i]}"
  if [ -e "$dir/kubectl" ]; then
    mkdir "$REPO/path-$i"
    ln -s "$dir"/* "$REPO/path-$i/" 2>/dev/null || true
    rm -f "$REPO/path-$i/kubectl"
    dir="$REPO/path-$i"
  fi
  path="$path:$dir"
done
! PATH="$path" command -v kubectl >/dev/null || fail "kubectl is still on the test's PATH"

DENIED="An error occurred (AccessDenied) when calling the ListPolicies operation: not authorized"
OFFLINE='Could not connect to the endpoint URL: "https://iam.example.test/"'
aws=(AWS_ACCESS_KEY_ID=other-id AWS_SECRET_ACCESS_KEY=other-value)
# on_dev_host "<script> <args...>" [ENV=VALUE ...]: sets $rc, $out and $calls.
on_dev_host() {
  local command
  read -ra command <<<"$1"
  shift
  : >"$REPO/calls"
  rc=0
  out="$(cd "$REPO" && env -i PATH="$path" HOME="$REPO/home" STUB_CALLS="$REPO/calls" STUB_ANSWER="$DENIED" \
    TF_STATE_ENDPOINT=https://s3.example.test TF_STATE_REGION=r "$@" \
    bash "scripts/${command[0]}.sh" "${command[@]:1}" 2>&1 </dev/null)" || rc=$?
  calls="$(cat "$REPO/calls")"
}
# stopped: one IAM read, then nothing: no create call, no complaint about
# kubectl and no secret printed.
stopped() {
  [ "$rc" = 1 ] && [[ "$calls" != *$'\n'* ]] && grep -q '^docker as other-id: .* iam list-policies ' <<<"$calls" &&
    ! grep -Eq 'kubectl|other-value' <<<"$out"
}
for command in \
  "agent-attachments-s3-credentials provision" \
  "backup-s3-credentials provision" "backup-s3-credentials provision tenant-policy" \
  "backup-s3-credentials provision tenant-minter" "backup-s3-credentials verify tenant-policy" \
  "build-cache-s3-credentials provision" "build-cache-s3-credentials provision minter" \
  "build-cache-s3-credentials verify minter" \
  "disk-snapshot-secret provision" "disk-snapshot-secret rotate-s3" \
  "object-storage-s3-credentials provision" "object-storage-s3-credentials access-logs" \
  "static-s3-credentials provision"; do
  on_dev_host "$command" "${aws[@]}"
  if stopped && grep -q "pair in AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY: it is not the account's root key" <<<"$out" &&
     grep -q 'export it as AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY' <<<"$out"; then
    pass "$command stops at a pair IAM refuses, before any change"
  else
    fail "$command with a refused pair (exit $rc) called '$calls': $out"
  fi
  on_dev_host "$command" "${aws[@]}" STUB_ANSWER="$OFFLINE"
  if stopped && grep -q 'could not ask Wasabi IAM' <<<"$out" && ! grep -q "not the account's root key" <<<"$out"; then
    pass "$command tells a network failure from a refusal"
  else
    fail "$command without a network (exit $rc) called '$calls': $out"
  fi
done
on_dev_host "agent-attachments-s3-credentials provision" WASABI_ROOT_ACCESS_KEY=other-id WASABI_ROOT_SECRET_KEY=other-value
stopped && grep -q 'pair in WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY: it is not' <<<"$out" \
  && pass "the refusal names the pair in use" || fail "a refused WASABI_ROOT_* pair (exit $rc): $out"
on_dev_host "agent-attachments-s3-credentials provision" "${aws[@]}" STUB_ROOT=1
grep -q ' s3api head-bucket ' <<<"$calls" \
  && pass "the root key goes on" || fail "the root key was stopped (exit $rc): $out"

# What administers no IAM is not asked for proof, and install needs no pair.
for command in "build-cache-s3-credentials verify" "static-s3-credentials verify" "static-s3-credentials revoke-legacy" \
  "object-storage-s3-credentials access-logs off"; do
  on_dev_host "$command" "${aws[@]}"
  if ! grep -q ' iam ' <<<"$calls" && ! grep -Eq "not the account's root key|kubectl( is required| not found|:)" <<<"$out"; then
    pass "$command asks IAM nothing, and finds kubectl"
  else
    fail "$command (exit $rc) called '$calls': $out"
  fi
done
own=(BEX_OBJECT_STORAGE_GATEWAY_TOKEN=t)
for name in BEX_OBJECT_STORAGE BEX_OBJECT_STORAGE_READ BEX_AGENT_ATTACHMENTS_S3 BEX_DISK_SNAPSHOT BEX_DISK_SNAPSHOT_READ; do
  own+=("${name}_ACCESS_KEY=own-id" "${name}_SECRET_KEY=own-value")
done
for command in "agent-attachments-s3-credentials install" "disk-snapshot-secret install" "object-storage-s3-credentials install"; do
  on_dev_host "$command" "${own[@]}"
  if [ "$rc" = 0 ] && ! grep -q '^docker' <<<"$calls" && grep -q '^kubectl: apply -f -' <<<"$calls"; then
    pass "$command works without a root key, and finds kubectl"
  else
    fail "$command (exit $rc) called '$calls': $out"
  fi
done

if [ "$failures" -ne 0 ]; then
  echo "error: $failures check(s) failed" >&2
  exit 1
fi
echo "wasabi-root: all checks passed"
