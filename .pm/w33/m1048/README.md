# w33 · m1048 — Workspace and organization plan downgrades preview real billable domains across org workspaces, stay open during dunning, clear cached login gates at once, and enforce legacy IP-rule and protected-environment guards

**Worker:** worker33 **Goal:** make workspace, organization, and service plan downgrades truthful and safe across every path — accurate custom-domain metering previews across all organization workspaces, unblocked recovery downgrades during dunning, immediate `twofactor.Gate` invalidation on cleared login enforcement, and consistent inbound-IP-rule and protected-environment Admin guards. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Evaluate all organization workspaces on `Enterprise → Scale` in `PlanChangeEffects` and exclude `HostRedirects` in the storeless fallback | 35m | — |
| t002 | Skip `RequirePlanBilling` on paid-to-lower-paid downgrades in `changePlan` and `changeOrganizationPlan` | 30m | — |
| t003 | Invalidate `twofactor.Gate` via `TwoFactorChanged` on downgrades below Pro and organization dissolution | 35m | t002 |
| t004 | Use `PubliclyRoutable()` and skip terminating Apps in `inboundIPRules`, and enforce `requireUnprotected` when `SetPlan("free")` clears `preDeployCommand` | 45m | — |
| t005 | Render parity — verify plan-downgrade previews, dunning recovery, login-gate clearing, and protected-environment refusals across GraphQL, REST, MCP, and dashboard | 25m | t001, t003, t004 |
| t006 | Simplify — run `/simplify` over the changed workspace, org, and apps plan-downgrade code | 20m | t005 |
| t007 | Test coverage — verify every regression test fails on pre-fix behavior and passes under `go test` and `make lint` | 25m | t006 |
| t008 | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links | 15m | t007 |

## Definition of done

- `workspacePlanChangeEffects(id, "scale")` on an `Enterprise` organization evaluates every workspace in the organization (not only the primary), emitting `custom_domains_metered` whenever any org workspace exceeds Scale's 25-domain allowance; the storeless K8s fallback in `planEffectUsage` excludes `App.Spec.HostRedirects` keys so it agrees with `CountedCustomDomains`.
- `workspaces.Service.ChangePlan` allows every paid-to-lower-paid downgrade (`enterprise → scale` on an org primary, and standalone `scale`/`enterprise → pro`/`scale`) under `ErrBillingEnforced` and without a payment method, while all upward paid transitions still run `RequirePlanBilling` before any write.
- Downgrading a standalone workspace below Pro (`Pro → Hobby`) or dissolving an organization (`Scale`/`Enterprise → Pro`/`Hobby`) immediately calls `s.TwoFactorChanged` for the affected workspace(s) and `core.OrganizationObject(orgID)`, unblocking previously refused callers in `twofactor.Gate` with zero TTL wait.
- `workspaces.Service.inboundIPRules` / `serviceRestrictsInbound` catches legacy `spec.type == ""` web services with restricting IP rules and ignores terminating Apps (`!a.DeletionTimestamp.IsZero()`).
- `apps.Service.checkPlan` enforces `s.requireUnprotected(ctx, a, "redefine")` whenever `planClearsPreDeploy(a, tier)` is true, refusing a non-Admin Developer (`403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED`) on REST `PATCH /v1/services/{id}`, GraphQL `updateServicePlan`, and MCP `update_service` (including `dryRun: true`) while allowing workspace Admins.
- `cd lego/backend && go test ./internal/workspaces/... ./internal/apps/... ./internal/twofactor/... ./internal/usage/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, item 1), verified against Render docs and `origin/main` `7fe1164001`; transfers [w34-routine/327](../../w34-routine/327.md), [w34-routine/328](../../w34-routine/328.md), [w34-routine/333](../../w34-routine/333.md), [w34-routine/334](../../w34-routine/334.md), and [w34-routine/380](../../w34-routine/380.md) from `w34-routine`.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) — closes live plan-downgrade gaps under [ADR018/identity-workspaces-account.md](../../../docs/ADR018/identity-workspaces-account.md) (**Workspace lifecycle**, **Workspaces per user / Organizations**, **Workspace-enforced 2FA**, **Workspace-enforced Google login**, **Organization-enforced 2FA and login methods**, **Workspace inbound IP rules**) and [ADR018/deployment-sources-iac.md](../../../docs/ADR018/deployment-sources-iac.md) (**Projects & environments**).
- **Expected outcome:** Admins downgrading workspaces, organizations, or services see truthful org-wide domain previews, can always downgrade out of dunning, experience immediate login-gate clearing, and cannot leak legacy inbound IP rules or let Developers erase protected-environment pre-deploy commands via Free-plan downgrades.
- **Why now:** All five defects are confirmed live in `origin/main` `7fe1164001` with zero external gates; fixing them together closes the entire plan-downgrade drift cluster in one pass.
- **Render parity closing task:** Included (`t005`) because this milestone changes customer-facing GraphQL, REST, MCP, and dashboard downgrade behavior.
