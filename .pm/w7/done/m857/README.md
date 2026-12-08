# w7 · m857 — Disable active autoscaling when a workspace downgrades below Pro, as Render does

**Worker:** worker7 **Goal:** downgrading a workspace from Pro or Scale to Hobby disables active autoscaling on every autoscaled service in the workspace (preserving saved range/targets for re-enable), emits `autoscaling_config_changed`, and shows truthful Render-matching downgrade copy across all 8 locales. **Status:** done

## Tasks (in order)

| id   | title                                                                                                           | est   | depends_on       |
| ---- | --------------------------------------------------------------------------------------------------------------- | ----- | ---------------- |
| t001 | Disable enabled `App.spec.autoscaling` across workspace services on downgrade below Pro — **DONE** | 1h15m | —                |
| t002 | Align `workspacePlanChangeEffects` and dashboard downgrade/Compute copy across all 8 locales — **DONE** | 1h    | t001             |
| t003 | Amend ADR030 §9 and ADR018 Autoscaling row; add standalone and org-downgrade integration tests — **DONE** | 45m   | t001, t002       |
| t004 | Render parity — **DONE** | 30m   | t003             |
| t005 | Simplify — **DONE** | 20m   | t004             |
| t006 | Test coverage — **DONE** | 30m   | t004, t005       |
| t007 | Closeout — **DONE** | 15m   | t006             |

## Definition of done

- Downgrading a Pro or Scale workspace (standalone or via organization dissolve) to Hobby turns off `App.spec.autoscaling.enabled` on every autoscaled service in the workspace (keeping saved min/max/targets via `turnOffAutoscaling`), emits `autoscaling_config_changed` per affected service, and reverts each service to its fixed `spec.replicas`.
- `workspacePlanChangeEffects` and the dashboard downgrade confirmation truthfully state that autoscaling will be disabled on the listed services across all 8 locales (no longer claiming existing autoscaling keeps running on Hobby), and `AutoscalingSection` copy matches.
- `docs/ADR030-pricing.md` §9 and `docs/ADR018/services-lifecycle.md` (Autoscaling row) record the parity alignment with no unsigned divergence remaining.
- Standalone Pro→Hobby and organization Scale→Hobby downgrade tests plus dashboard locale/confirmation tests pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-07; verified against `origin/main@2133f907b6`), item 1.
  - Render's downgrade confirmation lists **"autoscaling disabled"** on a downgrade below Pro ([workspace-plan-change.md](../../../../docs/render-artifacts/workspace-plan-change.md#L64)) and [render.com/docs/scaling](https://render.com/docs/scaling) gates autoscaling to Pro and higher.
  - `lego/backend/internal/workspaces/service.go:1602-1639` (`changePlan`) currently leaves `App.spec.autoscaling.enabled = true` running on Hobby; `dashboard/src/features/workspaces/locales/en.ts:1378` states "Existing autoscaling keeps running and can be turned off", resting on [ADR030 §9](../../../../docs/ADR030-pricing.md#L146-L157) with no user sign-off in ADR018.
- **Goal linkage:** Advances Pillar 1 & Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and ADR030 plan-gate truthfulness.
- **Expected outcome:** Hobby workspaces cannot keep running Pro-only autoscaling after a downgrade, and the downgrade confirmation matches actual platform behavior (matching `w6/m627`'s billing-email downgrade precedent).
- **Why now:** Every other Pro/Scale plan gate and billing-email downgrade is already enforced; closing this unsigned divergence removes the remaining autoscaling plan-gate loophole.
- **Decision state:** Aligning downgrade behavior to Render is the parity-first recommendation under ADR008 (not a divergent choice). Keeping existing autoscaling active on Hobby would require explicit user sign-off in `docs/ADR018/services-lifecycle.md`.
- **Render parity task:** included (`t004`) — changes customer-facing workspace downgrade behavior, `workspacePlanChangeEffects`, service autoscaling state across REST/GraphQL/MCP, and dashboard UI copy.

## Verification — 2026-12-08

- A real Postgres and OpenFGA test exercises Pro → Hobby and Scale → Hobby, including dissolution, in a single API server composition. The fake Kubernetes client verifies that manual replicas and saved targets survive, already-disabled and other-workspace services are untouched, and a failed patch is completed on retry. Re-upgrading allows the stored settings to be reused.
- The test matches the affected-services preview, checks disabled settings and the same event ID on REST, GraphQL and MCP, and checks the resulting workspace webhook feed. The dashboard tests check the confirmation wording and the safe turn-off control on a stale Hobby policy.
- Removing the workspace cleanup callback caused both downgrade cases to fail. Removing the composite patch's workspace lock caused the test that checks the live Kubernetes write to fail.
- The full Workspaces, Apps, and Pricing packages passed under the race detector with local dependencies. The API's downgrade and authorization sweeps passed under the race detector too. The broader race run also exercised an existing concurrent audit test double and timing-sensitive GraphQL and logs tests that failed in that run. The standard backend suite with dependencies passed.
- Dashboard lint and all 15,649 tests passed with four local test workers.
