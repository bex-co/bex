#!/usr/bin/env bash
# The object-store steps of the Prometheus block backup (w7/m1096), run in the
# pinned aws-cli image with the writer credential:
#
#   s3.sh list <work>    writes every key under the prefix to <work>/remote.txt
#   s3.sh upload <work>  uploads <work>/blocks/*, then makes the deletions in
#                        <work>/deletes.txt whose blocks are now in the bucket
#
# blocks.py decides what to upload and what to delete. This step checks only
# that each deletion's replacement made it: a block compaction removed while
# it was read is never packed, so the remote blocks it replaces stay until a
# later run uploads its successor. Any failed upload fails the run before
# anything is deleted.
set -euo pipefail

cmd="${1:?usage: s3.sh list|upload <work-dir>}"
work="${2:?usage: s3.sh list|upload <work-dir>}"
prefix="${BACKUP_PREFIX:-prometheus-blocks}"
s3() { aws --endpoint-url "$S3_ENDPOINT" "$@"; }
aws configure set default.s3.addressing_style path

case "$cmd" in
  list)
    # list-objects-v2 pages through the whole prefix and, unlike `s3 ls`,
    # exits 0 for an empty one. Text output prints None when it is empty.
    s3 s3api list-objects-v2 --bucket "$S3_BUCKET" --prefix "$prefix/" \
      --query 'Contents[].Key' --output text >"$work/listing.txt"
    # grep exits 1 when it keeps no line, which is an empty bucket.
    tr '\t' '\n' <"$work/listing.txt" | grep -v -x -e None -e '' >"$work/remote.txt" || true
    echo "$(wc -l <"$work/remote.txt") objects under $prefix/"
    ;;
  upload)
    cp "$work/present.txt" "$work/in-bucket.txt"
    uploaded=0
    for f in "$work"/blocks/*; do
      [ -e "$f" ] || continue
      name="${f##*/}"
      s3 s3 cp --only-show-errors "$f" "s3://$S3_BUCKET/$prefix/$name"
      echo "${name%%_*}" >>"$work/in-bucket.txt"
      uploaded=$((uploaded + 1))
      echo "uploaded $name"
    done
    deleted=0
    while read -r key holders; do
      [ -n "$key" ] || continue
      # A pipe, not a here-string: this image's bash keeps one in a file under
      # /tmp, and the root filesystem is read-only.
      if [ "$holders" != - ] && ! grep -q -x -F -f "$work/in-bucket.txt" < <(printf '%s' "$holders" | tr ',' '\n'); then
        echo "kept $key: none of $holders is in the bucket yet"
        continue
      fi
      s3 s3 rm --only-show-errors "s3://$S3_BUCKET/$prefix/$key"
      deleted=$((deleted + 1))
      echo "deleted $key (${holders/#-/past retention})"
    done <"$work/deletes.txt"
    echo "uploaded $uploaded, deleted $deleted"
    ;;
  *)
    echo "usage: s3.sh list|upload <work-dir>" >&2
    exit 2
    ;;
esac
