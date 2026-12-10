# w35 · m917 — Enforce protected-environment Admin gating on workspace-scoped env-group content writes and `ActionCapabilities`

**Worker:** worker35 **Goal:** Prevent non-Admin Developers from mutating env vars or secret files (and rolling protected services) through a workspace-scoped env group linked to a service in a protected environment, and align `ActionCapabilities` so the dashboard disables Edit up front. **Status:** blocked

## Tasks (in order)

| id   | title                                                                                                                                                     | est | depends_on |
| ---- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | Enforce `requireLinkedServicesAdmin` across all six env-group content-mutation verbs                                                                      | 45m | —          |
| t002 | Align `ActionCapabilities` `update_env_vars` with `protected \|\| linkedServiceProtected`                                                                 | 20m | t001       |
| t003 | Add regression tests for workspace-scoped env-group content writes and `ActionCapabilities` across REST, GraphQL, and MCP                                 | 30m | t001, t002 |
| t004 | Render parity                                                                                                                                             | 20m | t003       |
| t005 | Simplify                                                                                                                                                  | 20m | t004       |
| t006 | Test coverage                                                                                                                                             | 30m | t004       |
| t007 | Closeout                                                                                                                                                  | 15m | t005, t006 |

## Definition of done

- All six content-mutation verbs (`PatchEnvironment`, `SetEnvGroupVars`, `setEnvGroupVar`, `DeleteEnvGroupVar`, `SetEnvGroupFile`, `DeleteEnvGroupFile`) on a workspace-scoped env group linked to a service in a protected environment return `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` for a non-Admin Developer (including when re-checked under the group content lock against fresh `ServiceLinks`) and succeed for a workspace Admin across REST, GraphQL, and MCP.
- `envgroups.Service.ActionCapabilities` reports `update_env_vars` denied with reason `protected_environment_admin_required` for a non-Admin Developer on any workspace-scoped env group linked to a protected-environment service, matching `delete` and disabling dashboard Edit controls up front with "This action is limited to admins.".
- `go test ./internal/envgroups/... ./internal/api/...` passes with regression coverage for all six verbs, concurrent link races, and `ActionCapabilities`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w35` (2026-12-08; Projects, Environments & Environment Groups); exact continuation of `w31/161` / `w2/m812` (`lego/backend/internal/envgroups/protection.go:84-114`); Render parity references [`docs/ADR032-environments.md`](../../../../docs/ADR032-environments.md), [`docs/ADR018/deployment-sources-iac.md`](../../../../docs/ADR018/deployment-sources-iac.md), [`docs/ADR018/environment-config.md`](../../../../docs/ADR018/environment-config.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and tenant authorization enforcement across REST, GraphQL, MCP, and Dashboard (`docs/ADR006-bex-api.md`, `docs/ADR032-environments.md`).
- **Expected outcome:** A non-Admin Developer can no longer bypass protected-environment Admin restrictions to inject, overwrite, or delete runtime secrets/env vars or trigger rollouts of protected services through a linked workspace-scoped env group.
- **Why now:** Live authorization bypass on protected (e.g., production) environments — `DeleteEnvGroup` and `LinkService`/`UnlinkService` already enforce `requireLinkedServicesAdmin`, leaving the six content-write verbs and `ActionCapabilities` `update_env_vars` as an open gap.
- **Render parity task:** Included (`t004`) because this milestone changes customer-facing REST, GraphQL, MCP, and Dashboard authorization behavior on environment groups.

## Verification gate

The bex content-write and dashboard capability predicates currently differ from the linked-service checks on group deletion. Render’s [restricted actions documentation](https://render.com/docs/projects#restricted-actions) describes edits to services and groups in a protected environment. The repository captures and w31/161 do not establish whether the same restriction applies to a workspace-scoped group linked to a protected service.

Resume with an authenticated Render Developer and Admin fixture for a workspace-scoped environment group linked to a protected service. Compare variable and secret-file edits and the dashboard action state before deciding whether to extend the existing Admin predicate. No code changes were made. The draft was renumbered because m864 is already assigned upstream outside w35.
