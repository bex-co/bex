#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
verify="$repo_root/scripts/ssh-verify.sh"
openssh_shim="$repo_root/scripts/ssh-verify-openssh.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# The missing-Render-CLI preflight must not depend on the host carrying the Go
# toolchain used by the later live PTY probe. Provide only command discovery;
# this path must fail before the verifier could execute it.
mkdir -p "$tmp/bin"
printf '#!/usr/bin/env bash\nexit 99\n' > "$tmp/bin/go"
chmod +x "$tmp/bin/go"

set +e
output="$(
  PATH="$tmp/bin:$PATH" \
    BEX_API_URL=https://api.example.test \
    BEX_API_TOKEN=test-token \
    BEX_SSH_VERIFY_PRIVATE_KEY_FILE="$tmp/not-read" \
    BEX_SSH_EXPECTED_HOST_FINGERPRINT=SHA256:test \
    BEX_RENDER_CLI_VERIFY=1 \
    BEX_RENDER_CLI_BIN="$tmp/missing-render" \
    bash "$verify" 2>&1
)"
status=$?
set -e
[[ "$status" != 0 && "$output" == "FAIL Render CLI is not executable: $tmp/missing-render" ]] || {
  echo "exact Render CLI validation did not fail before fixture setup: $output" >&2
  exit 1
}

# The pin holds for the whole known_hosts file, because ssh trusts every line.
# shellcheck source=scripts/lib/ssh-edge.sh
source "$repo_root/scripts/lib/ssh-edge.sh"
ssh-keygen -q -t ed25519 -N '' -f "$tmp/gateway" >/dev/null
ssh-keygen -q -t ecdsa -N '' -f "$tmp/other" >/dev/null
pin="$(ssh-keygen -lf "$tmp/gateway.pub" | awk '{print $2}')"
gateway_line="ssh.example.test $(<"$tmp/gateway.pub")"
other_line="ssh.example.test $(<"$tmp/other.pub")"
printf '%s\n' "$gateway_line" >"$tmp/pinned_only"
printf '%s\n' "$gateway_line" "$other_line" >"$tmp/pinned_first"
printf '%s\n' "$other_line" "$gateway_line" >"$tmp/pinned_last"
printf '%s\n' "$other_line" >"$tmp/other_only"
: >"$tmp/no_keys"
bex_ssh_known_hosts_match "$tmp/pinned_only" "$pin" || {
  echo 'a known_hosts file holding only the pinned key was refused' >&2
  exit 1
}
for refused in pinned_first pinned_last other_only no_keys; do
  if bex_ssh_known_hosts_match "$tmp/$refused" "$pin"; then
    echo "a known_hosts file that is not exactly the pinned key was accepted: $refused" >&2
    exit 1
  fi
done

# The verifier itself, against an API that answers up to the unregistered key's
# login: the first check that needs a refusal, which ends the run here either way.
mkdir "$tmp/edge"
cat >"$tmp/edge/curl" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$TEST_CURL_ARGS"
[[ "$*" == *"--config -"* && "$(cat)" == "header = \"Authorization: Bearer $BEX_API_TOKEN\"" ]] || exit 99
case "${!#}" in
  */v1/services\?name=*) echo '[{"service":{"id":"srv-test","name":"fixture"}}]' ;;
  */v1/services/srv-test) echo '{"phase":"Running","ownerId":"tea-test","imagePath":"busybox","serviceDetails":{"plan":"starter","sshAddress":"srv-test@ssh.example.test"}}' ;;
  */v1/services/srv-test/instances) echo '[{"id":"srv-test-a"},{"id":"srv-test-b"}]' ;;
  */v1/services/srv-test/deploys*) echo '[{"deploy":{"status":"live"}}]' ;;
  *) exit 22 ;;
esac
SH
printf '#!/usr/bin/env bash\ncat "$TEST_KNOWN_HOSTS"\n' >"$tmp/edge/ssh-keyscan"
# What OpenSSH prints, and its exit status.
printf '#!/usr/bin/env bash\necho "$TEST_SSH_SAYS" >&2\nexit "$TEST_SSH_EXIT"\n' >"$tmp/edge/ssh"
chmod +x "$tmp/edge"/*
# login_case <passes|fails> <ssh's exit status> <what ssh says>
login_case() {
  local want="$1" output got=fails
  output="$(PATH="$tmp/edge:$tmp/bin:$PATH" TEST_CURL_ARGS="$tmp/curl.args" TEST_KNOWN_HOSTS="$tmp/pinned_only" TEST_SSH_EXIT="$2" TEST_SSH_SAYS="$3" \
    BEX_API_URL=https://api.example.test BEX_API_TOKEN=test-token BEX_SSH_VERIFY_SERVICE=fixture \
    BEX_SSH_VERIFY_PRIVATE_KEY_FILE="$tmp/other" BEX_SSH_EXPECTED_HOST_FINGERPRINT="$pin" \
    bash "$verify" 2>&1)" || true
  if grep -q '^PASS unknown key rejected$' <<<"$output"; then got=passes; fi
  grep -q '^PASS public TCP/22' <<<"$output" && [[ "$got" == "$want" ]] || {
    echo "a login that ends '$3' (exit $2) $got, want $want: $output" >&2
    exit 1
  }
}
login_case passes 255 'srv-test@ssh.example.test: Permission denied (publickey).'
login_case fails 255 'ssh: connect to host ssh.example.test port 22: Connection timed out'
login_case fails 255 'Connection closed by 192.0.2.1 port 22'
login_case fails 126 'sh: exit: Permission denied'
login_case fails 0 ''
# The stub answers only a request whose bearer came on stdin.
if grep -qF test-token "$tmp/curl.args"; then
  echo "the API token is one of curl's arguments" >&2
  exit 1
fi

mock_ssh="$tmp/ssh"
printf '%s\n' \
  '#!/usr/bin/env bash' \
  'printf "%s\n" "$@" >"$TEST_SSH_ARGS"' >"$mock_ssh"
chmod +x "$mock_ssh"

export TEST_SSH_ARGS="$tmp/ssh.args"
export BEX_SSH_VERIFY_REAL_SSH="$mock_ssh"
export BEX_SSH_VERIFY_CLI_KNOWN_HOSTS="$tmp/known_hosts"
export BEX_SSH_VERIFY_PRIVATE_KEY_FILE="$tmp/client-key"
export BEX_SSH_VERIFY_CLI_TARGET_LOG="$tmp/target"

touch "$BEX_SSH_VERIFY_CLI_KNOWN_HOSTS"
bash "$openssh_shim" 'srv-test-instance@ssh.example.test' 'exit 37'

[[ "$(<"$BEX_SSH_VERIFY_CLI_TARGET_LOG")" == 'srv-test-instance@ssh.example.test' ]]
for expected in \
  '-tt' \
  'BatchMode=yes' \
  'ConnectTimeout=10' \
  'StrictHostKeyChecking=yes' \
  "UserKnownHostsFile=$BEX_SSH_VERIFY_CLI_KNOWN_HOSTS" \
  'IdentitiesOnly=yes' \
  '-i' \
  "$BEX_SSH_VERIFY_PRIVATE_KEY_FILE" \
  'srv-test-instance@ssh.example.test' \
  'exit 37'; do
  grep -Fxq -- "$expected" "$TEST_SSH_ARGS" || {
    echo "OpenSSH shim omitted argument: $expected" >&2
    exit 1
  }
done

echo 'PASS SSH verifier host-key pin, bearer on stdin, refused logins, CLI pinning and OpenSSH shim'
