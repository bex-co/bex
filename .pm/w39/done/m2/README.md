# w39 · m2 — Live Metrics charts stay drawn while their window slides

**Worker:** worker39 **Goal:** a live tick updates charts, markers and the event timeline in place instead of flashing skeletons and rereading every event. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Charts keep their series when only the window moved — **DONE** | 45m | — |
| [t002](done/t002.md) | Event markers and the timeline stay, and a tick reads only recent events — **DONE** | 60m | — |
| [t003](done/t003.md) | Superseded metric and event windows leave the Apollo cache — **DONE** | 25m | t001, t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 25m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- A real-client page test across two ticks: the same SVG nodes stay connected, no skeleton appears, and hover, markers and timeline rows remain; the same for the datastore panel and the project view.
- A changed range, filter or resource never shows the old selection's data.
- A failed tick keeps the chart with a stale notice.
- With 450 events a tick sends one event request, late events still appear and expired ones leave.
- After 20 ticks cached windows stay at a fixed bound.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 2), filed by `/pmx them all to w39`. An adversarial verifier re-checked it at `origin/main` `12ae5d8f19` (2026-12-22) and reshaped it; the probe results below are theirs unless a line says inferred.
- **Goal linkage:** `docs/ADR008-vision.md`: usable first-party observability, with fewer reads on bex-api.
- **Expected outcome:** Watching a live range shows steady charts, and a busy service's tick costs one event request instead of up to 18.
- **Why now:** A new service opens on the 15-second range, so new users meet it first; `metric-section.tsx` already claims a refetch keeps the chart (w9-routine/m63), which new variables defeat.
- **Render parity:** Included. No recorded evidence says whether Render's charts stay drawn during a refresh, so claim no parity there without reading it. w4/m151 is the precedent for logs, which are not affected.

## Results (2026-12-22)

- **Charts.** `useHeldRead` holds a read's last answer while only the window's bounds move. Its key is every other variable plus `useLiveRange`'s new `windowKey`, because "every variable except start and end" alone would show one custom range's data under another. `useLastAnswer` did not fit: it holds no error, so the stale notice would vanish on the next tick. A refused read drops the chart (`isTransientReadError`, w39/m1).
- **Events.** `slidingEvents` replaces both event hooks' paging on Metrics: a tick reads from the newest event less five minutes, and every tenth tick reads the window whole. A whole read of 450 events is still 5 requests, so ten ticks cost 14 instead of 50. The Events tab keeps `useServiceEvents`, without the Metrics-only options.
- **Cache.** A window leaves the cache when a tick moves the last chart off it. Event reads stay out of the cache. A changed filter or a page left still leaves its last window behind, one per action, not per tick.
- **Also needed.** Event badges and lines, the timeline's day groups and the bars were keyed by position or by the newest event, so they remounted on every tick with the data held.
- **Definition of done, by test**, each failing with its fix reverted:
  - same charts, no skeleton, hover, markers and rows across two ticks on the three pages, another selection, a failed or refused tick, 20 ticks: `live-window.test.tsx`;
  - a shared window: `use-held-read.test.tsx`; bars: `svg-bar-chart.test.tsx`;
  - one request a tick with 450 events, late and expired events, the 2,000 cap: `sliding-events.test.ts`.
- **Parity.** No REST, GraphQL or MCP change. Render's bundle keeps the chart too, under an overlay bex does not draw: [w39/001](../../001.md).
