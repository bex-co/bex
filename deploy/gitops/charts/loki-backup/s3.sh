#!/usr/bin/env bash
# The object-store steps of the log store's backup, run in the pinned aws-cli
# image with the writer credential:
#
#   s3.sh list <work>    writes every key under the prefix to <work>/remote.txt
#   s3.sh upload <work>  deletes the keys in <work>/deletes.txt, then uploads
#                        <work>/packs/*
#
# pack.py decides both. The deletions are of what is past 30 days and replace
# nothing, so they do not wait for an upload. The packs go up one at a time in
# the order of their names, because a run counts as whole once its last one is
# in the bucket: any failed upload ends the run, and the next run starts where
# this one did. A pack that is not encrypted is never uploaded.
set -euo pipefail

cmd="${1:?usage: s3.sh list|upload <work-dir>}"
work="${2:?usage: s3.sh list|upload <work-dir>}"
prefix="${BACKUP_PREFIX:-loki-logs}"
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
    deleted=0
    while read -r key; do
      s3 s3 rm --only-show-errors "s3://$S3_BUCKET/$prefix/$key"
      deleted=$((deleted + 1))
    done <"$work/deletes.txt"
    uploaded=0
    for f in "$work"/packs/*; do
      [ -e "$f" ] || continue
      name="${f##*/}"
      case "$name" in
        *.age) ;;
        *) echo "error: $name is not encrypted; nothing more is uploaded" >&2; exit 1 ;;
      esac
      s3 s3 cp --only-show-errors "$f" "s3://$S3_BUCKET/$prefix/$name"
      uploaded=$((uploaded + 1))
    done
    echo "deleted $deleted, uploaded $uploaded"
    ;;
  *)
    echo "usage: s3.sh list|upload <work-dir>" >&2
    exit 2
    ;;
esac
