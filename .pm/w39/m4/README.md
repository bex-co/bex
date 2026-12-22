# w39 · m4 — Unsaved work survives a hovered link after a deploy, and the rows Render guards warn before leaving

**Worker:** worker39 **Goal:** hovering a link never reloads the page, and leaving an edited field asks first wherever Render asks. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record which forms Render guards | 15m | — |
| [t002](t002.md) | A failed hover preload never reloads the page | 40m | — |
| [t003](t003.md) | Webhook and build source settings register the fields Render guards | 35m | t001 |
| [t004](t004.md) | The other settings rows Render guards register too | 35m | t001 |
| [t005](t005.md) | Render parity | 20m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 25m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

## Definition of done

- With a failing chunk, hover, focus and touch cause no reload and typed text stays; a click reloads once at the destination.
- An initial-load failure still reloads once per build.
- Every field Render guards, in the recorded table, opens "Discard unsaved changes?" by name, and saving or reverting clears it.
- Tests show the forms Render leaves unguarded do not prompt.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 4), filed by `/pmx them all to w39`. An adversarial verifier re-checked it at `origin/main` `12ae5d8f19` (2026-12-22) and reshaped it; the probe results below are theirs unless a line says inferred.
- **Goal linkage:** ADR008 Render parity first: the guard matches Render's own, field by field.
- **Expected outcome:** A tab left open across a deploy keeps what was typed, and leaving an edited settings field asks first.
- **Why now:** Every new dashboard build re-arms the reload, and 12 production pins landed between 2026-12-15 and 2026-12-22. It needs an old tab, unsaved input and a link whose chunk changed.
- **Render parity:** Included. The proposal guards only what Render guards, under ADR008; a wider guard would be a divergence and is not signed off. **Main risk:** too broad a filter brings back w4/651's error page during a rollout.
