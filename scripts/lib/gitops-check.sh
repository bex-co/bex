# shellcheck shell=bash
# What a scripts/gitops-checks/ file that runs as its own process starts from.
# Source it first, from the repository root:
#
#   cd "$(dirname "$0")/../.."
#   . scripts/lib/gitops-check.sh
#   render="$(gitops_render bex-operator-prod)"
#
# Such a check reads only the tree and the renders it names, sets nothing
# another check reads, and never writes to a render. It reports a failure on
# stderr and sets fail=1; the exit status follows by itself, so a check cannot
# forget to return it. A command that fails unexpectedly fails the check.
set -euo pipefail
# Sorted captures are compared with text spelled out in C order (w5/231).
export LC_ALL=C

fail=0
check_tmp="$(mktemp -d)"
gitops_check_exit() {
  local rc=$?
  rm -rf "$check_tmp"
  [ "$rc" -ne 0 ] || rc="$fail"
  exit "$rc"
}
trap gitops_check_exit EXIT

# same WANT GOT MESSAGE: fail with MESSAGE and the entries that differ unless
# the two sorted lists, one entry a line, are the same.
same() {
  [ "$1" != "$2" ] || return 0
  echo "FAIL: $3" >&2
  diff <(printf '%s\n' "$1") <(printf '%s\n' "$2") | sed -n 's/^</  missing:/p; s/^>/  extra:  /p' >&2 || true
  fail=1
}

# gitops_render NAME: print the path of a rendered manifest. gitops-validate.sh
# renders each once and names their directory in GITOPS_RENDERS; a check run
# alone renders what it needs. argo-sources is what production's Argo CD
# Applications deploy besides the other two (scripts/lib/gitops-argo-sources.sh);
# argocd-install is Argo CD itself (scripts/ops/argocd-manifest.sh).
gitops_render() {
  local source out
  case "$1" in
    bex-operator-prod) source=lego/operator/config/prod ;;
    prod-apps) source=deploy/gitops/overlays/prod ;;
    argo-sources | argocd-install) ;;
    *) echo "FAIL: gitops_render knows no render named $1" >&2; return 1 ;;
  esac
  if [ -n "${GITOPS_RENDERS:-}" ]; then
    out="$GITOPS_RENDERS/$1.yaml"
    [ -s "$out" ] || { echo "FAIL: $out is missing or empty" >&2; return 1; }
  elif [ "$1" = argo-sources ]; then
    out="$check_tmp/$1.yaml"
    bash scripts/lib/gitops-argo-sources.sh "$(gitops_render prod-apps)" >"$out" || return 1
  elif [ "$1" = argocd-install ]; then
    out="$check_tmp/$1.yaml"
    bash scripts/ops/argocd-manifest.sh >"$out" || return 1
  else
    out="$check_tmp/$1.yaml"
    kubectl kustomize "$source" >"$out" || return 1
  fi
  printf '%s\n' "$out"
}
