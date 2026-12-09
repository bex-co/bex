# w33 · m804 — A Blueprint sync rolls each changed service once, with its `fromService`/`fromGroup` copies already set

**Worker:** worker33 **Goal:** one Blueprint sync opens at most one deploy per changed service, every release it starts already holds the variables the file copies (`fromService.envVarKey`, `fromGroup`), and an unchanged re-sync opens none. **Status:** blocked (t001 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A sync writes a service's changed and new env copies in one store write, with one projection, one audit row and at most one rollout (`w31/410`) — **DONE** | 35m | — |
| [t002](t002.md) | A key leaves `spec.Env` only in the same write that puts its copy in the store, and a sibling's `sync: false` copy is stored from the first deploy (`w31/411`) | 40m | t001 |
| [t003](t003.md) | Prove both on a local dev environment: deploy counts per service and the variable present from the first pod | 35m | t002 |
| [t004](t004.md) | Render parity | 25m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, about 3h10m**.

## Definition of done

- A sync that changes two existing `fromService.envVarKey` copies and adds a third on one service opens exactly one deploy for it, with no self-superseded canceled deploy, through MCP `deploy`, REST `POST /v1/blueprints/deploy`, `sync_blueprint`/`approve_blueprint` and GraphQL `syncBlueprint` (one shared path, `applyStackServices`).
- A sync that moves a literal into a `fromService.envVarKey` copy (or a `fromGroup` copy) opens at most one deploy, and no release of the service is ever created whose environment lacks the variable (checked on the `App` revisions and the projected Secret, not only the final state).
- A Blueprint whose consumer copies a sibling's `sync: false` literal stores the copy on the first deploy, and an immediate identical re-sync opens zero deploys.
- A failed copy write leaves the key on `spec.Env`.
- Replayed on a local `dev-N` (`scripts/dev-env.sh <N>`), then on `bex-canary` once production carries the commits; `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-06), item 4, checked against `HEAD` `b9a1f0b2ee` and Render's docs the same day; promotes and absorbs [w31/410](../../../w31/done/410.md) and [w31/411](../../../w31/done/411.md) (`/qa-find-bugs-mcp w31`, 2026-12-02).
- **Render reference:** render.com/docs/infrastructure-as-code: "Each push to the linked branch that modifies your Blueprint file triggers a deploy of any added or modified resources" (captured 2026-12-02 in [docs/render-artifacts/blueprint-pages.md](../../../../docs/render-artifacts/blueprint-pages.md#when-the-next-sync-runs)) and "Whenever you update a Blueprint, Render automatically redeploys any affected services to apply the new configuration" (read 2026-12-06). render.com/docs/blueprint-spec: a `fromService` `envVarKey` copy takes the referenced variable's value on each Blueprint sync (paraphrase; the section was read through a summary on 2026-12-06, not verbatim).
- **Not captured on Render:** how many deploys Render opens for one service in one sync. "A deploy of any … modified resources" is read as one per resource; bex opening N+1 self-superseding deploys and rolling a release without the copied variable contradict that reading and the copy's documented outcome.
- **Goal linkage:** ADR008 § Render parity first; ADR049 `render.yaml` parity ([docs/ADR049-render-yaml-parity.md](../../../../docs/ADR049-render-yaml-parity.md)).
- **Expected outcome:** no Blueprint sync serves traffic without a variable the file copies, and a sync of several copies costs one deploy, not N+1 canceled ones.
- **Why now:** `w31/411` serves live traffic with the copied variable missing on an ordinary second sync, and every cited line is unchanged at `b9a1f0b2ee` (`internal/secrets/copy.go:76-96`, `internal/apps/deploy.go:1631-1640`, `:4540-4543`).
- **Render parity:** included; Blueprint sync is a REST, GraphQL, MCP and dashboard surface (Manual sync and approve).


## Progress and replay gate

The copy write now merges all resolved values for a consumer in one quota-checked CAS and one release patch. The activity feed gets one action, while the workspace audit log keeps Render’s per-kind create and update events. Targeted tests cover a mixed generated/live batch, one deploy for two changed and one new key, no writes on quota refusal, a failed copy retaining the original literal, and a sibling seed copy present on create and unchanged on immediate re-sync.

The live replay needs an isolated w33 harness with OpenBao and a working local Kubernetes API. On 2026-12-08 the harness refused `bash scripts/dev-env.sh 33 status` because it accepts only slots 1–10, and the shared CAPD control-plane endpoint refused its readiness check. The mixed-copy regression now verifies that the copied binding and changed service settings reach one release, a failed copy preserves the preceding release, and an identical retry opens no new release. The local and production replays and closeout remain open.
