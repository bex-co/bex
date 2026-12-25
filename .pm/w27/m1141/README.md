# w27 · m1141 — Eight dashboard pages and their loading frames draw from one layout

**Worker:** worker27 **Goal:** a section added to one of these pages appears in its loading frame by itself, and forgetting it fails a test. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A shared way to draw a page and its loading frame from one section list | 1h15m | — |
| [t002](t002.md) | A service's Shell, Environment and Metrics pages share their loading frame | 2h | t001 |
| [t003](t003.md) | Environment group detail and the Postgres and Key Value create pages share their loading frame | 1h45m | t001 |
| [t004](t004.md) | Workspace Settings and Billing share their loading frame | 1h15m | t001 |
| [t005](t005.md) | Delete the replaced frames, and stop the skeleton file from growing | 30m | t002, t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 45m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, ~8h30m**.

## Definition of done

1. On a service's Shell, Environment and Metrics, an environment group, the Postgres and Key Value create pages, Workspace Settings and Billing, the loading frame and the ready page have the same sections in the same order (tests).
2. The eight pages were compared side by side, loading and ready, at 390px and 1440px, and the result is recorded.
3. Adding a section to one of these pages alone fails a test.
4. `dashboard/src/common/components/route-skeletons.tsx` has at most 4,000 lines (5,071 on 2026-12-24) and a test that keeps it from growing.
5. The frames still paint on a cold load, and the client's first download grows by no more than 2 KB compressed.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 5.
- **Evidence:** `route-skeletons.tsx` is a second, hand-written layout that grew by 130% in under three months, and feature directories hold another 9,880 lines of frames. By an estimate from titles, at least 30 closed board items fixed a loading frame that did not match its page. [w5/m124](../../w5/done/m124/README.md) shows that one list works.
- **Goal linkage:** the dashboard feels like Render's, with no layout jump on navigation ([ADR018](../../../docs/ADR018-render-parity.md)).
- **Expected outcome:** changing one of these pages no longer means editing a second layout.
- **Why now:** every parity change to a page is made twice today, and the file grows with each.
- **Risk:** a frame that moves into a lazy chunk never paints on a cold load ([w3-routine/066](../../w3-routine/done/066.md)). A shared layout has to stay small enough for the route's reference file.
- **Render parity applies:** the pages are user-facing.
