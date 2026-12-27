# w39 · m7 — Search finds the names Render's does and lists them in Render's groups and order

**Worker:** worker39 **Goal:** an abbreviated or half-remembered name finds its resource, under Render's headings, newest first. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Match names with fuzzysort at Render's threshold, and keep bex's literal matches for the rest | 20m | — |
| [t002](t002.md) | Show Render's headings in Render's order, newest first in each | 20m | t001 |
| [t003](t003.md) | Cap each group as Render does, with Show all | 10m | t002 |
| [t004](t004.md) | Render parity | 5m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 5m | t004 |
| [t006](t006.md) | Test coverage | 15m | t004 |
| [t007](t007.md) | Closeout | 5m | t005, t006 |

Render's search is fuzzy on names and groups results by kind, newest first. bex keeps literal substrings in two groups with a fixed order. The first draft of this item said Render puts an exact name first; the verifier read the code and found that the rank only picks which 50 results stay.

## Definition of done

- On production, `stapi`-style abbreviations find their service, and `cat`-style scattered letters do not.
- Results sit under Render's headings in Render's order, newest first inside each.
- A heading with more than 50 matches shows 50 and "Show all N"; a type matched only by a kind word shows 8.
- Partial ids, original names, build source details and translated kind words still match.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 1, with the grouping, order and caps moved here from item 3), filed by `/pm them to w39` the same day. An independent verifier re-checked it at `origin/main` `b18ecc03c1` against Render's public dashboard bundle (entry `index-D8BgFBVb.js`, chunk `index-C1TLYQNg.js`, read 2026-12-24 without signing in) and corrected it. Nobody watched a signed-in Render session; offsets below are into that chunk.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): the dashboard's search behaves as render.com's in every workspace.
- **Expected outcome:** People reach a resource without remembering its exact name, and large workspaces get a readable list.
- **Why now:** w39/m8, w39/m9 and w39/003 change the same file and build on this list, so it goes first.
- **Render parity:** Included. Dashboard only; no REST, GraphQL or MCP change is expected.
