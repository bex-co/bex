# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w6/m888 (ADR104 § Shared filesystems): bex-sandbox-claims decides what the
# shared-filesystems claim a sandbox Pod may mount can be. A sandbox namespace
# holds only shared-filesystems on bex-sfs (ReadWriteMany, no volume, data
# source or selector at creation), only the PV controller binds it, and
# bex-sfs serves no other namespace. Its envtest is
# lego/operator/internal/controller/sandbox_claim_admission_test.go.
echo "==> sandbox claim admission (bex-sandbox-claims) and the shared-filesystems store"
sandbox_claim_admission_render="$(kubectl kustomize deploy/gitops/base | yq \
  'select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    .metadata.name == "bex-sandbox-claims")')"
sandbox_claim_admission_objects="$(yq -N \
  '[.kind, .metadata.name,
    (.metadata.annotations."argocd.argoproj.io/sync-wave" // ""),
    (.spec.failurePolicy // ""),
    ((.spec.validationActions // []) | join(","))] | join(":")' \
  - <<<"$sandbox_claim_admission_render" | sort)"
expected_sandbox_claim_admission_objects=$'ValidatingAdmissionPolicy:bex-sandbox-claims:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-sandbox-claims:-2::Deny,Audit'
[ "$sandbox_claim_admission_objects" = "$expected_sandbox_claim_admission_objects" ] \
  || { echo "FAIL: sandbox claim admission policy/binding shape drifted" >&2; fail=1; }
# Every namespace, not a namespaceSelector: bex-sfs must be refused outside
# sandbox namespaces too.
sandbox_claim_admission_rule="$(yq -N \
  'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-claims") |
    [.spec.matchConstraints.resourceRules[0].resources[0],
     (.spec.matchConstraints.resourceRules[0].operations | sort | join(",")),
     ((.spec.matchConstraints.namespaceSelector // {}) | length)] | join(":")' \
  - <<<"$sandbox_claim_admission_render" | tr -d '\n')"
[ "$sandbox_claim_admission_rule" = "persistentvolumeclaims:CREATE,UPDATE:0" ] \
  || { echo "FAIL: sandbox claim admission match is '$sandbox_claim_admission_rule'" >&2; fail=1; }
for required_guard in \
  "namespaceObject.metadata.?labels['app.bex.co/regime'].orValue('') == 'sandbox'" \
  "object.metadata.?annotations['volume.beta.kubernetes.io/storage-class'].orValue(object.spec.?storageClassName.orValue('')) == 'bex-sfs'" \
  "oldObject.metadata.?annotations['volume.beta.kubernetes.io/storage-class'].orValue(oldObject.spec.?storageClassName.orValue('')) == 'bex-sfs'" \
  "request.operation == 'UPDATE' && !variables.sfsClass && !variables.oldSfsClass" \
  "variables.sandbox || !variables.sfsClass" \
  "object.metadata.name == 'shared-filesystems' && variables.sfsClass" \
  "object.spec.accessModes == ['ReadWriteMany']" \
  "!has(object.spec.dataSource) && !has(object.spec.dataSourceRef) && !has(object.spec.selector)" \
  "request.operation == 'CREATE' ? object.spec.?volumeName.orValue('') == ''" \
  "object.spec.?volumeName.orValue('') == variables.oldVolumeName" \
  "request.userInfo.username == 'system:serviceaccount:kube-system:persistent-volume-binder'"; do
  grep -qF "$required_guard" deploy/gitops/base/sandbox-claim-admission.yaml \
    || { echo "FAIL: sandbox claim admission guard lost: $required_guard" >&2; fail=1; }
done
# The bex-sfs class provisions a claim as its own namespace's directory and
# never deletes or chmods one; only sandbox nodes run the node plugin.
sfs_render="$(kubectl kustomize deploy/gitops/base)"
sfs_class="$(yq -N 'select(.kind == "StorageClass" and .metadata.name == "bex-sfs") |
  [.provisioner, .parameters.server, .parameters.share, .parameters.subDir, .parameters.onDelete,
   .parameters.mountPermissions, ((.parameters | keys) | length), .reclaimPolicy, .volumeBindingMode,
   (.mountOptions | join(","))] | join("|")' - <<<"$sfs_render" | tr -d '\n')"
[ "$sfs_class" = 'nfs.csi.k8s.io|sfs-store.bex-sfs.svc.cluster.local|/|${pvc.metadata.namespace}|retain|0|5|Delete|Immediate|nfsvers=4.2,hard' ] \
  || { echo "FAIL: the bex-sfs StorageClass is '$sfs_class'" >&2; fail=1; }
sfs_csi="$(yq -N '
  (select(.kind == "Deployment" and .metadata.name == "bex-sfs-csi-controller") |
    [.spec.template.spec.hostNetwork, .spec.template.spec.nodeSelector."bex.co/pool",
     (.spec.template.spec.containers[] | select(.name == "csi-provisioner") | .args | contains(["--extra-create-metadata=true"]))] | join(",")),
  (select(.kind == "DaemonSet" and .metadata.name == "bex-sfs-csi-node") |
    [.spec.template.spec.hostNetwork, .spec.template.spec.nodeSelector."bex.co/pool"] | join(",")),
  (select(.kind == "CSIDriver" and .metadata.name == "nfs.csi.k8s.io") | [.spec.attachRequired, .spec.fsGroupPolicy] | join(","))
' - <<<"$sfs_render" | sed '/^$/d' | tr '\n' '|')"
[ "$sfs_csi" = 'true,platform,true|true,sandbox|false,None|' ] \
  || { echo "FAIL: the shared-filesystems CSI driver is '$sfs_csi' (want hostNetwork controller on platform with --extra-create-metadata, hostNetwork node plugin on sandbox only, no attach, no fsGroup changes)" >&2; fail=1; }
# The store's volume: LUKS like the disk classes, XFS with project quotas,
# kept if its claim goes. Its passphrase Secret is the claim's name plus
# -luks: volumeClaimTemplate "data" of StatefulSet sfs-store, replica 0.
sfs_store_class="$(yq -N 'select(.kind == "StorageClass" and .metadata.name == "bex-sfs-store") |
  [.provisioner, .parameters."csi.storage.k8s.io/fstype", (.mountOptions | join(",")), .reclaimPolicy,
   .allowVolumeExpansion, .volumeBindingMode,
   .parameters."csi.storage.k8s.io/node-publish-secret-name", .parameters."csi.storage.k8s.io/node-publish-secret-namespace"] | join("|")' \
  - <<<"$sfs_render" | tr -d '\n')"
[ "$sfs_store_class" = 'csi.hetzner.cloud|xfs|prjquota|Retain|true|WaitForFirstConsumer|${pvc.name}-luks|${pvc.namespace}' ] \
  || { echo "FAIL: the bex-sfs-store StorageClass is '$sfs_store_class'" >&2; fail=1; }
sfs_store_render="$(kubectl kustomize lego/operator/config/sfs-store)"
sfs_store_claim="$(yq -N 'select(.kind == "StatefulSet" and .metadata.name == "sfs-store") |
  .metadata.namespace + "/" + .spec.volumeClaimTemplates[0].metadata.name + "-" + .metadata.name + "-0-luks:" +
  .spec.volumeClaimTemplates[0].spec.storageClassName' - <<<"$sfs_store_render" | tr -d '\n')"
sfs_store_secret="$(sed -n 's/^namespace="${BEX_SFS_NAMESPACE:-\(.*\)}"$/\1/p' scripts/ops/sfs-store-secret.sh)/$(sed -n 's/^secret_name="\(.*\)"$/\1/p' scripts/ops/sfs-store-secret.sh)"
[ "$sfs_store_claim" = "$sfs_store_secret:bex-sfs-store" ] \
  || { echo "FAIL: the store's claim needs Secret '$sfs_store_claim' on bex-sfs-store, but scripts/ops/sfs-store-secret.sh mints '$sfs_store_secret'" >&2; fail=1; }
grep -qx 'volume_key_field="encryption-passphrase"' scripts/ops/lib/volume-key.sh \
  || { echo "FAIL: scripts/ops/lib/volume-key.sh must mint hcloud-csi's key encryption-passphrase" >&2; fail=1; }
# NFS only from the nodes; the agent only from bex-api and Prometheus.
sfs_store_ingress="$(yq -N '
  (select(.kind == "CiliumNetworkPolicy" and .metadata.name == "sfs-store-nfs-ingress") |
    .spec.ingress[] | [(.fromEntities | sort | join(",")), (.toPorts[].ports[] | .port + "/" + .protocol)] | join(":")),
  (select(.kind == "NetworkPolicy" and .metadata.name == "sfs-store-ingress") |
    .spec.ingress[] | [(.from[0].namespaceSelector.matchLabels."kubernetes.io/metadata.name"),
      (.from[0].podSelector.matchLabels."app.kubernetes.io/name" // "*"), (.ports[] | .port)] | join(":"))
' - <<<"$sfs_store_render" | sed '/^$/d' | tr '\n' '|')"
[ "$sfs_store_ingress" = 'host,remote-node:2049/TCP|bex-system:bex-api:8080|monitoring:*:9100|' ] \
  || { echo "FAIL: the store's ingress is '$sfs_store_ingress'" >&2; fail=1; }
controller_egress_selector="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-controller-egress") |
    [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
     .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
     .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
     .spec.egress[0].toEntities[0],
     (.spec.egress[0].toPorts[0].ports | map(.port) | sort | join(","))] | join(":")' \
  "$EGRESS" | tr -d '\n')"
[ "$controller_egress_selector" = "opensandbox-system:opensandbox-controller-manager:opensandbox:kube-apiserver:443,6443" ] \
  || { echo "FAIL: OpenSandbox controller egress is '$controller_egress_selector'" >&2; fail=1; }
server_policy_identities="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and
    (.metadata.name == "opensandbox-server-ingress" or .metadata.name == "opensandbox-server-egress")) |
    [.metadata.name,
     .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount"] | join(":")' \
  "$EGRESS" | sed '/^$/d' | sort)"
expected_server_policy_identities=$'opensandbox-server-egress:opensandbox-server\nopensandbox-server-ingress:opensandbox-server'
[ "$server_policy_identities" = "$expected_server_policy_identities" ] \
  || { echo "FAIL: lifecycle-server Cilium policy identities drifted: '$server_policy_identities'" >&2; fail=1; }
server_callback_identity="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
    .spec.egress[] | select(.toEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace" == "bex-system") |
    .toEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount"' \
  "$EGRESS" | tr -d '\n')"
[ "$server_callback_identity" = "bex-api" ] \
  || { echo "FAIL: lifecycle-server callback lost bex-api ServiceAccount identity" >&2; fail=1; }
server_dns_names="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
    .spec.egress[].toPorts[]?.rules.dns[]?.matchName' \
  "$EGRESS" | sed '/^$/d' | sort | paste -sd, -)"
expected_server_dns_names='bex-api.bex-system.svc.cluster.local,bex-api.bex-system.svc.opensandbox-system.svc.cluster.local,bex-api.bex-system.svc.svc.cluster.local'
[ "$server_dns_names" = "$expected_server_dns_names" ] \
  || { echo "FAIL: lifecycle-server DNS allowlist drifted: '$server_dns_names'" >&2; fail=1; }
controller_dns_rules="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-controller-egress") |
    .spec.egress[].toPorts[]? | select(has("rules")) | .rules.dns[]?.matchName' \
  "$EGRESS" | sed '/^$/d' | wc -l | tr -d ' ')"
[ "$controller_dns_rules" = "0" ] \
  || { echo "FAIL: OpenSandbox controller regained a raw DNS egress rule" >&2; fail=1; }
controller_pod_identity="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
    [.metadata.namespace, .spec.template.spec.serviceAccountName,
     .spec.template.metadata.labels."app.kubernetes.io/name"] | join(":")' \
  - <<<"$opensandbox_controller_render" | tr -d '\n')"
[ "$controller_pod_identity" = "opensandbox-system:opensandbox-controller-manager:opensandbox" ] \
  || { echo "FAIL: rendered OpenSandbox controller identity drifted: '$controller_pod_identity'" >&2; fail=1; }
if kubectl kustomize deploy/gitops/overlays/local | yq -e \
  'select(.kind == "Application" and .metadata.name == "opensandbox-server")' - >/dev/null 2>&1; then
  echo "FAIL: local overlay must omit the gVisor/Cilium-only OpenSandbox server" >&2
  fail=1
fi
for required in \
  'build-args: OPENSANDBOX_SERVER_VERSION=0.2.2' \
  '${{ env.OPENSANDBOX_IMAGE }}@${{ steps.build_opensandbox.outputs.digest }}' \
  '${{ env.OPENSANDBOX_CONTROLLER_IMAGE }}@${{ steps.build_opensandbox_controller.outputs.digest }}' \
  'file: lego/agent-image/Dockerfile' \
  '${{ env.AGENT_SANDBOX_IMAGE }}@${{ steps.build_agent_sandbox.outputs.digest }}' \
  'AGENT_DIGEST: ${{ needs.build.outputs.agent_sandbox_digest }}' \
  'grep -qF "agent-image=${AGENT_SANDBOX_IMAGE}@${AGENT_DIGEST}"' \
  'group: bex-production-deploy' \
  'bash scripts/ops/deploy-superseded.sh "$GITHUB_SHA"' \
  'refusing stale digest write-back' \
  '[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]' \
  'grep -qF "digest: ${OPENSANDBOX_DIGEST}"' \
  'grep -qF "tag: ${OPENSANDBOX_CONTROLLER_TAG}@${CONTROLLER_DIGEST}"' \
  'deploy/opensandbox/kustomization.yaml' \
  'bash scripts/ops/push-main.sh' \
  'bash scripts/ops/opensandbox-server-secret.sh' \
  'wait for OpenSandbox control plane' \
  'BEX_EXPECTED_OPENSANDBOX_IMAGE' \
  'OPENSANDBOX_CONTROLLER_TAG: v0.2.0-bex-snapjobns-terminalpod' \
  'BEX_EXPECTED_OPENSANDBOX_CONTROLLER_IMAGE: ${{ env.OPENSANDBOX_CONTROLLER_IMAGE }}:${{ env.OPENSANDBOX_CONTROLLER_TAG }}@${{ needs.build.outputs.opensandbox_controller_digest }}' \
  'rollout restart' \
  'for deployment in opensandbox-controller-manager opensandbox-server' \
  '.status.availableReplicas'; do
  grep -qF "$required" .github/workflows/deploy.yml \
    || { echo "FAIL: deploy workflow lost OpenSandbox supply-chain/secret step: $required" >&2; fail=1; }
done
controller_digest_pattern='r"(?m)^(\s+tag: [^@\s]+@sha256:)[0-9a-f]{64}$"'
for path in .github/workflows/deploy.yml scripts/ops/deploy-superseded.sh; do
  grep -qF "$controller_digest_pattern" "$path" \
    || { echo "FAIL: $path hard-codes or omits the generated controller digest matcher" >&2; fail=1; }
  # w6/m470: both generated-field checks know bex.yaml's two SNI proxy pins.
  for proxy in kv-sni-proxy pg-sni-proxy; do
    grep -qF "r\"(?m)^(\\s+- ${proxy}=[^@\\n]+@sha256:)[0-9a-f]{64}\$\"" "$path" \
      || { echo "FAIL: $path omits the generated ${proxy} digest matcher (w6/m470)" >&2; fail=1; }
  done
done
if grep -qF 'git reset --soft HEAD~1' .github/workflows/deploy.yml; then
  echo "FAIL: deploy workflow restored the broken digest write-back retry" >&2
  fail=1
fi
bash -n scripts/ops/opensandbox-server-secret.sh \
  || { echo "FAIL: opensandbox-server-secret.sh is not valid shell" >&2; fail=1; }
grep -qF '"path":"/data/api_key"' scripts/ops/opensandbox-server-secret.sh \
  || { echo "FAIL: OpenSandbox Secret convergence no longer removes the legacy shared api_key" >&2; fail=1; }
# w8/248: the lifecycle server is one Recreate replica, so a restart is a window
# with no sandbox API. A deploy made three: the Secret mirror, Argo's digest
# roll and the wait step. The two scripted ones now happen only when needed.
grep -qF 'bex.co/lookup-token-secret-version' scripts/ops/opensandbox-server-secret.sh \
  || { echo "FAIL: the OpenSandbox Secret mirror no longer stamps the Secret version on the server's pod template" >&2; fail=1; }
if grep -q 'rollout restart' scripts/ops/opensandbox-server-secret.sh; then
  echo "FAIL: the OpenSandbox Secret mirror restarts the lifecycle server on every deploy again (w8/248)" >&2
  fail=1
fi
grep -qF 'opensandbox_converged "$deployment" 180 && continue' .github/workflows/deploy.yml \
  || { echo "FAIL: deploy workflow restarts the OpenSandbox control plane without first checking that it converged (w8/248)" >&2; fail=1; }
# The lifecycle server's Secret holds the tenant-lookup bearer, which only a
# bex-api of this release accepts. So before "roll bex onto the freshly-pushed
# image" the deploy may only create a missing Secret (--if-absent, a fresh
# cluster), and the call that rewrites it comes after that step.
opensandbox_mirror_order="$(awk '
  /^      - name: roll bex onto the freshly-pushed image$/ { rolled = 1 }
  /bash scripts\/ops\/opensandbox-server-secret\.sh/ {
    if ($0 ~ /--if-absent/) { if (!rolled) early = 1 }
    else if (rolled) late = 1
    else print "the Secret is rewritten before bex-api rolls"
  }
  END {
    if (!rolled) print "no step named \"roll bex onto the freshly-pushed image\""
    if (!early) print "no --if-absent call creates the Secret before bex-api rolls"
    if (!late) print "no call rewrites the Secret after bex-api rolls"
  }' .github/workflows/deploy.yml)"
[ -z "$opensandbox_mirror_order" ] || {
  echo "FAIL: deploy workflow writes the OpenSandbox lookup credential out of order: ${opensandbox_mirror_order//$'\n'/; }" >&2
  fail=1
}
bash -n scripts/ops/verify-sandbox-isolation.sh \
  || { echo "FAIL: verify-sandbox-isolation.sh is not valid shell" >&2; fail=1; }
for required_probe in \
  'api.github.com' \
  '169.254.169.254' \
  'learned approved public IP with approved SNI' \
  'private Kubernetes API target with approved SNI' \
  'sandbox to Kubernetes API' \
  'same-workspace peer 44772' \
  'cross-workspace peer 44772' \
  'nothing listens on 44772 of a Pod that runs no execd' \
  'lifecycle-server namespace + ServiceAccount + workload identity to a sandbox'"'"'s 44772' \
  'digest-pinned execd or unexpectedly gained an egress sidecar' \
  'bex-api label spoof on the default ServiceAccount' \
  'bex-api namespace + ServiceAccount + workload identity' \
  'sandbox-ports edge identity to a sandbox'"'"'s user port' \
  'sandbox-ports edge identity to execd' \
  'sandbox-ports edge identity to the user'"'"'s server on 44772 of a Pod that runs no execd' \
  'sandbox-ports edge identity to 44772 of a Pod that may run execd' \
  'sandbox-ports label spoof on the default ServiceAccount to a sandbox'"'"'s user port' \
  'a same-workspace App to a sandbox'"'"'s user port' \
  'Traefik'"'"'s namespace and ServiceAccount to a sandbox'"'"'s user port' \
  'lifecycle-server DNS exfiltration' \
  'controller DNS exfiltration' \
  'NamespaceReconciler admission boundary' \
  'sandbox Pod Security change' \
  'del(.metadata.labels["pod-security.kubernetes.io/enforce"])' \
  '.metadata.labels["pod-security.kubernetes.io/audit"] = "privileged"' \
  'arbitrary sandbox NetworkPolicy' \
  'sandbox Pod admission allowed non-sandbox node placement' \
  'sandbox Pod admission allowed automatic ServiceAccount-token mounting' \
  'sandbox Pod admission allowed omission of the sandbox regime identity' \
  'the sandbox Pod floor allowed a hostPath mount' \
  'admission boundary allowed relabeling kube-system' \
  'needs at least one rule' \
  'preflight_cluster' \
  'BEX_PREFLIGHT_ONLY' \
  'pods --subresource=exec' \
  'preflight-only mode made no fixture or API mutation' \
  'hardening resource' \
  'enable-l7-proxy' \
  'unique DNS-exfiltration query' \
  'setup-phase package registry' \
  'agent-phase package registry' \
  'agent-phase tenant allowlisted destination' \
  'agent-phase non-allowlisted destination' \
  'agent-phase same-workspace cross-sandbox isolation' \
  'session egress admission allowed a public CIDR escape hatch' \
  'sandbox egress admission allowed a public CIDR escape hatch' \
  'allow-all reaches a public non-HTTPS port' \
  'deny-all public HTTPS by IP' \
  'allow-list non-HTTPS port to the approved address' \
  'approved FQDN through the libc resolver' \
  'approved FQDN fetched by name over HTTPS' \
  'bex-api-session-egress' \
  'Hubble drops do not contain the unique denied DNS-exfiltration query' \
  'unix:///var/run/cilium/hubble.sock' \
  'collect_hubble_drops'; do
  grep -qF "$required_probe" scripts/ops/verify-sandbox-isolation.sh \
    || { echo "FAIL: sandbox isolation verifier lost probe: $required_probe" >&2; fail=1; }
done
for required_agent_probe in \
  'BEX_VERIFY_AGENT_DRIVER' \
  'POST "/v1/agent-sessions?ownerId=$BEX_WORKSPACE_A"' \
  'batchsandbox_by_label "$namespace" "bex.co/agent-session=$session"' \
  'peer sandbox to agent driver' \
  'gateway label spoof on the default ServiceAccount to agent driver' \
  'gateway workload identity to agent driver health endpoint' \
  'gateway workload identity to agent driver UI-message SSE endpoint' \
  'gateway workload identity cannot access a raw ACP launch route' \
  'agent driver refuses a standalone real-key launch' \
  'agent driver exposes no raw ACP launcher'; do
  grep -qF "$required_agent_probe" scripts/ops/verify-sandbox-isolation.sh \
    || { echo "FAIL: sandbox isolation verifier lost m37 probe: $required_agent_probe" >&2; fail=1; }
done

grep -qF 'hubble observe' scripts/ops/lib/verify-drop-record.sh \
  || { echo "FAIL: sandbox isolation verifier's drop record no longer comes from Hubble" >&2; fail=1; }

# The retention probe (ADR047 D12, w22/m413) rides the agent leg and is opt-in.
for required_retention_probe in \
  'BEX_VERIFY_AGENT_RETENTION' \
  'verify_agent_retention "$fixture_dir/owner-a.curl" "$agent_session_id"' \
  'verify_agent_retention_released "$namespace_a"'; do
  grep -qF "$required_retention_probe" scripts/ops/verify-sandbox-isolation.sh \
    || { echo "FAIL: sandbox isolation verifier lost the retention probe: $required_retention_probe" >&2; fail=1; }
done
for required_retention_check in \
  '/v1/agent-sessions/$session/interrupt' \
  'the stopped turn'"'"'s disk was not kept' \
  'did not start from the retained image' \
  'the canceled session left images in the registry'; do
  grep -qF "$required_retention_check" scripts/ops/lib/verify-agent-retention.sh \
    || { echo "FAIL: the retention probe lost a check: $required_retention_check" >&2; fail=1; }
done
grep -qF 'BEX_VERIFY_AGENT_RETENTION="${BEX_VERIFY_AGENT_RETENTION:-0}"' scripts/ops/verify-sandbox-isolation-live.sh \
  || { echo "FAIL: the live wrapper does not pass BEX_VERIFY_AGENT_RETENTION on" >&2; fail=1; }
grep -qF "BEX_VERIFY_AGENT_RETENTION: \${{ inputs.verify_agent_retention && '1' || '0' }}" .github/workflows/isolation-matrix.yml \
  || { echo "FAIL: isolation-matrix.yml lost the verify_agent_retention input" >&2; fail=1; }
