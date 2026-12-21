# w41 · m3 — Environment protection and network isolation need Pro, and a refused plan check is 403, as on Render

**Worker:** worker41 **Goal:** below Pro, protecting an environment is refused as turning network isolation on already is, and on REST either refusal is Render's documented 403; already-protected environments keep working, and the dashboard shows Render's paywall. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A plan check that refuses an environment write answers 403 on REST | 1h | w41/m1/t001 |
| [t002](t002.md) | Protection joins isolation behind Pro on every write path | 1h30m | t001 |
| [t003](t003.md) | The Permissions card shows Render's paywall below Pro | 1h | t002 |
| [t004](t004.md) | ADR030, ADR018 and the production count | 45m | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~6h10m**.

## Definition of done

1. In a Hobby workspace, turning network isolation on or protecting an environment answers 403 on REST `PATCH /v1/environments/{id}`, `POST /v1/environments` and `POST /v1/projects`, with Render's error body. GraphQL and MCP answer the coded `PLAN_FEATURE_REQUIRED` refusal (`params.feature` `networkIsolation` or the new protection key). A Blueprint that sets `permissions.protection: enabled` or `networking.isolation: enabled` in a Hobby workspace fails validation, and its apply writes nothing.
2. Turning either off, or re-sending the state an environment already has, is accepted on every plan. Environments a Hobby workspace protected before this ships stay protected and enforced.
3. Below Pro, an environment's Permissions card shows "Protected environments and team collaboration are available on the Pro plan." with Upgrade (8 locales) in place of its form, unless the environment is already protected.
4. ADR030 lists protection under Pro and higher, ADR018's Projects & environments row and `docs/render-artifacts/project-environments.md` say so, and the production count of protected environments in Hobby workspaces is recorded (read-only).
5. `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-21), item 3, filed by `/pmx them all to w41`. Supersedes [w1/180](../../w1/done/180.md), parked 2026-12-04 because Render's sources disagreed.
  - **Render** (live OpenAPI, read 2026-12-21, `update-environment`): "Enabling environment protection or network isolation requires Pro or higher (Professional or higher on legacy pricing). Requests that fail this plan check return `403`." Render's dashboard bundle (w1/180, re-read 2026-12-04) draws the Permissions card's Pro paywall on `DENY_INSUFFICIENT_TIER`: "Protected environments and team collaboration are available on the Pro plan." render.com/pricing (re-read 2026-12-21) still ticks "Protected environments" on Hobby.
  - **bex** (at `a86545a736`): the isolation refusal is `core.NewPlanFeatureError` (`lego/backend/internal/core/plan_gate.go`), a 400 on REST ("bad request: networkIsolationEnabled: network-isolated environments require the Pro plan or higher; …", pinned by `lego/backend/internal/environments/acl_test.go`). `planFeatures` has no protection feature, so every plan may protect.
- **Decision state:** w1/180 asked which Render source bex follows. On 2026-12-21 the agent, acting as platform owner on the user's delegation ("你是平台owner，验证它们真的是该做的"), chose its option B: follow Render's API reference. This was not the user's own call, and the user can reverse it. The reasons:
  - The API reference states the server's rule and its status code, and the dashboard bundle agrees with it; only the pricing table disagrees.
  - A bex Hobby workspace has one member (`lego/backend/internal/store/plans.go`, `MaxMembers: 1`). Protection restricts non-Admin members, so on Hobby it restricts no one, and the gate takes nothing away from a Hobby workspace.
  - Already-protected Hobby environments stay protected, the parity-sufficient choice network isolation already makes.
  - **If the user prefers Render's pricing page:** t002 and t003 are dropped and t001 stays, since every Render source puts isolation at Pro.
- **403 on the create routes:** Render documents the 403 on `update-environment`. `POST /environments` and `POST /projects` run the same check, so bex answers 403 there too. This is bex's reading under [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first), to revisit if a live read of Render differs.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR030](../../../docs/ADR030-pricing.md) (pricing and plan features); [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md), Projects & environments row.
- **Expected outcome:** a client written against Render's API reference reads the same status and the same plan rule from bex, and the settings page reads as Render's.
- **Why now:** Render's server contract settled the question w1/180 had parked since 2026-12-04, and its 403 is in the pin [w41/m1/t001](../done/m1/done/t001.md) moves to.
- **Render parity task included** (t005): REST, GraphQL, MCP, Blueprints and the dashboard change.
- **Out of scope:** other plan-gated refusals (inbound IP rules, webhooks, …) keep their 400; Render documents a 403 only for these two.
