#!/usr/bin/env bash
# A kind cluster's kubeconfig never lands in the user's own (2026-12-24).
#
# `kind create cluster` without --kubeconfig writes the new cluster's context
# into $KUBECONFIG, else ~/.kube/config, and makes it current; `kind delete
# cluster` then removes it and leaves no current-context. A maintainer's next
# kubectl has no context (or, while the cluster lives, the kind one), and clones
# on one machine race on the file. Three matrix scripts did this until their
# kubeconfig moved under ~/.cache/bex-kind/.
#
# This gate fails when a tracked *.sh or *.py under scripts/ runs `kind create
# cluster` (as a command, or Python's "kind", "create", "cluster") with no
# --kubeconfig on that line and no `export KUBECONFIG=` on an earlier line of
# the same file, and names each as file:line. Comment lines, and text that only
# mentions the command, are skipped. `kind delete cluster` is not checked: it only touches the file the
# create wrote to.
#
# Usage: bash scripts/kind-kubeconfig-validate.sh [<tree-ish>]
#   no argument  the working tree's tracked files
#   <tree-ish>   that commit's files (scripts/ship-gates.sh passes HEAD)
# KIND_KUBECONFIG_ROOT overrides the repository for the self-test
# (scripts/kind-kubeconfig-validate.test.sh).
set -euo pipefail
cd "${KIND_KUBECONFIG_ROOT:-$(dirname "$0")/..}"
rev="${1:-}"

files() {
  if [ -n "$rev" ]; then git ls-tree -r --name-only "$rev" -- scripts; else git ls-files -- scripts; fi
}
content() {
  if [ -n "$rev" ]; then git show "$rev:$1"; else cat -- "$1"; fi
}

bad=0
while IFS= read -r file; do
  case "$file" in *.sh | *.py) ;; *) continue ;; esac
  hits=$(content "$file" | awk -v file="$file" '
    /^[[:space:]]*#/ { next }
    /^[[:space:]]*export KUBECONFIG=/ { exported = 1 }
    /(^|[;&|(!]|then|do|else)[[:space:]]*kind create cluster|"kind", *"create", *"cluster"/ && !/--kubeconfig/ && !exported { print file ":" NR ": " $0 }
  ')
  if [ -n "$hits" ]; then
    printf '%s\n' "$hits" >&2
    bad=1
  fi
done < <(files)

if [ "$bad" = 1 ]; then
  echo "kind-kubeconfig-validate: give each kind create cluster above its own kubeconfig (--kubeconfig <file>, or export KUBECONFIG first), so the user's ~/.kube/config is never changed" >&2
  exit 1
fi
echo "kind-kubeconfig-validate: every kind cluster keeps its kubeconfig apart from the user's"
