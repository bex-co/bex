# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# OpenSandbox lifecycle-server GitOps shape (w3/m35): gVisor + immutable
# dependencies, no shared API key, least-privilege cluster reads, exact ingress,
# and an out-of-band tenant-lookup bearer rendered into the TOML at pod start.
echo "==> hardened OpenSandbox lifecycle server GitOps shape"
opensandbox_render="$(kubectl kustomize deploy/opensandbox)"
for opensandbox_class in gvisor:runsc gvisor-docker:runsc-docker; do
  opensandbox_runtime="$(class="${opensandbox_class%%:*}" yq -N \
    'select(.kind == "RuntimeClass" and .metadata.name == strenv(class)) |
      [.handler, .scheduling.nodeSelector."bex.co/pool",
       .scheduling.tolerations[0].key, .scheduling.tolerations[0].value,
       .scheduling.tolerations[0].effect] | join(":")' - <<<"$opensandbox_render" | tr -d '\n')"
  [ "$opensandbox_runtime" = "${opensandbox_class#*:}:sandbox:bex.co/sandbox:true:NoSchedule" ] \
    || { echo "FAIL: RuntimeClass ${opensandbox_class%%:*} shape is '$opensandbox_runtime'" >&2; fail=1; }
done

opensandbox_pod="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    [.spec.template.spec.serviceAccountName,
     .spec.template.spec.nodeSelector."bex.co/pool",
     .spec.template.spec.securityContext.runAsNonRoot,
     .spec.template.spec.securityContext.runAsUser,
     .spec.template.spec.securityContext.seccompProfile.type] | join(":")' \
  - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_pod" = "opensandbox-server:platform:true:10001:RuntimeDefault" ] \
  || { echo "FAIL: lifecycle-server pod hardening is '$opensandbox_pod'" >&2; fail=1; }
# The init container takes the tenant-lookup bearer from the Secret and nothing
# else from any Secret, and the mirror script writes every key named. Argo CD
# applies this manifest hours before the deploy rewrites the Secret, so rename
# the key in two releases: the first writes both and falls back to the old one.
opensandbox_secret_keys="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec.initContainers[0].env[].valueFrom.secretKeyRef |
    [.name, .key, .optional // false] | join(":")' \
  - <<<"$opensandbox_render" | sed '/^[[:space:]]*$/d')"
expected_opensandbox_secret_keys='opensandbox-server-auth:lookup_token:false'
[ "$opensandbox_secret_keys" = "$expected_opensandbox_secret_keys" ] \
  || { echo "FAIL: lifecycle-server init container reads Secret keys '$opensandbox_secret_keys'" >&2; fail=1; }
while IFS=: read -r _ opensandbox_secret_key _; do
  grep -qF -- "--from-file=${opensandbox_secret_key}=" scripts/ops/opensandbox-server-secret.sh \
    || { echo "FAIL: opensandbox-server-secret.sh does not write the key '$opensandbox_secret_key' the lifecycle server reads" >&2; fail=1; }
done <<<"$opensandbox_secret_keys"
opensandbox_config_ref="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec.volumes[] | select(.name == "config-template") | .configMap.name' \
  - <<<"$opensandbox_render" | tr -d '\n')"
case "$opensandbox_config_ref" in
  opensandbox-config-*) ;;
  *) echo "FAIL: OpenSandbox config has no content hash to trigger rollout: '$opensandbox_config_ref'" >&2; fail=1 ;;
esac
opensandbox_config_mounts="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec.containers[] | select(.name == "server") |
    .volumeMounts[] | select(.name == "rendered-config" or .name == "config-template") |
    [.name, .mountPath, .subPath, .readOnly] | join(":")' \
  - <<<"$opensandbox_render" | sed '/^[[:space:]]*$/d' | sort)"
expected_opensandbox_config_mounts=$'config-template:/etc/opensandbox/batchsandbox-template.yaml:batchsandbox-template.yaml:true\nrendered-config:/etc/opensandbox/sandbox-cluster.toml:sandbox-cluster.toml:true'
[ "$opensandbox_config_mounts" = "$expected_opensandbox_config_mounts" ] \
  || { echo "FAIL: OpenSandbox server config/template mounts can mask packaged files: '$opensandbox_config_mounts'" >&2; fail=1; }

opensandbox_images="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec | [.initContainers[].image, .containers[].image] | .[]' \
  - <<<"$opensandbox_render")"
if [ "$(wc -l <<<"$opensandbox_images" | tr -d ' ')" -ne 2 ] \
  || grep -q ':latest' <<<"$opensandbox_images" \
  || grep -Evq '^ghcr.io/bex-co/opensandbox-server@sha256:[a-f0-9]{64}$' <<<"$opensandbox_images"; then
  echo "FAIL: lifecycle-server images must use a CI-written digest or fail-closed bootstrap digest: $opensandbox_images" >&2
  fail=1
fi
if ! grep -qE '^    digest: sha256:[a-f0-9]{64}$' deploy/opensandbox/kustomization.yaml \
  || grep -qE '^    newTag:' deploy/opensandbox/kustomization.yaml; then
  echo "FAIL: OpenSandbox GitOps must never expose a mutable bootstrap tag" >&2
  fail=1
fi

opensandbox_cluster_verbs="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "opensandbox-server") |
    .rules[].verbs[]' - <<<"$opensandbox_render" | sort -u | paste -sd, -)"
[ "$opensandbox_cluster_verbs" = "get,list,watch" ] \
  || { echo "FAIL: lifecycle server cluster verbs are '$opensandbox_cluster_verbs', want read-only" >&2; fail=1; }
opensandbox_runtimeclass_rbac="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "opensandbox-server") |
    .rules[] | select(.apiGroups[]? == "node.k8s.io") |
    [(.resources | join(",")), (.resourceNames | join(",")), (.verbs | join(","))] | join(":")' \
  - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_runtimeclass_rbac" = "runtimeclasses:gvisor,gvisor-docker:get" ] \
  || { echo "FAIL: lifecycle server RuntimeClass read is '$opensandbox_runtimeclass_rbac'" >&2; fail=1; }
if yq -e \
  'select(.kind == "ClusterRole" and .metadata.name == "opensandbox-server") |
    .rules[] | select(.resources[]? == "namespaces")' \
  - <<<"$opensandbox_render" >/dev/null 2>&1; then
  echo "FAIL: lifecycle server does not need cluster-wide Namespace reads" >&2
  fail=1
fi
if yq -e \
  'select(.kind == "ClusterRoleBinding" and .roleRef.name == "bex-tenant-sandbox-server")' \
  - <<<"$opensandbox_render" >/dev/null 2>&1; then
  echo "FAIL: mutation-capable tenant sandbox role must never receive a ClusterRoleBinding" >&2
  fail=1
fi

opensandbox_ingress="$(yq -N \
  'select(.kind == "NetworkPolicy" and .metadata.name == "admit-only-bex-api") |
    [.metadata.namespace,
     .spec.podSelector.matchLabels."app.kubernetes.io/name",
     (.spec | has("ingress") | tostring),
     (.spec.ingress | length | tostring)] | join(":")' - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_ingress" = "opensandbox-system:opensandbox-server:true:0" ] \
  || { echo "FAIL: lifecycle-server ingress is '$opensandbox_ingress'" >&2; fail=1; }

batchsandbox_shape="$(yq -N \
  '[.metadata.labels."app.bex.co/regime",
    .spec.template.metadata.labels."app.bex.co/regime",
    .spec.template.spec.runtimeClassName,
    .spec.template.spec.automountServiceAccountToken,
    .spec.template.spec.nodeSelector."bex.co/pool",
    .spec.template.spec.tolerations[0].key,
    .spec.template.spec.tolerations[0].value,
    .spec.template.spec.tolerations[0].effect] | join(":")' \
  deploy/opensandbox/batchsandbox-template.yaml | tr -d '\n')"
[ "$batchsandbox_shape" = "sandbox:sandbox:gvisor-docker:false:sandbox:bex.co/sandbox:true:NoSchedule" ] \
  || { echo "FAIL: BatchSandbox security shape is '$batchsandbox_shape'" >&2; fail=1; }
# A sandbox rides out a 300 s node stall instead of the cluster's 45 s, under
# the sandbox MachineHealthCheck's 600 s (w9/m349/t006).
batchsandbox_stall="$(yq -N \
  '[.spec.template.spec.tolerations[] | select(.effect == "NoExecute") | .key + "=" + (.tolerationSeconds | tostring)] | sort | join(",")' \
  deploy/opensandbox/batchsandbox-template.yaml | tr -d '\n')"
[ "$batchsandbox_stall" = "node.kubernetes.io/not-ready=300,node.kubernetes.io/unreachable=300" ] \
  || { echo "FAIL: BatchSandbox node-stall tolerations are '$batchsandbox_stall'" >&2; fail=1; }
# A sandbox from an imported image pulls with its namespace's snapshot pull
# Secret, the same one the controller resumes with (w2/m358).
batchsandbox_pull="$(yq -N '[.spec.template.spec.imagePullSecrets[].name] | join(",")' \
  deploy/opensandbox/batchsandbox-template.yaml | tr -d '\n')"
resume_pull="$(yq -N '.controller.snapshot.resumePullSecret' \
  deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml | tr -d '\n')"
[ -n "$resume_pull" ] && [ "$batchsandbox_pull" = "$resume_pull" ] \
  || { echo "FAIL: BatchSandbox imagePullSecrets '$batchsandbox_pull' must be the controller's resumePullSecret '$resume_pull'" >&2; fail=1; }
# Both templates keep ndots:1; the hosted one says why (w8/m152).
for batchsandbox_template in \
  deploy/opensandbox/batchsandbox-template.yaml \
  scripts/dev-env/agent/batchsandbox-template.local.yaml; do
  batchsandbox_ndots="$(yq -N \
    '[.spec.template.spec.dnsConfig.options[] | select(.name == "ndots") | .value] | join(",")' \
    "$batchsandbox_template" | tr -d '\n')"
  [ "$batchsandbox_ndots" = "1" ] \
    || { echo "FAIL: $batchsandbox_template must set dnsConfig ndots to \"1\" (got '$batchsandbox_ndots')" >&2; fail=1; }
  # The Pod runs no execd (w22/m957): the label that lets bex-api and Cilium
  # serve 44772 ships with the execd image whose execd exits at once.
  [ "$(yq -N '.spec.template.metadata.labels."bex.co/execd"' "$batchsandbox_template")" = none ] \
    || { echo "FAIL: $batchsandbox_template must label its Pods bex.co/execd: none, as its execd image runs none" >&2; fail=1; }
  # Both keep /tmp on the root filesystem a snapshot and a suspension commit:
  # the sandbox container's one mount under /tmp, read-only, from an emptyDir,
  # keeps gVisor's own tmpfs off /tmp (w4/m819; sandbox-runsc-tmp.yml proves
  # it under the pool's runsc).
  batchsandbox_tmp="$(yq -N '
    .spec.template.spec as $s
    | [$s.containers[] | select(.name == "sandbox") | .volumeMounts[] | select(.mountPath == "/tmp/*")
       | . as $m
       | $m.mountPath + ":" + ($m.readOnly | tostring) + ":"
         + ([$s.volumes[] | select(.name == $m.name) | keys | .[] | select(. != "name")] | join("+"))]
    | join(",")' "$batchsandbox_template" | tr -d '\n')"
  [ "$batchsandbox_tmp" = "/tmp/.bex-keep:true:emptyDir" ] \
    || { echo "FAIL: $batchsandbox_template must mount one read-only emptyDir at /tmp/.bex-keep in its sandbox container (got '$batchsandbox_tmp')" >&2; fail=1; }
done

for required in \
  '[secure_runtime]' \
  'type = "gvisor"' \
  'k8s_runtime_class = "gvisor-docker"' \
  '[kubernetes.sandbox_docker]' \
  'capabilities_add = ["SYS_ADMIN", "NET_ADMIN"]' \
  'data_volume = {}' \
  'save_data = true' \
  'execd_image = "ghcr.io/bex-co/bex-operator:sandbox-execd-e8047365cbc2ed65da2cd317074ba21d42d6846a@sha256:bf344a2e2afc79cf17e40cfda68b4eeb0fca92c2b0ada9d58877e23f2a0ce0b3"' \
  '[kubernetes.execd_init_resources]' \
  'limits = { cpu = "500m" }' \
  'requests = { cpu = "100m" }' \
  'auth_token = "Bearer __BEX_SANDBOX_LOOKUP_TOKEN__"'; do
  # The execd-installer init container's CPU limit is the smallest plan's, so
  # a sandbox pod's CPU quota, which the used-CPU meter bills up to, is its
  # plan's (w22/020).
  grep -qF "$required" deploy/opensandbox/sandbox-cluster.toml \
    || { echo "FAIL: sandbox-cluster.toml lost: $required" >&2; fail=1; }
done
# The init container replaces this exact marker and refuses to start without it.
grep -qF 'marker = "__BEX_SANDBOX_LOOKUP_TOKEN__"' deploy/opensandbox/server-in-cluster.yaml \
  || { echo "FAIL: the lifecycle server's init container and sandbox-cluster.toml name different markers" >&2; fail=1; }
# The server writes these two names on a sandbox's Pod and the snapshot
# controller looks for them. Should they differ, a save leaves Docker's data out
# and nothing fails (ADR104 D6).
for docker_name in bex.co/docker-data bex-docker-data; do
  for docker_patch in server-sandbox-docker.py controller-docker-data.patch; do
    grep -qF "\"$docker_name\"" "deploy/opensandbox/patches/$docker_patch" \
      || { echo "FAIL: $docker_patch lost \"$docker_name\", which the server and the controller share" >&2; fail=1; }
  done
done
# The capabilities above are refused, and every create with them, unless
# admission names the same class and bex-api puts sandbox namespaces at Pod
# Security `privileged` (w9-routine/m1116).
grep -qF "expression: \"'gvisor-docker'\"" deploy/gitops/base/sandbox-pod-admission.yaml \
  || { echo "FAIL: bex-sandbox-pods' dockerRuntimeClass is not sandbox-cluster.toml's k8s_runtime_class" >&2; fail=1; }
[ "$(yq -N '.spec.template.spec.containers[0].env[] | select(.name == "BEX_SANDBOX_POD_SECURITY") | .value' \
  lego/operator/config/api/deployment.yaml | tr -d '\n')" = privileged ] \
  || { echo "FAIL: bex-api must set BEX_SANDBOX_POD_SECURITY=privileged while sandbox-cluster.toml adds Docker's capabilities" >&2; fail=1; }
if grep -Eq '^[[:space:]]*(\[egress\]|OPENSANDBOX_(INSECURE_SERVER|SERVER_API_KEY)|api_key[[:space:]]*=)' \
  deploy/opensandbox/sandbox-cluster.toml deploy/opensandbox/server-in-cluster.yaml; then
  echo "FAIL: OpenSandbox config restored the gVisor-incompatible sidecar or a shared/insecure server credential" >&2
  fail=1
fi
if ! grep -qF 'ARG OPENSANDBOX_SERVER_VERSION=0.2.2' deploy/opensandbox/server.Dockerfile \
  || ! grep -qF 'COPY requirements.lock' deploy/opensandbox/server.Dockerfile \
  || ! grep -qF 'opensandbox-server==${OPENSANDBOX_SERVER_VERSION}' deploy/opensandbox/server.Dockerfile \
  || ! grep -qxF 'opensandbox-server==0.2.2' deploy/opensandbox/requirements.lock \
  || grep -qE '^FROM .*:latest' deploy/opensandbox/server.Dockerfile; then
  echo "FAIL: OpenSandbox server package/base image must stay deliberately pinned" >&2
  fail=1
fi
if grep -Ev '^[[:space:]]*(#.*|$|[A-Za-z0-9_.-]+==[^[:space:]]+)$' deploy/opensandbox/requirements.lock >/dev/null; then
  echo "FAIL: OpenSandbox requirements.lock contains an unpinned dependency" >&2
  fail=1
fi
# The Docker runtime keeps execd, which its provider may call; the Kubernetes
# one stamps the hosted template, labelled as running none (w22/m957).
for legacy_config in deploy/opensandbox/sandbox.toml deploy/opensandbox/sandbox-k8s.toml; do
  legacy_execd='ghcr.io/bex-co/bex-operator:sandbox-execd-f5d392cb0355ab80f64039c2747c944dda50d258@sha256:fd36ca3618430c682788ffa902b2d061940b3b07912fad58a01d179af667eeea'
  [ "$legacy_config" = deploy/opensandbox/sandbox.toml ] \
    || legacy_execd='ghcr.io/bex-co/bex-operator:sandbox-execd-e8047365cbc2ed65da2cd317074ba21d42d6846a@sha256:bf344a2e2afc79cf17e40cfda68b4eeb0fca92c2b0ada9d58877e23f2a0ce0b3'
  for required in \
    'LEGACY LOCAL-DEV ONLY' \
    "execd_image = \"$legacy_execd\"" \
    'image = "opensandbox/egress:v1.0.12@sha256:ddf92e8f303c5715c8bbe8f346af80d7f14efaef6d760add92bf50e558b06c2a"'; do
    grep -qF "$required" "$legacy_config" \
      || { echo "FAIL: $legacy_config lost legacy-path pin/guard: $required" >&2; fail=1; }
  done
done
for legacy_start in scripts/start-opensandbox.sh scripts/start-opensandbox-k8s.sh; do
  grep -qF 'uvx --from opensandbox-server==0.2.2' "$legacy_start" \
    || { echo "FAIL: $legacy_start must pin opensandbox-server" >&2; fail=1; }
done

opensandbox_app="$(yq -N \
  'select(.kind == "Application" and .metadata.name == "opensandbox-server") |
    [.metadata.annotations."argocd.argoproj.io/sync-wave", .spec.source.path] | join(":")' \
  deploy/gitops/base/opensandbox-server.yaml | tr -d '\n')"
[ "$opensandbox_app" = "2:deploy/opensandbox" ] \
  || { echo "FAIL: OpenSandbox GitOps Application is '$opensandbox_app'" >&2; fail=1; }

opensandbox_controller_render="$(helm template opensandbox-controller \
  deploy/gitops/charts/opensandbox-controller -n opensandbox-system \
  -f deploy/gitops/base/values/opensandbox-controller.values.yaml \
  -f deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml)"
controller_image="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
    .spec.template.spec.containers[0].image' - <<<"$opensandbox_controller_render" | tr -d '\n')"
# The deploy workflow rebuilds and pins this patched controller by digest on
# every rollout, so validate the trusted repository/tag and immutable shape.
if ! grep -Eq '^ghcr\.io/bex-co/opensandbox-controller:v0\.2\.0-bex-snapjobns-terminalpod@sha256:[0-9a-f]{64}$' \
    <<<"$controller_image"; then
  echo "FAIL: OpenSandbox patched controller image is '$controller_image'" >&2
  fail=1
fi
controller_args="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
    .spec.template.spec.containers[0].args[]' - <<<"$opensandbox_controller_render")"
# w3/m405/t004: a platform-node drain never leaves the controller with no
# replica: two of them, one leader, and a budget that evicts one at a time.
controller_ha="$(for kind in Deployment PodDisruptionBudget; do
  yq -N "select(.kind == \"$kind\" and .metadata.name == \"opensandbox-controller-manager\") |
    (.spec.replicas // .spec.maxUnavailable)" - <<<"$opensandbox_controller_render"
done | paste -sd, -)"
[ "$controller_ha" = "2,1" ] && grep -qFx -- '--leader-elect' <<<"$controller_args" \
  || { echo "FAIL: production OpenSandbox controller is not 2 leader-elected replicas with a maxUnavailable 1 budget (replicas,maxUnavailable = '$controller_ha')" >&2; fail=1; }
# w3/m807: deploy.yml rebuilds and digest-pins bex's freeze-first
# image-committer on every rollout alongside the patched controller, so validate
# the trusted repository/tag and immutable digest shape.
if ! grep -Eq '^--image-committer-image=ghcr\.io/bex-co/opensandbox-controller:image-committer-v0\.1\.0-bex-freezefirst@sha256:[0-9a-f]{64}$' \
    <<<"$controller_args"; then
  echo "FAIL: production OpenSandbox controller image-committer arg is missing or untrusted" >&2
  fail=1
fi
for required in \
  '--snapshot-job-namespace=opensandbox-snapshot' \
  '--snapshot-registry=zot.bex-registry.svc:5000/snapshots' \
  '--snapshot-registry-insecure=true' \
  '--snapshot-push-secret=bex-snapshot-push' \
  '--resume-pull-secret=bex-snapshot-pull' \
  '--containerd-socket-path=/run/containerd/containerd.sock'; do
  grep -qFx -- "$required" <<<"$controller_args" \
    || { echo "FAIL: production OpenSandbox controller lost: $required" >&2; fail=1; }
done
# w3/m42/t002: snapshot transport is ENABLED with per-workspace scoping — the
# push credential lives only in the privileged job namespace and each tenant's
# resume-pull Secret is minted per `<ws>-sandbox` by the operator
# (SandboxNamespaceRegistryReconciler). The resume secret name must stay in
# lockstep with registry.SnapshotPullSecretName.
controller_cluster_verbs="$(yq -N \
  'select(.kind == "ClusterRole") | .rules[].verbs[]' - <<<"$opensandbox_controller_render" | sort -u | paste -sd, -)"
[ "$controller_cluster_verbs" = "get,list,watch" ] \
  || { echo "FAIL: OpenSandbox controller cluster verbs are '$controller_cluster_verbs', want informer-only" >&2; fail=1; }
controller_system_mutations="$(yq -N \
  'select(.kind == "Role" and .metadata.namespace == "opensandbox-system") |
    .rules[].resources[]' - <<<"$opensandbox_controller_render" | sort -u | paste -sd, -)"
[ "$controller_system_mutations" = "events,leases" ] \
  || { echo "FAIL: controller system-namespace mutation resources are '$controller_system_mutations'" >&2; fail=1; }
if yq -e \
  'select(.kind == "ClusterRole" and
    (.metadata.name == "opensandbox-manager-role" or .metadata.name == "bex-tenant-sandbox-controller")) |
    .rules[] | select(.resources[]? == "secrets")' \
  - <<<"$(printf '%s\n%s' "$opensandbox_controller_render" "$(kubectl kustomize deploy/gitops/base)")" >/dev/null 2>&1; then
  echo "FAIL: OpenSandbox controller has Secret access while snapshot credential flags are disabled" >&2
  fail=1
fi
if yq -e \
  'select(.kind == "ClusterRoleBinding" and
    (.roleRef.name == "bex-tenant-sandbox-controller" or .roleRef.name == "bex-tenant-sandbox-server"))' \
  - <<<"$(printf '%s\n%s' "$opensandbox_controller_render" "$opensandbox_render")" >/dev/null 2>&1; then
  echo "FAIL: an OpenSandbox mutation role received a ClusterRoleBinding" >&2
  fail=1
fi
if yq -e \
  'select(.kind == "RoleBinding" and .metadata.namespace == "opensandbox-system" and
    (.roleRef.name == "bex-tenant-sandbox-controller" or .roleRef.name == "bex-tenant-sandbox-server"))' \
  - <<<"$opensandbox_render" >/dev/null 2>&1; then
  echo "FAIL: OpenSandbox mutation roles must not create Pods in the credential-bearing system namespace" >&2
  fail=1
fi
sandbox_bind_roles="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-api-namespaces") |
    .rules[] | select(.verbs[]? == "bind") | .resourceNames[]' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sort)"
expected_sandbox_bind_roles=$'bex-operator-snapshot-pull\nbex-tenant-api\nbex-tenant-operator\nbex-tenant-sandbox-api\nbex-tenant-sandbox-controller\nbex-tenant-sandbox-server\nbex-tenant-ssh-gateway'
[ "$sandbox_bind_roles" = "$expected_sandbox_bind_roles" ] \
  || { echo "FAIL: namespace reconciler bind allowlist is '$sandbox_bind_roles'" >&2; fail=1; }
# bex-api's sandbox-namespace read (w10/m497) stays pods get/list and is bound
# only per namespace: never a ClusterRoleBinding.
sandbox_api_rules="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-tenant-sandbox-api") |
    .rules[] | [(.apiGroups | join(",")), (.resources | sort | join(",")), (.verbs | sort | join(","))] | join(":")' \
  deploy/gitops/base/tenant-namespace-clusterroles.yaml | sed '/^$/d')"
[ "$sandbox_api_rules" = ":pods:get,list" ] \
  || { echo "FAIL: bex-tenant-sandbox-api grants '$sandbox_api_rules', want pods get,list only" >&2; fail=1; }
if yq -e 'select(.kind == "ClusterRoleBinding" and .roleRef.name == "bex-tenant-sandbox-api")' \
  - <<<"$(kubectl kustomize deploy/gitops/base)" >/dev/null 2>&1; then
  echo "FAIL: bex-tenant-sandbox-api received a ClusterRoleBinding" >&2
  fail=1
fi
namespace_rolebinding_verbs="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-api-namespaces") |
    .rules[] | select(.resources[]? == "rolebindings") | .verbs[]' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sort | paste -sd, -)"
[ "$namespace_rolebinding_verbs" = "create,delete,get,list,update" ] \
  || { echo "FAIL: namespace reconciler RoleBinding verbs are '$namespace_rolebinding_verbs'" >&2; fail=1; }
namespace_object_verbs="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-api-namespaces") |
    .rules[] | select(.verbs[]? != "bind") |
    [(.resources | sort | join("+")), (.verbs | sort | join(","))] | join(":")' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sed '/^$/d' | sort)"
expected_namespace_object_verbs=$'ciliumnetworkpolicies:create,delete,get,update\nlimitranges+resourcequotas:create,get,list,update\nnamespaces:create,delete,get,list,update\nnetworkpolicies:create,delete,get,list,update\nrolebindings:create,delete,get,list,update'
[ "$namespace_object_verbs" = "$expected_namespace_object_verbs" ] \
  || { echo "FAIL: namespace reconciler object verbs drifted: '$namespace_object_verbs'" >&2; fail=1; }
namespace_admission_render="$(kubectl kustomize deploy/gitops/base | yq \
  'select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    (.metadata.name == "bex-api-tenant-namespaces" or .metadata.name == "bex-api-tenant-namespace-objects" or
     .metadata.name == "bex-api-session-egress" or .metadata.name == "bex-api-sandbox-egress"))')"
namespace_admission_objects="$(yq -N \
  '[.kind, .metadata.name,
    (.metadata.annotations."argocd.argoproj.io/sync-wave" // ""),
    (.spec.failurePolicy // ""),
    ((.spec.validationActions // []) | join(","))] | join(":")' \
  - <<<"$namespace_admission_render" | sort)"
expected_namespace_admission_objects=$'ValidatingAdmissionPolicy:bex-api-sandbox-egress:-3:Fail:\nValidatingAdmissionPolicy:bex-api-session-egress:-3:Fail:\nValidatingAdmissionPolicy:bex-api-tenant-namespace-objects:-3:Fail:\nValidatingAdmissionPolicy:bex-api-tenant-namespaces:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-api-sandbox-egress:-2::Deny,Audit\nValidatingAdmissionPolicyBinding:bex-api-session-egress:-2::Deny,Audit\nValidatingAdmissionPolicyBinding:bex-api-tenant-namespace-objects:-2::Deny,Audit\nValidatingAdmissionPolicyBinding:bex-api-tenant-namespaces:-2::Deny,Audit'
[ "$namespace_admission_objects" = "$expected_namespace_admission_objects" ] \
  || { echo "FAIL: namespace admission policy/binding shape drifted" >&2; fail=1; }
namespace_rbac_waves="$(yq -N \
  'select((.kind == "ClusterRole" or .kind == "ClusterRoleBinding") and .metadata.name == "bex-api-namespaces") |
    [.kind, .metadata.annotations."argocd.argoproj.io/sync-wave"] | join(":")' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sort)"
expected_namespace_rbac_waves=$'ClusterRole:-1\nClusterRoleBinding:-1'
[ "$namespace_rbac_waves" = "$expected_namespace_rbac_waves" ] \
  || { echo "FAIL: NamespaceReconciler RBAC must sync only after its admission boundary" >&2; fail=1; }
for required_guard in \
  "request.userInfo.username == 'system:serviceaccount:bex-system:bex-api'" \
  "matches('^tea-[0-9a-v]{20}$')" \
  "variables.target.metadata.name == variables.workspace + '-sandbox'" \
  "metadata.?labels['pod-security.kubernetes.io/enforce'].orValue('') == 'baseline'" \
  "(variables.regime == 'sandbox' &&" \
  "metadata.?labels['pod-security.kubernetes.io/enforce'].orValue('') == 'privileged'))" \
  "request.resource.resource != 'networkpolicies'" \
  "variables.target.metadata.name == 'default-deny'" \
  "variables.target.metadata.name in ['allow-same-namespace', 'allow-dns-egress', 'allow-opensandbox-server-execd']" \
  "variables.target.metadata.name.matches('^agent-session-egress-[a-f0-9]{16}$')" \
  "annotations['bex.co/model-endpoint']" \
  "!has(rule.toCIDR) && !has(rule.toCIDRSet) && !has(rule.toEntities)" \
  "rule.toPorts[0].ports[0].port == '443'" \
  "(!has(rule.toPorts[0].listener) ||" \
  "rule.toPorts[0].listener.?envoyConfig.?name.orValue('') == 'sandbox-credential-broker' &&" \
  "!has(rule.toPorts[0].listener.priority)))" \
  "rule.toPorts[0].ports[0].port == '8082'" \
  "rule.toPorts[0].ports[0].port == '8084'" \
  "annotations['bex.co/egress-posture'].orValue('') == 'full'" \
  "annotations['bex.co/egress-posture'].orValue('') in ['', 'full']" \
  "filter(rule, has(rule.toFQDNs)).size() == (variables.full ? 0 : 1)" \
  "filter(rule, has(rule.toEndpoints)).size() == (variables.full ? 4 : 3)" \
  "(variables.full && rule.toPorts[0].ports[0].port == '8085')" \
  "rule.toPorts[0].ports[0].port == '8085').size() == (variables.full ? 1 : 0)" \
  "variables.build ? variables.model == ''" \
  "rule.toPorts[0].ports[0].port == '8084').size() == (variables.build ? 0 : 1)" \
  "variables.model in ['" \
  "request.resource.resource != 'rolebindings'" \
  "request.operation == 'DELETE'" \
  "variables.target.metadata.name == variables.target.roleRef.name" \
  "variables.target.roleRef.name == 'bex-tenant-operator'" \
  "variables.target.roleRef.name == 'bex-tenant-sandbox-server'" \
  "variables.target.roleRef.name in ['bex-tenant-sandbox-server', 'bex-tenant-sandbox-controller', 'bex-tenant-ssh-gateway', 'bex-operator-snapshot-pull', 'bex-tenant-sandbox-api']" \
  "variables.target.roleRef.name == 'bex-tenant-sandbox-api' &&" \
  "variables.target.subjects[0].name == 'opensandbox-controller-manager'"; do
  grep -qF "$required_guard" deploy/gitops/base/bex-api-namespace-admission.yaml \
    || { echo "FAIL: NamespaceReconciler admission guard lost: $required_guard" >&2; fail=1; }
done
# bex-api-session-egress admits a session's model endpoint, and refuses a
# direct FQDN/SNI rule, from one provider list (three copies); each must equal
# sessionegress's modelProviderDomains, or a profile whose host is missing fails
# every create with "sandbox create failed".
providers() { grep -oE "[\"'][a-z0-9.-]+[\"']" | tr -d "\"'" | sort | paste -sd, -; }
go_providers="$(grep -E '^[[:space:]]*modelProviderDomains = \[\]string\{' lego/backend/internal/sessionegress/policy.go | providers)"
admitted_lists="$(grep -oE "\['api\.anthropic\.com'[^]]*\]" deploy/gitops/base/bex-api-namespace-admission.yaml || true)"
[ -n "$go_providers" ] && [ "$(grep -c . <<<"$admitted_lists")" = 3 ] \
  || { echo "FAIL: expected modelProviderDomains in sessionegress/policy.go and 3 provider lists in bex-api-session-egress" >&2; fail=1; }
while IFS= read -r admitted; do
  [ "$(providers <<<"$admitted")" = "$go_providers" ] \
    || { echo "FAIL: bex-api-session-egress provider list $admitted != sessionegress modelProviderDomains [$go_providers]" >&2; fail=1; }
done <<<"$admitted_lists"
sandbox_pod_admission_render="$(kubectl kustomize deploy/gitops/base | yq \
  'select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    .metadata.name == "bex-sandbox-pods")')"
sandbox_pod_admission_objects="$(yq -N \
  '[.kind, .metadata.name,
    (.metadata.annotations."argocd.argoproj.io/sync-wave" // ""),
    (.spec.failurePolicy // ""),
    ((.spec.validationActions // []) | join(","))] | join(":")' \
  - <<<"$sandbox_pod_admission_render" | sort)"
expected_sandbox_pod_admission_objects=$'ValidatingAdmissionPolicy:bex-sandbox-pods:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-sandbox-pods:-2::Deny,Audit'
[ "$sandbox_pod_admission_objects" = "$expected_sandbox_pod_admission_objects" ] \
  || { echo "FAIL: sandbox Pod admission policy/binding shape drifted" >&2; fail=1; }
sandbox_pod_admission_rule="$(yq -N \
  'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-pods") |
    [.spec.matchConstraints.resourceRules[0].resources[0],
     (.spec.matchConstraints.resourceRules[0].operations | sort | join(",")),
     .spec.matchConstraints.namespaceSelector.matchLabels."app.bex.co/regime"] | join(":")' \
  - <<<"$sandbox_pod_admission_render" | tr -d '\n')"
[ "$sandbox_pod_admission_rule" = "pods:CREATE,UPDATE:sandbox" ] \
  || { echo "FAIL: sandbox Pod admission match is '$sandbox_pod_admission_rule'" >&2; fail=1; }
# w9/m1116: bex-sandbox-pods is a sandbox namespace's Pod Security floor, so it
# also checks the containers an ephemeral-containers update adds.
sandbox_pod_admission_resources="$(yq -N \
  'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-pods") |
    .spec.matchConstraints.resourceRules[0].resources | join(",")' \
  - <<<"$sandbox_pod_admission_render" | tr -d '\n')"
[ "$sandbox_pod_admission_resources" = "pods,pods/ephemeralcontainers" ] \
  || { echo "FAIL: sandbox Pod admission must match pods and pods/ephemeralcontainers (got '$sandbox_pod_admission_resources')" >&2; fail=1; }
for required_guard in \
  "object.metadata.?labels['app.bex.co/regime'].orValue('') == 'sandbox'" \
  "object.spec.runtimeClassName in ['gvisor', variables.dockerRuntimeClass]" \
  "(variables.docker && c.name == 'sandbox' && cap in variables.dockerCapabilities)" \
  "variables.securityContexts.all(s," \
  "v.projected.?sources.orValue([]).all(s, has(s.configMap) || has(s.downwardAPI))" \
  "object.spec.?serviceAccountName.orValue('') in ['', 'default']" \
  "c.?envFrom.orValue([]).all(e, !has(e.secretRef))" \
  "c.?env.orValue([]).all(e, !e.?valueFrom.?secretKeyRef.hasValue())" \
  "!object.spec.?hostNetwork.orValue(false)" \
  "object.spec.?securityContext.?sysctls.orValue([]).all(s, s.name in variables.safeSysctls)" \
  "c.?ports.orValue([]).all(p, p.?hostPort.orValue(0) == 0)" \
  "object.spec.automountServiceAccountToken == false" \
  "object.spec.nodeSelector['bex.co/pool'] == 'sandbox'" \
  "request.operation != 'CREATE' || !has(object.spec.nodeName)" \
  "object.metadata.?labels['bex.co/sandbox-group'].orValue('').matches('^sbg-[0-9a-v]{20}\$')" \
  "object.metadata.?labels['bex.co/agent-session'].orValue('') == ''" \
  "object.metadata.?labels['bex.co/sandbox-group'].orValue('') == oldObject.metadata.?labels['bex.co/sandbox-group'].orValue('')" \
  "object.metadata.?labels['bex.co/sandbox-https'].orValue('') in ['', 'direct', 'brokered']" \
  "object.metadata.?labels['bex.co/sandbox-https'].orValue('') == oldObject.metadata.?labels['bex.co/sandbox-https'].orValue('')" \
  "object.metadata.?labels['bex.co/sandbox-id'].orValue('') == oldObject.metadata.?labels['bex.co/sandbox-id'].orValue('')" \
  "object.metadata.?labels['bex.co/workspace'].orValue('') == oldObject.metadata.?labels['bex.co/workspace'].orValue('')" \
  "object.metadata.?labels['bex.co/agent-session'].orValue('') == oldObject.metadata.?labels['bex.co/agent-session'].orValue('')" \
  "object.metadata.?labels['bex.co/agent-repository'].orValue('') == oldObject.metadata.?labels['bex.co/agent-repository'].orValue('')" \
  "object.metadata.?labels['bex.co/agent-branch'].orValue('') == oldObject.metadata.?labels['bex.co/agent-branch'].orValue('')" \
  "object.metadata.?labels['bex.co/agent-dispatch-turn'].orValue('') == oldObject.metadata.?labels['bex.co/agent-dispatch-turn'].orValue('')" \
  "object.metadata.?labels['bex.co/egress'].orValue('') == oldObject.metadata.?labels['bex.co/egress'].orValue('')" \
  "object.metadata.?labels['bex.co/execd'].orValue('') == oldObject.metadata.?labels['bex.co/execd'].orValue('')" \
  "object.metadata.?labels['bex.co/workspace'].orValue('') in ['', namespaceObject.metadata.?labels['app.bex.co/workspace'].orValue('')]" \
  "object.metadata.?labels['bex.co/sandbox-id'].orValue('').matches('^(sbx-[0-9a-v]{20})?\$')" \
  "object.metadata.?labels['bex.co/egress'].orValue('') in ['', 'allow-all', 'allow-list', 'deny-all']" \
  "object.metadata.?labels['bex.co/execd'].orValue('') in ['', 'none']" \
  "(!object.metadata.?labels['bex.co/agent-session'].hasValue() ||" \
  "(!object.metadata.?labels['bex.co/sandbox-id'].hasValue() && !object.metadata.?labels['bex.co/egress'].hasValue())" \
  "(has(v.persistentVolumeClaim) && v.persistentVolumeClaim.claimName == 'shared-filesystems'))" \
  "m.?subPath.orValue('').matches('^sfs-[0-9a-v]{20}\$')"; do
  grep -qF "$required_guard" deploy/gitops/base/sandbox-pod-admission.yaml \
    || { echo "FAIL: sandbox Pod admission guard lost: $required_guard" >&2; fail=1; }
done
if grep -qF "oldObject.metadata.?labels['bex.co/sandbox-group'].orValue('') == ''" deploy/gitops/base/sandbox-pod-admission.yaml; then
  echo "FAIL: sandbox-pod-admission allows adding bex.co/sandbox-group on UPDATE (ADR123 F4)" >&2
  fail=1
fi
