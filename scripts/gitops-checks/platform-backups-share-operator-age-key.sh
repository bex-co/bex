#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/platform-backups-share-operator-age-key.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# A static backup CronJob encrypts to the bex-backup-age ConfigMap of its own
# namespace, which its chart keeps optional for clusters without a key. So
# production declares one beside every CronJob that reads it, each with the key
# the operator gives the paid Key Value backups, and no CronJob uploads without
# it (ADR050 §1).
echo "==> production declares the backup key beside every CronJob that encrypts to it, equal to the operator's, and none runs without it"
key="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[] | select(.name == "BEX_BACKUP_AGE_PUBLIC_KEY") | .value' \
  "$(gitops_render bex-operator-prod)")"
if ! [[ "$key" =~ ^age1[a-z0-9]{58}$ ]]; then
  echo "FAIL: the operator's BEX_BACKUP_AGE_PUBLIC_KEY is '$key', not one age public key" >&2
  fail=1
fi

yq -o=json -I=0 'select(.kind == "CronJob")' "$(gitops_render argo-sources)" | jq -c '
  select(any(.spec.jobTemplate.spec.template.spec | (.initContainers // [])[], .containers[];
    any(.envFrom[]?; .configMapRef.name == "bex-backup-age")))
  | (.spec.jobTemplate.spec.template.spec.initContainers // []) as $steps
  | {job: "\(.metadata.namespace)/\(.metadata.name)", steps: [$steps[].name], encrypt: ($steps[] | select(.name == "encrypt"))}' \
  >"$check_tmp/readers"
readers="$(jq -r '.job' "$check_tmp/readers" | sort)"
want_readers="kube-system/etcd-backup
monitoring/loki-backup
monitoring/prometheus-backup
secrets/openbao-backup"
if [ "$readers" != "$want_readers" ]; then
  echo "FAIL: the CronJobs on the left (<) must read bex-backup-age, and those on the right (>) do:" >&2
  diff <(printf '%s\n' "$want_readers") <(printf '%s\n' "$readers") >&2 || true
  fail=1
fi

want="$(sed "s|/.*| $key|" <<<"$want_readers" | sort -u)"
got="$(yq -N 'select(.kind == "ConfigMap" and .metadata.name == "bex-backup-age") | .metadata.namespace + " " + .data.AGE_PUBLIC_KEY' \
  "$(gitops_render prod-apps)" | sort)"
if [ "$got" != "$want" ]; then
  echo "FAIL: bex-backup-age must hold the operator's key in the namespaces on the left (<), and production declares those on the right (>):" >&2
  diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") >&2 || true
  fail=1
fi

# Run each encrypt step as production renders it, without a key. It must refuse,
# and nothing may come between it and the upload.
while IFS= read -r reader; do
  job="$(jq -r '.job' <<<"$reader")"
  steps="$(jq -r '.steps | join(" ")' <<<"$reader")"
  if [[ "$steps" != *" encrypt" ]]; then
    echo "FAIL: $job runs its steps in the order '$steps', and encrypt must be the last" >&2
    fail=1
  fi
  step=(env -i)
  while IFS= read -r word; do step+=("$word"); done < <(jq -r '.encrypt | (.env[]? | "\(.name)=\(.value)"), .command[]' <<<"$reader")
  step+=("$(jq -r '.encrypt.args[]' <<<"$reader")")
  rc=0
  said="$("${step[@]}" 2>&1)" || rc=$?
  if [ "$rc" = 0 ] || [[ "$said" != *AGE_PUBLIC_KEY* ]]; then
    echo "FAIL: $job's encrypt step must refuse to run without AGE_PUBLIC_KEY; it exits $rc and says: $said" >&2
    fail=1
  fi
done <"$check_tmp/readers"
