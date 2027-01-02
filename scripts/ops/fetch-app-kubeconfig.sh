#!/usr/bin/env bash
# Fetch the app cluster's admin kubeconfig via a control-plane node (w1/m19.1).
#
# Post-pivot there is no mgmt cluster: discover a CP node by its CAPH label
# through the hcloud API and SSH-fetch /etc/kubernetes/admin.conf (key-only
# :22 — the recorded auth-only baseline, docs/ADR019-infra-credentials.md). The
# admin.conf already points at the kube-api LB, so no rewriting is needed.
#
# Usage:  scripts/ops/fetch-app-kubeconfig.sh <output-path>
# Env:    HCLOUD_TOKEN        (required) Hetzner Cloud API token. Exported =>
#                             used as is and .env is never read (CI passes it
#                             from a secret). Unset => taken from the
#                             repository-root .env (w21/097), so a local run is
#                             one command.
#         BEX_SSH_KEY_PATH    SSH private key override (otherwise
#                             BEX_SSH_PRIVATE_KEY_FILE or ~/.ssh/bex)
#         The control-plane host key is pinned by scripts/ops/lib/ssh-hostkey.sh,
#         first match wins, and an unknown or changed key fails closed before
#         admin.conf is read (w1/m66 F7):
#         BEX_SSH_KNOWN_HOSTS_FILE  authoritative known-hosts file
#         BEX_SSH_KNOWN_HOSTS       its content (as the workflows hold it)
#         BEX_CP_SSH_HOST_KEY_FILE  the stable control-plane host key (w6/m153
#                                   t008), default ~/.ssh/bex_cp_host_ed25519;
#                                   its public half becomes the one-line pin
#                                   `* ssh-ed25519 <key>` (w3/m472). The `.pub`
#                                   half alone is enough.
#         None of them => trust-on-first-use against ~/.ssh/known_hosts, with
#         a notice; a host-key failure then stops after one pass, since a stale
#         local entry never heals by retrying.
#         CLUSTER_NAME        cluster name (default bex)
# When it loads .env (and with it infra/ops.local.conf and infra/ops.conf, where
# the paths are), only this script's own inputs come from it (HCLOUD_TOKEN,
# BEX_SSH_PRIVATE_KEY_FILE and the three pin inputs above), each only when the
# caller has not set it. The files are read in a subshell and the values are
# assigned, not exported, so the rest of them (S3 keys, proxy or KUBECONFIG
# settings, ...) never reaches the curl/ssh/kubectl children. A group- or
# other-readable .env is refused by scripts/ops/lib/env-file.sh. The token is never
# printed, and never on a command line: curl reads it from stdin
# (scripts/ops/lib/curl-auth.sh), so `ps` cannot show it (w3/m472).
# Callers: .github/workflows/app-cluster.yml, .github/workflows/deploy.yml
#          and local operators.
set -euo pipefail

OUT="${1:?usage: fetch-app-kubeconfig.sh <output-path>}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# A dev host keeps kubectl in ~/.local/toolchains/bin, off a non-interactive
# shell's PATH (w37/040); the success line then says where it is. Inline, not
# scripts/lib/toolchains-path.sh: jobs holding credentials run this file, and
# they run only scripts/ops/ (scripts/ops_boundary_guard.py).
toolchains_kubectl=""
if ! command -v kubectl >/dev/null 2>&1 && [ -x "${HOME:-}/.local/toolchains/bin/kubectl" ]; then
  toolchains_kubectl="$HOME/.local/toolchains/bin/kubectl"
  PATH="$PATH:$HOME/.local/toolchains/bin"
fi

# bex_fetch_env_inputs: fill in this script's own inputs from the repository
# root's .env (resolved from this file's location, not the cwd) for the ones
# the caller has not set. Each value is read in a subshell and assigned as a
# plain shell variable, so nothing else in .env, and not even the token, is
# exported into the curl/ssh/kubectl children.
bex_fetch_env_inputs() {
  local env_file name value
  env_file="$(cd "$SCRIPT_DIR/../.." && pwd)/.env"
  [ -e "$env_file" ] || return 0
  # shellcheck source=scripts/ops/lib/env-file.sh
  source "$SCRIPT_DIR/lib/env-file.sh"
  bex_env_file_guard "$env_file" || return 1 # once here, so a refusal prints once, not per name
  for name in HCLOUD_TOKEN BEX_SSH_PRIVATE_KEY_FILE BEX_SSH_KNOWN_HOSTS_FILE BEX_SSH_KNOWN_HOSTS BEX_CP_SSH_HOST_KEY_FILE; do
    [ -z "${!name:-}" ] || continue
    value="$(bex_load_env "$env_file" > /dev/null && printf '%s' "${!name:-}")" || {
      echo "error: could not load $env_file" >&2
      return 1
    }
    [ -z "$value" ] || printf -v "$name" '%s' "$value"
  done
}
[ -n "${HCLOUD_TOKEN:-}" ] || bex_fetch_env_inputs || exit 1

: "${HCLOUD_TOKEN:?HCLOUD_TOKEN is required}"
KEY="${BEX_SSH_KEY_PATH:-${BEX_SSH_PRIVATE_KEY_FILE:-$HOME/.ssh/bex}}"
CLUSTER="${CLUSTER_NAME:-bex}"
# shellcheck source=scripts/ops/lib/ssh-hostkey.sh
source "$SCRIPT_DIR/lib/ssh-hostkey.sh"
# shellcheck source=scripts/ops/lib/curl-auth.sh
source "$SCRIPT_DIR/lib/curl-auth.sh"

TMP=""
SSH_ERR=""
cleanup() {
  [ -z "$TMP" ] || rm -f -- "$TMP"
  [ -z "$SSH_ERR" ] || rm -f -- "$SSH_ERR"
  bex_ssh_hostkey_cleanup
}
trap cleanup EXIT
bex_ssh_hostkey_args

# A control-plane roll replaces nodes (new IPs, new host keys) one at a time,
# so for a few minutes every candidate can fail strict host-key checking even
# though the pinned keys are still current for the nodes that will remain
# (w6/m153: a deploy and a drill failed mid-roll on 2026-10-24, then fetched
# fine once it settled). Rediscover the nodes and retry for a bounded time
# when — and only when — host-key verification is what failed against a pin.
# Under trust-on-first-use the failure is a stale ~/.ssh/known_hosts entry,
# which no amount of waiting heals, so that stops after one pass (w3/m472).
# Strict checking is never relaxed.
ATTEMPTS="${BEX_KUBECONFIG_FETCH_ATTEMPTS:-6}"
[ "$BEX_SSH_HOSTKEY_TIER" != tofu ] || ATTEMPTS=1
RETRY_SECONDS="${BEX_KUBECONFIG_FETCH_RETRY_SECONDS:-60}"

# A refused token is named here. A bare `curl -sf` ended the script inside
# $(discover) under `set -e` with curl's exit code and no message at all, so a
# stale HCLOUD_TOKEN read as missing production access.
discover() {
  local response status
  response=$(bex_curl_bearer HCLOUD_TOKEN -sS -w '\n%{http_code}' \
    "https://api.hetzner.cloud/v1/servers?label_selector=caph-cluster-${CLUSTER}") || {
    echo "error: could not reach the Hetzner Cloud API (curl exit $?)" >&2
    return 1
  }
  status=${response##*$'\n'}
  case "$status" in
    200) ;;
    401 | 403)
      echo "error: the Hetzner Cloud API refused HCLOUD_TOKEN (HTTP $status): it is revoked, expired or from" >&2
      echo "       another project. Put the current production project's token in .env (ADR019)." >&2
      return 1
      ;;
    *)
      echo "error: the Hetzner Cloud API answered HTTP $status to the control-plane server list" >&2
      return 1
      ;;
  esac
  jq -r --arg p "${CLUSTER}-control-plane" '
        [.servers[]
          | select(.status == "running")
          | select(.name | startswith($p))]
        | sort_by(.created) | reverse[]
        | .public_net.ipv4.ip // empty' <<< "${response%$'\n'*}"
}

TMP=$(mktemp "${OUT}.tmp.XXXXXX")
SSH_ERR=$(mktemp "${OUT}.ssherr.XXXXXX")

attempt=1
while :; do
  CP_IPS=$(discover)
  [ -n "$CP_IPS" ] || { echo "no running control-plane servers found for $CLUSTER" >&2; exit 1; }
  # This repository's Actions logs are public, and node addresses stay out of
  # them (w5/m501, ADR019 §Decision 5): register each address as a mask before
  # anything can print it. Stderr, so a caller that silences stdout keeps it.
  if [ "${GITHUB_ACTIONS:-}" = true ]; then
    while IFS= read -r CP_IP; do echo "::add-mask::$CP_IP" >&2; done <<< "$CP_IPS"
  fi
  hostkey_failed_ips=""
  while IFS= read -r CP_IP; do
    if ssh -o BatchMode=yes -o ConnectTimeout=8 \
        "${BEX_SSH_HOSTKEY_ARGS[@]}" -i "$KEY" "root@${CP_IP}" \
        'cat /etc/kubernetes/admin.conf' > "$TMP" 2> "$SSH_ERR" \
      && kubectl --kubeconfig "$TMP" --request-timeout=10s cluster-info >/dev/null; then
      chmod 600 "$TMP"
      mv "$TMP" "$OUT"
      TMP=""
      echo "app kubeconfig -> $OUT (via CP $CP_IP)"
      [ -z "$toolchains_kubectl" ] || echo "kubectl is not on your PATH: run $toolchains_kubectl"
      exit 0
    fi
    cat "$SSH_ERR" >&2
    if grep -q "Host key verification failed" "$SSH_ERR"; then
      hostkey_failed_ips="${hostkey_failed_ips:+$hostkey_failed_ips }$CP_IP"
    fi
    echo "control-plane $CP_IP unavailable; trying the next candidate" >&2
  done <<< "$CP_IPS"

  if [ -z "$hostkey_failed_ips" ] || [ "$attempt" -ge "$ATTEMPTS" ]; then
    break
  fi
  echo "every reachable control plane failed host-key verification (attempt $attempt/$ATTEMPTS) — a roll may be in progress; retrying in ${RETRY_SECONDS}s" >&2
  attempt=$((attempt + 1))
  sleep "$RETRY_SECONDS"
done

if [ -n "$hostkey_failed_ips" ] && [ "$BEX_SSH_HOSTKEY_TIER" = tofu ]; then
  echo "error: the host key of $hostkey_failed_ips does not match its entry in your local ~/.ssh/known_hosts" >&2
  echo "       (trust on first use, no pin). Control-plane IPs are reused across rolls, so the entry" >&2
  echo "       is stale, and retrying never heals it. Pin the authenticated key instead:" >&2
  echo "         BEX_CP_SSH_HOST_KEY_FILE  the stable control-plane host key (default" >&2
  echo "                                   ~/.ssh/bex_cp_host_ed25519; its .pub half is enough), or" >&2
  echo "         BEX_SSH_KNOWN_HOSTS_FILE  a known-hosts file holding the verified pin." >&2
  echo "       Without either, recover the pin with the 'Verify production SSH trust' workflow" >&2
  echo "       (docs/ADR019-infra-credentials.md, Local access recovery). Do not delete the entry" >&2
  echo "       and accept the next key: that is trust on first use again." >&2
elif [ -n "$hostkey_failed_ips" ]; then
  echo "error: control-plane host keys still do not match the pinned BEX_SSH_KNOWN_HOSTS after $attempt attempt(s)." >&2
  echo "       Either a control-plane roll is still running, or the pin is stale: re-pin the" >&2
  echo "       current control-plane host keys from an authenticated source, in the file that" >&2
  echo "       BEX_SSH_KNOWN_HOSTS_FILE names (infra/ops.local.conf), then push them to GitHub with" >&2
  echo "       scripts/gh-secrets.sh (docs/ADR019-infra-credentials.md). Never trust on first use." >&2
fi
echo "no reachable, healthy control-plane server found for $CLUSTER" >&2
exit 1
