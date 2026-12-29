# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Platform backup supply chain (w1/m66 F16, from the 2026-08-10 security scan).
# These Pods hold the raw etcd/OpenBao snapshot, Prometheus's blocks or Loki's
# files, and the S3 upload credentials, on one shared volume, so every stage
# that runs before the upload is as sensitive as the data itself. Two invariants:
#   1. every image is content-addressed (a moved tag must not change what runs);
#   2. no stage resolves code from a package repository at run time.
echo "==> platform backup CronJobs are digest-pinned and install nothing at runtime"
backup_age_pins=""
for backup_chart in deploy/gitops/charts/etcd-backup/cronjob.yaml \
  deploy/gitops/charts/openbao-backup/cronjob.yaml \
  deploy/gitops/charts/prometheus-backup/cronjob.yaml \
  deploy/gitops/charts/loki-backup/cronjob.yaml; do
  backup_imgs="$(yq -N '.spec.jobTemplate.spec.template.spec | [(.initContainers // [])[], (.containers // [])[]] | .[] | .image' \
    "$backup_chart")"
  while IFS= read -r img; do
    [ -n "$img" ] || continue
    case "$img" in
      *@sha256:*) ;;
      *)
        echo "FAIL: $backup_chart runs '$img' by tag — pin it by @sha256 digest (w1/m66 F16)" >&2
        fail=1
        ;;
    esac
  done <<< "$backup_imgs"
  # Inspect the executed args only: the charts mention `apk add` in a comment
  # explaining why it was removed, and that must not trip the guard.
  backup_args="$(yq -N '.spec.jobTemplate.spec.template.spec | [(.initContainers // [])[], (.containers // [])[]] | .[] | (.args // [])[]' \
    "$backup_chart")"
  if grep -qE '(apk[[:space:]]+add|apt-get[[:space:]]+install|yum[[:space:]]+install|pip[[:space:]]+install)' <<<"$backup_args"; then
    echo "FAIL: $backup_chart installs packages at run time next to snapshot data + upload credentials (w1/m66 F16)" >&2
    fail=1
  fi
  # The pinned age artifact must be checksum-verified before it executes.
  if grep -q 'FiloSottile/age/releases' <<<"$backup_args" \
    && ! grep -q 'sha256sum -c' <<<"$backup_args"; then
    echo "FAIL: $backup_chart downloads the age binary without verifying it against the pinned SHA-256 (w1/m66 F16)" >&2
    fail=1
  fi
  backup_age_pins+="$(yq -N '.spec.jobTemplate.spec.template.spec.initContainers[].env[]? | select(.name == "AGE_VERSION" or .name == "AGE_SHA256") | .value' \
    "$backup_chart" | paste -sd ' ' -) $backup_chart"$'\n'
done
# The age binary is reviewed once: every chart that fetches it pins the same
# version and digest, so bumping one without the others fails here.
if [ "$(cut -d' ' -f1,2 <<<"$backup_age_pins" | grep -v '^ *$' | sort -u | wc -l)" -gt 1 ]; then
  echo "FAIL: the backup charts pin different age releases; bump them together:" >&2
  printf '%s' "$backup_age_pins" >&2
  fail=1
fi
