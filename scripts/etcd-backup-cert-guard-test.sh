#!/usr/bin/env bash
set -euo pipefail

# Self-test for the etcd-backup host certificate guard. Runs the SAME
# single-sourced yq expression scripts/gitops-validate.sh uses
# (scripts/lib/etcd-backup-cert-guard.yq) against fixtures, proving it:
#   (a) flags the old whole-directory mount of /etc/kubernetes/pki/etcd,
#   (b) flags --key=.../server.key even with file mounts,
#   (c) flags a fourth hostPath file (ca.key),
#   (d) flags a non-snapshot container mounting a host certificate volume,
#   (e) passes the chart as committed.

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/.." && pwd)"
guard="$(cat "$here/lib/etcd-backup-cert-guard.yq")"
chart="$repo/deploy/gitops/charts/etcd-backup/cronjob.yaml"
command -v yq >/dev/null || { echo "missing required command: yq" >&2; exit 1; }

violations() { yq ea "$guard" - | sed '/^$/d'; }

fail=0
expect_flagged() { # $1 = case, stdin = manifest
  local out
  out="$(violations)"
  if [ -z "$out" ]; then
    echo "FAIL [$1]: guard passed a manifest it must flag" >&2
    fail=1
  else
    echo "ok   [$1]: flagged: $(head -1 <<<"$out")"
  fi
}

# (e) the committed chart passes.
out="$(violations <"$chart")"
if [ -n "$out" ]; then
  echo "FAIL [committed chart]: guard flagged: $out" >&2
  fail=1
else
  echo "ok   [committed chart]: passes"
fi

# (a) the pre-fix shape: the whole pki/etcd directory, server.crt/server.key.
expect_flagged "whole-directory mount" <<'YAML'
apiVersion: batch/v1
kind: CronJob
metadata: { name: etcd-backup, namespace: kube-system }
spec:
  jobTemplate:
    spec:
      template:
        spec:
          initContainers:
            - name: snapshot
              command: [etcdctl, --cacert=/etc/kubernetes/pki/etcd/ca.crt, --cert=/etc/kubernetes/pki/etcd/server.crt, --key=/etc/kubernetes/pki/etcd/server.key, snapshot, save, /backup/etcd-snapshot.db]
              volumeMounts: [{ name: etcd-certs, mountPath: /etc/kubernetes/pki/etcd, readOnly: true }]
          containers: [{ name: upload }]
          volumes:
            - { name: etcd-certs, hostPath: { path: /etc/kubernetes/pki/etcd, type: Directory } }
YAML

# (b) file mounts, but the server key on the command line.
yq '(.spec.jobTemplate.spec.template.spec.initContainers[] | select(.name == "snapshot") | .command) |= map(sub("healthcheck-client[.]key", "server.key"))' "$chart" \
  | expect_flagged "server.key on the command line"

# (c) a fourth hostPath file: the CA signing key.
yq '.spec.jobTemplate.spec.template.spec.volumes += [{"name": "etcd-ca-key", "hostPath": {"path": "/etc/kubernetes/pki/etcd/ca.key", "type": "File"}}]' "$chart" \
  | expect_flagged "ca.key as a fourth hostPath"

# (d) the credentialed upload container mounting a host certificate volume.
yq '(.spec.jobTemplate.spec.template.spec.containers[] | select(.name == "upload") | .volumeMounts) += [{"name": "etcd-client-key", "mountPath": "/k", "readOnly": true}]' "$chart" \
  | expect_flagged "upload container mounts the client key"

exit "$fail"
