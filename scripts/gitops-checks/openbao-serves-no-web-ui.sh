#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/openbao-serves-no-web-ui.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
sources="$(gitops_render argo-sources)"
OPENBAO_BASE_VALUES="${OPENBAO_BASE_VALUES:-deploy/gitops/base/values/openbao.values.yaml}"

# OpenBao's listener serves a web UI at /ui/ when its config says ui = true, as
# each of the chart's default configs does. Nothing uses one: the ops scripts
# reach OpenBao with the bao CLI through kubectl port-forward. The config the
# chart takes, from production's values and from base's (the local clusters'),
# sets ui once, to false.
echo "==> OpenBao serves no web UI"

# ui VALUES: the ui settings in the server config the chart takes from VALUES,
# by its mode (openbao.mode in the chart's _helpers.tpl), on one line with
# comments and spaces removed. Where the chart takes a config of its own (a
# mode's config left unset, or dev mode), that config says ui = true.
ui() {
  yq -o=json '.' <<<"$1" | jq -r '.server // {} | def on: tostring == "true";
    if (.dev.enabled | on) then null
    elif (.ha.enabled | on) then (if (.ha.raft.enabled | on) then .ha.raft.config else .ha.config end)
    else .standalone.config end // "ui = true" | strings' |
    sed -E 's/#.*//; s|//.*||; s/[[:space:]]//g' | { grep -E '^"?ui"?=' || true; } | paste -sd ' ' -
}

# want NAME VALUES: fail unless the config the chart takes from VALUES sets ui
# once, to false.
want() {
  local settings
  settings="$(ui "$2")"
  [ "$settings" = "ui=false" ] && return
  echo "FAIL: $1: the config the OpenBao chart takes sets '${settings:-no ui}'; want 'ui = false' once, so OpenBao serves no web UI at /ui/" >&2
  fail=1
}

production="$(yq 'select(.kind == "ArgoChartValues" and .metadata.name == "openbao") | .spec.values' "$sources")"
if [ -n "$production" ]; then
  want "production's values" "$production"
else
  echo "FAIL: $sources renders no ArgoChartValues openbao, so this check looks at nothing" >&2
  fail=1
fi
want "$OPENBAO_BASE_VALUES" "$(cat "$OPENBAO_BASE_VALUES")"
