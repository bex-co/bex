# ADR: OpenBao root-token rotation and Shamir re-key runbook

**Status:** accepted; operational runbook (w7/m37). Companion to [ADR013-secrets.md](ADR013-secrets.md) (the OpenBao substrate) and [ADR015-openbao-backup-restore.md](ADR015-openbao-backup-restore.md) (backup/restore). The Shamir unseal keys and root token live in `.env` and GitHub Actions secrets; both must be updated together when either operation runs.

## Context

OpenBao's bootstrap secrets have two independent rotation axes:

| Rotation | When | Scope | Disruption |
| --- | --- | --- | --- |
| **Root token** | Suspected token compromise; audit cleanup | Replaces the privileged token only; unseal keys unchanged | None (store stays unsealed) |
| **Shamir re-key** | Suspected unseal key compromise; changing the share/threshold config | Replaces all unseal keys; root token unchanged | None (store stays unsealed; only the key material changes) |

These operations are independent: rotate the root token to retire a compromised admin token without touching the unseal keys, or re-key to replace the unseal keys without rotating the token.

**Trust boundary:** whoever runs these procedures holds `.env` and the existing root token. They have full access to the tenant secret store. This is the same trust boundary as `bao-init.sh` and `scripts/gh-secrets.sh`; apply the same custody rules: never print keys or tokens to a terminal, never log them, run in a private shell session.

## 1. Root token rotation

The old root token creates the new one, and is revoked only once the new one works and is in `.env`.

`bao operator generate-root`, which makes a root token from the unseal keys alone, answers `405` on the OpenBao production runs (2.5.5): the listener refuses it unless its configuration says `disable_unauthed_generate_root_endpoints = false`. A store whose root token is lost needs that setting for as long as the operation takes.

### Procedure

```sh
# 0. Point at the live cluster.
export KUBECONFIG=infra/local/bex.kubeconfig

# 1. Port-forward to OpenBao with the helper bao-init.sh uses: the kernel picks
#    the local port, and BAO_ADDR is set only once kubectl has reported it, so
#    no key goes to another process on a fixed port. Run it in bash (not zsh)
#    from the repository root.
. scripts/ops/lib/port-forward.sh
trap pf_stop_all EXIT
if pf_start kubectl -n secrets -- service/openbao 8200; then
  export BAO_ADDR="http://$pf_addr"
else
  unset BAO_ADDR
  echo "STOP: no port-forward to OpenBao; present no key" >&2
fi

# 2. Load .env. bex_load_env refuses a file another user can read. The bao CLI
#    reads its token from BAO_TOKEN, so no command line carries one.
. scripts/ops/lib/env-file.sh && bex_load_env ./.env
export BAO_TOKEN="$BAO_ROOT_TOKEN"
```

```sh
# 3. Create the new root token, and check that it can list the mounts.
new_root_token="$(bao token create -policy=root -orphan -format=json | jq -er .auth.client_token)"
BAO_TOKEN="${new_root_token:?}" bao secrets list >/dev/null && echo "new root token validated"
```

```sh
# 4. Write it to .env with bao-init.sh's own function: never printed, and .env
#    stays 0600 throughout. The parentheses matter: sourcing the script turns on
#    `set -euo pipefail`.
(source scripts/ops/bao-init.sh; set_env_var BAO_ROOT_TOKEN "${new_root_token:?}")

# 5. Once .env holds the new token, revoke the old one, which BAO_TOKEN still has.
bex_load_env ./.env
[ "$BAO_ROOT_TOKEN" = "$new_root_token" ] && bao token revoke -self
export BAO_TOKEN="$BAO_ROOT_TOKEN"
```

```sh
# 6. Push to GitHub Actions secrets.
scripts/gh-secrets.sh
echo "BAO_ROOT_TOKEN pushed to GitHub Actions secrets"
```

```sh
# 7. Verify the next deploy unseals correctly (idempotent path).
bash scripts/ops/bao-init.sh
```

---

## 2. Shamir re-key

`bao operator rotate-keys` replaces the unseal keys without touching the root token or the tenant data. (Its older name, `bao operator rekey`, answers `405` on OpenBao 2.5.5.) Use this when one or more unseal keys are suspected to be compromised, or when changing the share count / threshold.

> **Take a Raft snapshot first.** Re-key rewrites the master key encryption but does not touch the stored data. A snapshot before the operation is a belt-and-suspenders precaution.

```sh
# The whole procedure is break-glass: neither scoped operator credential creates
# a Job (codex round-9 #2) or opens a session in `secrets` (ADR019 §Decision 7).
export KUBECONFIG=infra/local/bex.kubeconfig

# Snapshot before re-key.
kubectl -n secrets create job --from=cronjob/openbao-backup openbao-backup-prerekey
kubectl -n secrets wait --for=condition=complete job/openbao-backup-prerekey --timeout=5m
```

### Procedure

```sh
# 0. Port-forward (as in root token rotation, step 1: in bash) and authenticate.
. scripts/ops/lib/port-forward.sh
trap pf_stop_all EXIT
if pf_start kubectl -n secrets -- service/openbao 8200; then
  export BAO_ADDR="http://$pf_addr"
else
  unset BAO_ADDR
  echo "STOP: no port-forward to OpenBao; present no key" >&2
fi
. scripts/ops/lib/env-file.sh && bex_load_env ./.env
export BAO_TOKEN="$BAO_ROOT_TOKEN"
```

```sh
# 1. Initiate re-key (same 5 shares / 3 threshold as the original init; adjust if needed).
nonce="$(bao operator rotate-keys -init -key-shares=5 -key-threshold=3 -format=json | jq -r .nonce)"
echo "rekey nonce: $nonce"
```

```sh
# 2. Present the three existing unseal keys.
for key in "$BAO_UNSEAL_KEY_1" "$BAO_UNSEAL_KEY_2" "$BAO_UNSEAL_KEY_3"; do
  result="$(printf '%s' "$key" | bao operator rotate-keys -nonce="$nonce" -format=json -)"
  complete="$(printf '%s' "$result" | jq -r '.complete')"
  [ "$complete" = "true" ] && {
    # The last key submission returns the new keys.
    new_keys="$result"
    break
  }
done
```

```sh
# 3. Write the new unseal keys to .env with bao-init.sh's own function: never
#    printed, and .env stays 0600 throughout. The parentheses matter: sourcing
#    the script turns on `set -euo pipefail`, so a missing key stops the block
#    before it writes.
(
  source scripts/ops/bao-init.sh
  new_key1="$(printf '%s' "$new_keys" | jq -er '.keys_base64[0]')"
  new_key2="$(printf '%s' "$new_keys" | jq -er '.keys_base64[1]')"
  new_key3="$(printf '%s' "$new_keys" | jq -er '.keys_base64[2]')"
  set_env_var BAO_UNSEAL_KEY_1 "$new_key1"
  set_env_var BAO_UNSEAL_KEY_2 "$new_key2"
  set_env_var BAO_UNSEAL_KEY_3 "$new_key3"
  echo "new unseal keys written to .env"
)
bex_load_env ./.env  # this shell still has the old ones
```

```sh
# 4. Verify the new keys unseal correctly.
#    Re-seal to prove the new keys work (skip in prod unless you have a maintenance window).
#    In prod, confirm by unsealing after the next pod restart (pod restarts come back sealed).
#
# Dev verification:
#   kubectl -n secrets delete pod openbao-0
#   kubectl -n secrets wait --for=condition=Ready pod/openbao-0 --timeout=3m  # will NOT be ready (sealed)
#   bex_load_env ./.env
#   bash scripts/ops/bao-init.sh                           # unseals with new keys
#   kubectl -n secrets wait --for=condition=Ready pod/openbao-0 --timeout=3m  # now Ready
echo "Verify: delete a non-leader pod and re-run bash scripts/ops/bao-init.sh to confirm new keys unseal"
```

```sh
# 5. Push new keys to GitHub Actions.
scripts/gh-secrets.sh
echo "BAO_UNSEAL_KEY_1/2/3 pushed to GitHub Actions secrets"
```

```sh
# 6. Verify end-to-end unseal with the new keys.
bash scripts/ops/bao-init.sh
bash scripts/bao-verify.sh
```

## After either operation

Both operations require the same follow-up:

1. **`.env` is updated** — confirm with `grep BAO_ .env | wc -l` (should be 4: three keys + token).
2. **GitHub Actions secrets are updated** — `scripts/gh-secrets.sh` pushes them; verify in the repo's Settings → Secrets.
3. **Next deploy.yml run** unseals idempotently using the new material (the `bao-init.sh` step in deploy.yml reads from GitHub Actions secrets).
4. **Physical backup** — if `.env` is also backed up offline (e.g., on an encrypted USB), update that copy now.

## Handling a partially completed re-key

If the re-key initiation succeeded but the process was interrupted before all threshold keys were presented, the rekey can be cancelled:

```sh
bao operator rotate-keys -cancel
```

This discards the pending re-key and returns to the original unseal keys. If the re-key completed (all keys were presented) but `.env` was not updated, the new keys are only in that shell's `new_keys`: run step 3 before you close it. If that shell is gone, use the Raft snapshot taken before re-key to restore, then start over.
