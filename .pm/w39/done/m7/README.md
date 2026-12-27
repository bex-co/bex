# w39 · m7 — Search finds the names Render's does and lists them in Render's groups and order

**Worker:** worker39 **Goal:** an abbreviated or half-remembered name finds its resource, under Render's headings, newest first. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Match names with fuzzysort at Render's threshold, and keep bex's literal matches for the rest — **DONE** | 20m | — |
| [t002](done/t002.md) | Show Render's headings in Render's order, newest first in each — **DONE** | 20m | t001 |
| [t003](done/t003.md) | Cap each group as Render does, with Show all — **DONE** | 10m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 5m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 5m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 15m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 5m | t005, t006 |

Render's search is fuzzy on names and groups results by kind, newest first. bex keeps literal substrings in two groups with a fixed order. The first draft of this item said Render puts an exact name first; the verifier read the code and found that the rank only picks which 50 results stay.

## Definition of done

- On production, `stapi`-style abbreviations find their service, and `cat`-style scattered letters do not.
- Results sit under Render's headings in Render's order, newest first inside each.
- A heading with more than 50 matches shows 50 and "Show all N"; a type matched only by a kind word shows 8.
- Partial ids, original names, build source details and translated kind words still match.
- `cd dashboard && yarn lint && yarn test` passes.

## As shipped (2026-12-26)

- The bundle was read again on 2026-12-26 (entry `index-D8BgFBVb.js`, through the page's import map); every rule above holds. Render also cuts Shortcuts to 8 for a query, and so does bex.
- `search-matching.ts` holds the rules and `global-search-dialog.tsx` one row shape for every kind. `fuzzySearch` (`dashboard/src/common/lib/fuzzy-search.ts`) is Render's shared helper, which the Datastore URL picker uses too.
- An empty query still finds everything, under the same headings and the 50 limit, until w39/003.

## Seen on production (2026-12-27)

**Unblocked and closed 2026-12-27.** The gate cleared: pin `462788f51039` carries `3ac7efdf9f`. Walked in Chrome as the QA user in workspace `bex`, at 1280 and 375 px, changing nothing there.

1. `edash` lists `eden-dash-v3` alone, `twcrm` lists `twenty-crm` alone, and `mtk` finds nothing. `cat` does not match by name; it lists `metrics-loki-gateway` because that service's id contains "cat", which is bex's literal id match (w6/m50).
2. **This step changed.** It asked an empty search to list every heading. The pin also carries w39/003 (`686ace7bb4`), after which an empty search shows recent searches, or "Search for anything" when there are none, as Render's does. The QA user had none and saw that. The order was checked on the typed query `e` instead: Shortcuts, Services, Projects, Environments, Environment Groups, Blueprints, Sandbox Groups, each dated heading newest first. Webhooks and Build Sources had no match, so their headings were hidden.
3. `service` mixes services, Postgres and Key Value newest first: `beancount-forum-redis` and three databases sit above the older `beancount-forum`.
4. `web service` lists 8 web services, without a button.
5. The workspace has too few resources for the 50 limit, so the walk added 60 made-up services to the browser's copy of the services answer. `padded` listed 50 with "Show all 60 services" (in Chinese, the account's language). Enter on the button listed all 60 and opened nothing, and a new query went back to 50.
6. A full id and ten characters of one find `metrics-loki`, `block-eden-mono` finds the renamed `eden-dash-v3`, and `数据库` finds the four Postgres databases. The workspace has no build source; `global-search-dialog.test.tsx` covers its details.
7. `yarn lint` and `yarn test` pass in CI's dashboard-test run at `17fedf4f84`.

Found on the way and filed as w39/005: after some query changes the list stays scrolled past its first, selected row.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 1, with the grouping, order and caps moved here from item 3), filed by `/pm them to w39` the same day. An independent verifier re-checked it at `origin/main` `b18ecc03c1` against Render's public dashboard bundle (entry `index-D8BgFBVb.js`, chunk `index-C1TLYQNg.js`, read 2026-12-24 without signing in) and corrected it. Nobody watched a signed-in Render session; offsets below are into that chunk.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): the dashboard's search behaves as render.com's in every workspace.
- **Expected outcome:** People reach a resource without remembering its exact name, and large workspaces get a readable list.
- **Why now:** w39/m8, w39/m9 and w39/003 change the same file and build on this list, so it goes first.
- **Render parity:** Included. Dashboard only; no REST, GraphQL or MCP change is expected.
