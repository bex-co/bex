# w35 · m1086 — Environment group pages read and behave as Render's: delete, move and clone dialogs, linked services, list search and Move group

**Worker:** worker35 **Goal:** an environment group's pages use Render's delete phrase and words, name a move's or clone's destination, describe linked services, find a group by its `evg-` id and offer Move group only where it can do something, as Render's do **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Render's delete dialog: phrase, title, button and toast | 30m | — |
| [t002](t002.md) | Landing after delete, and move and clone toasts that name the destination | 30m | t001 |
| [t003](t003.md) | Linked Services rows with type icon, runtime, repository and branch | 30m | — |
| [t004](t004.md) | Group list: search by `evg-` id, arrow-key navigation and Render's empty state | 30m | — |
| [t005](t005.md) | Hide Move group in a workspace with no projects, and mark the docs page partial until this ships | 20m | — |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

## Definition of done

- Deleting a group takes `sudo delete <name>` and reads Render's title, button and toast; an environment-scoped group lands on its environment and a workspace-level one on `/env-groups`.
- Move and clone toasts name the destination, and Linked Services rows show type, runtime, repository and branch.
- Pasting an `evg-` id in the list search finds the group, and the arrow keys navigate results.
- In a workspace with no projects, Move group is absent.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files): an audit of Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10) and render.com/docs/configure-environment-variables, re-verified by hand at `origin/main` `ad55de5347`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a Render user finds the same words, phrases and controls on bex's environment group pages.
- **Why now:** the delete phrase is a real difference: a user typing Render's phrase is refused.
- **Related:** w1/m683 (blocked) owns the environment settings page Render lands on after deleting an environment-scoped group.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10): `EditableEnvGroup-DU8bhuj8.js` (delete phrase, title, button, toast), `EnvGroupsForUser-DFhkUzsr.js` (search keys, keyboard navigation, empty state); render.com/docs/configure-environment-variables (Move group).
- bex: `dashboard/src/features/env-groups/components/env-group-actions.tsx:102`, `:180-186`; `dashboard/src/features/env-groups/locales/en.ts:248`, `:273`, `:301`, `:479`; `dashboard/src/routes/env-groups_.$groupId.tsx:235-237`; `dashboard/src/features/env-groups/components/linked-services-card.tsx:139-160`; `dashboard/src/routes/env-groups.tsx:87-90`.
