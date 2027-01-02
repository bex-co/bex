# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The client-identity sanitizer must front every request on the tenant HTTP
# entrypoints, its Middleware must ship in the Traefik release (whose CRDs it
# needs), and its Cloudflare ranges must equal core's proxied-host detector's
# (w8/m123). Ahead of it, bex-edge-headers names the edge "cloudflare" in every
# answer's Server header, as Render's edge does (w4/m687).
echo "==> Traefik entrypoints sanitize client-identity headers"
for render in base prod; do
  # Captured first: grep -q closing the pipe early would fail yq under pipefail.
  traefik_args="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .args[]' "$tmp/traefik-$render.yaml")"
  for ep in web websecure; do
    # Check the rendered chart, including prod deep-merges: an ignored/moved
    # values key must not restore Traefik's 60-second whole-body read deadline.
    if ! grep -qxF -- "--entryPoints.$ep.transport.respondingTimeouts.readTimeout=10800s" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep must allow 10800s to read a request whole, as Render passed on a 3 h upload (w8/207, w37/m1148)" >&2
      fail=1
    fi
    # Render's edge keeps a connection with no request on it for 400 s
    # (w8-routine/567), where Traefik's default is 180 s.
    if ! grep -qxF -- "--entryPoints.$ep.transport.respondingTimeouts.idleTimeout=400s" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep must keep an idle connection 400s (respondingTimeouts.idleTimeout), as Render's edge does (w8-routine/567)" >&2
      fail=1
    fi
    # Render's edge gives the headers 15 s in all and cuts a body silent for
    # 15 s, with no answer (w37/m1148); bex's Traefik build reads both flags.
    for timeout in readHeaderTimeout readGapTimeout; do
      if ! grep -qxF -- "--entryPoints.$ep.transport.respondingTimeouts.$timeout=15s" <<<"$traefik_args"; then
        echo "FAIL: $render Traefik entrypoint $ep must set respondingTimeouts.$timeout=15s, Render's (w37/m1148)" >&2
        fail=1
      fi
    done
    if ! grep -qxF -- "--entryPoints.$ep.http.middlewares=traefik-bex-edge-headers@kubernetescrd,traefik-bex-client-ip-headers@kubernetescrd" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep does not run traefik-bex-edge-headers@kubernetescrd then traefik-bex-client-ip-headers@kubernetescrd first" >&2
      fail=1
    fi
    # w8/402: a caller's X-Forwarded-For reaches the app with the client
    # appended, as on Render; the sanitizer rewrites every other forwarded header.
    if ! grep -qxF -- "--entryPoints.$ep.forwardedHeaders.insecure" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep must keep a caller's X-Forwarded-For (forwardedHeaders.insecure, w8/402)" >&2
      fail=1
    fi
  done
  # Render's edge announces 256 streams on an HTTP/2 connection, where
  # Traefik's default is 250. web speaks no HTTP/2.
  if ! grep -qxF -- "--entryPoints.websecure.http2.maxConcurrentStreams=256" <<<"$traefik_args"; then
    echo "FAIL: $render Traefik entrypoint websecure must allow 256 streams on an HTTP/2 connection (http2.maxConcurrentStreams), as Render's edge does" >&2
    fail=1
  fi
  # Render's edge answers an app that starts no answer within 100 minutes with
  # Cloudflare's 524 (w37/063): the default ServersTransport, which every
  # tenant route uses, waits that long, and bex's Traefik build answers the 524.
  if ! grep -qxF -- "--serversTransport.forwardingTimeouts.responseHeaderTimeout=6000s" <<<"$traefik_args"; then
    echo "FAIL: $render Traefik must wait 6000s for an app's answer to start (serversTransport.forwardingTimeouts.responseHeaderTimeout), Render's 100 minutes (w37/063)" >&2
    fail=1
  fi
  # Once an answer has started, Render's edge ends one that sends nothing for
  # 6,000 s (w37/071); bex's Traefik build reads the gap from the default
  # ServersTransport.
  if ! grep -qxF -- "--serversTransport.forwardingTimeouts.responseGapTimeout=6000s" <<<"$traefik_args"; then
    echo "FAIL: $render Traefik must end an answer that sends nothing for 6000s once it has started (serversTransport.forwardingTimeouts.responseGapTimeout), as Render's edge does (w37/071)" >&2
    fail=1
  fi
  # The edge plugin holds request bodies on its scratch volume (w37/m1148,
  # hold.go's holdDir): mounted there, with a sizeLimit above the plugin's
  # 2 GiB so the kubelet never evicts an edge pod for it.
  hold_mount="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .volumeMounts[] | select(.name == "bex-request-hold") | .mountPath' "$tmp/traefik-$render.yaml")"
  hold_limit="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.volumes[] | select(.name == "bex-request-hold") | .emptyDir.sizeLimit' "$tmp/traefik-$render.yaml")"
  hold_dir="$(grep -oE '^	holdDir = "[^"]+"' deploy/gitops/charts/traefik-plugins/clientipheaders/hold.go | cut -d'"' -f2)"
  if [ -z "$hold_dir" ] || [ "$hold_mount" != "$hold_dir" ] || [ "$hold_limit" != 3Gi ]; then
    echo "FAIL: $render Traefik must mount the bex-request-hold emptyDir (sizeLimit 3Gi, got '$hold_limit') at the plugin's holdDir '$hold_dir' (got '$hold_mount')" >&2
    fail=1
  fi
  sanitizer="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "bex-client-ip-headers" and .metadata.namespace == "traefik") | .spec.plugin | keys | .[]' "$tmp/traefik-$render.yaml")"
  if [ "$sanitizer" != bexClientIPHeaders ]; then
    echo "FAIL: $render Traefik release lacks the traefik/bex-client-ip-headers Middleware using plugin bexClientIPHeaders (got '$sanitizer')" >&2
    fail=1
  fi
  colo="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "bex-client-ip-headers" and .metadata.namespace == "traefik") | .spec.plugin.bexClientIPHeaders.colo' "$tmp/traefik-$render.yaml")"
  if ! grep -qxE '[A-Z]{3}' <<<"$colo"; then
    echo "FAIL: $render Traefik's bex-client-ip-headers Middleware must name the three-letter colo every CF-Ray ends with (got '$colo')" >&2
    fail=1
  fi
  edge_headers="$(yq -N -o=json -I=0 'select(.kind == "Middleware" and .metadata.name == "bex-edge-headers" and .metadata.namespace == "traefik") | .spec' "$tmp/traefik-$render.yaml")"
  if [ "$edge_headers" != '{"headers":{"customResponseHeaders":{"Server":"cloudflare"}}}' ]; then
    echo "FAIL: $render Traefik release lacks the traefik/bex-edge-headers Middleware that sets Server: cloudflare and nothing else (got '$edge_headers')" >&2
    fail=1
  fi
done
cidrs() { grep -oE '"[0-9a-f.:]+/[0-9]+"' "$1" | tr -d '"' | sort; }
if ! diff <(cidrs lego/backend/internal/core/proxiedhosts.go) <(cidrs deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go) >/dev/null; then
  echo "FAIL: the client-identity plugin's Cloudflare ranges differ from lego/backend/internal/core/proxiedhosts.go's cloudflareRanges — update both together" >&2
  fail=1
fi
# The plugin's staticSite instance marks a request with no Accept-Encoding for
# the static server (w8/363); a renamed marker on one side alone would leave
# every icon's header-less GET on the decoded gzip body.
marker() { grep -oE "^const $1 = \"[^\"]+\"" "$2"; }
if [ -z "$(marker noAcceptEncodingHeader lego/operator/internal/staticserver/encoding.go)" ] ||
  [ "$(marker noAcceptEncodingHeader lego/operator/internal/staticserver/encoding.go)" != "$(marker noAcceptEncodingHeader deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go)" ]; then
  echo "FAIL: the client-identity plugin's noAcceptEncodingHeader differs from lego/operator/internal/staticserver/encoding.go's — update both together" >&2
  fail=1
fi
# It marks a request that came over HTTP/2 and names the field the static
# server lists each answer's order in (w8-routine/537); a name renamed on one
# side alone would put every static site's answer back in an app's order, or
# hand its client the static server's list.
for name in edgeHTTP2Header edgeOrderHeader; do
  if [ -z "$(marker "$name" lego/operator/internal/staticserver/edgeorder.go)" ] ||
    [ "$(marker "$name" lego/operator/internal/staticserver/edgeorder.go)" != "$(marker "$name" deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go)" ]; then
    echo "FAIL: the client-identity plugin's $name differs from lego/operator/internal/staticserver/edgeorder.go's — update both together" >&2
    fail=1
  fi
done
# The plugin marks a request the edge answered itself in the request the access
# log records, and the shipper drops its line, as Render's request log never
# lists one (w8-routine/509): a header renamed on one side, or not kept, puts
# every scanner's TRACE back in a web service's request log.
refusal="$(grep -oE '^const edgeRefusalHeader = "[^"]+"' deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go | cut -d'"' -f2)"
for render in base prod; do
  traefik_args="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .args[]' "$tmp/traefik-$render.yaml")"
  if [ -z "$refusal" ] || ! grep -qxF -- "--accesslog.fields.headers.names.$refusal=keep" <<<"$traefik_args"; then
    echo "FAIL: $render Traefik's access log does not keep the client-identity plugin's edgeRefusalHeader ('$refusal'), which the log shipper drops refused lines by" >&2
    fail=1
  fi
done
if [ -z "$refusal" ] || ! grep -qF "= \"\\\"request_$refusal\\\"\"" deploy/gitops/base/log-shipper.yaml; then
  echo "FAIL: the log shipper's request_logs does not read the client-identity plugin's edgeRefusalHeader ('$refusal') as request_$refusal" >&2
  fail=1
fi
