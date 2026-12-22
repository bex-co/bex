# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Barman Cloud is vendored for the same reproducibility reason as kpack. Pin
# the upstream bytes, controller placement/image, CRD + TLS resources, and the
# three credential-reference-only ObjectStores. These checks deliberately inspect
# only Secret names/key names; no credential data is present or decoded.
echo "==> vendored Barman Cloud Plugin v0.13.0 + ObjectStore contracts"
BARMAN_ASSET="deploy/gitops/charts/barman-cloud-plugin/upstream/manifest-0.13.0.yaml"
BARMAN_SHA="d2e71e7b06822448f1a421f05781846cfdb9cc621e7ef32eef5e20c5133213b0"
actual_barman_sha="$(sha256sum "$BARMAN_ASSET" | awk '{print $1}')"
if [ "$actual_barman_sha" != "$BARMAN_SHA" ]; then
  echo "FAIL: $BARMAN_ASSET SHA-256 is $actual_barman_sha (want $BARMAN_SHA)" >&2
  fail=1
fi
barman_render="$(kubectl kustomize deploy/gitops/charts/barman-cloud-plugin)"
barman_deployment="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "barman-cloud") |
  [.metadata.namespace,
   .spec.template.spec.containers[0].image,
   .spec.template.spec.nodeSelector."bex.co/pool",
   .spec.template.spec.tolerations[0].key,
   .spec.template.spec.tolerations[0].value,
   .spec.template.spec.tolerations[0].effect] | join("|")' \
  - <<<"$barman_render" | tr -d '\n')"
if [ "$barman_deployment" != "cnpg-system|ghcr.io/cloudnative-pg/plugin-barman-cloud:v0.13.0@sha256:71589dbac582333442812b07b31f7ea4d00324a8358aac7ca507dabf9f4b6c96|platform|bex.co/platform|true|NoSchedule" ]; then
  echo "FAIL: Barman plugin deployment contract is '$barman_deployment'" >&2
  fail=1
fi
barman_sidecar_image="$(yq -N '
  select(.kind == "Secret" and .metadata.namespace == "cnpg-system" and
    .metadata.name == "plugin-barman-cloud-m5m67kfh8f") |
  .data.SIDECAR_IMAGE | @base64d' - <<<"$barman_render" | tr -d '\n')"
if [ "$barman_sidecar_image" != "ghcr.io/cloudnative-pg/plugin-barman-cloud-sidecar:v0.13.0@sha256:990361af3319f9e23aafa0f6d7981f99bf1f69b4e6a85cf1bc7d71d6f09bb288" ]; then
  echo "FAIL: Barman sidecar image is not digest-pinned: '$barman_sidecar_image'" >&2
  fail=1
fi
# The Barman controller's Secret grant is load-bearing in a non-obvious way, and
# both directions are wrong (w7/m77, .pm/w7/036.md):
#
#   too much - upstream also grants create/delete on every Secret cluster-wide,
#              which the ObjectStore reconciler never uses.
#   too little - removing the rule outright broke EVERY new managed Postgres on
#              the platform. The controller creates a per-cluster Role granting
#              get/watch/list on that cluster's backup credential, and Kubernetes
#              privilege-escalation prevention requires it to HOLD those verbs to
#              delegate them. It fails silently: Roles created earlier keep
#              working, so only new databases hang in Provisioning.
#
# Pin the exact verb set. NOTE the previous version of this check used jq's
# `index(...)`, which this yq does not implement; the error was swallowed by
# `2>&1` and the non-zero exit read as "no match", so the guard silently passed
# for its whole life. Keep stderr visible and compare a rendered string.
barman_secret_verbs="$(yq ea -N '
  [.. | select(has("kind")) |
   select(.kind == "ClusterRole" and .metadata.name == "plugin-barman-cloud") |
   .rules[] | select(.apiGroups[0] == "" and .resources[0] == "secrets") |
   .verbs | join(",")] | join(";")' - <<<"$barman_render")"
if [ "$barman_secret_verbs" != "get,list,watch" ]; then
  echo "FAIL: Barman controller Secret verbs are '$barman_secret_verbs', want exactly 'get,list,watch'" >&2
  echo "      (empty => new managed Postgres cannot provision anywhere; adding create/delete => over-granted)" >&2
  fail=1
fi
for resource in \
  'CustomResourceDefinition:objectstores.barmancloud.cnpg.io' \
  'Certificate:barman-cloud-client' \
  'Certificate:barman-cloud-server'; do
  kind="${resource%%:*}"
  name="${resource#*:}"
  if ! yq -e "select(.kind == \"$kind\" and .metadata.name == \"$name\")" \
    - <<<"$barman_render" >/dev/null; then
    echo "FAIL: rendered Barman plugin is missing $kind/$name" >&2
    fail=1
  fi
done

objectstores_render="$(kubectl kustomize deploy/gitops/charts/barman-cloud-objectstores)"
for expected in \
  'auth|auth-dbs|s3://bex-tfstate/auth-dbs|https://s3.eu-central-2.wasabisys.com|7d|auth-dbs-backup-s3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY' \
  'bex-system|bex-db|s3://bex-tfstate/bex-db|https://s3.eu-central-2.wasabisys.com|7d|bex-db-backup-s3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY' \
  'default|bex-tenant-postgres|s3://bex-tfstate/postgres|https://s3.eu-central-2.wasabisys.com|30d|bex-db-backup-s3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY'; do
  namespace="${expected%%|*}"
  rest="${expected#*|}"
  name="${rest%%|*}"
  actual="$(yq -N \
    "select(.kind == \"ObjectStore\" and .metadata.namespace == \"$namespace\" and .metadata.name == \"$name\") |
      [.metadata.namespace,
       .metadata.name,
       .spec.configuration.destinationPath,
       .spec.configuration.endpointURL,
       .spec.retentionPolicy,
       .spec.configuration.s3Credentials.accessKeyId.name,
       .spec.configuration.s3Credentials.accessKeyId.key,
       .spec.configuration.s3Credentials.secretAccessKey.key] | join(\"|\")" \
    - <<<"$objectstores_render" | tr -d '\n')"
  if [ "$actual" != "$expected" ]; then
    echo "FAIL: ObjectStore $namespace/$name contract is '$actual' (want '$expected')" >&2
    fail=1
  fi
done
# The tenant sidecar's resources are explicit (w2/m247): unset, the workspace
# LimitRange's tierless defaults (2 CPU/4Gi limits) inflated every instance Pod.
tenant_sidecar="$(yq -N \
  'select(.kind == "ObjectStore" and .metadata.name == "bex-tenant-postgres") |
    .spec.instanceSidecarConfiguration.resources |
    [.requests.cpu, .requests.memory, .limits.cpu, .limits.memory] | join("|")' \
  - <<<"$objectstores_render" | tr -d '\n')"
if [ "$tenant_sidecar" != '100m|128Mi|1|1Gi' ]; then
  echo "FAIL: bex-tenant-postgres sidecar resources are '$tenant_sidecar' (want 100m|128Mi|1|1Gi, documented in tenant-postgres.yaml)" >&2
  fail=1
fi
if yq -e 'select(.kind == "Secret")' - <<<"$objectstores_render" >/dev/null 2>&1; then
  echo "FAIL: ObjectStore manifests must reference out-of-band Secrets, never render a Secret" >&2
  fail=1
fi
plugin_wave="$(yq -N '.metadata.annotations."argocd.argoproj.io/sync-wave" + "|" + .spec.source.path' deploy/gitops/base/barman-cloud-plugin.yaml)"
stores_wave="$(yq -N '.metadata.annotations."argocd.argoproj.io/sync-wave" + "|" + .spec.source.path' deploy/gitops/base/barman-cloud-objectstores.yaml)"
postgres_wave="$(yq -N '.metadata.annotations."argocd.argoproj.io/sync-wave" + "|" + .spec.source.path' deploy/gitops/base/bex-postgres.yaml)"
if [ "$plugin_wave" != "2|deploy/gitops/charts/barman-cloud-plugin" ] \
  || [ "$stores_wave" != "3|deploy/gitops/charts/barman-cloud-objectstores" ] \
  || [ "$postgres_wave" != "4|deploy/gitops/charts/bex-postgres" ]; then
  echo "FAIL: Barman plugin/ObjectStore/bex-postgres Applications lost their ordered GitOps paths" >&2
  fail=1
fi
if kubectl kustomize deploy/gitops/overlays/local | yq -e \
  'select(.kind == "Application" and .metadata.name == "barman-cloud-objectstores")' - >/dev/null 2>&1; then
  echo "FAIL: local overlay must omit credential-backed ObjectStores" >&2
  fail=1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
