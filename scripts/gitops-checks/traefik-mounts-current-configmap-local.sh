# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Traefik loads its local plugin only at startup, so plugin code reaches the
# edge only when the pods roll. The plugin ConfigMap's name carries a hash of
# its files and Traefik mounts it by that exact name, so a code change rolls
# the pods — unless the mounted name is stale, which would keep serving the
# superseded (unpruned) ConfigMap's code forever (w4/m164).
echo "==> Traefik mounts the current ConfigMap of every local plugin"
# Each generated ConfigMap is "<volume>-<hash>"; Traefik mounts it under the
# volume of the same base name (WebSocket/arrival meter, client-identity
# sanitizer w8/m123, the S3 route's metadata-name case w21/113).
plugin_cms="$(kubectl kustomize deploy/gitops/charts/traefik-plugins | yq -N 'select(.kind == "ConfigMap") | .metadata.name')"
for want in bex-websocket-egress-plugin bex-client-ip-headers-plugin bex-s3-metadata-case-plugin; do
  if ! grep -qE "^$want-[a-z0-9]+$" <<<"$plugin_cms"; then
    echo "FAIL: charts/traefik-plugins generates no $want ConfigMap" >&2
    fail=1
  fi
done
for plugin_cm in $plugin_cms; do
  volume="${plugin_cm%-*}"
  for render in base prod; do
    mounted="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.volumes[] | select(.name == "'"$volume"'") | .configMap.name' "$tmp/traefik-$render.yaml")"
    scalar mounted "$mounted" || fail=1
    if [ "$mounted" != "$plugin_cm" ]; then
      echo "FAIL: $render Traefik mounts ConfigMap '$mounted' for $volume but charts/traefik-plugins generates '$plugin_cm' — set that name in deploy/gitops/base/values/traefik.values.yaml so the edge loads the new plugin code" >&2
      fail=1
    fi
  done
done
