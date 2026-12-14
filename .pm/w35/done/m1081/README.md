# w35 · m1081 — Changing Root Directory opens Render's Verify Settings dialog and saves its fields together

**Worker:** worker35 **Goal:** a Root Directory change on a service's or build source's Settings asks the owner to verify the commands and paths that run relative to it, and saves them all with one deploy, as Render's dashboard does **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | One GraphQL write for Root Directory and the fields that depend on it — **DONE** | 60m | — |
| [t002](done/t002.md) | Render's Verify Settings dialog with Update Fields on a service's Settings — **DONE** | 75m | t001 |
| [t003](done/t003.md) | The same dialog on a build source's Settings — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Retire the w5/m13 "deliberate" note and update ADR018 — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- Changing Root Directory on a service's Settings opens "Verify Settings" with Render's description, prefilled with exactly the fields that service's type and runtime use.
- Update Fields saves Root Directory and those fields in one write and starts exactly one deploy; closing the dialog saves nothing.
- A build source's Settings behaves the same.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of render.com/docs/monorepo-support and Render's dashboard bundle `index-DPzq91A4.js` (read 2026-12-10), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** moving a service's root directory costs one correct deploy instead of a failed deploy followed by one more per corrected command.
- **Why now:** every extra deploy is a failed deploy and paid pipeline minutes for monorepo users; w5/m13's "deliberate" single-field save predates w6/m558 and has no ADR018 sign-off.
- **Render parity task:** included, because the dashboard and GraphQL change.

## Evidence

- Render: `https://render.com/docs/monorepo-support` (read 2026-12-14): "In the dialog that appears, verify your service's build and start commands (which will now run relative to the new root directory)." then "Click _Update Fields_."
- Render dashboard bundle (`https://dashboard.render.com/assets/index-CyDLP_q0.js`, read 2026-12-14):
  - Service modal (`data-testid="rootDir-modal-content"`): title `Verify Settings`, description `The settings below are relative to the root directory. Please review and update your settings as required.`, submit button `Update Fields`, cancel button `Cancel`. Fields by kind: native web/private/worker (`Root Directory`, required `Build Command`, required `Start Command`), static site (`Root Directory`, optional `Build Command`, required `Publish Directory`), native cron job (`Root Directory`, required `Build Command`, required `Command`), Docker service/cron (`Root Directory`, `Dockerfile Path`, `Docker Build Context Directory`, optional `Docker Command`).
  - Build source modal (`data-testid="artifactSourceRootDir-modal-content"`): same title, description, and buttons; native build source shows `Root Directory` + `Build Command`, Docker build source shows `Root Directory` + `Dockerfile Path` + `Docker Build Context Directory`.
- Cross-surface comparison (t005):
  - **Dashboard (services):** matches Render's title, description, testid, submit/cancel labels, per-kind fields, live `<rootDir>/ $` and `<rootDir>/` prefixes, one GraphQL `setRootDir` write, and zero writes on Cancel/Escape.
  - **Dashboard (build sources):** matches Render's title, description, testid, submit/cancel labels, native/Docker fields, one GraphQL `updateBuildSource` write, and zero writes on Cancel/Escape.
  - **GraphQL:** `setRootDir` accepts optional `buildCommand`, `startCommand`, `command`, `dockerCommand`, `publishPath`, `dockerfilePath`, `dockerContext` alongside `id` and `rootDir`, preflights every field through `preflightServicePatch` (zero writes on any invalid field), and lands in one CR patch opening at most one `settings_change` deploy (zero on suspended or no-op). `updateBuildSource` already validates and applies `git.rootDir` alongside `git.buildCommand` / `git.dockerfilePath` / `git.dockerContext` atomically via `Service.UpdateBuildSource`.
  - **REST & MCP:** REST `PATCH /v1/services/{id}` and MCP `update_service` already accept `rootDir` together with the same companion fields through `Service.ApplyServicePatch` (save-only, no deploy, matching Render's API); REST `PATCH /v1/build-sources/{id}` and MCP `update_build_source` already share `Service.UpdateBuildSource`.
  - **Documented differences (not newly introduced regressions):** (1) `Dockerfile Path` and `Docker Build Context Directory` stay optional in the modal (blank restores the default `Dockerfile` / `.`) because bex's `AppView.DockerfilePath` returns `""` for default Dockerfiles and its Settings rows allow blank; Render's modal Yup schema requires non-blank strings prefilled with `./Dockerfile` / `.`. (2) Static site Publish Directory keeps bex's sentence-case `Publish directory` (`services.publishPathLabel`). (3) Build Source Settings saves without triggering a build per `ADR097` (Render's bundle checks for an optional `build` on `updateArtifactSourceV2`).
- Simplify (t006): moved conflicting-command validation inside `setRootDirWithSettings` after `AuthorizeApp` so unauthorized callers receive `forbidden` before 400 (with `AuditVerbSetRootDir` recorded), dropped dead `a == nil` branch, merged coupled `verifyOpen`/`verifiedBranch` state into single `verifyBranch: string | null` in `BuildSourceSettingsForm`, and consolidated duplicate native-required checks into `isNativeService` in `VerifyRootDirDialog`.
- Verification (t007): `go test ./...` in `lego/backend` (all packages, including `rootdir_verify_settings_test.go` covering native, static, Docker, native/Docker cron, invalid-field whole-write refusals, authz-before-validation, suspended/no-op, and build source atomic writes), `go test ./...` in `lego/cli`, `make fmt-check lint-backend` in `lego/operator` (0 issues), and `yarn lint && yarn test` in `dashboard/` (1100 files / 17278 tests passed, including `use-root-dir.test.ts`, `build-deploy-section.test.tsx`, `build-source-tabs.test.tsx`, `services.$serviceId.settings.test.tsx`, `schema-validity.test.ts`, and all i18n parity suites).
