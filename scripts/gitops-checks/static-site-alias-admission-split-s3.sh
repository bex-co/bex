# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Static-site trust boundaries (w7/m54): Traefik must keep ExternalName support
# for two platform features, so API-server admission — not convention — pins
# every tenant alias to one of those exact operator-owned shapes. The object
# store credentials are deliberately two different names and provider policies.
echo "==> static-site alias admission and split S3 credential contracts"
BASE_RENDER="$(kubectl kustomize deploy/gitops/base)"
# The operator's cluster-wide controller verbs are safe only while admission
# confines its exact ServiceAccount to tenant/build namespace classes and a
# no-token/no-host/no-privileged Pod grammar.
operator_workload_admission_objects="$(yq -N '
  select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    (.metadata.name == "bex-operator-workloads" or
     .metadata.name == "bex-operator-service-namespaces" or
     .metadata.name == "bex-operator-object-namespaces" or
     .metadata.name == "bex-operator-daemonsets" or
     .metadata.name == "bex-operator-daytoday-workloads" or
     .metadata.name == "bex-build-job-shape")) |
  [.kind, .metadata.name,
   .metadata.annotations."argocd.argoproj.io/sync-wave",
   (.spec.failurePolicy // ""),
   ((.spec.validationActions // []) | sort | join(","))] | join(":")' \
  - <<<"$BASE_RENDER" | sed '/^[[:space:]]*$/d' | sort)"
expected_operator_workload_admission_objects=$'ValidatingAdmissionPolicy:bex-build-job-shape:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-daemonsets:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-daytoday-workloads:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-object-namespaces:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-service-namespaces:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-workloads:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-build-job-shape:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-daemonsets:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-daytoday-workloads:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-object-namespaces:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-service-namespaces:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-workloads:-2::Audit,Deny'
[ "$operator_workload_admission_objects" = "$expected_operator_workload_admission_objects" ] || {
  echo "FAIL: operator workload admission policy/binding shape drifted" >&2
  fail=1
}
for required_operator_workload_guard in \
  "system:serviceaccount:bex-system:bex-controller-manager" \
  "system:serviceaccount:kube-system:bex-operator" \
  "kubernetes.io/metadata.name: bex-build" \
  "app.bex.co/regime'].orValue('') == 'hosting'" \
  "automountServiceAccountToken == false" \
  "request.operation == 'DELETE' ? oldObject : object" \
  'resources: ["persistentvolumeclaims"]' \
  'resources: ["images", "builds"]' \
  "!has(v.hostPath)" \
  "!c.?securityContext.?privileged.orValue(false)" \
  "bex-kubeconfig" \
  "bex-ca" \
  "variables.target.metadata.name.startsWith('dskbak-')" \
  "variables.target.metadata.name.startsWith('pub-')" \
  "variables.containerPolicy in variables.containerPolicyCaps" \
  "cap in variables.containerPolicyCaps[variables.containerPolicy]" \
  "o.uid == variables.podMetadata.?labels['app.bex.co/app-uid'].orValue('')" \
  "o.apiVersion == 'app.bex.co/v1alpha1' && o.kind == 'App'" \
  "variables.pod.containers.size() == 1" \
  "(request.resource.resource == 'deployments' && variables.pod.containers.size() == 2 &&" \
  "variables.pod.containers[1].name == 'edge-cache' &&" \
  "!variables.pod.?shareProcessNamespace.orValue(false)))" \
  "(c.name in ['app', 'predeploy'] ?" \
  "(variables.imageCompatibilityWorkload && c.name in ['app', 'predeploy'] &&" \
  "c.?securityContext.?capabilities.?drop.orValue([]) == ['ALL']" \
  "['CHOWN', 'DAC_OVERRIDE', 'SETUID', 'SETGID']" \
  "['CHOWN', 'DAC_OVERRIDE', 'FOWNER', 'SETGID', 'SETUID', 'SYS_CHROOT']" \
  "['DAC_OVERRIDE', 'CHOWN', 'FOWNER']" \
  "variables.pod.priorityClassName == 'bex-datastore'" \
  "variables.pod.priorityClassName == 'bex-background' &&" \
  "variables.podMetadata.?labels['app.bex.co/component'].orValue('') == 'static-images'" \
  "o.apiVersion == 'app.bex.co/v1alpha1' && o.kind in ['KeyValue', 'Database'] && o.?controller.orValue(false)" \
  "variables.target.metadata.name.startsWith('purge-db-')" \
  "variables.target.metadata.?labels['app.bex.co/database-uid'].orValue('') != ''" \
  "variables.target.metadata.name.startsWith('purge-kv-')" \
  "variables.target.metadata.?labels['app.bex.co/keyvalue-uid'].orValue('') != ''" \
  "t.?key.orValue('') != 'bex.co/serving-pool' ||" \
  "t.?value.orValue('') in variables.servingPools" \
  "(variables.appOwnedWorkload || variables.keyValueStatefulSet) &&" \
  "o.apiVersion == 'app.bex.co/v1alpha1' && o.kind == 'KeyValue' &&" \
  "o.name == variables.podMetadata.?labels['app.bex.co/keyvalue'].orValue('')" \
  "t.?key.orValue('') != 'bex.co/build-only' ||" \
  "variables.podMetadata.?labels['app.bex.co/component'].orValue('') == 'build'"; do
  grep -qF "$required_operator_workload_guard" deploy/gitops/base/operator-workload-admission.yaml || {
    echo "FAIL: operator workload admission lost '$required_operator_workload_guard'" >&2
    fail=1
  }
done
# w21/m409: three privilege paths the round-25 audit found are refused by every
# policy that can author them, so each clause must appear once per policy, not
# just somewhere in the file: a projected volume may not source a crown Secret
# (the workload and day-to-day policies; the build Job policy admits a
# projection of non-crown Secrets alone, the packed secret files a build reads,
# w32/027), every policy admits only the three tenant pools' tolerations, and a
# host port is refused in containers, init containers and ephemeral containers of
# all three. The workload and day-to-day policies know bex-build by its name,
# never by a label. The one capability a static site's publish adds is pinned the
# same way, in the two policies that judge its Job. So is what a restricted
# container says of itself, once for containers and once for init containers in
# each of the three: no escalation, ALL dropped (and once more in each
# siteReaders), and RuntimeDefault as its effective seccomp, which a container's
# own profile decides over the pod's.
for required_privilege_clause in \
  "2|has(s.secret) ? !(s.secret.name in variables.crownSecrets) : (has(s.configMap) || has(s.downwardAPI))" \
  "1|v.projected.?sources.orValue([]).all(s, has(s.secret) && !(s.secret.name in variables.crownSecrets))" \
  "3|t.?key.orValue('') in ['bex.co/serving-pool', 'bex.co/build-only', 'bex.co/overflow']" \
  "2|namespaceObject != null && namespaceObject.metadata.name == 'bex-build'" \
  "9|p.?hostPort.orValue(0) == 0" \
  "2|c.?securityContext.?capabilities.?add.orValue([]) == ['DAC_OVERRIDE']).map(c, c.name)" \
  "6|c.?securityContext.?allowPrivilegeEscalation.orValue(true) == false" \
  "8|c.?securityContext.?capabilities.?drop.orValue([]) == ['ALL'] &&" \
  "6|variables.pod.?securityContext.?seccompProfile.?type.orValue('')) == 'RuntimeDefault'"; do
  clause_count="${required_privilege_clause%%|*}"
  clause_text="${required_privilege_clause#*|}"
  clause_found="$(grep -Fc "$clause_text" deploy/gitops/base/operator-workload-admission.yaml || true)"
  if [ "$clause_found" -lt "$clause_count" ]; then
    echo "FAIL: operator workload admission has '$clause_text' on $clause_found lines, want $clause_count" >&2
    fail=1
  fi
done
# DELETE is namespace-confined above, but must not re-validate the old Pod
# against today's CREATE/UPDATE grammar: doing so could make a legacy workload
# impossible for the operator to clean up. Each of the fifteen shape
# validations (the seventh is the w2/m247 priority grammar, the eighth the
# w2/m250 pool grammar, the ninth the w21/m409 host-port rule, the tenth the
# w41/m9 rule that the only CSI volume is Managed OIDC's, read-only, the
# eleventh the w22/m1231 overflow toleration, the last four the PgBouncer
# EndpointSlice's ports and targets, the Pooler template, the Cluster's
# Pod-shaping fields and the kpack Image's placement) explicitly short-circuits
# on DELETE.
operator_delete_shape_bypasses="$(grep -Fc "request.operation == 'DELETE' ||" deploy/gitops/base/operator-workload-admission.yaml || true)"
if [ "$operator_delete_shape_bypasses" -ne 15 ]; then
  echo "FAIL: operator workload admission has $operator_delete_shape_bypasses DELETE shape bypasses, want 15" >&2
  fail=1
fi
# w21/m409: the activator, drain-guard and node-fence (w10/m779) identities hold
# cluster-wide patch rights that RBAC cannot narrow, so each is confined by its
# own policy; the envtests (cmd/activator/admission_test.go,
# internal/drainguard/admission_test.go, internal/nodefence/admission_test.go)
# prove what they deny, and this pins that the policies stay deployed and keep
# their clauses.
confined_write_objects="$(yq -N '
  select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    (.metadata.name == "bex-activator-writes" or .metadata.name == "bex-drain-guard-writes" or
     .metadata.name == "bex-node-fence-writes")) |
  [.kind, .metadata.name,
   .metadata.annotations."argocd.argoproj.io/sync-wave",
   (.spec.failurePolicy // ""),
   ((.spec.validationActions // []) | sort | join(","))] | join(":")' \
  - <<<"$BASE_RENDER" | sed '/^[[:space:]]*$/d' | sort)"
expected_confined_write_objects=$'ValidatingAdmissionPolicy:bex-activator-writes:-3:Fail:\nValidatingAdmissionPolicy:bex-drain-guard-writes:-3:Fail:\nValidatingAdmissionPolicy:bex-node-fence-writes:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-activator-writes:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-drain-guard-writes:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-node-fence-writes:-2::Audit,Deny'
[ "$confined_write_objects" = "$expected_confined_write_objects" ] || {
  echo "FAIL: activator/drain-guard/node-fence write admission policy/binding shape drifted" >&2
  fail=1
}
for required_activator_guard in \
  "request.userInfo.username == 'system:serviceaccount:bex-system:bex-activator'" \
  "object.spec == oldObject.spec" \
  "object.spec.selector.?matchLabels['app.bex.co/app'].orValue('') == object.metadata.name" \
  "object.spec.?replicas.orValue(1) == 1" \
  "oldObject.spec.?replicas.orValue(0) < 1" \
  "object.spec.template == oldObject.spec.template" \
  "T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\$')"; do
  grep -qF "$required_activator_guard" deploy/gitops/base/activator-admission.yaml || {
    echo "FAIL: activator admission lost '$required_activator_guard'" >&2
    fail=1
  }
done
for required_drain_guard_clause in \
  "request.userInfo.username == 'system:serviceaccount:bex-system:bex-drain-guard'" \
  "!('node-role.kubernetes.io/control-plane' in oldObject.metadata.?labels.orValue({}))" \
  "object.spec.selector.?matchLabels['app.bex.co/app'].orValue('') == object.metadata.name" \
  "object.spec.template.metadata.?finalizers.orValue([])" \
  "object.spec.template.metadata.?ownerReferences.orValue([])" \
  "object.spec.template.metadata.?generateName.orValue('')" \
  "object.spec.template.metadata.?name.orValue('')" \
  "object.spec.template.metadata.?namespace.orValue('')" \
  "t.effect == 'NoSchedule' && t.?value.orValue('') == '' &&" \
  "oldObject.spec.?taints.orValue([]).exists(o, o.key == 'node.cluster.x-k8s.io/outdated-revision')" \
  "variables.annotations.all(k, k == variables.movingFrom ||"; do
  grep -qF "$required_drain_guard_clause" deploy/gitops/base/drain-guard-admission.yaml || {
    echo "FAIL: drain-guard admission lost '$required_drain_guard_clause'" >&2
    fail=1
  }
done
# The fence may taint only a node the node lifecycle controller reports
# unreachable, and only with the taint and the mark together (w10/m779).
for required_node_fence_clause in \
  "request.userInfo.username == 'system:serviceaccount:bex-capi:bex-node-fence'" \
  "variables.taints.filter(t, t.key != variables.oos) == variables.oldTaints.filter(t, t.key != variables.oos)" \
  "request.operation == 'UPDATE' && request.?subResource.orValue('') == ''" \
  "(!variables.wasFenced && !variables.wasMarked && variables.fenced && variables.marked &&" \
  "variables.readyStatus == 'Unknown' &&" \
  "(variables.wasFenced && variables.wasMarked && !variables.fenced && !variables.marked &&" \
  "variables.oldLabels.all(k, k in variables.labels)"; do
  grep -qF "$required_node_fence_clause" deploy/gitops/base/node-fence-admission.yaml || {
    echo "FAIL: node-fence admission lost '$required_node_fence_clause'" >&2
    fail=1
  }
done
# w7/m57: the bex-tenant-api / bex-tenant-operator ClusterRoles grant cluster-wide
# `secrets` write — safe ONLY because they are bound per-tenant-namespace by
# RoleBinding (never a ClusterRoleBinding). A ClusterRoleBinding to either would
# make every workspace's Secrets readable/writable cluster-wide. Guard it the same
# way the sandbox mutation roles are guarded above.
if yq -e \
  'select(.kind == "ClusterRoleBinding" and
    (.roleRef.name == "bex-tenant-api" or .roleRef.name == "bex-tenant-operator"))' \
  - <<<"$BASE_RENDER" >/dev/null 2>&1; then
  echo "FAIL: a secret-bearing tenant role (bex-tenant-api/bex-tenant-operator) received a ClusterRoleBinding — bind it per-namespace only" >&2
  fail=1
fi
alias_admission_shape="$(yq -N '
  select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-operator-platform-aliases") |
  [.metadata.annotations."argocd.argoproj.io/sync-wave",
   .spec.failurePolicy,
   (.spec.matchConstraints.resourceRules[0].operations | sort | join(",")),
   (.spec.matchConstraints.resourceRules[0].resources | join(",")),
   (.spec.validations | length | tostring)] | join(":")' \
  - <<<"$BASE_RENDER" | tr -d '\n')"
[ "$alias_admission_shape" = "-3:Fail:CREATE,UPDATE:services:4" ] || {
  echo "FAIL: static-site alias admission shape is '$alias_admission_shape'" >&2
  fail=1
}
alias_binding_shape="$(yq -N '
  select(.kind == "ValidatingAdmissionPolicyBinding" and
         (.metadata.name == "bex-operator-platform-aliases" or
          .metadata.name == "bex-operator-platform-aliases-default")) |
  [.metadata.name,
   .metadata.annotations."argocd.argoproj.io/sync-wave",
   .spec.policyName,
   (.spec.validationActions | sort | join(",")),
   (.spec.matchResources.namespaceSelector.matchLabels."app.kubernetes.io/managed-by" // ""),
   (.spec.matchResources.namespaceSelector.matchLabels."app.kubernetes.io/part-of" // ""),
   (.spec.matchResources.namespaceSelector.matchLabels."app.bex.co/regime" // ""),
   ([.spec.matchResources.namespaceSelector.matchExpressions[]? |
      select(.key == "app.bex.co/workspace" and .operator == "Exists")] | length | tostring),
  (.spec.matchResources.namespaceSelector.matchLabels."kubernetes.io/metadata.name" // "")] |
  join(":")' - <<<"$BASE_RENDER" | sed '/^$/d' | sort)"
expected_alias_binding_shape=$'bex-operator-platform-aliases-default:-2:bex-operator-platform-aliases:Audit,Deny::::0:default\nbex-operator-platform-aliases:-2:bex-operator-platform-aliases:Audit,Deny:bex-controlplane:bex:hosting:1:'
[ "$alias_binding_shape" = "$expected_alias_binding_shape" ] || {
  echo "FAIL: static-site alias binding shape is '$alias_binding_shape'" >&2
  fail=1
}
for required_alias_invariant in \
  "system:serviceaccount:bex-system:bex-controller-manager" \
  "bex-static-server.bex-system.svc.cluster.local" \
  "bex-activator.bex-system.svc.cluster.local" \
  "app.bex.co/platform-alias" \
  "app.kubernetes.io/managed-by" \
  "ownerReferences"; do
  grep -qF "$required_alias_invariant" deploy/gitops/base/operator-alias-admission.yaml || {
    echo "FAIL: operator alias admission lost '$required_alias_invariant'" >&2
    fail=1
  }
done

traefik_external_names="$(yq -N '.providers.kubernetesIngress.allowExternalNameServices' \
  deploy/gitops/base/values/traefik.values.yaml | tr -d '\n')"
[ "$traefik_external_names" = "true" ] || {
  echo "FAIL: ExternalName support changed; static and maintenance aliases require it" >&2
  fail=1
}

tenant_alias_writes="$(yq -N '
  select((.kind == "ClusterRole" or .kind == "Role") and
    (.metadata.name == "bex-tenant-api" or .metadata.name == "bex-tenant-ssh-gateway" or
     .metadata.name == "bex-api-apps" or .metadata.name == "bex-ssh-apps")) |
  .rules[] | select(.resources[]? == "services" or .resources[]? == "ingresses") |
  .verbs[] | select(test("^(create|update|patch|delete|deletecollection)$"))' \
  - <<<"$BASE_RENDER" | tr '\n' ' ')"
[ -z "$tenant_alias_writes" ] || {
  echo "FAIL: a tenant-facing ClusterRole gained Service/Ingress mutation: $tenant_alias_writes" >&2
  fail=1
}

publish_secret="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "controller-manager") |
  .spec.template.spec.containers[].env[] |
  select(.name == "BEX_STATIC_PUBLISH_S3_SECRET") | .value' \
  lego/operator/config/manager/manager.yaml | tr -d '\n')"
[ "$publish_secret" = "bex-static-publish-s3" ] || {
  echo "FAIL: manager static publish Secret is '$publish_secret'" >&2
  fail=1
}
publish_compat_secret="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "controller-manager") |
  .spec.template.spec.containers[].env[] |
  select(.name == "BEX_STATIC_S3_SECRET") | .value' \
  lego/operator/config/manager/manager.yaml | tr -d '\n')"
[ "$publish_compat_secret" = "bex-static-publish-s3" ] || {
  echo "FAIL: manager rollout-compatible static publish Secret is '$publish_compat_secret'" >&2
  fail=1
}
read_secret="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "static-server") |
  .spec.template.spec.containers[].envFrom[] | select(has("secretRef")) | .secretRef |
  [.name, ((.optional // false) | tostring)] | join(":")' \
  lego/operator/config/staticserver/deployment.yaml | tr -d '\n')"
[ "$read_secret" = "bex-static-read-s3:false" ] || {
  echo "FAIL: static-server read Secret contract is '$read_secret'" >&2
  fail=1
}
metadata_fallback="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "static-server") |
  .spec.template.spec.containers[].env[] |
  select(.name == "AWS_EC2_METADATA_DISABLED") | .value' \
  lego/operator/config/staticserver/deployment.yaml | tr -d '\n')"
[ "$metadata_fallback" = "true" ] || {
  echo "FAIL: static-server must disable AWS metadata credential fallback" >&2
  fail=1
}
if grep -R -nE 'BEX_STATIC_S3_SECRET|name: static-s3$' \
    lego/operator/cmd lego/operator/internal/publish >/dev/null || \
   grep -R -nE 'name: static-s3$' lego/operator/config >/dev/null; then
  echo "FAIL: legacy shared static S3 Secret contract remains in runtime code/config" >&2
  fail=1
fi
