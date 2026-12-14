# w35 · m1086 — Environment group pages read and behave as Render's: delete, move and clone dialogs, linked services, list search and Move group

**Worker:** worker35 **Goal:** an environment group's pages use Render's delete phrase and words, name a move's or clone's destination, describe linked services, find a group by its `evg-` id and offer Move group only where it can do something, as Render's do **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's delete dialog: phrase, title, button and toast — **DONE** | 30m | — |
| [t002](done/t002.md) | Landing after delete, and move and clone toasts that name the destination — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Linked Services rows with type icon, runtime, repository and branch — **DONE** | 30m | — |
| [t004](done/t004.md) | Group list: search by `evg-` id, arrow-key navigation and Render's empty state — **DONE** | 30m | — |
| [t005](done/t005.md) | Hide Move group in a workspace with no projects, and mark the docs page partial until this ships — **DONE** | 20m | — |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

## Definition of done

- Deleting a group takes `sudo delete <name>` and reads Render's title, button and toast; an environment-scoped group lands on its environment and a workspace-level one on `/env-groups`.
- Move and clone toasts name the destination, and Linked Services rows show type, runtime, repository and branch.
- Pasting an `evg-` id in the list search finds the group, and the arrow keys navigate results.
- In a workspace with no projects, Move group is absent.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files): an audit of Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10) and render.com/docs/configure-environment-variables, re-verified by hand at `origin/main` `ad55de5347`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a Render user finds the same words, phrases and controls on bex's environment group pages.
- **Why now:** the delete phrase is a real difference: a user typing Render's phrase is refused.
- **Related:** w1/m683 (blocked) owns the environment settings page Render lands on after deleting an environment-scoped group.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: Render's dashboard bundle (entry `index-DPzq91A4.js`, read 2026-12-10; re-read 2026-12-14 on `EditableEnvGroup-C-LM2y10.js` sha256 `649be8b35b129ace…`, `EnvGroupsForUser-CW1xYACF.js` sha256 `85ec41ac6a37a4c8…`, `datatableFilter-CQb3DLL6.js`, `ConfirmDeleteModal-DyA-o-sg.js`, `strings-Bzt0w2ym.js`, `urls-DQzPu9ya.js`); `render.com/docs/configure-environment-variables` (`3342da17673f`).
- bex (before): `dashboard/src/features/env-groups/components/env-group-actions.tsx:102`, `:180-186`; `dashboard/src/features/env-groups/locales/en.ts:248`, `:273`, `:301`, `:479`; `dashboard/src/routes/env-groups_.$groupId.tsx:235-237`; `dashboard/src/features/env-groups/components/linked-services-card.tsx:139-160`; `dashboard/src/routes/env-groups.tsx:87-90`.

## Outcome (2026-12-14)

- **Delete dialog & landing (`t001`–`t002`):** `EnvGroupActions` (`dashboard/src/features/env-groups/components/env-group-actions.tsx`) now requires `sudo delete <name>` (checked via shared `sudoCommandMatches`), titles the dialog `Delete Environment Group`, labels the confirm button `Delete Env Group`, and passes `group.name` into `deleteGroup` so `useEnvGroupMutations` (`use-env-groups.ts`) toasts `Deleted <name>.` across all 8 locales (`locales/*.ts`) and evicts cached `environments`. Because `w1/m683`'s `/project/$projectId/environment/$environmentId/settings` route is already shipped on `main` (`cf73fe4fab`), deleting an environment-scoped group lands directly on Render's environment settings page (`urls-DQzPu9ya.js` `vn`), while workspace-level groups (or unresolved scopes) land on `/env-groups`.
- **Move & clone toasts (`t002`):** `EnvGroupActions` resolves destination workspace or project + environment names and passes `EnvGroupTransferContext` to `moveGroup` / `cloneGroup`, producing Render's `Moved <name> into the <environment> environment of <project>.` / `Moved <name> to <workspace>.` and `Cloned <name> … as <cloneName>.` toasts in all 8 locales.
- **Linked Services rows (`t003`):** `LinkedServicesCard` (`linked-services-card.tsx`) displays each linked service's type icon (`ResourceTypeIcon`), canonical name link (`/static/$serviceId` for static sites), runtime badge, and repository link + branch (`formatRepoLabel` / `repoBrowseUrl`) or configured `imagePath` for image-backed services. Added `imagePath` to the dashboard's `Services` client query (`services.graphql`, regenerated `definitions.ts`, and `local-bex.mjs` defaults); REST, GraphQL server schema, and MCP are unchanged.
- **List search, keyboard navigation & empty state (`t004`):** `EnvGroupsPage` (`env-groups.tsx`) matches a pasted `evg-` ID (case-insensitive) alongside name, supports `ArrowDown`/`ArrowUp` wrapping highlight, `Enter` navigation (`Cmd`/`Ctrl+Enter` in a new tab), and blur/focus highlight restoration over `EnvGroupsTable`'s sorted rows (`env-groups-table.tsx`), and renders `"You have no environment groups."` across all 8 locales.
- **Hide Move group & docs ledger (`t005`):** `EnvGroupActions` hides `Manage → Move group` for workspace-level groups when the workspace has no projects; `docs/render-artifacts/docs-pages.md` `configure-environment-variables` (`3342da17673f`) stays `matched` citing `w35/m1086`.
- **Render parity (`t006`):** compared every surface against Render's live public bundle (2026-12-14, hashes above), recorded evidence in `docs/ADR018/environment-config.md` and `docs/render-artifacts/env-groups-live-parity.md`, confirmed no REST / GraphQL server / MCP change is needed, and filed remaining detail-action drifts (Manage menu `Delete group` label, page-footer `Delete Env Group` / `Clone Env Group` buttons, move/clone landing on environment settings, and Clone routing to `/new/env-group` with no projects) as [w35/007](../../007.md).
- **Simplify (`t007`):** replaced local `normalizeSudoCommand` with shared `sudoCommandMatches` (`@/common/lib/sudo-command`), unified `MoveEnvGroupContext` + `CloneEnvGroupContext` into `EnvGroupTransferContext`, and collapsed duplicate `ArrowDown`/`ArrowUp` branches in `handleSearchKeyDown`.
- **Test coverage (`t008`):** updated and expanded `env-group-actions.test.tsx`, `use-env-groups.test.ts`, `linked-services-card.test.tsx`, and `env-groups.test.tsx` (plus `status.test.ts` and `use-cached-linkable-services.test.tsx` for `imagePath`). Full `yarn lint` (`typecheck`, `eslint`, `knip`) and `yarn test` (`1,106` files, `17,399` tests), `go test ./internal/api` GraphQL checks, `render-docs-drift.test.sh`, `pm-board-validate.py`, and `docs-links-validate.sh` passed.
