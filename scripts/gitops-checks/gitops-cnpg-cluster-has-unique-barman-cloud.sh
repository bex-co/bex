# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Every checked-in CNPG Cluster must continuously archive through the supported
# plugin. The guard resolves each namespaced ObjectStore reference and rejects a
# duplicate destination/serverName pair; its synthetic fixtures prove both the
# red and green paths so a future refactor cannot turn the scan into a no-op.
echo "==> every GitOps CNPG Cluster has a unique Barman Cloud archive identity"
bash scripts/cnpg-backup-guard.sh || fail=1
bash scripts/cnpg-backup-guard.sh --self-test || fail=1

# Physical tenant backups and the operator's logical-export/purge jobs must
# address the same transport. The values are non-secret; credential bytes remain
# exclusively in the referenced out-of-band Secret. Local must stay disabled
# because its overlay deliberately omits the credential-backed ObjectStores.
prod_operator_render="$(kubectl kustomize lego/operator/config/prod)"
default_operator_render="$(kubectl kustomize lego/operator/config/default)"
tenant_backup_env="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] |
    select(.name == "BEX_DB_BACKUP_DESTINATION" or
           .name == "BEX_DB_BACKUP_ENDPOINT" or
           .name == "BEX_DB_BACKUP_S3_SECRET" or
           .name == "BEX_KV_BACKUP_DESTINATION" or
           .name == "BEX_KV_BACKUP_ENDPOINT" or
           .name == "BEX_KV_BACKUP_S3_SECRET" or
           .name == "BEX_TENANT_BACKUP_KEYS") |
    .name + "=" + .value] | sort | join("|")' \
  - <<<"$prod_operator_render" | tr -d '\n')"
# BEX_TENANT_BACKUP_KEYS=workspace: production's paid datastores wait for
# their workspace's own backup key and never receive the shared one. Only
# production has the minter, so the check below keeps it out of default/local.
expected_tenant_backup_env='BEX_DB_BACKUP_DESTINATION=s3://bex-tfstate/postgres|BEX_DB_BACKUP_ENDPOINT=https://s3.eu-central-2.wasabisys.com|BEX_DB_BACKUP_S3_SECRET=bex-db-backup-s3|BEX_KV_BACKUP_DESTINATION=s3://bex-tfstate/keyvalue|BEX_KV_BACKUP_ENDPOINT=https://s3.eu-central-2.wasabisys.com|BEX_KV_BACKUP_S3_SECRET=bex-kv-backup-s3|BEX_TENANT_BACKUP_KEYS=workspace'
if [ "$tenant_backup_env" != "$expected_tenant_backup_env" ]; then
  echo "FAIL: prod tenant backup env contract is '$tenant_backup_env' (want '$expected_tenant_backup_env')" >&2
  fail=1
fi
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DB_BACKUP_DESTINATION" or
                  .name == "BEX_DB_BACKUP_ENDPOINT" or
                  .name == "BEX_DB_BACKUP_S3_SECRET" or
                  .name == "BEX_KV_BACKUP_DESTINATION" or
                  .name == "BEX_KV_BACKUP_ENDPOINT" or
                  .name == "BEX_KV_BACKUP_S3_SECRET" or
                  .name == "BEX_TENANT_BACKUP_KEYS" or
                  .name == "BEX_DISK_SNAPSHOT_KEYS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must leave tenant datastore backups and workspace backup and snapshot keys disabled" >&2
  fail=1
fi
