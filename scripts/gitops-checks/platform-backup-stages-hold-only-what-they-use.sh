#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/platform-backup-stages-hold-only-what-they-use.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Every stage of a static backup CronJob runs without root, capabilities, a
# writable root filesystem or a ServiceAccount token, but for what is listed:
# only root reads kubeadm's client key and the snapshot etcdctl writes, and
# OpenBao's snapshot step logs in with its token (ADR050 §2).
echo "==> every platform backup stage holds only the rights it uses"
render="$(gitops_render argo-sources)"
want="kube-system/etcd-backup compress runs as uid 0
kube-system/etcd-backup snapshot runs as uid 0
secrets/openbao-backup snapshot mounts a ServiceAccount token"
got="$(yq -o=json -I=0 'select(.kind == "CronJob")' "$render" | jq -r '
  .metadata as $job | .spec.jobTemplate.spec.template.spec as $pod
  | (($pod.initContainers // []) + $pod.containers) as $stages
  | select(any($stages[]; any(.envFrom[]?; .configMapRef.name == "bex-backup-age")))
  | [$pod.volumes[]? | select(any(.projected.sources[]?; .serviceAccountToken)) | .name] as $tokens
  | $stages[] | . as $stage | .securityContext as $own
  | ( ($own.runAsUser // $pod.securityContext.runAsUser // 0 | select(. == 0) | "runs as uid 0"),
      ($own | select(.privileged == true or .allowPrivilegeEscalation != false) | "may gain privileges"),
      ($own.capabilities | select((.drop // [] | index("ALL") | not) or (.add // []) != []) | "keeps capabilities"),
      ($own | select(.readOnlyRootFilesystem != true) | "can write its root filesystem"),
      ($own.seccompProfile // $pod.securityContext.seccompProfile | select(.type != "RuntimeDefault") | "has no seccomp profile"),
      ($pod | select(.automountServiceAccountToken != false) | "gets a ServiceAccount token by default"),
      ($stage.volumeMounts[]? | select(.name | IN($tokens[])) | "mounts a ServiceAccount token"))
  | "\($job.namespace)/\($job.name) \($stage.name) \(.)"' | sort)"
if [ "$got" != "$want" ]; then
  echo "FAIL: the backup stages may hold the rights on the left (<), and production's render gives those on the right (>):" >&2
  diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") >&2 || true
  fail=1
fi

# bash 4.2, which the aws-cli image has, writes a here-document to a file under
# /tmp, so on a read-only root filesystem the command it feeds reads nothing.
heredocs="$(yq -o=json -I=0 'select(.kind == "CronJob" or .kind == "ConfigMap")' "$render" | jq -r '
  select(.metadata.name | test("^(etcd|openbao|prometheus|loki)-backup")) | .metadata.name as $name
  | (.data // {} | to_entries[] | select(.key | endswith(".sh")) | .value),
    (.spec.jobTemplate.spec.template.spec // {} | (.initContainers[]?, .containers[]?) | .args[]?)
  | select(contains("<<")) | $name' | sort -u | paste -sd' ' -)"
if [ -n "$heredocs" ]; then
  echo "FAIL: a stage's script uses a here-document or here-string, which needs a writable /tmp: $heredocs" >&2
  fail=1
fi
