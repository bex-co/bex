# Troubleshooting and lifecycle

Use the exact installed version, selected workspace, resource ID, returned state, and sanitized error. Distinguish a client-side rejection, a control-plane response, guest execution failure, and an uncertain transport outcome. Do not report a fix as verified without exercising the affected operation.

| Symptom | Check and next action |
| --- | --- |
| Missing group or resource not found | Check the workspace and access, then the resource state. Listing groups doesn't create one, but first sandbox creation can create the default group automatically. |
| Created ID but first call fails | Wait for `running` with bounded status requests. Retry only status checks or harmless readiness probes with backoff; a 404 or 409 alone doesn't prove that a submitted workload never started. |
| `SandboxEndedError` on exec or file op | The sandbox is already `terminated` or `errored` (check `sandbox_status` / `sandboxStatus` and end time). Retrying won't help; recreate or restore from a snapshot. |
| Command returns nonzero | Read stderr and the exit code. It's a workload failure, not an API failure. |
| Stream drops or lacks final exit | Outcome is unknown. Check artifacts or side effects before retrying; cancelling doesn't kill the remote process. |
| Create request times out | A sandbox may exist. Check the workspace before retrying, and don't delete unrelated sandboxes. |
| HTML 403 from an API request | Check the response source and request ID. A gateway or WAF block isn't a filesystem permission error inside the guest. Escalate with sanitized details. |
| File transfer fails | Check the absolute path, that the source exists, destination permissions, and file versus tar format. Inspect any partial local extraction before retrying. |
| `SandboxDownloadTooLargeError` (TypeScript) | `download()` caps buffered responses at 256 MiB by default (TS 1.8.0+). Pass `{ maxSizeBytes }` or switch to streaming `copyFrom()` (TS 1.9.0+) with an explicit `maxSizeBytes`. |
| TypeScript upload with trailing slash fails | Check the installed version; TypeScript 1.5.0+ normalizes transfer paths. Use an explicit absolute destination and inspect file versus directory semantics. |
| No Python output until completion | Output is buffered; use `python -u`. |
| Image delete fails with `ImageInUseError` / `SandboxImageInUseError` | Report the sandboxes or snapshots named in the error. If the user only asked to delete the image, leave those resources in place and explain that they block deletion. If the user has authorized removing all the named resources, remove them and retry deleting the image. |
| `SANDBOX_PORTS_UNSUPPORTED`, or a 400 on a create that exposes a port | bex does not offer exposed public ports yet: a create that exposes one (`expose_ports`, `exposePorts`, `--expose-ports`) is refused with a 400 saying sandbox ports at a public URL are not available on bex yet, and the `ports` calls (`expose`, `list`, `get`, `hide`; `bex sandboxes ports`) answer `404 SANDBOX_PORTS_UNSUPPORTED`. Create sandboxes without exposed ports. |
| Brokered credential not injected or rejected | Verify exact hostname match (outbound HTTPS), method/path filters, `enabled=true`, and that the domain is allowed by any `allow-list` egress policy. Creating, deleting, restoring, or changing a secret value or domain requires the workspace **Admin** role. See [credential brokering](credential-brokering.md). |
| Snapshot unavailable or restore fails | Check capture status, group, expiry/TTL, name or ID, and plan match for runtime snapshots; see [snapshots](snapshots.md). |
| Restored files exist but network access differs | Omitting `network_policy` on restore inherits the source's policy; if the source had broader access during setup, override it explicitly on restore and verify with a bounded probe. New commands use new env values; runtime-resumed processes retain their original environment. |
| HTTP 429 or concurrency errors | Operations have separate rate limits per user, shared across that user's API keys (and groups have concurrency limits: 1,000 default for Pro+, 100 for Hobby, plus 2 concurrent image imports per group). The CLI surfaces the API error message. Bound concurrency, back off, and leave capacity for cleanup. |

## Lifetime is not idle timeout

The runtime lifetime (`timeout_seconds` / `timeoutSeconds` / `--timeout`, default 24 hours) limits continuous runtime and resets after suspension/resume. Its maximum is 30 days across all workspaces (including Hobby), or pass `0` to disable automatic termination so a sandbox can run indefinitely. It is not an absolute wall-clock retention deadline; enforce a separate caller deadline and termination if that is required.

The idle timeout (`idle_timeout_seconds` / `idleTimeoutSeconds` / `--idle-timeout`, default 900 seconds) controls automatic suspension when no command execution or file transfer is in progress. Set both deliberately—setting both to `0` disables both automatic termination and automatic suspension. The CLI accepts `60` to `86400` seconds (or `0` to disable); note some published docs still list `300` to `86400`, so always compare the returned effective setting with the request.

## Suspend and recover a suspended sandbox

You can explicitly suspend a running sandbox with `sandboxes.suspend(id)` (SDK 1.11.0+) or `bex sandboxes suspend "$SANDBOX_ID" [--wait]`. Open commands and connections end. SDK `suspend()` returns once suspension starts (and succeeds if already `suspending` or `suspended`); poll `from_id()` / `get()` until status is `suspended` if needed.

There is still **no explicit `resume` method or CLI command**; `resuming` is a state, not an API. Status polling does not wake a suspended sandbox, and SDK readiness helpers reject that state. Executing a command or transferring a file automatically resumes a sandbox suspended within the last 30 days.

When explaining recovery, include both timeout budgets and the failure path:

1. Trigger wake on the existing sandbox with a harmless command or file operation under a finite **caller timeout**, for example 30 seconds. A guest command timeout alone cannot bound a stalled wake request. Do not replay a mutating workload as a probe.
2. After wake starts, wait for `running` using the SDK helper with a separate deadline, for example 120 seconds. Manual polling must bound each request and stop on `errored` or `terminated`.
3. If it remains `suspended`, reaches a terminal state, or either deadline expires, report the state and preserve the ID for recovery. Once running, verify the preserved files before resuming work; on bex, memory and running processes do not survive a suspension, so restart what the work needs.

Check [current lifecycle documentation](https://render.com/docs/sandboxes-creating.md) ([HTML](https://render.com/docs/sandboxes-creating)) if the target workspace behaves differently. If wake cannot be established, report the gap and preserve the sandbox. Snapshots require a running source. Detached background processes do not keep a sandbox awake, and external connections do not survive suspension.

## Recovery completion

Retrieve outputs before disposing of anything. If one of several restores fails, clean up the ones that succeeded too. Report both the workload failure and any cleanup failure, with the IDs needed to finish recovery. Don't rerun a mutating workload just because cleanup or result retrieval failed.

Sources: [Python lifecycle client](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/client.py), [TypeScript client](https://github.com/render-oss/sdk/blob/typescript/v1.14.0/typescript/src/sandboxes/index.ts).
