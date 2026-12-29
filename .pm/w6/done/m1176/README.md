# w6 · m1176 — A service, Postgres or Key Value keeps the name its owner typed, as Render's does

**Worker:** worker6 **Goal:** bex stores, compares and answers a service's, a Postgres's and a Key Value's name exactly as it was typed, one of spaces, a padded one, a long one and one with control characters included, and each place that prints a name escapes or shortens it there. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api keeps, compares and derives from a name as typed, and refuses only an empty one — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Mails, pushes, invoices, log streams, metrics streams, the audit log and Blueprint claims cope with any name — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The dashboard sends a name as typed, shows something to click for a blank one, and lets its owner delete it — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | The CLI's text output and the mobile app print any name safely — **DONE** | 45m | t001 |
| [t005](done/t005.md) | ADR018, ADR006, ADR009, ADR020 and the CLI checklist record the rule — **DONE** | 20m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- `TestPGRenderNamesAreKeptAsTyped` (`lego/backend/internal/api`) passes: through the composed server and its store it pins, for a static site, a Postgres and a Key Value, the create's 201 for `" "`, `" parity-probe "`, 101 `a`s, a tab and a newline, an escape sequence, markup and 300 characters; the name as typed on the create, the read and the list; `?name=` matching the exact text; the 409 for a name in use; a rename that moves neither slug, URL nor `databaseName`; and an empty rename refused.
- ADR018 § API contract's row "Create refusals beside the region" says bex matches, and records the empty rename as the one signed-off difference.
- In a browser at 1440 px and 390 px, a service named `" "` can be opened, read and deleted from the dashboard.

## Source + Goal linkage

- **Source:** promoted from [w6/465](../465.md) by `/loopx w6` on 2026-12-29. That note holds Render's answers, read live on 2026-12-28, and the choice: bex keeps every name but an empty one as typed, and an empty rename stays refused on all three kinds. It splits because the name reaches four products (bex-api, the dashboard, the CLI, the mobile app) and about 150 source files.
- **bex before** (`8345ca0865`): `core.CheckDatastoreName` refused a blank, padded, over-long or control-character name on a Postgres and a Key Value, `apps.serviceNameLabel` trimmed a service's and refused the rest, and the CRDs capped a datastore's name at 100 characters.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** `POST /v1/postgres` with `name: " parity-probe "` answers 201 with that name and `databaseName` `parity_probe`; `GET /v1/postgres?name=parity-probe` does not list it.
- **Why now:** [w6/439](../439.md) settled where the name is judged on the three creates, so what bex keeps of it was the last difference in that contract.
