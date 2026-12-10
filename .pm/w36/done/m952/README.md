# w36 · m952 — A Blueprint plan lists, and its sync applies, every change the file declares, with every error

**Worker:** worker36 **Goal:** a plan names each new `fromGroup` link, each unseeded `generateValue`/`sync: false` key, each declared `PORT` and each build-source reference the apply will write, validation reports every resource's error, and MCP `update_blueprint` returns the Blueprint its plan left. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A service plan lists new `fromGroup` links and unseeded `generateValue`/`sync: false` keys — **DONE** | 50m | — |
| [t002](done/t002.md) | A build-source plan lists the same changes, and its `fromDatabase`/`fromService` references — **DONE** | 35m | t001 |
| [t003](done/t003.md) | A declared `PORT` is planned and written on image and Docker web services — **DONE** | 30m | — |
| [t004](done/t004.md) | Validation reports every resource's error — **DONE** | 25m | — |
| [t005](done/t005.md) | MCP `update_blueprint` returns the Blueprint as its plan left it — **DONE** | 20m | — |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 35m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

9 tasks, 240m (4h00m).

## Definition of done

- An existing service or build source that gains a `fromGroup` link, a `generateValue`/`sync: false` key it does not hold, a `fromDatabase`/`fromService` reference, or a declared `PORT` its env does not hold plans `update` on REST `POST /v1/blueprints/validate` and `POST /v1/blueprints/{id}/syncs`, GraphQL `validateBlueprint` / `planBlueprintSync` and MCP `validate_bex_yml` / `plan_blueprint`; the plan waits for Approve and the approved sync writes the change. No plan carries a value.
- A file with planning errors on two resources gets both errors, located, on every validate surface and in a failed plan's notices.
- MCP `update_blueprint` settling `no_changes` returns the same `status` and `lastSync` as the next `get_blueprint`.
- `cd lego/backend && go test ./internal/apps/...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` (2026-12-10, Blueprints / `render.yaml`), re-verified against Render's docs and bex's code at `origin/main` `933fe620c7` (local `f3dbab39f2`) and filed by `/pm`; item 3. Absorbs [w34-routine/307](source-307.md), [w34-routine/420](source-420.md), [w34-routine/445](source-445.md) and [w34-routine/288](source-288.md), moved here as evidence and re-read at the checked revision.
- **Render evidence:** Render's dashboard bundle plans "Add environment group <eg> to <type> <name>" and "Create environment variable with key <key> for <type> <name>" and lists every error under "There were a few problems" ([blueprint-pages.md](../../../../docs/render-artifacts/blueprint-pages.md)); its pinned `validate-blueprint` answer carries `errors`, "A list of validation errors"; a service binds to "the port specified by the `PORT` environment variable". 288 is a consistency fix (Render documents `UpdateBlueprintResponse`'s shape, not its timing): the answer must not contradict the next read.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the ADR018 row Blueprint / `render.yaml` IaC (◐ on every surface) in [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md); [ADR049](../../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** the plan a person approves is the change the sync makes, and a broken file shows all its problems at once.
- **Why now:** a file whose only change is a new group link, a seeded secret or a `PORT` plans `no_changes` today, so plan-and-approve never applies it, and a multi-error file is fixed one error per round trip.
- **Not in this milestone:** the `managedBy: "blueprint"` marker after a file drops a variable (w34-routine/548, 404): w36/m922 recorded it as not Render parity. The value-guessing oracle in the same planner (w34-routine/219) is hardening, not parity; t001 must not widen it.
- **Collision:** run after w36/m950, which adds an operation to the same planner and `planChangesAnything`.
- **Render parity task:** included (t006): plan and validate answers change on REST, GraphQL, MCP and the dashboard.

## Closeout (2026-12-10)

Every task done; the definition of done holds in `go test ./...` (`lego/backend`, `lego/cli`), `make lint` and `yarn lint && yarn test` (`dashboard/`), and each new test fails with its fix reverted. Recorded on the ADR018 Blueprint row. Deviations:

- The plan names the writes in the action's `message`, keys and group names only (`adds environment group shared; creates environment variables SEEDED, SESSION_SECRET`), beside the one value-free `envVars` row (`git.envVars` on a build source). A caller refused the resource's variable names (w36/m921), or a plan with no name source wired, gets every declared `generateValue`/`sync: false` key as a possible creation (`creates whichever of … it does not hold (this plan cannot read its variable names)`), as `planEnvGroupVars` lists a group it cannot read: the answer is the same whatever the resource holds.
- t003 removed `dropServedPortEnv` outright: since w4/m741 an exported `PORT` is `sync: false`, so it only struck declared literals. `generatedPortEnv`'s own predicates (w34-routine/420's third point) are export-side and were left as they are.
- t004: a refusal found before another resource's non-refusal error stands in that error's place, as it did when the plan stopped at the first refusal. No current plan refusal carries a conflict sentinel first, so the conflict-first case is covered at `blueprintRefusalValidation`, which now serves both validation stages.
- t005: since w36/m950 a `created` Blueprint's plan settles `no_changes` only over resources it already manages, so the test claims the service for the Blueprint first, as m950's tests of that branch do, and changes the branch (the fake fetcher serves only `render.yaml`). `update_blueprint`'s plan keeps recording `apps.PlanBlueprint` as its audit verb.
- Two fixtures (`TestBlueprintEmptyEnvironmentSerializedReapply`, `TestBlueprintEmptyInlineEnvironmentKeepsGroupAndSeedOwnership`) wired an env seeder without the name source production wires beside it (`server.go`, both the secrets service); they now wire both.
