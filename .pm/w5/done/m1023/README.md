# w5 · m1023 — A one-off job stays canceled across interrupted writes and concurrent reads

**Worker:** worker5 **Goal:** A stopped command records cancellation exactly once and preserves the run’s timestamps. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Persist cancellation intent with terminal-state protection — **DONE** | 40m | — |
| [t002](done/t002.md) | Reconcile termination and recover interrupted cancellations — **DONE** | 55m | t001 |
| [t003](done/t003.md) | Preserve completion timestamps and billing across concurrent reads — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 35m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- Race a read after deletion and interrupt the cancellation write. On recovery a canceled run stays canceled across list, get and retries. No false failure event is emitted.
- A genuine completion retains its original outcome. Lost jobs without a cancel still fail after the grace period, and a failed delete can be retried safely.
- Billing keeps the real start and the cancellation cutoff. An unstarted job bills zero.

## Source + Goal linkage

- **Source:** One-off jobs proposal 2, independently checked at `697d153f2f` after [w6/m998](../../../w6/done/m998/README.md). [Render’s cancellation endpoint](https://api-docs.render.com/reference/cancel-job) and [job states](https://api-docs.render.com/reference/list-job) distinguish canceled from failed. In `jobs/service.go`, Cancel deletes the AppJob before UpdateJobStatus. With PostgreSQL and a fake AppJob client, a GET after deletion of a three-minute-old run but before the write recorded failed. Cancel then returned 409. Failing the write produced the same false failure on the following read.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md#render-parity-first), pillars 1–3. [Render’s one-off jobs guide](https://render.com/docs/one-off-jobs) describes the customer contract. [ADR018](../../../../docs/ADR018/services-lifecycle.md) tracks it under One-off jobs (run a command).
- **Expected outcome:** A stopped command records cancellation exactly once and preserves the run’s timestamps.
- **Why now:** The two-minute missing-object grace has already expired on longer runs. An operator finalizer can finish before the next read and leave no cancellation evidence.
- **Render parity included.** Compare REST cancel, get and list, GraphQL, MCP, CLI and dashboard status. Render specifies manual termination and visible states. The recovery mechanism is a bex recommendation.
- **Out of scope:** The separate event policy for canceled runs and project log visibility (w6/264).
