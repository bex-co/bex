# w37 · m979 — A save, a build or a setting opens at most one deploy, and only for a change

**Worker:** worker37 **Goal:** Each save, build or setting change opens at most one deploy per service, and an unchanged value opens none, so deploy history and rollouts follow what the user changed. **Status:** blocked (t001–t003 and t005–t007 done; t004 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One build deploys each linked service once, however the service is named](done/t001.md) — **DONE** | 25m | — |
| t002 | [A deploying environment save during an in-flight deploy opens one waiting deploy](done/t002.md) — **DONE** | 35m | — |
| t003 | [Setting a port or publish path to its current value opens no deploy](done/t003.md) — **DONE** | 35m | — |
| t004 | [Live check on dev-37](t004.md) | 30m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

## Definition of done

1. On `dev-37`, `POST /v1/build-sources/{buildSourceId}/builds` (and GraphQL `triggerBuild`, MCP `trigger_build_source_build`) naming one linked service by its `srv-` id and by its name opens one `awaiting_build` deploy for it, not two.
2. A "Save and deploy" environment edit made while a deploy is in flight, under Render's Wait policy, opens exactly one waiting deploy, and that deploy runs the served build once the first finishes. No self-superseded canceled row appears in the deploy history.
3. Setting a service's port, or a static site's publish path, to its current value answers the unchanged service and opens no deploy, on GraphQL, MCP and the dashboard.
4. `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 2: the deploy lifecycle), 2026-12-10, item 3, verified against `origin/main@06b29c92cb` the same day. Absorbs w34-routine/409, 412, 130 and 133, each carrying a 2026-12-10 scope note.
- **Verified in code:** `resolveBuildDeployTargets` (`lego/backend/internal/deploys/build_sources.go:334-361`) appends one target per entry of `deploy.serviceIds` after `AuthorizeApp` resolves names and ids alike, and never dedupes by `core.AppPublicID`. `finalizeEnvironmentPatch` applies `rollout.WithSaveOnly` only when `saveMode == SaveModeOnly` (`secrets/batch.go:568`), so with a deferred deploy (`deferServedBuildDeploy`, `:669`) the edit also rolls at once and supersedes it. `SetPort` returns early only for clearing an unset port (`apps/service.go:6687`), then stamps `RestartedAt`. `SetPublishPath` stamps it with no check (`:7977-7980`).
- **Render:** Render's Wait overlap policy queues a single deploy behind the one in flight (the policy w4/667 implemented). Render's `PATCH /services/{id}` saves settings without deploying (w8-routine/m135). That an unchanged value opens no deploy is a recommendation under ADR008, not verified against Render's dashboard.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 Deploys](../../../docs/ADR018/deploys.md) rows on build-source deploys, overlapping deploys and settings changes.
- **Expected outcome:** No back-to-back rollouts of the same build, no phantom canceled deploys in history, and no redeploy for a save that changed nothing.
- **Why now:** Each of these restarts production instances for nothing: a duplicate rollout, a full rebuild instead of the served build (409), or a restart for an unchanged value. All four sit unowned in w34-routine.
- **Render parity:** Included: REST, GraphQL and MCP build triggers, environment saves and the two setters, plus the dashboard's settings forms.

## Outcome

- **2026-12-11, `388dac4271`:** A custom-scope build naming a service by its `srv-` id and by its name opens one `awaiting_build` deploy for it, and a suspended service named twice is skipped once (`resolveBuildDeployTargets` dedupes by `core.AppPublicID`). A "Save and deploy" environment edit that moves a Blueprint-declared variable off `spec.Env` behind a deploy in flight holds that move for the waiting deploy (`rollout.WithSaveOnly`), so the waiting deploy is the only one and runs the served build. `SetPort` and `SetPublishPath` answer the unchanged service for the value it has, with no write, audit row or deploy, on GraphQL, REST and MCP; the old port guard's swallowing of a change to 10000 is gone with it. Definition of done item 4 holds: `go test ./...` passes in `lego/backend`, and `make lint` passes.
- **Left:** t004's live check (definition of done items 1–3). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and this host has no kind, kubectl or helm. The check runs on production as the QA user once its pin carries `388dac4271` (t004), then t008 closes out, closing w34-routine/409, 412, 130 and 133.
