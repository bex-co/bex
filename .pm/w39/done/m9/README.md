# w39 · m9 — Search finds environments, webhooks and sandbox groups, and filters by kind, as Render's does

**Worker:** worker39 **Goal:** every kind of resource bex has can be found from search and narrowed to one kind. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add environments, webhooks and sandbox groups — **DONE** | 15m | — |
| [t002](done/t002.md) | Add Render's filter strip — **DONE** | 20m | t001 |
| [t003](done/t003.md) | Pasted sandbox and snapshot ids, and the two stream shortcuts — **DONE** | 15m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 10m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 5m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 15m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 5m | t005, t006 |

Render's search covers ten kinds with a filter strip. bex leaves out environments, webhooks and sandbox groups and has no filter.

## Definition of done

- On production, an environment, a webhook and a sandbox group are each found by name and open their page.
- The strip narrows results to one kind and behaves as Render's when a kind is empty.
- A pasted sandbox or snapshot id opens it.
- Log Streams and Metrics Stream open at their sections.
- `cd dashboard && yarn lint && yarn test` passes.

## As shipped (2026-12-26)

- The lists and rows are in `dashboard/src/common/components/dashboard-layout/use-search-resources.tsx`, the strip in `search-filter.tsx`. The environments come from the placement read the search already makes. Webhooks and sandbox groups add two reads per opening, and nothing polls.
- The bundle was read again (entry `index-D8BgFBVb.js` and the tab control, id and status chunks, through the page's import map). The differences bex keeps are in [search-shortcuts.md](../../../../docs/render-artifacts/search-shortcuts.md).
- `bex.co/docs/platform/build-sources` exists now, so the Build Sources docs shortcut shipped too. The Sandboxes docs page still answers 404.
- Checked in Chrome on Linux against the offline API with three webhooks added to its answers, at 390 and 1280px: the strip, a click on a kind and the arrow keys after it, a pasted id's row, and "otel" + Enter landing on `/observability#metrics-stream`.

## Seen on production (2026-12-27)

**Unblocked and closed 2026-12-27.** The gate cleared: pin `462788f51039` carries `81a5c0d440` (`git merge-base --is-ancestor`). Walked in Chrome on Linux as the QA user in workspace `bex`. The one thing made there was the webhook `qa-20261227-m9-hook` (disposable), created disabled so it sent nothing, then deleted; its page now says it does not exist.

1. Each new kind is found by name and opens its page: `production` lists the four environments and "CRM / Production" opened its own; part of its name opened the webhook, and part of its name the sandbox group `qa-m311-cli-walk`. The word `sandbox` lists the group too.
2. The strip:
   - It is hidden for an empty search and for a query without results. A kind without matches is disabled.
   - Webhooks, then Environments, each showed that kind alone, with focus still in the field. The arrow keys moved through the four environments only, and Enter opened the selected one.
   - With Environments chosen, `loki` showed All, and `production` went back to Environments.
   - On the tabs, Right and Left wrap and skip disabled ones, Enter opens no result, and Down returns to the field.
   - Clearing the query removed the strip, and the next query started on All.
   - At 390 px it scrolls sideways to the chosen tab; at 768 and 1280 px it fits. The page never overflows, and axe finds no violation in the dialog at any of the three.
3. A sandbox's id, pasted with spaces around it, offered "Open sandbox" and opened that sandbox's drawer; 23 characters of it found nothing.
4. A snapshot's id offered "Open snapshot" and went to `/sandbox-snapshots/<id>`. The workspace has no snapshot, and making one needs a running, billed sandbox, so **no real snapshot was opened in this walk**. An id that does not exist said "Snapshot not found", and with a made-up snapshot in the browser's copy of the answers the group's Snapshots page opened with its drawer. w1/m658's production walk opened a real one from the same address.
5. `otel` and Enter landed on `/observability#metrics-stream`, `log streams` on `#log-streams`, each with its section in view.
6. `yarn lint` and `yarn test` pass in CI's dashboard-test run at `17fedf4f84`; `dashboard/` has not changed since.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 3, with the headings, order and caps moved to w39/m7), filed by `/pm them to w39` the same day. An independent verifier re-checked it at `origin/main` `b18ecc03c1` against Render's public dashboard bundle (entry `index-D8BgFBVb.js`, chunk `index-C1TLYQNg.js`, read 2026-12-24 without signing in) and corrected it. Nobody watched a signed-in Render session; offsets below are into that chunk.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): the dashboard's search behaves as render.com's in every workspace.
- **Expected outcome:** Everything in the sidebar can be reached from search.
- **Why now:** Sandbox groups ship in every workspace but cannot be searched, and the strip needs w39/m7's headings.
- **Render parity:** Included. Dashboard only; no REST, GraphQL or MCP change is expected.
