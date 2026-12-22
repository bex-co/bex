# w39 · m2 — Live Metrics charts stay drawn while their window slides

**Worker:** worker39 **Goal:** a live tick updates charts, markers and the event timeline in place instead of flashing skeletons and rereading every event. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Charts keep their series when only the window moved | 45m | — |
| [t002](t002.md) | Event markers and the timeline stay, and a tick reads only recent events | 60m | — |
| [t003](t003.md) | Superseded metric and event windows leave the Apollo cache | 25m | t001, t002 |
| [t004](t004.md) | Render parity | 20m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 25m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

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
