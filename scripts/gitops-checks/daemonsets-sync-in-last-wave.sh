#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/daemonsets-sync-in-last-wave.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Argo applies a sync wave only once the one before it is healthy, and a
# DaemonSet is healthy only when every node runs its Pod. So one node that
# cannot start that Pod stops the sync before the next wave, and Argo starts
# no newer sync while that one runs: on 2026-12-25 one node of twenty kept
# bex-api, the operator and the dashboard on old images for hours. Argo does
# not wait for the last wave. The tenant-headroom placeholder is Pending by
# design while the tenant pool is full, so the same holds for it (w2/048).
echo "==> no sync waits for a DaemonSet or the tenant headroom (w27/013)"

# The DaemonSets a later wave needs, each with what needs it. A node that
# cannot start one of these does stop the sync (PlatformGitOpsStalled pages).
early=(
  # bex-api starts agent sessions from this image, and a session on a node
  # without it waits about 89 s for the pull (w22/m1173).
  bex-system/bex-agent-image-prewarm
)

found=" "
for render in bex-operator-prod prod-apps; do
  file="$(gitops_render "$render")"
  # <wave> <kind> <namespace>/<name>, the last wave at the end.
  waves="$(yq -N 'select(.kind) | [.metadata.annotations."argocd.argoproj.io/sync-wave" // "0",
    .kind, (.metadata.namespace // "") + "/" + .metadata.name] | join(" ")' "$file" | sort -n)"
  last="$(awk 'END {print $1}' <<<"$waves")"
  grep -q ' DaemonSet ' <<<"$waves" || { echo "FAIL: $render renders no DaemonSet, so this check looks at nothing" >&2; fail=1; }
  while read -r wave kind name; do
    if [[ " ${early[*]} " == *" $name "* ]]; then
      found+="$name "
    else
      echo "FAIL: $kind $name is in sync wave $wave of $render, whose last is $last: one Pod of it that cannot start stops every sync there. Set argocd.argoproj.io/sync-wave: \"$last\", or list it as early in $0 with what needs it" >&2
      fail=1
    fi
  done < <(awk -v last="$last" '($2 == "DaemonSet" || $3 == "bex-system/tenant-headroom") && $1 < last' <<<"$waves")
done
for name in "${early[@]}"; do
  [[ "$found" == *" $name "* ]] || { echo "FAIL: $0 lists DaemonSet $name as early, but no app has it before its last wave" >&2; fail=1; }
done
