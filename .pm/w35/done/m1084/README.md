# w35 · m1084 — A service's linked environment groups show read-only variable and file tables with Show secret, Copy value and View secret file, as Render's do

**Worker:** worker35 **Goal:** a service's Environment page shows every linked group's variables and secret files in read-only tables whose values can be revealed and copied, as Render's does, so a service's whole configuration can be inspected from its own page **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read each linked group's variables and files on the service page, gated by the viewer's value permission — **DONE** | 45m | — |
| [t002](done/t002.md) | Read-only variables table per linked group: masked values, Show secret, Copy value, Show more from 10 rows — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Read-only files table with View secret file — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Ledger: the ADR018 Environment row, and w1/m701's note points here — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- Each linked group on a service's Environment page shows its variables and secret files in read-only tables.
- A member allowed to view values reveals and copies every value and opens every file; a member who is not allowed sees masked values with the server's reason.
- Lists of 10 or more collapse behind Show more, and nothing in these tables is editable.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files): an audit of Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10), re-verified by hand at `origin/main` `ad55de5347`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a service's whole configuration, its own and its groups', can be inspected and copied from its own page.
- **Why now:** the most-used Environment page hides every linked value; the board noted it (`.pm/w1/blocked/m701/README.md`) but never filed it, and there is no sign-off.
- **Related:** w36/m921 (open) owns which keys may see env values; w1/m701 (blocked) owns the OIDC recommendation on the same page.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10; re-read 2026-12-14 on entry `index-CyDLP_q0.js` `hle` / `mle` / `b8`, `VariablesActionButtons-D-pbiaMI.js` `yr` / `An`, `evcommon-BIRSTIBW.js` `H`): linked-group cards with `editable:!1`; `Copy value`, `Show secret` / `Hide secret`; `View secret file` read-only modal with `Done`; `Show more` / `Show less` at `gr = 10` rows (`max-h-[490px] overflow-y-auto`); masked values with server reason when not allowed.
- bex (before): `dashboard/src/features/services/components/env-groups-panel.tsx:657-698` rendered key badges only.

## Outcome (2026-12-14)

- **Implementation (`t001`–`t003`):** `dashboard/src/features/services/components/env-groups-panel.tsx` (`LinkedEnvGroupContents`, `LinkedEnvTable`, `LinkedEnvVarRow`, `LinkedSecretFileRow`) renders read-only variable (`Key` / `Value`) and secret-file (`File name` / `Contents`) tables per linked group, using `useRevealEnvGroupVar` and `useRevealEnvGroupSecretFile`, gated by `useCapabilities` + `useAdminOnlyActions("envGroup", group.id)` (`envGroupActions` `view_env_vars`, matching the group page and REST/GraphQL/MCP `GetEnvGroupVar` / `GetEnvGroupFile` rules) plus raced GraphQL refusal handling. `SecretFileContentDialog` (`secret-file-content-dialog.tsx`) gains `readOnly` mode (read-only `Contents` textarea, single `Done` button, server refusal display). Compact 10-row collapse shares `useCompactEnvLists` and `CompactListToggle` (`env-rows-skeleton.tsx`). Overridden-by-service, creation-order precedence markers and per-table OIDC recommendations stay; translations added in all eight locales (`dashboard/src/features/services/locales/*.ts`).
- **Ledger (`t004`):** updated `docs/ADR018/environment-config.md` (Environment groups row), `docs/render-artifacts/service-environment-page.md`, and `.pm/w1/blocked/m701/README.md`.
- **Render parity (`t005`):** compared against Render's live public bundle (read 2026-12-14, hashes in `docs/ADR018/environment-config.md`): variables table, `Copy value`, `Show secret` / `Hide secret`, `View secret file` read-only modal, 10-row `Show more` / `Show less`, denied-viewer masked values + server reason, and OIDC banner placement match; server-side permission parity verified in `lego/backend/internal/envgroups/{protection,service,graphql}.go`. Sibling drift filed as [w35/005](../../done/005.md) (`BuildSourceEnvGroupsPanel` still renders badges on a build source's Environment tab where Render's `hle` serves `ArtifactSource` with the same read-only tables).
- **Simplify (`t006`):** extracted shared `CompactListToggle` into `env-rows-skeleton.tsx`, extracted `LinkedEnvTable` and unified `LinkedEnvName` in `env-groups-panel.tsx`, and replaced `overridden.filter(...).length > 0` with `.some(...)`.
- **Test coverage (`t007`):** added `dashboard/src/features/services/components/__tests__/env-groups-panel-tables.test.tsx` (10 tests with real Apollo client + real reveal hooks covering reveal/hide, masked & revealed copy, multi-group isolation, read-only `View secret file`, non-editability, 9-vs-10-row `Show more` / `Show less`, protected-environment Developer vs unprotected workspace group, Viewer refusal, raced GraphQL refusals, in-flight revocation drop, and OIDC detection on revealed values) and read-only/refusal tests in `secret-file-content-dialog.test.tsx`.
