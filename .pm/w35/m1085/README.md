# w35 · m1085 — The Environment page edits variables and secret files on their own cards, as Render's does

**Worker:** worker35 **Goal:** the Variables card and the Secret Files card each have their own Edit, draft and save, on a service's Environment page and on an environment group's page, as Render's do **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Separate draft, Edit, Cancel and Save for the Variables and Secret Files cards on a service | 90m | — |
| [t002](t002.md) | Secret Files card: Edit in read mode for existing files, and a save toast that names the card | 45m | t001 |
| [t003](t003.md) | The same split on the environment group page | 45m | t002 |
| [t004](t004.md) | Drop the w1/178 note from ADR018 | 15m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- On a service's Environment page, editing secret files never opens the variables draft, and the reverse; each card saves only its own changes with the page's save choices.
- An existing secret file is edited from the Secret Files card's own Edit, and the save toast names the card.
- An environment group's page behaves the same.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files): an audit of Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10), re-verified by hand at `origin/main` `ad55de5347`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** changing one secret file no longer means opening and saving every variable.
- **Why now:** the divergence is recorded in ADR018 (w1/178) without a sign-off, which the parity rule does not let stand.
- **Related:** w1/m700 (blocked) owns the save choices per service type on the same save bar.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10): each card (`OD`) has its own form and Edit (`sre`), and the save handler takes `isFile`.
- bex: `dashboard/src/features/services/components/service-environment-editor.tsx:1296`, `:1397-1413`, `:1487-1530`.
