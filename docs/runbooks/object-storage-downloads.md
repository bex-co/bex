# Runbook: count presigned object downloads (turn the access log on, ObjectStorageDownloadsUncounted)

**What it is:** `ea objects get` and the Render SDKs download from Wasabi directly, on a presigned URL, so bex reads what was sent from Wasabi's request log of `bex-objects-oregon` and `bex-objects-frankfurt`. `objectstorage.DownloadMeter` in bex-api reads the log every five minutes and adds the bytes to the workspace's outbound bandwidth, which is billed beyond the plan's allowance. Design: [ADR112 § D2](../ADR112-object-storage.md#d2--contract-a-the-four-render-routes-served-as-the-pinned-cli-and-sdks-call-them). While the log is off, those downloads are free and nothing fails; S3 reads and public buckets are billed either way.

## Turn it on

1. Check that production runs a release with the meter: this prints two lines, one a region.

   ```bash
   kubectl -n bex-system port-forward deploy/bex-api 18091:8091 &
   curl -s localhost:18091/metrics | grep '^bex_usage_object_storage_access_log_on'
   ```

2. The first time, read what Wasabi really writes, on a throwaway bucket. Wasabi does not document how it logs a quote, a space or a newline. With its root key (`WASABI_ROOT_ACCESS_KEY` and `WASABI_ROOT_SECRET_KEY` in `.env`) exported as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`, and the AWS CLI:

   ```bash
   export AWS_DEFAULT_REGION=us-west-1 AWS_ENDPOINT_URL=https://s3.us-west-1.wasabisys.com AWS_REQUEST_CHECKSUM_CALCULATION=when_required
   b=bex-log-check-$(date +%s) key='a"b c'
   for n in "$b" "$b-logs"; do aws s3api create-bucket --bucket "$n" --create-bucket-configuration LocationConstraint=us-west-1; done
   aws s3api put-bucket-logging --bucket "$b" --bucket-logging-status '{"LoggingEnabled":{"TargetBucket":"'"$b"'-logs","TargetPrefix":"access/"}}'
   head -c 20000000 /dev/zero | aws s3 cp - "s3://$b/$key"
   url=$(aws s3 presign "s3://$b/$key")
   curl -so /dev/null "$url"                                                # a quote and a space in the key
   curl -so /dev/null -A 'a"b' "$url"                                       # a quote in the user agent
   curl -so /dev/null --request-target "/$b/$key?${url#*\?}" "$url"         # a space in the request itself
   curl -so /dev/null "$url&x-a=1"                                          # a parameter that is not signed
   curl -so /dev/null --limit-rate 1M --max-time 5 "$url"                   # a download cut off
   curl -so /dev/null "$AWS_ENDPOINT_URL/$b/x%0Ay"                          # a newline in the key
   aws s3api delete-objects --bucket "$b" --delete '{"Objects":[{"Key":"a\"b c"}]}'
   ```

   A few hours later, print the lines, and delete both buckets when you have read them:

   ```bash
   logs=$(mktemp -d) && aws s3 cp --recursive "s3://$b-logs/access/" "$logs" && cat "$logs"/*
   for n in "$b" "$b-logs"; do aws s3 rb --force "s3://$n"; done
   ```

   | What to look for | If it is not so |
   | --- | --- |
   | Every line begins with the bucket's owner: the request for `x%0Ay` is one line, not two. | **Leave the log off.** A line is then not one request, and bex cannot bill from it. |
   | The downloads' operation is `REST.GET.OBJECT`, and their request holds the whole query, `X-Amz-Signature` included. | Leave the log off: no download would be billed. |
   | The download cut off says about 5 MB sent, not 20. | Leave the log off: it would bill bytes that were not sent. |
   | The download cut off has a status of 200 or 206. | bex reports such a download as `unverified` and does not bill it. |
   | The one with `x-a=1` was refused (403). | bex reports such a download as `unverified` and does not bill it. |

   A quote or a space may be written in any way. Note in [ADR112 § Not verified](../ADR112-object-storage.md#not-verified) what you saw.

3. With Wasabi's root key in `.env` as `WASABI_ROOT_ACCESS_KEY` and `WASABI_ROOT_SECRET_KEY` (or exported as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`), from the root of this repository on a machine with Docker. Not `TF_STATE_ACCESS_KEY`: that is an IAM user's key, which Wasabi refused `iam:ListPolicies` and `iam:CreatePolicy`, and the script never reads it ([ADR019](../ADR019-infra-credentials.md)).

   ```bash
   bash scripts/object-storage-s3-credentials.sh access-logs
   ```

   It creates `bex-objects-oregon-logs` and `bex-objects-frankfurt-logs`, lets `bex-object-storage` list, read and delete what is in them, and turns the log on. It prints `request log on:` for each region. It is safe to run again.

4. Download an object of a workspace of your own twice on one URL and once with `Range: bytes=0-9`, then wait. Wasabi says nothing about how late a log file arrives; allow a few hours. `GET /v1/usage` for that workspace must then show `egress_bytes` on the "Object storage" resource, more by twice the object's size and 10 bytes, and the two "Object downloads" panels on the Billing and metering dashboard must show the bytes and `records: download`.

Turn it off with `bash scripts/object-storage-s3-credentials.sh access-logs off`. Files already written are still read and billed.

## ObjectStorageDownloadsUncounted

Some of what the log says could not be counted, so it is not billed. Nothing is billed wrongly. The panel "Object downloads: access log records" says which kind it is.

| What rises | It means |
| --- | --- |
| `records: unverified` | Wasabi answered a request that names bex's credential, and bex cannot confirm that it signed the URL, that the request came within the URL's 15 minutes, or that the bytes fit the object. The log does not hold the request as it was sent, or gives no status. Or the line of a URL bex signed can be read more than one way, or is longer than 64 KiB. |
| `records: malformed`, more than all others | The log's format is not the one `parseAccessRecord` reads. A few are normal. |
| `files: failed` | A file cannot be read, its downloads cannot be written, or the log bucket cannot be listed. bex-api logs `object storage download meter: <file> in <region>: <error>` and tries again every five minutes. |
| `files: expired` | A file was more than five days old when it was found and was deleted unread, after bex-api or the log was away that long. |

For an `unverified` record on a URL bex signed, bex-api logs the workspace: `object storage download meter: <file> in <region>: <n> requests on URLs signed for workspace <id> are unverified, so they are not billed; the log gives about <b> bytes for them, an estimate`. One workspace alone points at what its client sends; several at once point at the log's format.

The bytes tell whether the amount is worth a look: outbound bandwidth beyond the plan's allowance costs $0.015 per GiB ([ADR030 §14](../ADR030-pricing.md#14-each-plan-includes-outbound-bandwidth-as-on-render-decided-2026-11-10-shipped-in-w6m319)), so 1 TiB is about $15. bex deletes the log file, so this line is the only record of them. They are read from lines that did not hold, and a request whose line gives no amount adds 0: bill nothing from them.

If none of these rises, no replica can list the log bucket any more, though one could within the last day: its bucket or its line in the credential's policy is gone. Run `access-logs` again within five days, after which the oldest files are deleted unread.

Replacing the credential leaves a few hours of downloads uncounted: the logs that arrive afterwards name the old key, and their records read as `other`.

To see a record, copy one log file with the root key. Its lines hold presigned URLs, which work for 15 minutes from when they were made, so do not paste one anywhere.

If `records: other` rises and `records: download` stays at zero while downloads are made, the log leaves the query string out of the request, and bex cannot tell a presigned download from its own reads. Turn the log off: presigned downloads then need another way to be counted (ADR112 § Not verified).
