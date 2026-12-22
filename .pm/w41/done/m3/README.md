# w41 · m3 — Environment protection and network isolation need Pro, and a refused plan check is 403, as on Render

**Worker:** worker41 **Goal:** below Pro, protecting an environment is refused as turning network isolation on already is, and on REST either refusal is Render's documented 403; already-protected environments keep working, and the dashboard shows Render's paywall. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A plan check that refuses an environment write answers 403 on REST — **DONE** | 1h | w41/m1/t001 |
| [t002](done/t002.md) | Protection joins isolation behind Pro on every write path — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The Permissions card shows Render's paywall below Pro — **DONE** | 1h | t002 |
| [t004](done/t004.md) | ADR030, ADR018 and the production count — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~6h10m**.

## Definition of done

1. In a Hobby workspace, turning network isolation on or protecting an environment answers 403 on REST `PATCH /v1/environments/{id}`, `POST /v1/environments` and `POST /v1/projects`, with Render's error body. GraphQL and MCP answer the coded `PLAN_FEATURE_REQUIRED` refusal (`params.feature` `networkIsolation` or the new protection key). A Blueprint that sets `permissions.protection: enabled` or `networking.isolation: enabled` in a Hobby workspace fails validation, and its apply writes nothing.
2. Turning either off, or re-sending the state an environment already has, is accepted on every plan. Environments a Hobby workspace protected before this ships stay protected and enforced.
3. Below Pro, an environment's Permissions card shows "Protected environments and team collaboration are available on the Pro plan." with Upgrade (8 locales) in place of its form, unless the environment is already protected.
4. ADR030 lists protection under Pro and higher, ADR018's Projects & environments row and `docs/render-artifacts/project-environments.md` say so, and the production count of protected environments in Hobby workspaces is recorded (read-only).
5. `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-21), item 3, filed by `/pmx them all to w41`. Supersedes [w1/180](../../../w1/done/180.md), parked 2026-12-04 because Render's sources disagreed.
  - **Render** (live OpenAPI, read 2026-12-21, `update-environment`): "Enabling environment protection or network isolation requires Pro or higher (Professional or higher on legacy pricing). Requests that fail this plan check return `403`." Render's dashboard bundle (w1/180, re-read 2026-12-04) draws the Permissions card's Pro paywall on `DENY_INSUFFICIENT_TIER`: "Protected environments and team collaboration are available on the Pro plan." render.com/pricing (re-read 2026-12-21) still ticks "Protected environments" on Hobby.
  - **bex** (at `a86545a736`): the isolation refusal is `core.NewPlanFeatureError` (`lego/backend/internal/core/plan_gate.go`), a 400 on REST ("bad request: networkIsolationEnabled: network-isolated environments require the Pro plan or higher; …", pinned by `lego/backend/internal/environments/acl_test.go`). `planFeatures` has no protection feature, so every plan may protect.
- **Decision state:** w1/180 asked which Render source bex follows. On 2026-12-21 the agent, acting as platform owner on the user's delegation ("你是平台owner，验证它们真的是该做的"), chose its option B: follow Render's API reference. This was not the user's own call, and the user can reverse it. The reasons:
  - The API reference states the server's rule and its status code, and the dashboard bundle agrees with it; only the pricing table disagrees.
  - A bex Hobby workspace has one member (`lego/backend/internal/store/plans.go`, `MaxMembers: 1`). Protection restricts non-Admin members, so on Hobby it restricts no one, and the gate takes nothing away from a Hobby workspace.
  - Already-protected Hobby environments stay protected, the parity-sufficient choice network isolation already makes.
  - **If the user prefers Render's pricing page:** t002 and t003 are dropped and t001 stays, since every Render source puts isolation at Pro.
- **403 on the create routes:** Render documents the 403 on `update-environment`. `POST /environments` and `POST /projects` run the same check, so bex answers 403 there too. This is bex's reading under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), to revisit if a live read of Render differs.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR030](../../../../docs/ADR030-pricing.md) (pricing and plan features); [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md), Projects & environments row.
- **Expected outcome:** a client written against Render's API reference reads the same status and the same plan rule from bex, and the settings page reads as Render's.
- **Why now:** Render's server contract settled the question w1/180 had parked since 2026-12-04, and its 403 is in the pin [w41/m1/t001](../m1/done/t001.md) moves to.
- **Render parity task included** (t005): REST, GraphQL, MCP, Blueprints and the dashboard change.
- **Out of scope:** other plan-gated refusals (inbound IP rules, webhooks, …) keep their 400; Render documents a 403 only for these two.

## What shipped (2026-12-21)

- **t001.** `core.environmentFeatureRefusal` answers an environment plan refusal on `ErrForbidden`, so REST is 403 with Render's error body (`{id, message}`; the `PLAN_FEATURE_REQUIRED` code is filtered on Render's operations), while GraphQL keeps `extensions.code` `PLAN_FEATURE_REQUIRED` with its params and MCP its `PLAN_FEATURE_REQUIRED: ` prefix. The message drops the `bad request:` prefix it carried as a 400: `networkIsolationEnabled: network-isolated environments require the Pro plan or higher; this workspace is on Hobby`. Every other plan feature keeps its 400 (`NewPlanFeatureError`).
- **t002.** `core.FeatureEnvironmentProtection` (`params.feature` `environmentProtection`, Pro) and `RequireEnvironmentProtection`/`EnvironmentProtectionRefusal`, with isolation's rules: only turning protection on below Pro is refused. Every write path checks it before any write: `environments.Service` create (`createWithACL`), `Update` and `SetACL` (through `requireACLPlan`, which judges the merged settings, so re-sending the current state passes), MCP `update_environment`'s preflight, `projects.Service`'s create with environments (`invalid request body at /environments/<i>/protectedStatus: …`), and the Blueprint validate (`…/permissions/protection`) and apply (inside the grouping transaction, which rolls back). Protection enforcement on already-protected environments is unchanged.
- **t003.** Below Pro, the Permissions card hides Edit and shows "Protected environments and team collaboration are available on the Pro plan." with Upgrade (8 locales, `environments.permissionsPaywall`), as the Connections card shows its gate; an already protected environment keeps its form. The loading frame draws the same gate (`permissionsGated` in `useEnvironmentSettingsAccess`).
- **t004.** ADR030 moves Protected environments from "Same on every plan" to a gate after Render's API reference (§9 table, machine codes, the plan-table row and a paragraph on the row), `plan_table_test.go` holds the row to `gateByAPIReference` (it fails once the pricing page stops ticking Hobby), and ADR018's Projects & environments row, its surface-pins line and `docs/render-artifacts/project-environments.md`'s Plans line state the shipped rule. **Production count** (read-only, `bex-db` primary, 2026-12-22T00:41Z): 78 Hobby workspaces held 1 environment, neither protected nor isolated; no Hobby environment was protected, so nothing is grandfathered.
- **t005 (Render parity).** REST, GraphQL and MCP share the service verbs, so they refuse and accept the same cases; only the transport differs (403, coded GraphQL error, coded MCP text). Blueprint validate and apply refuse the same files. The dashboard gates the one surface that writes protection (the Permissions card); the New environment dialog and the environment menu never set it. The bex CLI has no environment command. Not observed: Render's own 403 message text and whether Render answers 403 on `POST /environments` and `POST /projects` (bex's reading, as recorded above); no Render SDK walk was run, because the composed-server test (`TestEnvironmentPlanChecksAnswerRenders403`) already validates each 403 body against the pinned schema, and w41 has no dev-N stack for a browser walk.
- **t006 (Simplify).** `/simplify` ran over the diff and reflowed one doc comment. The rest was already shared as written: the Upgrade row both choice cards draw is `ProPlanGate`, the refusal's message and params are built once (`planFeatureRefusal`), and both environment gates share `requireEnvironmentFeature` and `environmentFeatureRefusal`.
- **t007 (Test coverage).** `TestEnvironmentPlanChecksAnswerRenders403` (api, composed server: the three REST routes, 403 body, nothing written, Pro accepted), `TestEnvironmentPlanRefusalsAreCodedOnGraphQLAndMCP` and `TestEnvironmentProtectionNeedsProPlan` (environments: every verb, legacy protection re-sent, renamed and unprotected on Hobby), `TestCreateWithEnvironmentsFollowsThePlan` (projects, Postgres), `TestBlueprintValidateReportsHobbyProtection` and `TestBlueprintValidateKeepsLegacyProtection` (apps), the core gate tests, and the dashboard's card, hook and loading-frame tests. Reverting the 403, the `requireACLPlan` protection check, the Blueprint apply gate or the dashboard gate each fails a test.

