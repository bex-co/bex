# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# etcd-backup host certificates: the snapshot step gets kubeadm's health-check
# client certificate and key plus the CA certificate as three read-only files,
# never the pki/etcd directory with the etcd CA's signing key and the server and
# peer keys. Single-sourced with its self-test (scripts/etcd-backup-cert-guard.test.sh).
echo "==> etcd-backup CronJob mounts only the health-check client cert, its key and the CA cert"
etcd_cert_violations="$(yq ea "$(cat scripts/lib/etcd-backup-cert-guard.yq)" \
  deploy/gitops/charts/etcd-backup/cronjob.yaml | sed '/^$/d')"
if [ "$(yq ea '[select(.kind == "CronJob" and .metadata.name == "etcd-backup")] | length' \
  deploy/gitops/charts/etcd-backup/cronjob.yaml)" != 1 ]; then
  echo "FAIL: deploy/gitops/charts/etcd-backup/cronjob.yaml no longer holds exactly one etcd-backup CronJob; the certificate guard would check nothing" >&2
  fail=1
elif [ -n "$etcd_cert_violations" ]; then
  while IFS= read -r v; do
    echo "FAIL: etcd-backup CronJob: $v (mount ca.crt, healthcheck-client.crt and healthcheck-client.key as type: File only)" >&2
  done <<< "$etcd_cert_violations"
  fail=1
fi
