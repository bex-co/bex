#!/usr/bin/env bash
# w7/m1028: run the checkout's plugin on the pinned Traefik against a real
# Ingress and EndpointSlice, without replacing the shared mock edge.
# Usage: bash scripts/mock-edge-no-deploy.sh 7
set -euo pipefail
cd "$(dirname "$0")/.."
[[ ${1:-} =~ ^[0-9]+$ ]] || { echo "pass the dev environment number" >&2; exit 2; }
ns="dev-$1"
kube() { kubectl --kubeconfig infra/local/bex.kubeconfig -n "$ns" "$@"; }
tmp=$(mktemp -d)
name="edge-check-$RANDOM-$$"
cleanup() {
  if [[ -n ${forward:-} ]]; then kill "$forward" 2>/dev/null || true; fi
  kube delete --ignore-not-found --wait=false -f "$tmp/resources.yaml"
  kube delete --ignore-not-found "configmap/$name-plugin"
  rm -r "$tmp"
}
plugin=deploy/gitops/charts/traefik-plugins/clientipheaders
image=$(yq -er '.image.tag' deploy/gitops/base/values/traefik.values.yaml)
# Only this temporary controller observes the unique ingress class. The
# namespaced watches are the Kubernetes Ingress provider's (including TLS).
sed -e "s/EDGE/$name/g" -e "s/DEVNS/$ns/g" -e "s|PIN|$image|g" >"$tmp/resources.yaml" <<'YAML'
apiVersion: v1
kind: Pod
metadata: {name: EDGE, labels: {app: EDGE}}
spec:
  automountServiceAccountToken: false
  securityContext: {runAsUser: 10001, runAsNonRoot: true, seccompProfile: {type: RuntimeDefault}}
  containers:
  - name: echo
    image: alpine:3
    securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
    imagePullPolicy: IfNotPresent
    command:
    - sh
    - -ec
    - |
      cat >/tmp/respond <<'SH'
      #!/bin/sh
      read method path rest
      while read line && [ "${#line}" -gt 1 ]; do :; done
      if [ "$path" = /health ] && [ ! -f /tmp/fail ]; then
        printf 'HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok'
      else
        printf 'HTTP/1.1 503 Service Unavailable\r\nContent-Type: text/plain; charset=utf-8\r\nX-Content-Type-Options: nosniff\r\nConnection: close\r\n\r\nno available server\n'
      fi
      SH
      chmod +x /tmp/respond
      exec nc -lk -p 8080 -e /tmp/respond
    readinessProbe: {httpGet: {path: /health, port: 8080}, periodSeconds: 2, failureThreshold: 1}
---
apiVersion: v1
kind: Service
metadata: {name: EDGE}
spec:
  selector: {app: EDGE}
  ports: [{port: 8080, targetPort: 8080}]
---
apiVersion: v1
kind: Service
metadata: {name: EDGE-hold}
spec:
  selector: {app: EDGE}
  ports: [{port: 8080, targetPort: 8080}]
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: EDGE}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: EDGE}
rules:
- apiGroups: [""]
  resources: [services, secrets]
  verbs: [list, watch, get]
- apiGroups: [networking.k8s.io]
  resources: [ingresses]
  verbs: [list, watch, get]
- apiGroups: [discovery.k8s.io]
  resources: [endpointslices]
  verbs: [list, watch, get]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: EDGE}
subjects: [{kind: ServiceAccount, name: EDGE, namespace: DEVNS}]
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: EDGE}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: EDGE
  annotations:
    kubernetes.io/ingress.class: EDGE
    traefik.ingress.kubernetes.io/router.middlewares: origin@file
spec:
  rules:
  - host: EDGE.example.test
    http:
      paths:
      - path: /
        pathType: Prefix
        backend: {service: {name: EDGE, port: {number: 8080}}}
---
apiVersion: v1
kind: ConfigMap
metadata: {name: EDGE-config}
data:
  dynamic.yml: |
    http:
      middlewares:
        origin:
          plugin:
            bexClientIPHeaders:
              originServer: true
              noDeploy: true
---
apiVersion: v1
kind: Pod
metadata: {name: EDGE-traefik}
spec:
  serviceAccountName: EDGE
  securityContext: {runAsUser: 10001, runAsNonRoot: true, seccompProfile: {type: RuntimeDefault}}
  containers:
  - name: traefik
    image: docker.io/traefik:PIN
    readinessProbe: {tcpSocket: {port: 8000}, periodSeconds: 1}
    securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
    imagePullPolicy: IfNotPresent
    args:
    - --entryPoints.web.address=:8000
    - --providers.kubernetesIngress.namespaces=DEVNS
    - --providers.kubernetesIngress.ingressClass=EDGE
    - --providers.kubernetesIngress.disableClusterScopeResources=true
    - --providers.kubernetesIngress.allowEmptyServices=true
    - --providers.file.filename=/config/dynamic.yml
    - --experimental.localPlugins.bexClientIPHeaders.moduleName=github.com/bex-co/bex-client-ip-headers
    - --experimental.abortOnPluginFailure=true
    volumeMounts:
    - {name: plugin, mountPath: /plugins-local/src/github.com/bex-co/bex-client-ip-headers}
    - {name: config, mountPath: /config}
  volumes:
  - name: plugin
    configMap: {name: EDGE-plugin}
  - name: config
    configMap: {name: EDGE-config}
YAML
trap cleanup EXIT
kube create configmap "$name-plugin" --from-file="$plugin/.traefik.yml" --from-file="$plugin/clientipheaders.go" \
  --from-file="$plugin/country.go" --from-file="$plugin/go.mod"
kube create -f "$tmp/resources.yaml"
kube wait --for=condition=Ready "pod/$name" "pod/$name-traefik" --timeout=90s
kubectl --kubeconfig infra/local/bex.kubeconfig -n "$ns" port-forward --address=127.0.0.1 "pod/$name-traefik" :8000 >"$tmp/forward" 2>&1 &
forward=$!
for _ in {1..100}; do
  port=$(sed -n 's/^Forwarding from 127.0.0.1:\([0-9]*\).*/\1/p' "$tmp/forward")
  [[ -n $port ]] && break
  sleep .1
done
[[ -n $port ]] || { cat "$tmp/forward"; exit 1; }
request() {
  curl --max-time 5 -sS -H "Host: $name.example.test" -D "$tmp/headers" -o "$tmp/body" \
    -w '%{http_code}' "http://127.0.0.1:$port$1"
}
# Wait for the router, then for endpoint withdrawal or recovery.
await_status() {
  for _ in {1..30}; do
    if [[ $(request /health) == "$1" ]]; then return; fi
    sleep 1
  done
  cat "$tmp/headers" "$tmp/body" >&2
  return 1
}
app_response() {
  await_status 200
  [[ $(request /) == 503 && $(cat "$tmp/body") == "no available server" ]]
  if grep -qi '^X-Render-Routing:' "$tmp/headers"; then return 1; fi
}
app_response
kube exec "$name" -- touch /tmp/fail
await_status 502
for _ in {1..5}; do
  [[ $(request /) == 502 && $(cat "$tmp/body") == "Bad Gateway" ]]
  grep -qi '^X-Render-Routing: no-deploy' "$tmp/headers"
  if grep -qi '^Retry-After:' "$tmp/headers"; then exit 1; fi
done
# The Ingress changes independently of the Middleware. With the same
# fallback enabled, the hold's upstream 503 must still pass through.
route_to() {
  kube patch ingress "$name" --type=json -p \
    "[{\"op\":\"replace\",\"path\":\"/spec/rules/0/http/paths/0/backend/service/name\",\"value\":\"$1\"}]"
}
# Reuse the responder as a healthy stand-in for the activator while
# keeping the direct pool empty.
kube patch service "$name" -p '{"spec":{"selector":{"app":"edge-check-missing"}}}'
kube exec "$name" -- rm /tmp/fail
route_to "$name-hold"
app_response
route_to "$name"
await_status 502
kube patch service "$name" -p "{\"spec\":{\"selector\":{\"app\":\"$name\"}}}"
app_response
echo "OK: app 503, five no-deploy 502s, hold 503, direct 502, app 503 after recovery"
