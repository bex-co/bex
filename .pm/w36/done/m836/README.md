# w36 · m836 — Build-source CRUD, multi-workspace tenancy, billing enforcement, and wire-contract parity

**Worker:** worker36 **Goal:** Fix post-create `404` races, missing billing enforcement, non-default workspace tenancy bugs, and field-level REST/GraphQL/MCP wire-contract bugs across build-source CRUD and service-link mutations. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                              | est   | depends_on       |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----- | ---------------- |
| t001 | Harden `CreateBuildSource`: enforce `RequireBillingMutation`, bind target tenant before link checks, and never return `404` after storing carrier — **DONE**       | 50m   | —                |
| t002 | Fix multi-workspace tenancy, authz-before-validation, and atomicity in `UpdateBuildSource` and `DeleteBuildSource` — **DONE**                                      | 1h    | —                |
| t003 | Fix `UpdateBuildSource` empty-string clears & `git.region` switches, `LinkBuildSource` `dryRun`, `PATCH` `buildSourceId: ""`, `SetRuntime`, and `tenantNames` — **DONE** | 1h15m | t002             |
| t004 | Tighten build-source validation (`TrimmedLabel`, inverted time ranges, no raw ID echo, list authz-first) and MCP `clearCache` JSON Schema type — **DONE**          | 45m   | t002             |
| t005 | Render parity — **DONE**                                                                                                                                           | 25m   | t001, t003, t004 |
| t006 | Simplify — **DONE**                                                                                                                                                | 20m   | t005             |
| t007 | Test coverage — **DONE**                                                                                                                                           | 35m   | t005, t006       |
| t008 | Closeout — **DONE**                                                                                                                                                | 15m   | t007             |

## Definition of done

- `POST /v1/build-sources` (and GraphQL/MCP twins) rejects billing-enforced workspaces with `409 BILLING_ENFORCED`, rejects cross-workspace `serviceIds` even when `ownerId` is omitted, and never returns `404` when the carrier has already been stored (verified by a test simulating a post-create read miss).
- `DeleteBuildSource` reconciles `roomForBuildSources` on `a.Labels[core.LabelTenant]`, and `UpdateBuildSource` authorizes before input validation, checks name uniqueness on `a.Labels[core.LabelTenant]`, validates/commits `SetAppDisplayName` before mutating live source (leaving source intact on `409 BUILD_SOURCE_NAME_TAKEN`), and skips `markSourcePending` on no-op or rename-only updates.
- `UpdateBuildSource` accepts explicit `""` clears on optional Git fields (matching Render's OpenAPI `PATCH /build-sources/{id}`), persists `git.region` on image→git transitions while enforcing linked-service region/command compatibility and matching any prior build region when switching back to git after image, `LinkBuildSource(..., dryRun: true)` returns the previewed linked service, `REST PATCH /v1/services/{id}` refuses explicit `buildSourceId: ""` (enforcing mutual exclusion), `SetRuntime` refuses `""` and build-source-linked services, and `tenantNames` / `serviceNameAvailable` excludes `TypeBuildSource` carriers.
- `parseBuildSourceFilter` rejects inverted time ranges (`After > Before`), build-source names enforce `core.TrimmedLabel`, validators never echo arbitrary untrusted IDs, `list_build_sources` authorizes before filter validation, and MCP `trigger_build_source_build.clearCache` emits an explicit typed JSON Schema property.
- `go test ./internal/apps/... ./internal/api/...` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs [`w33/018`](../../../w33/done/018.md) and [`w34-routine/072`](../../../w34-routine/done/072.md), [`077`](../../../w34-routine/done/077.md), [`131`](../../../w34-routine/done/131.md), [`237`](../../../w34-routine/done/237.md), [`242`](../../../w34-routine/done/242.md), [`350`](../../../w34-routine/done/350.md), [`361`](../../../w34-routine/done/361.md), [`371`](../../../w34-routine/done/371.md), [`372`](../../../w34-routine/done/372.md), [`440`](../../../w34-routine/done/440.md), [`546`](../../../w34-routine/done/546.md), plus the build-source slices of [`w34-routine/167`](../../../w34-routine/167.md), [`171`](../../../w34-routine/done/171.md), [`172`](../../../w34-routine/done/172.md), [`203`](../../../w34-routine/203.md), [`534`](../../../w34-routine/534.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and multi-workspace tenancy / billing integrity (`docs/ADR022-tenant-isolation.md`, `docs/ADR030-pricing.md`).
- **Expected outcome:** Eliminates silent data corruption on `UpdateBuildSource`, quota leaks on non-default workspaces, billing-enforcement bypasses, and duplicate-creating `404` retries on `POST /v1/build-sources`.
- **Why now:** `w33/018` reproduced live on production (pin `915739057174`, 2026-12-06), and `350`/`361`/`371`/`372`/`237` affect every multi-workspace and billing-enforced tenant creating or editing build sources.
- **Render parity task:** Included (`t005`) because this milestone changes REST, GraphQL, and MCP build-source CRUD and service-patch contracts.
