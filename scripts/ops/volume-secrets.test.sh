#!/usr/bin/env bash
# Tests for the scripts that mint a platform volume's LUKS passphrase through
# scripts/ops/lib/volume-key.sh: the shared-filesystems store's (w6/m888) and
# the registry's (w4/m714). Each Secret is created once, with the key
# hcloud-csi reads, and never rewritten; an existing Secret without the key
# fails the run; the value never reaches a command line or the output. No
# cluster: kubectl is a stub on PATH.
#
#   bash scripts/ops/volume-secrets.test.sh
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

WORKFLOW=".github/workflows/deploy.yml"
STUBS="$(mktemp -d)"
trap 'rm -rf "$STUBS"' EXIT
LOG="$STUBS/calls.log"
STATE="$STUBS/state"

# The stub keeps the cluster in $STATE: a file `namespace` when $STUB_NS
# exists, and `secret` holding the Secret's base64 key (empty: no key) when
# the Secret exists. `create -f -` stores the manifest in created.yaml.
cat >"$STUBS/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_LOG"
case "$*" in
  "get namespace $STUB_NS") [ -e "$STUB_STATE/namespace" ] ;;
  "create namespace $STUB_NS") touch "$STUB_STATE/namespace" ;;
  "-n $STUB_NS get secret $STUB_SECRET") [ -e "$STUB_STATE/secret" ] ;;
  "-n $STUB_NS get secret $STUB_SECRET -o jsonpath={.data.encryption-passphrase}")
    [ -e "$STUB_STATE/secret" ] && cat "$STUB_STATE/secret" ;;
  "create -f -")
    cat >"$STUB_STATE/created.yaml"
    if [ "${STUB_CREATE_RACE:-0}" = 1 ]; then
      printf '%s' cmFjZWQ= >"$STUB_STATE/secret" # another run's Secret
      echo "Error from server (AlreadyExists): secrets \"$STUB_SECRET\" already exists" >&2
      exit 1
    fi
    sed -n 's/^  encryption-passphrase: //p' "$STUB_STATE/created.yaml" >"$STUB_STATE/secret" ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_STUB
chmod +x "$STUBS/kubectl"

FAILURES=0
ok() { echo "ok   $1"; }
bad() {
  echo "FAIL $1"
  FAILURES=$((FAILURES + 1))
}

# run [ENV=VALUE ...]: run the script against the stub's current state; sets
# $out and $rc.
run() {
  : >"$LOG"
  out="$(env PATH="$STUBS:$PATH" STUB_LOG="$LOG" STUB_STATE="$STATE" STUB_NS="$NS" STUB_SECRET="$SECRET" "$@" bash "$SCRIPT" 2>&1)"
  rc=$?
}
reset() { rm -rf "$STATE"; mkdir -p "$STATE"; }

# check_mint SCRIPT NS SECRET: SCRIPT's whole contract.
check_mint() {
  SCRIPT="$1" NS="$2" SECRET="$3"
  echo "$SCRIPT:"

  # --- first run: namespace and Secret are created -----------------------------
  reset
  run
  [ "$rc" -eq 0 ] && ok "a first run succeeds" || bad "a first run exited $rc: $out"
  grep -qx "create namespace $NS" "$LOG" && ok "creates the missing namespace" || bad "did not create the namespace"
  manifest="$STATE/created.yaml"
  if [ -s "$manifest" ]; then
    grep -qx "  name: $SECRET" "$manifest" && grep -qx "  namespace: $NS" "$manifest" &&
      grep -qx 'type: Opaque' "$manifest" &&
      ok "creates $NS/$SECRET" || bad "the Secret's name, namespace or type is wrong"
    value="$(base64 --decode <"$STATE/secret")"
    [[ "$value" =~ ^[0-9a-f]{64}$ ]] &&
      ok "the key encryption-passphrase is 32 random bytes in hex" ||
      bad "encryption-passphrase is not 64 hex characters"
    { grep -qF -- "$value" "$LOG" || grep -qF -- "$value" <<<"$out"; } &&
      bad "the passphrase reached a command line or the output" ||
      ok "the passphrase stays off command lines and output"
    grep -q '^apply' "$LOG" && bad "applied instead of creating" || ok "creates with kubectl create, never apply"
  else
    bad "no Secret manifest was created"
  fi

  # --- a second run keeps it -----------------------------------------------------
  before="$(cat "$STATE/secret" 2>/dev/null)"
  run
  [ "$rc" -eq 0 ] && grep -qF "kept $NS/$SECRET" <<<"$out" &&
    ok "a second run keeps the Secret" || bad "a second run exited $rc: $out"
  grep -qE '^(create|apply)' "$LOG" && bad "a second run wrote to the cluster" || ok "a second run writes nothing"
  [ "$(cat "$STATE/secret")" = "$before" ] && ok "the passphrase is never rotated" || bad "the passphrase changed"

  # --- an existing Secret without the key fails, untouched ---------------------
  reset
  touch "$STATE/namespace"
  : >"$STATE/secret"
  run
  [ "$rc" -ne 0 ] && grep -qF 'refusing to replace it' <<<"$out" && ! grep -qE '^(create|apply)' "$LOG" &&
    ok "a Secret without encryption-passphrase fails the run and is left alone" ||
    bad "a Secret without the key was not refused (exit $rc): $out"

  # --- an existing namespace is not recreated -----------------------------------
  reset
  touch "$STATE/namespace"
  run
  [ "$rc" -eq 0 ] && ! grep -qx "create namespace $NS" "$LOG" &&
    ok "an existing namespace is left alone" || bad "recreated an existing namespace (exit $rc)"

  # --- a concurrent run's Secret wins ------------------------------------------
  reset
  run STUB_CREATE_RACE=1
  [ "$rc" -eq 0 ] && grep -qF 'created concurrently' <<<"$out" && [ "$(cat "$STATE/secret")" = cmFjZWQ= ] &&
    ok "a Secret another run created first is kept" || bad "a concurrent create was not handled (exit $rc): $out"

  # --- no path rewrites the Secret ---------------------------------------------
  grep -hv '^[[:space:]]*#' "$SCRIPT" scripts/ops/lib/volume-key.sh | grep -qE 'ROTATE|apply_secret|kubectl[^|]* (apply|patch|replace|delete)' &&
    bad "$SCRIPT has a path that rewrites the Secret" || ok "$SCRIPT has no rotate or apply path"

  # --- the deploy runs it -------------------------------------------------------
  grep -qF "bash $SCRIPT" "$WORKFLOW" &&
    ok "deploy.yml installs the volume key" || bad "deploy.yml does not run $SCRIPT"
}

check_mint scripts/ops/sfs-store-secret.sh bex-sfs data-sfs-store-0-luks
check_mint scripts/ops/registry-volume-secret.sh bex-registry zot-pvc-zot-0-luks

[ "$FAILURES" -eq 0 ] || { echo "$FAILURES failure(s)" >&2; exit 1; }
echo "all volume-secrets tests passed"
