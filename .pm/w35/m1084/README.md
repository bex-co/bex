# w35 · m1084 — A service's linked environment groups show read-only variable and file tables with Show secret, Copy value and View secret file, as Render's do

**Worker:** worker35 **Goal:** a service's Environment page shows every linked group's variables and secret files in read-only tables whose values can be revealed and copied, as Render's does, so a service's whole configuration can be inspected from its own page **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read each linked group's variables and files on the service page, gated by the viewer's value permission | 45m | — |
| [t002](t002.md) | Read-only variables table per linked group: masked values, Show secret, Copy value, Show more from 10 rows | 60m | t001 |
| [t003](t003.md) | Read-only files table with View secret file | 45m | t002 |
| [t004](t004.md) | Ledger: the ADR018 Environment row, and w1/m701's note points here | 15m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- Each linked group on a service's Environment page shows its variables and secret files in read-only tables.
- A member allowed to view values reveals and copies every value and opens every file; a member who is not allowed sees masked values with the server's reason.
- Lists of 10 or more collapse behind Show more, and nothing in these tables is editable.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files): an audit of Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10), re-verified by hand at `origin/main` `ad55de5347`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a service's whole configuration, its own and its groups', can be inspected and copied from its own page.
- **Why now:** the most-used Environment page hides every linked value; the board noted it (`.pm/w1/blocked/m701/README.md`) but never filed it, and there is no sign-off.
- **Related:** w36/m921 (open) owns which keys may see env values; w1/m701 (blocked) owns the OIDC recommendation on the same page.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10): linked-group cards with `editable:!1`; `Show secret`, `Copy value` (`evcommon-B_DuTmUC.js`); `View secret file` (`VariablesActionButtons-C_gJGRzk.js`).
- bex: `dashboard/src/features/services/components/env-groups-panel.tsx:657-698` renders key badges only.
