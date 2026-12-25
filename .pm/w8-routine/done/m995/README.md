# w8-routine · m995 — The weekly `render-dashboard-ops` job fails when a fragment or enum bex mirrors from Render's dashboard bundle gains or loses a field or a value

**Worker:** worker8 **Goal:** the job that reads Render's dashboard bundle every Monday also compares a short ledger of the GraphQL fragments and enums bex mirrors. It fails when a listed fragment gains or loses a field or leaves the bundle, or when no enum in the bundle has exactly a listed enum's values. Each failure names the ledger row, what changed, and the bex item that mirrors it. A month like the one between 2026-11-26 and 2026-12-24, when `sandboxLifecycleEventFields` gained `source` and a new `trigger` enum while `sandboxEvents` kept its name, then turns the job red on the first Monday. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The parser reads every named fragment's selection as field paths and every string enum's values, and `list` prints both — **DONE** | 1h | — |
| [t002](done/t002.md) | `dashboard-operations.md` lists the fragments and enums bex mirrors from `sandboxEvents`, and `check` fails when one drifts, naming the row and its pointer — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Simplify — **DONE** | 15m | t002 |
| [t004](done/t004.md) | Test coverage — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Closeout — **DONE** | 10m | t003, t004 |

Total: **5 tasks, about 3h10m**.

## Definition of done

1. `scripts/render-dashboard-ops.sh list` prints every named fragment in the bundle (name, type condition, field paths, chunk families) and every TypeScript string enum (values, chunk families), beside the operations, flags and URLs. A bundle in which it reads no fragment or no enum fails with a message naming what it could not find, as the other parsers do.
2. [`docs/render-artifacts/dashboard-operations.md`](../../../../docs/render-artifacts/dashboard-operations.md) has a Fragment table and an Enum table. Together they list the fragments bex mirrors from `sandboxEvents`: `allSandboxEvents`, `sandboxEventFields`, `sandboxLifecycleEventFields`, `sandboxExecutionEventFields` and `sandboxSnapshotEventFields`, each with its selection. They also list the enums read by `sandboxEventFields.outcome`, `sandboxLifecycleEventFields.lifecycleType`, `sandboxLifecycleEventFields.trigger` and `sandboxLifecycleEventFields.source`, with their values. Each row's pointer names the bex item that mirrors it. The file's prose says what is compared, and that the job never compares a fragment bex does not mirror.
3. `scripts/render-dashboard-ops.sh check` fails in three cases: a listed fragment gains or loses a field path, a listed fragment leaves the bundle, or no enum in the bundle has exactly a listed enum's values. Each failure names `file:line`, the paths or values gained and lost (for an enum, against the bundle's closest enum, given as a hint), and the row's pointer. A change of field order or whitespace is no drift, and neither is a fragment or enum that Render adds and the ledger does not list.
4. The job passes on Render's bundle of the day with the new rows. It is run once by hand, and the entry and chunk count go in the ledger's read line.
5. `scripts/render-dashboard-ops.test.sh` has checks for each failure in 3 and for each malformed-row rule. It replays the 2026-11-26 → 2026-12-24 change: a ledger with the 2026-11-26 rows, read against a bundle shaped like today's, fails on `source` and on the trigger enum. It also extends the committed-ledger check to the new tables. Each check fails with its code reverted.

## Findings from triage (2026-12-25, Render's bundle `index-D8BgFBVb.js`, 517 chunks)

- **Fragments.** The crawl holds 156 named fragments, each defined in one chunk only, and every one parses with `root_fields`. They are `gql` template literals that interpolate the fragments they spread after the closing brace (`${on}`). In chunk `deploy-DuqaG330.js`, `allSandboxEvents` is `{ ...sandboxEventFields ...sandboxLifecycleEventFields ...sandboxExecutionEventFields ...sandboxSnapshotEventFields }`, and `sandboxLifecycleEventFields` is `{ lifecycleType trigger source user { id email avatarDownload { url } } }`. `root_fields` (`scripts/lib/render_dashboard_ops.py:287`) returns only the top-level fields and skips nested selections, so the field paths (`user.avatarDownload.url`) need a recursive reader.
- **Enums have no names.** The crawl holds 165 TypeScript string enums that `ENUM_BODY` (`:457`) reads, with 146 distinct value sets. GraphQL codegen's enums sit in the `git-*` chunks, each key equal to its value (`or=function(e){return e.API=`API`,e.CLI=`CLI`,…,e}({})`), and minification drops the type's name. So an enum row is keyed by the fragment field that reads it (`sandboxLifecycleEventFields.trigger`) and found in the bundle by its value set.
- **Exact match, not nearest.** The 2026-11-26 trigger enum, `SDK CLI API DASHBOARD IDLE_TIMEOUT SYSTEM`, shares four values with today's source enum and two with today's trigger enum. A nearest-match rule would have compared the old row with the wrong enum. So a row holds only when some enum in the bundle has exactly its values. Otherwise it fails, and the closest enum (most shared values) appears only as a hint in the message.
- **The ledger reader refuses other tables.** `read_ledger` turns any row outside an Operation or Flag table into a problem (`:1434`), so the new headers have to be taught to it. `scripts/render-ledger-owners.py` judges every table that has Disposition and Pointer columns (`:60`). A Fragment or Enum table without a Disposition column stays out of that check, and needs no disposition: every row is mirrored by definition.
- **The committed-ledger check** (`scripts/render-dashboard-ops.test.sh:300-323`) builds a bundle from the committed rows. It has to emit the listed fragments and enums too, or it fails as soon as the tables land.
- **Where the job runs:** `render-dashboard-ops` in `.github/workflows/render-schema-drift.yml:88` (Mondays); the tests in `.github/workflows/scripts.yml:228`.

## Closeout (2026-12-25)

Each point of the definition of done, read on Render's bundle of 2026-12-25 (entry `index-D8BgFBVb.js`, 517 chunks):

1. `scripts/render-dashboard-ops.sh list` prints 156 fragments (name, type, one-line selection, field paths, chunk families) and 146 enums (values, chunk families) beside the 738 operations, 34 flags and 395 URLs. A bundle with no fragment or no enum fails naming what to update ("found no named GraphQL fragment in … chunks; … update FRAGMENT", "found no TypeScript string enum …; … update ENUM_BODY"), checked by the fixture tests.
2. [dashboard-operations.md § Fragments and enums bex mirrors](../../../../docs/render-artifacts/dashboard-operations.md#fragments-and-enums-bex-mirrors) has the Fragment table (`allSandboxEvents`, `sandboxEventFields`, `sandboxExecutionEventFields`, `sandboxLifecycleEventFields`, `sandboxSnapshotEventFields`) and the Enum table (`sandboxEventFields.outcome`, `sandboxLifecycleEventFields.lifecycleType`, `.source`, `.trigger`), each pointing at the bex item that mirrors it, and prose on what is compared and that an unlisted shape never is.
3. `check` fails a listed fragment that gains or loses a path or leaves, and a listed enum no bundle enum matches exactly, quoting `file:line`, the paths or values gained and lost (for an enum, against the closest enum, as a hint) and the pointer. Reordered selections and enum members, and unlisted fragments and enums, pass ([t004](done/t004.md)).
4. Run by hand on 2026-12-25: `scripts/render-dashboard-ops.sh check` exits 0, "the 5 fragments and 4 enums bex mirrors match: 738 operations, 34 flags, 395 URLs, 156 fragments and 146 enums in 517 chunks (entry index-D8BgFBVb.js)". The ledger's read line records it. Three gone URL rows in `dashboard-routes.md` that turned the job red on that bundle before this change were dropped in `a8f836d793`.
5. `bash scripts/render-dashboard-ops.test.sh` passes, with each failure and malformed-row rule checked, the 2026-11-26 → 2026-12-24 replay failing on exactly `source` and the trigger enum, and the committed-ledger check emitting the new tables. Each spot-checked mutation turned at least one check red ([t004](done/t004.md)).

## Source + Goal linkage

- **Source:** promoted from [w8-routine/507](../507.md) on 2026-12-25 by `/loopx w8-routine`. w8-routine/m992/t006 filed that note after w8-routine/495 found, by reading the chunk by hand, that Render's `sandboxEvents` shape had changed a month earlier.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Every customer-facing behavior keeps matching render.com only if bex sees when Render changes it. This job is how the parity effort learns about dashboard-only changes ([dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md)).
- **Expected outcome:** a field or enum value that Render adds to or removes from a shape bex mirrors turns the Monday job red, naming the bex item to reopen, instead of waiting for someone to reread the bundle. Unrelated fragments stay out of it, so the job does not fail on pages bex does not mirror.
- **Why now:** bex answered the old `sandboxEvents` shape for about a month (w8-routine/495). Since w8-routine/m992 and w8-routine/m994, bex's lifecycle events and the drawer's fold copy Render's enums value by value, so a value Render adds would reach users as a blank label or a missing card.
- **Render parity is omitted** because nothing a user meets changes: a CI job, its fixtures and a ledger. No REST, GraphQL, MCP, CLI or dashboard surface changes.
