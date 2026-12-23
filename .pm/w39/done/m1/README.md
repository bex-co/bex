# w39 · m1 — A failed background refresh keeps the loaded page on screen

**Worker:** worker39 **Goal:** one failed poll no longer replaces a loaded page with an error screen or drops what the user was typing. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Settle one retention rule for by-id reads and extend `useLastAnswer` to carry it — **DONE** | 35m | — |
| [t002](done/t002.md) | The seven detail hooks keep their resource, with a "couldn't refresh" notice — **DONE** | 50m | t001 |
| [t003](done/t003.md) | Overview and environment lists keep their rows when a poll fails — **DONE** | 40m | t001 |
| [t004](done/t004.md) | Global search says when some resources could not be loaded — **DONE** | 20m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

- For each of the seven detail hooks, a timer-driven 502 and a GraphQL null root keep the loaded data; not-found, forbidden and unauthenticated still replace the page.
- A layout test shows a typed draft surviving a failed poll with no unmount, and the notice clearing on the next good poll.
- Changing the id or the workspace never shows the previous resource.
- Overview keeps its rows, with a notice, when one list or every list fails.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 1), filed by `/pmx them all to w39`. An adversarial verifier re-checked it at `origin/main` `12ae5d8f19` (2026-12-22) and reshaped it; the probe results below are theirs unless a line says inferred.
- **Goal linkage:** `docs/ADR008-vision.md`: the dashboard is the platform's human surface, and a short network fault must not cost the user their work.
- **Expected outcome:** A Wi-Fi change, laptop wake or API blip leaves pages, dialogs, drafts and an open Shell in place.
- **Why now:** It is the most damaging defect the audit found, and earlier fixes took it one page at a time (w4/138, w4/m227, w4/262). It is infrequent: w3-routine/m244 counted 12 edge 502/503s in about 129k requests over three days.
- **Render parity:** Included: the pages' visible error behaviour changes. **Main risk:** showing data after access is revoked, which t001 and its tests must rule out.

## Results (2026-12-22)

- **The rule.** `useKeptAnswer` (`dashboard/src/common/hooks/use-last-answer.ts`) wraps a polled `useQuery` that sets `errorPolicy: "none"`: Apollo then keeps the data beside the error, for the same variables only, and caches no null. The seven by-id reads cannot answer partial errors (`gqlutil.Field` never returns one; `repoEmptyResolve` swallows its own; an agent session's `childCount` is non-null, so its failure empties the whole root). `isTransientReadError` (`resource-read-state.ts`) decides: network faults, 5xx, throttling, timeouts, `*_UNAVAILABLE` and uncoded errors keep the answer; every other coded answer, a 401 and a 403 replace it, stay replaced through a later outage, and leave the cache. `ownDeleteActive()` is unchanged.
- **Also needed.** Other reads of the same root fields (storage, allow lists, queue, eviction policy, …) and a hover preload of the open page could cache a GraphQL null over the page, so they use "none" too. `awaitRefetchQueries` rejects a committed write when such a query cannot refetch, so the deploy, restart and org workspace writes go through `refetchAfterWrite`.
- **Remaining polling hooks.** All but the exemptions in `kept-answer-invariant.test.ts` use the rule; each exemption carries its reason there (Logs by w4/830, Metrics for w39/m2, the rest already keep their answer).
- **Definition of done, by test** (nine reversions tried one at a time, each caught by its test; the changed-id case comes from Apollo and was not reverted):
  - seven hooks, transient and refused answers, changed id: `use-kept-answer.test.tsx`;
  - typed draft, no unmount, notice clears: `service-detail-failed-poll.test.tsx`;
  - Overview with one list and every list failing: `home-page-failed-poll.test.tsx`;
  - ⌘K: `global-search-dialog.test.tsx`; a new unprotected poller: `kept-answer-invariant.test.ts`;
  - preload and committed writes: `service-detail-preload.test.ts`, `refetch-after-write.test.tsx`.
- **Workspace.** A by-id read resolves its own workspace, so it has no workspace key; lists are keyed by the workspace in their variables.
- **Parity.** No REST, GraphQL or MCP change. The notice is recorded in `docs/ADR018/bex-ahead-of-render.md` and `docs/render-artifacts/resource-not-found.md`; how Render's own page looks after a failed refresh was not seen live.
