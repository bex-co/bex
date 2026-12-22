# w39 · m1 — A failed background refresh keeps the loaded page on screen

**Worker:** worker39 **Goal:** one failed poll no longer replaces a loaded page with an error screen or drops what the user was typing. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Settle one retention rule for by-id reads and extend `useLastAnswer` to carry it | 35m | — |
| [t002](t002.md) | The seven detail hooks keep their resource, with a "couldn't refresh" notice | 50m | t001 |
| [t003](t003.md) | Overview and environment lists keep their rows when a poll fails | 40m | t001 |
| [t004](t004.md) | Global search says when some resources could not be loaded | 20m | — |
| [t005](t005.md) | Render parity | 20m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 25m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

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
