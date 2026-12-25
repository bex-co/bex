# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# bex's Traefik build answers plain HTTP that reaches a listener on one of
# Cloudflare's HTTPS ports as Render's hosts do (deploy/traefik patch 0007,
# w8-routine/512). So websecure must listen on one of them, or that answer
# quietly turns back into Traefik's 404, and web on none, or every plain-HTTP
# request would be refused. The ports are the patch's own list.
echo "==> Traefik's websecure listens on a Cloudflare HTTPS port and web on none (w8-routine/512)"
https_ports="$(grep -ohE 'edgeHTTPSPorts = \[\.\.\.\]int\{[0-9, ]+\}' deploy/traefik/patches/*.patch | grep -oE '[0-9]+' | sort -n | tr '\n' ' ')"
if [ "$https_ports" != "443 2053 2083 2087 2096 8443 " ]; then
  echo "FAIL: deploy/traefik's patches name Cloudflare's HTTPS ports as '$https_ports', not 443 2053 2083 2087 2096 8443 — update this check with them" >&2
  fail=1
fi
for render in base prod; do
  traefik_args="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .args[]' "$tmp/traefik-$render.yaml")"
  for ep in web websecure; do
    port="$(grep -oE -- "^--entryPoints\\.$ep\\.address=:[0-9]+" <<<"$traefik_args" | grep -oE '[0-9]+$' || true)"
    https=no
    [ -n "$port" ] && [[ " $https_ports" == *" $port "* ]] && https=yes
    if [ -z "$port" ] || { [ "$ep" = websecure ] && [ "$https" = no ]; } || { [ "$ep" = web ] && [ "$https" = yes ]; }; then
      echo "FAIL: $render Traefik entrypoint $ep listens on '${port:-no port}': websecure must listen on one of Cloudflare's HTTPS ports ($https_ports) and web on none" >&2
      fail=1
    fi
  done
done
