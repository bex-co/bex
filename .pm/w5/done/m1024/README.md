# w5 · m1024 — Filtered job lists reflect the current run before pagination

**Worker:** worker5 **Goal:** A poll returns jobs matching their observed status and time bounds, with a usable next cursor. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Refresh relevant unfinished commands before applying mutable filters — **DONE** | 45m | — |
| [t002](done/t002.md) | Fill result pages and advance the cursor over the right jobs — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 25m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 35m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

## Definition of done

- On independent first reads, a command that just finished matches its new status and finish bounds, and disappears from running. A just-started run matches its start bounds. No prior GET or background pass is needed.
- With limit 1 and alternating matches, return the right first and subsequent rows in deterministic order without gaps or duplicates for a stable set. Restrict work to authorized service commands.

## Source + Goal linkage

- **Source:** One-off jobs proposal 3, independently checked at `697d153f2f` after [w6/m998](../../../w6/done/m998/README.md). [Render’s list operation](https://api-docs.render.com/reference/list-job) filters by status and times. `store.ListJobs` applies predicates and the page limit before `jobs.Service.listFetched` refreshes each selected row. With PostgreSQL and a fake AppJob client, a newer finished command still stored as running was missing from succeeded and finishedAfter reads. A running request with limit 1 returned that succeeded job instead of the older running job.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md#render-parity-first), pillars 1 and 3. [Render’s one-off jobs guide](https://render.com/docs/one-off-jobs) describes the customer contract. [ADR018](../../../../docs/ADR018/services-lifecycle.md) tracks it under One-off jobs (run a command).
- **Expected outcome:** A poll returns jobs matching their observed status and time bounds, with a usable next cursor.
- **Why now:** A migration poll can miss success until a GET or background sync happens. Adding adapter arguments in w6/263 would otherwise spread the same issue.
- **Render parity included.** Exercise the REST filters and check all existing GraphQL, MCP, CLI and dashboard list call paths. Keep the current authorization order.
- **Out of scope:** New adapter arguments (w6/263), cursor authorization (w34-routine/157), inverted bounds (w34-routine/159) and role policy (w34-routine/256).
