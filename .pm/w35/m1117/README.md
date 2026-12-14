# w35 · m1117 — Project Render's default `dockerfilePath` on GraphQL `Service` and restore required Docker fields in Verify Settings

**Worker:** worker35 **Goal:** GraphQL `Service.dockerfilePath` (and `BuildSourceGit.dockerfilePath`) returns Render's default path on default-Dockerfile Docker services just as REST already does, letting the Verify Settings dialog enforce Render's required-field validation without breaking default-Dockerfile services. **Status:** todo

## Tasks (in order)

| id   | title                                                                                    | est | depends_on                     |
| ---- | ---------------------------------------------------------------------------------------- | --- | ------------------------------ |
| t001 | Verify Render's default GraphQL `dockerfilePath` and project it in `lego/backend`        | 45m | —                              |
| t002 | Restore required Docker path validation in Verify Settings and update dashboard fixtures | 45m | w35/m1117/t001                 |
| t003 | Render parity                                                                            | 30m | w35/m1117/t002                 |
| t004 | Simplify                                                                                 | 20m | w35/m1117/t003                 |
| t005 | Test coverage                                                                            | 30m | w35/m1117/t003                 |
| t006 | Closeout                                                                                 | 15m | w35/m1117/t004, w35/m1117/t005 |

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
