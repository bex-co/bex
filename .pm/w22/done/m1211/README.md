# w22 · m1211 — A workspace under billing enforcement cannot start builds, deploys or stored uploads by the paths that skip the gate

**Worker:** worker22 **Goal:** every path that starts a build, a rollout or stored bytes for an enforced workspace refuses as `Trigger` and `Rebuild` do, and a census keeps new ones from skipping it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record the rule for saves that roll, and list every billing gate in a census — **DONE** | 50m | — |
| [t002](done/t002.md) | Gate agent environment builds and attachment uploads — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Gate the deferred deploy worker, and end the row on a billing refusal — **DONE** | 40m | t001 |
| [t004](done/t004.md) | Gate turning the edge cache on — **DONE** | 20m | t001 |
| [t005](done/t005.md) | Stop a rollout at the tracker when the workspace is enforced — **DONE** | 55m | t001 |
| [t006](done/t006.md) | Answer a held rollout the same way from secrets, env groups and settings — **DONE** | 55m | t005 |
| [t007](done/t007.md) | Gate object-storage writes in bex-api and the S3 gateway — **DONE** | 55m | t001 |
| [t008](done/t008.md) | Render parity — **DONE** | 25m | t002, t003, t004, t006, t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

Total: **11 tasks, ~6h30m**.

## Definition of done

1. Under enforcement each path in the table below is refused with `BILLING_ENFORCED`, or saves without rolling where that is the recorded choice, and leaves no queued build, deploy row or stored object.
2. Turning things off, deleting, unlinking and unchanged values still succeed.
3. The census fails when a listed function gains or loses its gate, and when a deploy or storage writer has neither a gate nor a written reason.
4. For each operation listed: a valid request answers 409, an invalid one 400.

## What verification found (2026-12-21)

- No `RequireBilling*` call is in `rollout/`, `secrets/`, `envgroups/`, `s3gw/`, `objectstorage/` or `api/object*.go`, and no ADR text exempts them. [ADR040](../../../../docs/ADR040-billing-metronome.md) already says deploys are gated under enforcement.
- Open: w34-routine/351 (`api/objects_render.go:112`, `s3gw`), 353 (`agentsessions/repo_environment_builds.go:246`, `289`), 354 (`agentsessions/attachments.go:167`), 357 (`rollout/rollout.go:366`, `402`), 364's billing half (`apps/edge_cache.go:94`), 370 (`deploys/restart_wait.go:313`; a refusal would also be retried, `:347`).
- Not here: w34-routine/362 is fixed in code and owned by w36/m982, and custom domains belong to w33/m919.
- A billing flag per operation was proposed and dropped: the gate depends on the change (scale-down, turning features off and no-ops stay open), so the census lists call sites with their condition.
- **Choice on w34-routine/357, not a user decision:** ADR040 settles that the rollout stops, not what the save does. Default: save without rolling and return `rolloutError` where the field exists, refuse with 409 elsewhere. No record of Render's behavior was found; t001 looks, and Render's wins if found.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 2 (billing half), checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** billing reliability, and one answer per rule on every surface ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** an enforced workspace stops gaining compute and storage, whichever button or API it uses.
- **Why now:** 26 commit subjects since 2026-12-02 move or add a billing gate one entry point at a time, and nothing notices a path that never had one.
- **Render parity:** included: refusals change on REST, GraphQL and MCP.
