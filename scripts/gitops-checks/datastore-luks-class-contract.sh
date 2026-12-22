# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w4/m714: Postgres and Key Value volumes are encrypted at rest on production.
# The operator names BEX_DATASTORE_STORAGE_CLASS on every Cluster and Key Value
# claim and mints "<pvc>-luks" for each (volumeLUKSSecretName); the class must
# be the whole-volume LUKS class whose shape is pinned above, so its
# ${pvc.name}-luks template resolves to exactly that Secret.
echo "==> datastore LUKS class contract (w4/m714)"
prod_datastore_class="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_DATASTORE_STORAGE_CLASS") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_datastore_class" = "$disk_sc_name" ] \
  || { echo "FAIL: prod operator BEX_DATASTORE_STORAGE_CLASS is '$prod_datastore_class' (want '$disk_sc_name' — Postgres and Key Value volumes must stay encrypted at rest)" >&2; fail=1; }
grep -q '^const DiskLUKSSecretSuffix = "-luks"$' lego/types/v1alpha1/disknames.go \
  && grep -q '^	return claim + appv1alpha1.DiskLUKSSecretSuffix$' lego/operator/internal/controller/volume_key.go \
  || { echo "FAIL: the operator's datastore passphrase Secret is no longer <pvc>-luks (volumeLUKSSecretName), which $DISK_SC's \${pvc.name}-luks template fetches" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DATASTORE_STORAGE_CLASS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_DATASTORE_STORAGE_CLASS (the CAPD mock and dev-N have no hcloud LUKS class)" >&2
  fail=1
fi
# w6/m729: a new Postgres's filesystem is its storage size, as on Render. The
# operator names BEX_POSTGRES_STORAGE_CLASS on every new Cluster and writes
# each claim's bound into "<pvc>-luks"; the class must be the bounded LUKS
# class whose shape is pinned above.
prod_postgres_class="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_POSTGRES_STORAGE_CLASS") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_postgres_class" = "$bounded_disk_sc_name" ] \
  || { echo "FAIL: prod operator BEX_POSTGRES_STORAGE_CLASS is '$prod_postgres_class' (want '$bounded_disk_sc_name' — a Postgres filesystem must stay its storage size, and encrypted)" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_POSTGRES_STORAGE_CLASS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_POSTGRES_STORAGE_CLASS (the CAPD mock and dev-N have no hcloud bounded class)" >&2
  fail=1
fi
# w2/m245: public Postgres serves Let's Encrypt certificates in production
# only. Prod must name the HTTP-01 ClusterIssuer the chart installs; the
# local/default render must not, or a mock cluster orders certificates for
# production *.db.bex.co names it cannot validate.
prod_db_issuer="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_DB_CLUSTER_ISSUER") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_db_issuer" = "letsencrypt-prod" ] && grep -q '^  name: letsencrypt-prod$' deploy/gitops/charts/cert-manager-issuers/clusterissuers.yaml \
  || { echo "FAIL: prod operator BEX_DB_CLUSTER_ISSUER is '$prod_db_issuer' (want the installed letsencrypt-prod ClusterIssuer)" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DB_CLUSTER_ISSUER")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_DB_CLUSTER_ISSUER (a mock cluster cannot answer HTTP-01 for production names)" >&2
  fail=1
fi
