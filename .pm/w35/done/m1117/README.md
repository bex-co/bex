# w35 · m1117 — Project Render's default `dockerfilePath` on GraphQL `Service` and restore required Docker fields in Verify Settings

**Worker:** worker35 **Goal:** GraphQL `Service.dockerfilePath` (and `BuildSourceGit.dockerfilePath`) returns Render's default path on default-Dockerfile Docker services just as REST already does, letting the Verify Settings dialog enforce Render's required-field validation without breaking default-Dockerfile services. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Verify Render's default GraphQL `dockerfilePath` and project it in `lego/backend` — **DONE** | 45m | — |
| [t002](done/t002.md) | Restore required Docker path validation in Verify Settings and update dashboard fixtures — **DONE** | 45m | w35/m1117/t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 30m | w35/m1117/t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | w35/m1117/t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | w35/m1117/t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 15m | w35/m1117/t004, w35/m1117/t005 |

## Definition of done

- A repo-backed Docker service (or Docker git Build Source) created with no explicit `dockerfilePath` returns Render's default Dockerfile path on GraphQL (`Service.dockerfilePath` / `BuildSourceGit.dockerfilePath`) as well as REST (`render.go:685`), while non-Docker, prebuilt-image, and build-source-linked services continue to return `""` and echoing the read-back default back to `setDockerfilePath`/`setRootDir`/`updateBuildSource` remains a no-op with zero rebuild.
- The Verify Settings dialog (`dashboard/src/features/services/components/verify-root-dir-dialog.tsx`) matches Render's bundle by prefilling and requiring non-blank Dockerfile Path and Docker Build Context Directory for Docker services and Docker build sources, without breaking existing default-Dockerfile services.
- `make test lint` (operator/backend/types), `yarn lint && yarn test` (dashboard), and `bash scripts/docs-links-validate.sh` exit 0, and `docs/ADR018/` records the closed parity gap.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` (item #4) surfaced during `w35/m1081` (`8763a70d5e`), where Verify Settings had to keep Dockerfile Path and Build Context optional because GraphQL `Service.dockerfilePath` read back `""` on default-Dockerfile services.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and GraphQL↔REST consistency (`docs/ADR006-bex-api.md`).
- **Expected outcome:** GraphQL matches REST and render.com for default-Dockerfile services, and Verify Settings matches Render's required-field behavior without a workaround.
- **Why now:** `w35/m1081` just shipped Verify Settings with a documented workaround solely because of this backend read-back gap; closing it now removes the divergence before anything else depends on `""`.
- **Render parity task:** Included (`t003`) because this changes both the GraphQL API contract and the dashboard Verify Settings / Settings UI.
- **Open recommendation (not a user sign-off):** Defaulting `viewDockerfilePath` to `"./Dockerfile"` (matching REST `lego/backend/internal/apps/render.go:685`) unless live Render GraphQL/bundle evidence shows `"Dockerfile"` is this proposal's recommendation under ADR008 Render parity first.

## Evidence

- **Render verification (t001, 2026-12-14):** Verified against Render's live public dashboard bundle (`https://dashboard.render.com/assets/index-CyDLP_q0.js`) and Render's pinned OpenAPI spec (`w8/154`): both service and build source Dockerfile Path help text states `"Defaults to ./Dockerfile"`, service Verify Settings (`rootDir-modal-content`) prefills directly from GraphQL `e.dockerfilePath` / `e.baseDir` with `pn().trim().required()`, and build source Verify Settings (`artifactSourceRootDir-modal-content`) prefills directly from `e.buildConfig.dockerFilePath` / `e.buildConfig.baseDir` with `pn().trim().required()`.
- **Backend & cross-surface parity (t001, t003):** `viewDockerfilePath` (`lego/backend/internal/apps/settings_check.go`) projects `defaultDockerfilePath` (`"./Dockerfile"`, shared with `render.go:685`) for repo-backed Dockerfile builds while returning `""` for non-Docker, prebuilt-image, and raw build-source-linked specs; `linkedBuildView` (`build_sources.go:1486`) projects `viewDockerfilePath(carrier.Spec)` so GraphQL, REST, and MCP agree on services linked to Docker/native/image build sources. `sameDockerfilePath` ensures echoing `"./Dockerfile"` or `""` to `setDockerfilePath`, `setRootDir`, `updateBuildSource`, REST `PATCH`, or MCP `update_service` is a no-op with zero CR writes, zero deploys, and zero spurious audit events, while resetting a custom path back to default and switching a Docker build source off Docker cleanly clear or update as expected. `docs/ADR018/services-lifecycle.md` updated in both the Build Sources and Root Directory rows.
- **Dashboard (t002):** `VerifyRootDirDialog` (`dashboard/src/features/services/components/verify-root-dir-dialog.tsx`) prefills Dockerfile Path (`./Dockerfile`) and Docker Build Context Directory (`.`) for both `docker-service` and `build-source-docker`, removes their `Optional` badges, and requires non-blank values (`Cannot be blank`), while keeping inline Settings cards working for default and custom paths.
- **Simplify (t004):** Shared `defaultDockerfilePath` between `settings_check.go` and `render.go`, collapsed `sameDockerfilePath` to read `viewDockerfilePath(spec)` once, unified `publishPath`/`dockerfilePath`/`dockerContext` required-path validation through `requiredPathError` in `VerifyRootDirForm`, and eliminated duplicated `showDockerPaths` checks in `VerifyRootDirDialog`.
- **Verification (t005–t006):** `go test ./internal/apps/...` (including `TestDefaultDockerfilePathReadBackAcrossSurfaces` and `TestDefaultDockerfilePathNoOpRoundTripsAndResets`), `go test ./...` in `lego/backend`, `lego/types`, and `lego/cli`, `make lint` from `lego/operator/` (0 issues across all 4 Go modules), `yarn lint && yarn test` in `dashboard/` (1113 files / 17643 tests passed, including `verify-root-dir-dialog.test.tsx`, `build-deploy-section.test.tsx`, `build-source-tabs.test.tsx`, `services.$serviceId.settings.test.tsx`), `python3 scripts/pm-board-validate.py`, and `bash scripts/docs-links-validate.sh`.
