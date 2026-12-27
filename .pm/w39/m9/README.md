# w39 · m9 — Search finds environments, webhooks and sandbox groups, and filters by kind, as Render's does

**Worker:** worker39 **Goal:** every kind of resource bex has can be found from search and narrowed to one kind. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Add environments, webhooks and sandbox groups | 15m | — |
| [t002](t002.md) | Add Render's filter strip | 20m | t001 |
| [t003](t003.md) | Pasted sandbox and snapshot ids, and the two stream shortcuts | 15m | t001 |
| [t004](t004.md) | Render parity | 10m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 5m | t004 |
| [t006](t006.md) | Test coverage | 15m | t004 |
| [t007](t007.md) | Closeout | 5m | t005, t006 |

Render's search covers ten kinds with a filter strip. bex leaves out environments, webhooks and sandbox groups and has no filter.

## Definition of done

- On production, an environment, a webhook and a sandbox group are each found by name and open their page.
- The strip narrows results to one kind and behaves as Render's when a kind is empty.
- A pasted sandbox or snapshot id opens it.
- Log Streams and Metrics Stream open at their sections.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 3, with the headings, order and caps moved to w39/m7), filed by `/pm them to w39` the same day. An independent verifier re-checked it at `origin/main` `b18ecc03c1` against Render's public dashboard bundle (entry `index-D8BgFBVb.js`, chunk `index-C1TLYQNg.js`, read 2026-12-24 without signing in) and corrected it. Nobody watched a signed-in Render session; offsets below are into that chunk.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): the dashboard's search behaves as render.com's in every workspace.
- **Expected outcome:** Everything in the sidebar can be reached from search.
- **Why now:** Sandbox groups ship in every workspace but cannot be searched, and the strip needs w39/m7's headings.
- **Render parity:** Included. Dashboard only; no REST, GraphQL or MCP change is expected.
