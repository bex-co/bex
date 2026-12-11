# w36 · m951 — What Blueprint validation passes, the apply does not refuse after it has written

**Worker:** worker36 **Goal:** every refusal a Blueprint apply can meet for a create, a `fromGroup` link across environments, a private reference to a Free web service, or `checksPass` is reported by validate and raised before the apply's first write, so a refused file leaves nothing behind. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Apply runs the create-time checks before its first write — **DONE** | 45m | — |
| [t002](done/t002.md) | A `fromGroup` link to a group scoped to another environment is refused at validate and before any apply write — **DONE** | 60m | — |
| [t003](done/t003.md) | A `host`/`hostport` reference to an existing Free web service is refused when the file leaves out its `plan` — **DONE** | 30m | — |
| [t004](done/t004.md) | `autoDeployTrigger: checksPass` is checked before any write on every path — **DONE** | 45m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

8 tasks, 270m (4h30m).

## Definition of done

- For each of: (a) a create refused at admission on the stack's last resource, (b) a `fromGroup` link to a group scoped to another environment, (c) a `host`/`hostport` reference to an existing Free web service the file declares without `plan`, (d) `checksPass` on a repository without the Checks permission: REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint` and MCP `validate_bex_yml` answer `valid: false` with a located error.
- Applying the same file through `deploy`, `create_blueprint`, a sync or an approval refuses with zero writes: listing projects, environments, env groups, Postgres, Key Value and build sources before and after shows no change.
- A multi-field service `PATCH` with (d) writes no field, and `dryRun: true` create refuses (d) as the create does.
- `cd lego/backend && go test ./internal/apps/...` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` (2026-12-10, Blueprints / `render.yaml`), re-verified against Render's docs and bex's code at `origin/main` `933fe620c7` (local `f3dbab39f2`) and filed by `/pm`; item 2. Absorbs [w34-routine/300](source-300.md), [w34-routine/299](source-299.md), [w34-routine/419](source-419.md) and [w34-routine/282](source-282.md), moved here as evidence and re-read at the checked revision (300's sub-item 5 is already caught at compile). w34-routine/338, proposed with this item, was absorbed by [w5/m931](../../../w5/done/m931/README.md) on 2026-12-10 and is not repeated here.
- **Render evidence (read 2026-12-09):** [private-network](https://render.com/docs/private-network) (Free web services can't receive), [blueprint-spec](https://render.com/docs/blueprint-spec) ("Render retains the current compute plan for an existing service"), [configure-environment-variables](https://render.com/docs/configure-environment-variables#scoping-a-group-to-a-single-environment) (group scoped to one environment), and [infrastructure-as-code](https://render.com/docs/infrastructure-as-code): "If your Blueprint file contains errors, the page instead displays details about those errors" and "If planning fails, fix and push your changes, then plan again". Render states no all-or-nothing rule: t001 and t004 hold bex's own contract (`DeployStack`'s "nothing partially created"; ADR018 w5/m126 "Each create's own plan runs at validate and preview … Each refusal carries the apply's message and code"), which no Render behavior contradicts.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the ADR018 row Blueprint / `render.yaml` IaC (◐ on every surface) in [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md); [ADR049](../../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** a `render.yaml` that validates applies, and one that cannot apply is refused up front, leaving nothing to clean up.
- **Why now:** a refused apply today can leave billable Postgres and Key Value instances, env groups and environments behind, on every surface and on auto-sync; Render's Free private-network rule is skipped whenever a file omits `plan`, which is the usual shape for an existing service.
- **Collision:** t002 and w36/m922 t001 both change `planEnvGroupMove`; t003 and w5/m931 t001 share the effective-tier helper.
- **Render parity task:** included (t005): validate, plan and apply answers change on REST, GraphQL and MCP.

## Closeout (2026-12-10)

Shipped as one commit with this move. Validate (REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint`, MCP `validate_bex_yml`) answers each of the four refusals `valid: false`, located, and every apply (`deploy`, `create_blueprint`, a manual or automatic sync, an approval) refuses it before its first write. `blueprint_refused_apply_test.go` runs each through validate on all three surfaces and through `DeployStack`, `CreateBlueprint`, `SyncBlueprint` and `ApproveBlueprint` (a plan made before the workspace changed), with the workspace's projects, environments, env groups, services, build sources, Postgres and Key Value unchanged after each refusal. Each new test fails with its fix reverted (mutation-checked). `go test ./...` in `lego/backend` and `make lint` pass. Recorded in the ADR018 Blueprint row and ADR049 § What validate refuses, the apply refuses before it writes.

Deviations:

- t001: the create preview runs inside `deployParsedStack`, after its other pre-write checks, for a deploy, a sync and an approval (`DeployRequest.currentActions`), and before admission for a one-step create. An approval previews the plan made when it applies, not the approved one. Step 2 needed no separate check: a new service's link to an existing build source is the create preview's (`planStackApp` → `buildSourceLink`), and an existing service's is the plan's (`blueprintServiceLink`); `TestBlueprintLinkedCommandRefusalWritesNothing` pins w34-routine/300's own repro. A one-step create now resolves a new service's omitted branch twice (its preview and its apply), as a sync's plan and apply already did; `TestCreateBlueprintBuildsTheRepositoryDefaultBranch` says so.
- t002: `refuseMisscopedGroupLinks` runs in `blueprintActionPlan`, which validate, plan and every apply path run before the first write, so `preflightBlueprintEnv` does not repeat it.
- t003: the w5/m931 helper had not landed; `blueprintKeptTier` is added for it and used by `checkBlueprintScalingPlanGate`.
- t004: a Blueprint create's gate is its create plan's (`planNewApp`, shared with `dryRun: true` create); `previewBlueprintChecksPass` covers existing services. A CLI validate that does not know the file's repository passes `checksPass` on a service building from it, and the create or sync judges it. `ChecksPermitted` is asked once per request per repository.
- t005: no drift to file.
