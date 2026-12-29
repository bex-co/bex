#!/usr/bin/env bash
# Self-test for operator-kubeconfig.sh, with kubectl stubbed on PATH. No
# cluster and no real credential: the token below is a dummy.
#   * under umask 022 the minted kubeconfig, and every file beside it, is
#     private to its owner at each step, not only at the end;
#   * a refused credential, and a path that is a directory, leave nothing.
# What each real credential may do is operator_credentials_envtest_test.go's.
set -euo pipefail
cd "$(dirname "$0")/.."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bin="$work/bin"
out="$work/home/.kube/minted.kubeconfig"
export MODES="$work/modes" CALLS="$work/calls" OUT_DIR="$work/home/.kube"
mkdir -p "$bin"

fails=0
check() { # desc command...
  local desc="$1"
  shift
  if "$@"; then echo "    ok: $desc"; else echo "FAIL: $desc" >&2; fails=$((fails + 1)); fi
}
mode() { stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }
export -f mode

# Every stub first records the mode of each file in the output directory. kubectl
# answers can-i from the kubeconfig it is given, so a check that reads another
# file than the minted one fails; SESSIONS=yes is a role that is too wide.
for command in cat chmod mv kubectl; do
  cat >"$bin/$command" <<'STUB'
#!/usr/bin/env bash
for file in "$OUT_DIR"/*; do
  [ ! -f "$file" ] || echo "$(mode "$file") ${0##*/}" >>"$MODES"
done
[ "${0##*/}" = kubectl ] || exec "/bin/${0##*/}" "$@"
echo "$*" >>"$CALLS"
case "$*" in
  *"get serviceaccount"*) ;;
  *"create token"*) echo dummy-token ;;
  *certificate-authority-data*) echo Q0E= ;;
  *"config view"*) echo https://192.0.2.1:6443 ;;
  *"auth can-i"*"--subresource= "*) echo no; exit 1 ;;
  *"auth can-i"*)
    if [ -n "${SESSIONS:-}" ] || grep -q '^current-context: bex-operator-exec@' "$KUBECONFIG"; then echo yes; else echo no; exit 1; fi
    ;;
  *"get pods"*) grep -q 'token: dummy-token' "$KUBECONFIG" ;;
  *) echo "unexpected kubectl $*" >&2; exit 64 ;;
esac
STUB
  chmod +x "$bin/$command"
done

mint() { (umask 022 && PATH="$bin:$PATH" bash scripts/operator-kubeconfig.sh "$@") >"$work/output" 2>&1; }
refused() { ! mint "$@"; }
no_token_minted() { ! grep 'create token' "$CALLS" >&2; }
always_private() { [ -s "$MODES" ] && ! grep -v '^600 ' "$MODES" >&2; }
only_file() { [ "$(ls -A "$OUT_DIR")" = "${out##*/}" ]; }
nothing_left() { [ -z "$(ls -A "$OUT_DIR")" ]; }

for session in "" --exec; do
  echo "==> mint ${session:-day-to-day}"
  rm -rf "$OUT_DIR" "$MODES"
  check "a first mint succeeds" mint ${session:+"$session"} "$out"
  check "it holds the token" grep -q 'token: dummy-token' "$out"
  check "no file was open to others at any step" always_private
  check "it ends as 600" [ "$(mode "$out")" = 600 ]
  check "nothing else is left beside it" only_file
done

echo "==> mint again over a file others can read"
chmod 644 "$out"
check "it succeeds" mint "$out"
check "it ends as 600" [ "$(mode "$out")" = 600 ]

echo "==> a credential that may do too much"
export SESSIONS=yes
check "it is refused" refused "$out"
check "the refusal names what it may do" grep -q 'can it get pods/exec? want no' "$work/output"
check "neither it nor the earlier one is left" nothing_left
unset SESSIONS

echo "==> a directory as the output path"
: >"$CALLS"
check "it is refused" refused "$OUT_DIR"
check "no token was minted" no_token_minted
check "nothing is left in it" nothing_left

if [ "$fails" -gt 0 ]; then
  echo "FAIL: $fails check(s)" >&2
  exit 1
fi
echo "PASS: operator-kubeconfig.sh"
