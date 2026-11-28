# rt-simplify-logic ledger

Earlier runs' **Deferred** and **Skipped** findings, read at the start of every run and updated by its change (see the ground rules in [SKILL.md](SKILL.md)). One line per finding, newest first, at most 40 entries.

## Deferred

None yet.

## Skipped

- 2026-11-28 lego/backend/internal/deploys/service.go Cancel — twin Deferred/AwaitingBuild queue-drain blocks differ by queue protocol; unifying adds indirection without removing a hazard (same reason as setSuspended below).
- 2026-11-28 lego/backend/internal/store/reconciler.go recordDeploy/ReconcileOnce/observedDeployStatus — long precedence chains already factored into named helpers; reordering risks which status wins.
- 2026-11-28 lego/backend/internal/agentsessions/service.go Steer — 200-line sequential validation pipeline with early returns; splitting makes once-called helpers.
- 2026-11-28 lego/backend/internal/apps/blueprint.go runSync — sequential fetch/admit/stage orchestration already factored into failSource/settleStage closures.
- 2026-11-28 lego/backend/internal/core/base.go resolveAuthorizedApp — sensitive ordered authz resolution; reordering risks the denial-vs-absence answer.
- 2026-11-28 lego/backend/internal/events/service.go view — Render-ordered per-type field mapping; table-driving splits field sets without removing a hazard.
- 2026-11-28 lego/backend/internal/logs/service.go followBuild — streaming orchestration with phase-order comments; inherent concurrency, not convoluted branching.
- 2026-11-28 dashboard/src/features/services/lib/cron.ts — robfig port pinned by the shared vector table; restructuring risks parity.
- 2026-11-28 dashboard/src/features/metrics/lib/chart-events.ts describeEvent — type taxonomy switch with per-type wording; idiomatic dispatch.
- 2026-11-20 lego/backend/internal/apps/blueprint_state_plan.go PlanBlueprintResource — long service branch is sequential per-field gates with early returns, other arms are a kind dispatch; splitting makes once-called helpers.
- 2026-11-20 lego/backend/internal/apps/deploy.go parseCompiledStack — 170 lines but linear build/env/database/service passes with early returns; no shared condition to table.
- 2026-11-20 lego/backend/internal/usage/service.go resolveServiceNames — long but three independent kind blocks; the sandbox Deleted override is intentional specialization, covered by comments.
- 2026-11-20 lego/backend/internal/apps/service.go setSuspended — else-if ladder reads as sequential resume guards; unifying the verbs adds indirection without removing a hazard.
- 2026-11-20 lego/backend/internal/agentsession/model.go RegisteredModelEndpoint — 4-operator condition is the documented release/route/BYO precedence; tests pin each arm.
- 2026-11-20 lego/backend/internal/sandbox/agent_dispatch.go CleanupAgentDispatches — negated match condition is the documented abandoned-generation rule; naming it is cosmetic.
- 2026-11-17 lego/backend/internal/apps/blueprint_plan.go probeBlueprintServiceSpec — long but already table-driven (appliers + applies/omits); restructuring risks the plan/apply parity it guards.
- 2026-11-17 lego/backend/internal/agenttranscript/coalesce.go toolChunk — big switch is a chunk-type dispatch with linear cases, not convoluted logic.
- 2026-11-17 lego/backend/internal/apps/deploy.go currentStateCopyProblems — deep-looking nesting is loop guards with continue; already in early-exit style.
