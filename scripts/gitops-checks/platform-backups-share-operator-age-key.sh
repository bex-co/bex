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

# Without a key each encrypt step must refuse, and nothing may come between it
# and the upload. The two openings that refuse are spelled out here and compared
# as text: a check runs nothing that a manifest holds. To reword one, change it
# here too.
cat >"$check_tmp/required" <<'EOF'
if [ -z "${AGE_PUBLIC_KEY:-}" ]; then
  if [ "${AGE_REQUIRED:-false}" != false ]; then
    echo "error: bex-backup-age has no AGE_PUBLIC_KEY, which this cluster requires; nothing is uploaded" >&2
    exit 1
  fi
  echo "bex-backup-age has no AGE_PUBLIC_KEY; this backup is uploaded without age encryption"
  exit 0
fi
EOF
cat >"$check_tmp/always" <<'EOF'
: "${AGE_PUBLIC_KEY:?bex-backup-age has no AGE_PUBLIC_KEY}"
EOF
jq -r --rawfile required "$check_tmp/required" --rawfile always "$check_tmp/always" '
  def values($name): [.env[]? | select(.name == $name) | .value];
  (.steps | join(" ")) as $steps
  | (select($steps | endswith(" encrypt") | not)
      | "\(.job) runs its steps in the order \u0027\($steps)\u0027, and encrypt must be the last"),
    (.job as $job | .encrypt | (.args[0] // "" | tostring) as $script
      | if .command != ["/bin/sh", "-ceu"] or (.args | length) != 1 then "is not one script run by /bin/sh -ceu"
        elif values("AGE_PUBLIC_KEY") != [] then "sets AGE_PUBLIC_KEY itself"
        elif $script | startswith($always) then empty
        elif $script | startswith($required) | not then "does not begin with an opening this check knows"
        elif values("AGE_REQUIRED") != ["true"] then "does not set AGE_REQUIRED once, to \u0027true\u0027"
        else empty end
      | "\($job)\u0027s encrypt step must refuse to run without AGE_PUBLIC_KEY, and it \(.)")' \
  "$check_tmp/readers" >"$check_tmp/wrong"
if [ -s "$check_tmp/wrong" ]; then
  sed 's/^/FAIL: /' "$check_tmp/wrong" >&2
  fail=1
fi
