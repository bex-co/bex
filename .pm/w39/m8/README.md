# w39 · m8 — A search result is a link that shows where it lives, when it last changed and its status

**Worker:** worker39 **Goal:** people can tell same-named resources apart in search and open several in new tabs. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Every result is a real link | 20m | — |
| [t002](t002.md) | Ctrl/Cmd-Enter opens the highlighted result in a new tab | 10m | t001 |
| [t003](t003.md) | Show placement, time and status, fresh each time search opens | 25m | t001 |
| [t004](t004.md) | Fit the columns on a desktop and a phone | 10m | t003 |
| [t005](t005.md) | Render parity | 5m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 5m | t005 |
| [t007](t007.md) | Test coverage | 20m | t005 |
| [t008](t008.md) | Closeout | 5m | t006, t007 |

What Render shows per kind (about 1636672-1642091):

| Kind | Placement | Time | Status |
| --- | --- | --- | --- |
| Service, cron job | project / environment, else "Ungrouped services" | `lastDeployedAt ?? updatedAt` | yes |
| Postgres, Key Value | same | `updatedAt` | yes |
| Environment group | same, else "—" | `updatedAt` | none |
| Build source | project, else "—" | `updatedAt` | none |
| Blueprint | none | last sync | from its list |
| Project, environment | "N services" | newest member's, else "Never" | rolled up |
| Shortcut | its description | none | none |

Render reads a row's status once when the row becomes visible, skips suspended resources and never polls.

## Definition of done

- On production, Ctrl/Cmd-click, middle click and Ctrl/Cmd-Enter open a result in a new tab with the search still open.
- Each row shows the placement, time and status in the table, as of opening the search.
- Leaving search open sends no requests.
- Rows fit at 390, 768 and 1280px, and axe passes.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 2), filed by `/pm them to w39` the same day. An independent verifier re-checked it at `origin/main` `b18ecc03c1` against Render's public dashboard bundle (entry `index-D8BgFBVb.js`, chunk `index-C1TLYQNg.js`, read 2026-12-24 without signing in) and corrected it. Nobody watched a signed-in Render session; offsets below are into that chunk.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): the dashboard's search behaves as render.com's in every workspace.
- **Expected outcome:** People open the right resource the first time, or several at once.
- **Why now:** Fuzzy matching (w39/m7) returns more similar names, which makes telling them apart matter more.
- **Render parity:** Included. Dashboard only; no REST, GraphQL or MCP change is expected.
