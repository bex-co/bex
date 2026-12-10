# w36 · m950 — Adopting existing resources plans Render's "Associate … with this Blueprint", and the Blueprint then manages and lists them

**Worker:** worker36 **Goal:** a Blueprint whose file names resources no Blueprint manages plans one `associate` action for each, waits for Approve, and once applied claims, labels and lists them; `deploy` with `repo` registers a Blueprint that owns and lists what it deployed. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | An unowned resource the file names plans an `associate` action, and an adopt-only plan waits for Approve | 60m | — |
| [t002](t002.md) | Applying an `associate` action claims and labels the resource, and opens no deploy | 40m | t001 |
| [t003](t003.md) | `deploy` with `repo` registers a Blueprint that owns what it deployed, and env groups list under their current names | 45m | — |
| [t004](t004.md) | The sync page reads Render's Associate sentence, and ADR049 says adopting plans an association | 30m | t001 |
| [t005](t005.md) | Render parity | 20m | t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 35m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

8 tasks, 255m (4h15m).

## Definition of done

- Disconnect a Blueprint and create it again with `existingResources: "adopt"` over its unchanged resources: REST `POST /v1/blueprints`, GraphQL `createPlannedBlueprint` and MCP `create_blueprint` answer `planningOutcome: "planned"` with one `associate` action per resource, and the dashboard sync page reads Render's "Associate … with this Blueprint" for each.
- After Approve, `get_blueprint` / `GET /v1/blueprints/{id}` / GraphQL `blueprint` list every one of them, each holds a `blueprint_resource_claims` row and the ownership labels, no deploy was opened for them, and a second Blueprint naming one is refused with `BLUEPRINT_RESOURCE_CONFLICT`.
- MCP `deploy` / REST `POST /v1/blueprints/deploy` with `repo` produce a Blueprint whose read lists what the deploy created; an owned env group renamed outside the file is listed under its current name.
- A Blueprint whose resources it already owns and that match the file still settles `no_changes`.
- `cd lego/backend && go test ./internal/apps/...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` (2026-12-10, Blueprints / `render.yaml`), re-verified against Render's docs and bex's code at `origin/main` `933fe620c7` (local `f3dbab39f2`) and filed by `/pm`; item 1. Absorbs four QA findings, moved here as evidence: [w34-routine/304](source-304.md) and [w34-routine/447](source-447.md) (one root cause), [w34-routine/310](source-310.md) and the env-group half of [w34-routine/312](source-312.md) (its build-source half was fixed by `3aba3d8a3b`, w36/m837). Every cited line was re-read at the checked revision and still holds.
- **Render evidence (read 2026-12-09):** [render.com/docs/infrastructure-as-code](https://render.com/docs/infrastructure-as-code): `--existing-resources adopt` "takes over matching resources and updates them to match your Blueprint"; Blueprint-managed resources "show an icon in the Render Dashboard". Render's dashboard bundle plans `CaptureService`/`CaptureDatabase`/… actions worded "Associate <type> <name> with this Blueprint" ([blueprint-pages.md](../../../docs/render-artifacts/blueprint-pages.md) § Action sentences). Render's prose does not say when it plans a capture; the action exists only to bring an existing resource under a Blueprint, so planning it for each unowned match is the reading this milestone takes.
- **Divergence without sign-off:** ADR049 ("Its resources come under its ownership on its next sync") and blueprint-pages.md § Still apart record the missing association, and no section file under `docs/ADR018/` records the user's sign-off, so AGENTS.md's parity rule says to amend them.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the ADR018 row Blueprint / `render.yaml` IaC (◐ on every surface) in [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md); [ADR049](../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** an adopted resource is managed from the first approved plan: listed under its Blueprint, claimed, and guarded against a second Blueprint.
- **Why now:** adopting is the path `generate_blueprint` and REST/GraphQL create advertise (REST defaults to `adopt`). Today the "synced" Blueprint lists `resources: []` and two Blueprints can adopt the same service, which defeats w8-routine/m23's fail-closed ownership. `deploy` with `repo` (310) is bex's own verb, included because its Blueprint otherwise lists nothing.
- **Collision:** w36/m922 and w36/m952 also change `blueprint_state_plan.go` and `planChangesAnything`; run this milestone before m952.
- **Render parity task:** included (t005): Blueprint plan, approve and read answers change on REST, GraphQL, MCP and the dashboard.
