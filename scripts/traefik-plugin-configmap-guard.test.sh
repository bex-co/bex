#!/usr/bin/env bash
# traefik-plugin-configmap-guard.sh passes on the tree as committed, refuses a
# plugin change whose ConfigMap name Traefik's values still give as it was,
# names the name to set, and passes once that name is set. Needs kubectl and
# yq v4 (gitops.yml installs both).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() {
  echo "FAIL: $*" >&2
  exit 1
}
tree="$tmp/tree"
plugins=deploy/gitops/charts/traefik-plugins
values=deploy/gitops/base/values/traefik.values.yaml
mkdir -p "$tree/scripts" "$tree/$(dirname "$plugins")" "$tree/$(dirname "$values")"
cp "$root/scripts/traefik-plugin-configmap-guard.sh" "$tree/scripts/"
cp -R "$root/$plugins" "$tree/$plugins"
cp "$root/$values" "$tree/$values"
guard() { bash "$tree/scripts/traefik-plugin-configmap-guard.sh" >"$tmp/out" 2>&1; }
mounted() { yq -N ".deployment.additionalVolumes[] | select(.name == \"$1\") | .configMap.name" "$tree/$values"; }

guard || fail "the committed tree was refused: $(cat "$tmp/out")"

# The plugin's code changes and its mounted name does not: refused, naming the new name.
old=$(mounted bex-client-ip-headers-plugin)
echo '// changed' >>"$tree/$plugins/clientipheaders/clientipheaders.go"
if guard; then fail "a plugin change with its old ConfigMap name passed"; fi
want=$(sed -n "s/.* mounts ConfigMap '$old' for volume bex-client-ip-headers-plugin, but .* now generates '\([^']*\)'.*/\1/p" "$tmp/out")
[[ "$want" =~ ^bex-client-ip-headers-plugin-[a-z0-9]+$ ]] && [ "$want" != "$old" ] \
  || fail "the refusal does not name the new ConfigMap: $(cat "$tmp/out")"
[ "$(wc -l <"$tmp/out")" = 1 ] || fail "plugins this change left alone were refused too: $(cat "$tmp/out")"

# The name it names is the one that passes.
yq -i "(.deployment.additionalVolumes[] | select(.name == \"bex-client-ip-headers-plugin\") | .configMap.name) = \"$want\"" "$tree/$values"
guard || fail "the name the refusal gave did not pass: $(cat "$tmp/out")"

# A mounted name no plugin generates, and a plugin mounted by no volume.
s3=$(mounted bex-s3-metadata-case-plugin)
yq -i '(.deployment.additionalVolumes[] | select(.name == "bex-s3-metadata-case-plugin") | .configMap.name) = "bex-s3-metadata-case-plugin-stale"' "$tree/$values"
if guard; then fail "a stale mounted name passed"; fi
grep -qF "mounts ConfigMap 'bex-s3-metadata-case-plugin-stale' for volume bex-s3-metadata-case-plugin, but $plugins now generates '$s3'" "$tmp/out" \
  || fail "a stale mounted name was misreported: $(cat "$tmp/out")"
yq -i 'del(.deployment.additionalVolumes[] | select(.name == "bex-s3-metadata-case-plugin"))' "$tree/$values"
if guard; then fail "a plugin no volume mounts passed"; fi
grep -qF "mounts ConfigMap 'none' for volume bex-s3-metadata-case-plugin" "$tmp/out" || fail "an unmounted plugin was misreported: $(cat "$tmp/out")"

# Without kubectl it refuses, rather than passing an unchecked change.
mkdir "$tmp/bin"
for tool in dirname yq; do ln -s "$(command -v "$tool")" "$tmp/bin/$tool"; done
if PATH="$tmp/bin" "$BASH" "$tree/scripts/traefik-plugin-configmap-guard.sh" >"$tmp/out" 2>&1; then fail "the guard passed without kubectl"; fi
grep -qF "kubectl is not on PATH" "$tmp/out" || fail "a missing kubectl was misreported: $(cat "$tmp/out")"
echo "PASS: traefik-plugin-configmap-guard.sh names the ConfigMap a plugin change needs"
