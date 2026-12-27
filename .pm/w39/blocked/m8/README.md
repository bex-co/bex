# w39 · m8 — A search result is a link that shows where it lives, when it last changed and its status

**Worker:** worker39 **Goal:** people can tell same-named resources apart in search and open several in new tabs. **Status:** blocked (t001–t007 done; t008 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Every result is a real link — **DONE** | 20m | — |
| [t002](done/t002.md) | Ctrl/Cmd-Enter opens the highlighted result in a new tab — **DONE** | 10m | t001 |
| [t003](done/t003.md) | Show placement, time and status, fresh each time search opens — **DONE** | 25m | t001 |
| [t004](done/t004.md) | Fit the columns on a desktop and a phone — **DONE** | 10m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 5m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 5m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 20m | t005 |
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

## As shipped (2026-12-26)

- The option is the link (`dashboard/src/common/components/dashboard-layout/search-result-item.tsx`), with no `onSelect` and `preload={false}`: hovering rows would run their routes' loaders. `Command` turns Enter into a click on the selected link.
- The list hooks take `refresh`. `useWorkspacePlacement` also reads the projects, so a warm opening sends seven reads; with nothing cached `Projects` is an eighth.
- A docs shortcut now leaves the search open, as Render's `_blank` shortcuts do.
- The rows were read again in the bundle (entry `index-D8BgFBVb.js`; the chunk named below is gone, and its offsets hold in the entry). Every row of the table above holds. bex's differences are in [search-shortcuts.md](../../../../docs/render-artifacts/search-shortcuts.md).
- Checked in Chrome on Linux against the offline API, with 64 more services added to its answers: Ctrl-click, middle click and Ctrl-Enter open one new tab and keep the query and focus; Escape then returns focus to the Search button; a plain click and Enter add one history entry; a service suspended between two openings shows as Suspended; 35 seconds open sent the same requests as 35 seconds closed; nothing overflows at 390, 768, 800 and 1280px. The headings and "Show all 60 services" of w39/m7 draw and work.
- Not checked: Cmd on a Mac. The code treats it as Ctrl, and the tests cover both.

## Left to do on production

Signed in as the QA user in workspace `bex`, press ⌘K.

1. Ctrl-click, middle-click and Ctrl-Enter a service: each opens a new tab, and the search and its query stay.
2. Compare a service, a Postgres, an environment group, a Blueprint and a project with the table above.
3. Look at 390, 768 and 1280px.
4. Then close t008.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 2), filed by `/pm them to w39` the same day. An independent verifier re-checked it at `origin/main` `b18ecc03c1` against Render's public dashboard bundle (entry `index-D8BgFBVb.js`, chunk `index-C1TLYQNg.js`, read 2026-12-24 without signing in) and corrected it. Nobody watched a signed-in Render session; offsets below are into that chunk.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): the dashboard's search behaves as render.com's in every workspace.
- **Expected outcome:** People open the right resource the first time, or several at once.
- **Why now:** Fuzzy matching (w39/m7) returns more similar names, which makes telling them apart matter more.
- **Render parity:** Included. Dashboard only; no REST, GraphQL or MCP change is expected.
