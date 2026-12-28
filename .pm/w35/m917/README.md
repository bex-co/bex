# w35 · m917 — Enforce protected-environment Admin gating on workspace-scoped env-group content writes and `ActionCapabilities`

**Worker:** worker35 **Goal:** Prevent non-Admin Developers from mutating env vars or secret files (and rolling protected services) through a workspace-scoped env group linked to a service in a protected environment, and align `ActionCapabilities` so the dashboard disables Edit up front. **Status:** todo (t002 and t003 done; t001 next: it shipped in `cf7495dbd6` except for repeating the check under the content lock on every write)

## Tasks (in order)

| id   | title                                                                                                                                                     | est | depends_on |
| ---- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ---------- |
| [t001](t001.md) | Enforce `requireLinkedServicesAdmin` across all six env-group content-mutation verbs                                                                      | 45m | —          |
| [t002](done/t002.md) | Align `ActionCapabilities` `update_env_vars` with `protected \|\| linkedServiceProtected` — **DONE**                                                                 | 20m | t001       |
| [t003](done/t003.md) | Add regression tests for workspace-scoped env-group content writes and `ActionCapabilities` across REST, GraphQL, and MCP — **DONE** | 30m | t001, t002 |
| [t004](t004.md) | Render parity                                                                                                                                             | 20m | t003       |
| [t005](t005.md) | Simplify                                                                                                                                                  | 20m | t004       |
| [t006](t006.md) | Test coverage                                                                                                                                             | 30m | t004       |
| [t007](t007.md) | Closeout                                                                                                                                                  | 15m | t005, t006 |

## Definition of done

- All six content-mutation verbs (`PatchEnvironment`, `SetEnvGroupVars`, `setEnvGroupVar`, `DeleteEnvGroupVar`, `SetEnvGroupFile`, `DeleteEnvGroupFile`) on a workspace-scoped env group linked to a service in a protected environment return `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` for a non-Admin Developer (including when re-checked under the group content lock against fresh `ServiceLinks`) and succeed for a workspace Admin across REST, GraphQL, and MCP.
- `envgroups.Service.ActionCapabilities` reports `update_env_vars` denied with reason `protected_environment_admin_required` for a non-Admin Developer on any workspace-scoped env group linked to a protected-environment service, matching `delete` and disabling dashboard Edit controls up front with "This action is limited to admins.".
- `go test ./internal/envgroups/... ./internal/api/...` passes with regression coverage for all six verbs, concurrent link races, and `ActionCapabilities`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w35` (2026-12-08; Projects, Environments & Environment Groups); exact continuation of `w31/161` / `w2/m812` (`lego/backend/internal/envgroups/protection.go:84-114`); Render parity references [`docs/ADR032-environments.md`](../../../docs/ADR032-environments.md), [`docs/ADR018/deployment-sources-iac.md`](../../../docs/ADR018/deployment-sources-iac.md), [`docs/ADR018/environment-config.md`](../../../docs/ADR018/environment-config.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and tenant authorization enforcement across REST, GraphQL, MCP, and Dashboard (`docs/ADR006-bex-api.md`, `docs/ADR032-environments.md`).
- **Expected outcome:** A non-Admin Developer can no longer bypass protected-environment Admin restrictions to inject, overwrite, or delete runtime secrets/env vars or trigger rollouts of protected services through a linked workspace-scoped env group.
- **Why now:** Live authorization bypass on protected (e.g., production) environments — `DeleteEnvGroup` and `LinkService`/`UnlinkService` already enforce `requireLinkedServicesAdmin`, leaving the six content-write verbs and `ActionCapabilities` `update_env_vars` as an open gap.
- **Render parity task:** Included (`t004`) because this milestone changes customer-facing REST, GraphQL, MCP, and Dashboard authorization behavior on environment groups.

## Verification gate (cleared 2026-12-25)

The milestone was parked on whether Render's restriction on edits to groups in a protected environment also covers a workspace-scoped group linked to a protected service. [Render's docs](https://render.com/docs/projects#restricted-actions) do not say, and the gate asked for a Render Developer and Admin fixture to find out. The draft was renumbered to w35/m917 because its first number was already taken in another workstream.

## Decision 2026-12-25 — the user: the Admin rule applies

- **Affected:** t001 to t004. **Source:** explicit user decision, signed off in [ADR018](../../../docs/ADR018/environment-config.md) (Environment groups row) and stated in [ADR032](../../../docs/ADR032-environments.md#environment-groups-that-a-protected-service-links).
- **Chosen:** while a live service that a group links is in a protected environment, only a workspace Admin may view, change, clone or export the group's variables and secret files, delete the group, or link it to another service, whatever the group's own scope.
- **Basis:** a linked service runs with the group's values. bex may be stricter than Render here, which ADR018 records as a signed-off divergence, so no Render fixture is needed.
- **Wider than this milestone asked:** viewing is an Admin's too, so t002's "`ActionViewEnvVars` remains unchanged" no longer applies.
- **Remaining gates:** none.

## State on `main` (checked 2026-12-28 at `adef20f61e`)

`cf7495dbd6` shipped the rule as `envgroups.requireValuesAdmin`.

| Definition of done | Holds | Evidence |
| --- | --- | --- |
| The six content verbs refuse a Developer and accept an Admin | yes | `TestProtectedEnvGroupVerbsNeedAnAdmin` runs all six on a workspace group and an environment group, for both roles, protected and not. A one-off run of all six on each surface gave a Developer 403 on REST and `PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` on GraphQL and MCP, and an Admin success. |
| The check is repeated under the content lock against fresh `ServiceLinks` | **in part** | The verbs hand the check to `withGroupContent`. It does not yet run there on every write, as `DeleteEnvGroup`'s does on every delete (t001). |
| `ActionCapabilities` denies `update_env_vars` as it does `delete` | yes | `TestEnvGroupActionsAgreeWithTheVerbs`; `envGroupActions` in `TestLinkedEnvGroupValuesRefuseADeveloperOnEverySurface`. The dashboard's group editor takes its blocked reason from that row, and `src/features/env-groups` passes (206 tests). |
| `go test ./internal/envgroups/... ./internal/api/...` passes with coverage of the six verbs, link races and `ActionCapabilities` | **in part** | Both pass, with the six verbs and `ActionCapabilities` covered. The link race has no test yet (t006); `TestAGroupProtectedDuringTheWaitIsRefused` covers a group moved into a protected environment while a write waits. |

On REST, the four single-item operations answer the 403 with its message and `params.environmentId` but without the `code`, because Render's own operations carry only Render's error codes (w8/411). `PUT /env-vars` and `PATCH /contents` carry the `code`.

**Next:** t001 repeats the check on every write, t006 adds the link race test, then t004, t005 and t007 close the milestone.
