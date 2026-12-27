# w27 · m1143 — An action reads as available only where it works, and a new action without that check fails a test

**Worker:** worker27 **Goal:** what a client is told about an action is what the action then does. **Status:** done (2026-12-27)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Five actions stop reading as available where the verb refuses them — **DONE** | 45m | — |
| [t002](done/t002.md) | Apps and deploys check each action's row against its verb in one table each — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Key Value and Postgres do the same — **DONE** | 20m | t001 |
| [t004](done/t004.md) | An action nobody has compared with its verb fails a test — **DONE** | 25m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 10m | t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~2h45m**.

## Definition of done

1. Each of the five disagreements in t001, and the cron job's wrong reason, has a case that failed before its fix.
2. Every action id has a case that calls its real verb, or a test fails and names the id.
3. No case stubs a verb, and the reason is compared as well as ready or not.
4. Every intended difference carries its reason beside it.
5. The dashboard and mobile have a sentence for every reason a row can carry.

## What verification found (2026-12-26, at `a69e610f1d`)

- Ten pull requests since 2026-12-20 fixed a row that disagreed with its verb: #551 #562 #578 #580 #628 #635 #640 #655 #656 #666. Three landed on the last day.
- 51 `TestActionCapabilities_*` tests in 17 files compare parts of this. None asks for a case when an action is added.
- Rows and verbs were compared across plan, billing, suspension, role, protection, failed, upgrading, recovering and expired states. The five in t001 were the only unintended differences.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 5, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request (`/pmx`, 2026-12-27).
- **Goal linkage:** the API and the dashboard tell the truth about what a click will do ([ADR008](../../../../docs/ADR008-vision.md), [ADR006](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** five controls stop failing after the click, and the next disagreement fails a test.
- **Why now:** it is the class the bug-hunt routine fixed most often in the last two weeks, one row at a time.
- **Render parity:** included; the rows reach the dashboard and mobile through GraphQL.

## What shipped (2026-12-27)

`coretest.ActionTable` calls the real verb beside each row that `ActionCapabilities` gives, over a list of states and callers, and compares the reason too. Apps, deploys, Key Value, Postgres and `internal/api` each have one. Environment groups keep their role and protection matrix.

1. **Each case failed before its fix.** With the old sources, the tables fail on:
   - a cron job's shell with no payment method, and its wrong reason when nothing has been released;
   - a deploy, linked to a build source that never built or is gone;
   - Add Disk with a disk already there, with two instances and with autoscaling;
   - Restore while a restore runs;
   - Postgres `manage_credentials` for a connected app.

   The `internal/api` table found a sixth: Resume of a service whose build source never built. It is fixed too.
2. **Every action id has a case.** A new id in a scratch copy failed twice: Key Value's table named `flush_keys`, and `TestEveryActionPackageComparesItsRows` named a package that projects an action and has no table.
3. **No case stubs a verb, and the reason is compared.** A refusal the helper does not know agrees with no row, so a broken fixture does not pass for a refusal. Restart, Resume's deploy and a cron job's shell end in other packages, so `internal/api` compares them through the composed server.
4. **Every intended difference carries its reason** and the words the verb refuses with. They are a repeated Suspend or Resume, a deploy from an empty repository, a public Key Value store's allow list under billing enforcement, that list on an older store with persistence off, and connection info that is not written yet.
5. **Both clients have a sentence for every reason.** Five reasons are new, in 8 languages. A test in each client reads the list from `core/decision.go`.

**Checked by breaking it (t007):** one row and one verb gate in each of the six packages. Every table failed and named the action and the state. One break slipped through at first: an intended difference hid a verb that refused for another reason. It now has to name the verb's answer.

**Render (t005):** the verbs refuse as before. Render's docs also keep a disk off a cron job and off a service with several instances, and they give a cron job's shell a temporary instance. They do not say whether a second disk or a second restore is refused, and its dashboard in those states is unread ([ADR018](../../../../docs/ADR018/other-datastores-storage.md)).

**In the dashboard:** the Disk tab asks again when the disk, a restore or the scaling changes. Restart in the Manual Deploy menu follows its own row, so a live service whose build source has not built can still restart.
