# Runbook: count presigned object downloads (turn the access log on, ObjectStorageDownloadsUncounted)

**What it is:** `ea objects get` and the Render SDKs download from Wasabi directly, on a presigned URL, so bex reads what was sent from Wasabi's request log of `bex-objects-oregon` and `bex-objects-frankfurt`. `objectstorage.DownloadMeter` in bex-api reads the log every five minutes and adds the bytes to the workspace's outbound bandwidth, which is billed beyond the plan's allowance. Design: [ADR112 § D2](../ADR112-object-storage.md#d2--contract-a-the-four-render-routes-served-as-the-pinned-cli-and-sdks-call-them). While the log is off, those downloads are free and nothing fails; S3 reads and public buckets are billed either way.

## Turn it on

1. Check that production runs a release with the meter: this prints two lines, one a region.

   ```bash
   kubectl -n bex-system port-forward deploy/bex-api 18091:8091 &
   curl -s localhost:18091/metrics | grep '^bex_usage_object_storage_access_log_on'
   ```

2. With Wasabi's root credential in `TF_STATE_ACCESS_KEY` and `TF_STATE_SECRET_KEY` (or `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`), from the root of this repository on a machine with Docker:

   ```bash
   bash scripts/object-storage-s3-credentials.sh access-logs
   ```

   It creates `bex-objects-oregon-logs` and `bex-objects-frankfurt-logs`, lets `bex-object-storage` list, read and delete what is in them, and turns the log on. It prints `request log on:` for each region. It is safe to run again.

3. Download an object of a workspace of your own twice on one URL and once with `Range: bytes=0-9`, then wait. Wasabi says nothing about how late a log file arrives; allow a few hours. `GET /v1/usage` for that workspace must then show `egress_bytes` on the "Object storage" resource, more by twice the object's size and 10 bytes, and the two "Object downloads" panels on the Billing and metering dashboard must show the bytes and `records: download`.

Turn it off with `bash scripts/object-storage-s3-credentials.sh access-logs off`. Files already written are still read and billed.

## ObjectStorageDownloadsUncounted

Some of what the log says could not be counted, so it is not billed. Nothing is billed wrongly. The panel "Object downloads: access log records" says which kind it is.

| What rises | It means |
| --- | --- |
| `records: unverified` | Wasabi answered a request that names bex's credential, and bex cannot confirm that it signed the URL, that the request came within the URL's 15 minutes, or that the bytes fit the object. The log does not hold the request as it was sent. Or the line of a URL bex signed can be read more than one way, or is longer than 64 KiB. |
| `records: malformed`, more than all others | The log's format is not the one `parseAccessRecord` reads. A few are normal. |
| `files: failed` | A file cannot be read, its downloads cannot be written, or the log bucket cannot be listed. bex-api logs `object storage download meter: <file> in <region>: <error>` and tries again every five minutes. |
| `files: expired` | A file was more than five days old when it was found and was deleted unread, after bex-api or the log was away that long. |

For an `unverified` record on a URL bex signed, bex-api logs the workspace: `object storage download meter: <file> in <region>: <n> requests on URLs signed for workspace <id> are unverified, so they are not billed`. One workspace alone points at what its client sends; several at once point at the log's format.

If none of these rises, no replica can list the log bucket any more, though one could within the last day: its bucket or its line in the credential's policy is gone. Run `access-logs` again within five days, after which the oldest files are deleted unread.

Replacing the credential leaves a few hours of downloads uncounted: the logs that arrive afterwards name the old key, and their records read as `other`.

To see a record, copy one log file with the root credential. Its lines hold presigned URLs, which work for 15 minutes from when they were made, so do not paste one anywhere.

If `records: other` rises and `records: download` stays at zero while downloads are made, the log leaves the query string out of the request, and bex cannot tell a presigned download from its own reads. Turn the log off: presigned downloads then need another way to be counted (ADR112 § Not verified).
