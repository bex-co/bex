# w10 · m802 — Surface live autoscaled instance count in the service header and Compute page without breaking REST's manual `numInstances` contract

**Worker:** worker10 **Goal:** record the active Deployment's live replica count on `AppStatus` and expose it as GraphQL `Service.runningInstances` so the dashboard service header and Compute page show how many instances an autoscaled service is actually running, while keeping REST `serviceDetails.numInstances` and MCP `get_service` equal to `spec.replicas` per Render's pinned OpenAPI contract. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add `RunningReplicas *int32` to `AppStatus` (+ CRD codegen) populated by the operator from the active Deployment's live replica count — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Project `RunningInstances *int32` onto `AppView` and GraphQL `Service.runningInstances`, keeping REST `serviceDetails.numInstances` and MCP `get_service` as `spec.replicas` — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Display live `runningInstances` in `service-detail-header.tsx` (`instancesFact`) and `AutoscalingSection` across all 8 locales — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t006 |

Total: **7 tasks, about 6h05m**.

## Definition of done

1. On an autoscaled service with `spec.replicas = 1` scaled to 4 ready pods, `App.status.runningReplicas` reads `4`, GraphQL `Service.runningInstances` reads `4`, REST `serviceDetails.numInstances` and MCP `get_service` remain `1` (Render OpenAPI parity preserved), and the dashboard header's **Instances** fact and Compute → Autoscaling section both show `4` (not `1`).
2. Suspended, sleeping, and never-served services preserve the existing `w4/547` header semantics (`0`, `0 (N when resumed)` / sleeping), and pre-rollout CRs without `status.runningReplicas` fall back cleanly (`annotAutoscaleReplicas` when autoscaling is enabled, else `spec.replicas`).
3. `make lint` and `make test` in `lego/operator/`, `go test ./...` in `lego/backend/`, and `yarn lint && yarn test` in `dashboard/` pass, and [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md) records the verified behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w10` 2026-12-06 (Horizontal Autoscaling, Option A verified against `origin/main` `fdf083d84a`), item 4, filed by `/pmx w10`.
- **Verified code evidence (`fdf083d84a`):**
  - Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) defines `serviceDetails.numInstances` as *"For a manually scaled service, this is the number of instances the service is scaled to. DOES NOT indicate the number of running instances for an autoscaled service."*
  - `lego/backend/internal/apps/service.go:1372` sets `AppView.Replicas = a.Spec.Replicas`, which `lego/backend/internal/apps/render.go:502` maps to `details["numInstances"]` (correct for REST).
  - `lego/types/v1alpha1/app_types.go:2551` (`AppStatus`) has no live replica-count field, and `dashboard/src/features/services/components/service-detail-header.tsx:1074-1081` (`instancesFact`) renders `String(service.replicas)` — showing `Instances: 1` while an autoscaled service runs and bills N instances.
  - `dashboard/src/features/services/components/service-compute-page.tsx:69,97` and `autoscaling-section.tsx` never show the live autoscaled instance count beside the min–max range.
- **Recommendation recorded (not a user decision; ADR008 Render parity first):** Keep REST `serviceDetails.numInstances` strictly equal to `spec.replicas` per Render's OpenAPI contract and expose the live count as an additive GraphQL field (`Service.runningInstances`) consumed by the dashboard header and Autoscaling card (Render's header has no Instances fact; bex's header is bex-native per `w4/547`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and honest operational/billing visibility on [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md) (**Autoscaling config**).
- **Expected outcome:** Operators viewing an autoscaled service immediately see how many instances are actually running and incurring compute cost, while REST, Terraform, and MCP clients retain Render's exact `numInstances` contract.
- **Why now:** Autoscaling is live on production (`w4/m364`), so reporting `Instances: 1` while multiple paid pods run directly misleads operators about running capacity and spend.
- **Render parity task included:** Adds GraphQL `Service.runningInstances`, verifies REST `serviceDetails.numInstances` and MCP `get_service` remain Render-conformant, and updates the dashboard header and Compute page.
