# w37 · m979 — A save, a build or a setting opens at most one deploy, and only for a change

**Worker:** worker37 **Goal:** Each save, build or setting change opens at most one deploy per service, and an unchanged value opens none, so deploy history and rollouts follow what the user changed. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One build deploys each linked service once, however the service is named](done/t001.md) — **DONE** | 25m | — |
| t002 | [A deploying environment save during an in-flight deploy opens one waiting deploy](done/t002.md) — **DONE** | 35m | — |
| t003 | [Setting a port or publish path to its current value opens no deploy](done/t003.md) — **DONE** | 35m | — |
| t004 | [Live check on dev-37](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t007 |

## Definition of done

1. On `dev-37`, `POST /v1/build-sources/{buildSourceId}/builds` (and GraphQL `triggerBuild`, MCP `trigger_build_source_build`) naming one linked service by its `srv-` id and by its name opens one `awaiting_build` deploy for it, not two.
2. A "Save and deploy" environment edit made while a deploy is in flight, under Render's Wait policy, opens exactly one waiting deploy, and that deploy runs the served build once the first finishes. No self-superseded canceled row appears in the deploy history.
3. Setting a service's port, or a static site's publish path, to its current value answers the unchanged service and opens no deploy, on GraphQL, MCP and the dashboard.
4. `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 2: the deploy lifecycle), 2026-12-10, item 3, verified against `origin/main@06b29c92cb` the same day. Absorbs w34-routine/409, 412, 130 and 133, each carrying a 2026-12-10 scope note.
- **Verified in code:** `resolveBuildDeployTargets` (`lego/backend/internal/deploys/build_sources.go:334-361`) appends one target per entry of `deploy.serviceIds` after `AuthorizeApp` resolves names and ids alike, and never dedupes by `core.AppPublicID`. `finalizeEnvironmentPatch` applies `rollout.WithSaveOnly` only when `saveMode == SaveModeOnly` (`secrets/batch.go:568`), so with a deferred deploy (`deferServedBuildDeploy`, `:669`) the edit also rolls at once and supersedes it. `SetPort` returns early only for clearing an unset port (`apps/service.go:6687`), then stamps `RestartedAt`. `SetPublishPath` stamps it with no check (`:7977-7980`).
- **Render:** Render's Wait overlap policy queues a single deploy behind the one in flight (the policy w4/667 implemented). Render's `PATCH /services/{id}` saves settings without deploying (w8-routine/m135). That an unchanged value opens no deploy is a recommendation under ADR008, not verified against Render's dashboard.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 Deploys](../../../../docs/ADR018/deploys.md) rows on build-source deploys, overlapping deploys and settings changes.
- **Expected outcome:** No back-to-back rollouts of the same build, no phantom canceled deploys in history, and no redeploy for a save that changed nothing.
- **Why now:** Each of these restarts production instances for nothing: a duplicate rollout, a full rebuild instead of the served build (409), or a restart for an unchanged value. All four sit unowned in w34-routine.
- **Render parity:** Included: REST, GraphQL and MCP build triggers, environment saves and the two setters, plus the dashboard's settings forms.

## Outcome

- **2026-12-11, `388dac4271`:** A custom-scope build naming a service by its `srv-` id and by its name opens one `awaiting_build` deploy for it, and a suspended service named twice is skipped once (`resolveBuildDeployTargets` dedupes by `core.AppPublicID`). A "Save and deploy" environment edit that moves a Blueprint-declared variable off `spec.Env` behind a deploy in flight holds that move for the waiting deploy (`rollout.WithSaveOnly`), so the waiting deploy is the only one and runs the served build. `SetPort` and `SetPublishPath` answer the unchanged service for the value it has, with no write, audit row or deploy, on GraphQL, REST and MCP; the old port guard's swallowing of a change to 10000 is gone with it. Definition of done item 4 holds: `go test ./...` passes in `lego/backend`, and `make lint` passes.
- **Left:** t004's live check (definition of done items 1–3). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and this host has no kind, kubectl or helm. The check runs on production as the QA user once its pin carries `388dac4271` (t004), then t008 closes out, closing w34-routine/409, 412, 130 and 133.

## Unblock (2026-12-11, verified finding)

- **Affected:** t004, t008. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `e1dcd4c3be0e` (`609df743a8`), carries `388dac4271` (`git merge-base --is-ancestor 388dac4271 e1dcd4c3be0e` succeeds), and both of production's `bex-api` pods run that pin's image digest (`bex-operator@sha256:e5ded6e4c62f…`).
- **Next:** t004's live check on production as the QA user in `bex-canary`, then t008 closes out and closes w34-routine/409, 412, 130 and 133. Nothing is needed from the user.

## Production check (2026-12-11, t004, pin `e1dcd4c3be0e`)

Walked 21:44–21:56 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with a run-minted all-permissions key (`scripts/qa-mcp.py`) for REST, GraphQL and MCP, on resources created for it over REST (disposable): the git build source `qa-20261211-m979-bds` (`bds-dce6tbumd7js73f930ag`, Docker, `examples/hello-go` of `bex-co/bex` at `main`) with the Free web services `qa-20261211-m979-a` (`srv-dce6tf6md7js73f930d0`) and `qa-20261211-m979-b` (`srv-dce6tff82oss738l9is0`) linked to it; the Blueprint `qa-20261211-m979-bp` (`exs-dce6tjf82oss738l9iv0`, `create_new` on `examples/retained-env/render.yaml`) and its Free image service `retained-env-7lw3` (`srv-dce6tjf82oss738l9j0g`, `traefik/whoami`, with `MESSAGE`, `EXTRA` and `CLICKME` on `spec.Env`); and the static site `qa-20261211-m979-static` (`srv-dce6tln82oss738l9j2g`, `examples/static-site`, publish path `.`). Every first deploy was live by 21:46:00.

**DoD 1: a build naming one linked service by its `srv-` id and by its name opens one deploy for it.** Each call sent `deploy: {serviceScope: "custom", serviceIds: ["srv-dce6tf6md7js73f930d0", "qa-20261211-m979-a"]}` after the previous build's deploy was live.

| Surface | Sent | Build | `deploys` | Planned deploy, live at |
| --- | --- | --- | --- | --- |
| REST `POST /v1/build-sources/{id}/builds` | 21:46:22 | `bld-dce6ubv82oss738l9j60` | one, for service a | `dep-dce6ubv82oss738l9j6g`, 21:48:15 |
| GraphQL `triggerBuild` | 21:48:29 | `bld-dce6vbn82oss738l9j9g` | one, for service a | `dep-dce6vbn82oss738l9ja0`, 21:50:40 |
| MCP `trigger_build_source_build` | 21:50:45 | `bld-dce70dn82oss738l9jm0` | one, for service a | `dep-dce70dn82oss738l9jmg`, 21:52:33 |

Each answered `skippedServices: []`. REST and GraphQL read each planned deploy as `created` (Render's status for bex's `awaiting_build`), with `buildId` naming its build, until the build finished. Service a's history then held one deploy per build and nothing canceled after its first. Service b got no deploy from any of the three builds.

**DoD 2: a "Save and deploy" while a deploy is in flight opens one waiting deploy, which runs the served build.** On `retained-env-7lw3`, each round started a deploy, then within a second sent a deploying save of one Blueprint-declared variable:

| Surface of the save | Deploy in flight (sent) | Save opened | First live | Waiting deploy live |
| --- | --- | --- | --- | --- |
| MCP `patch_service_environment`, `EXTRA` | `dep-dce719v82oss738l9k10` (MCP `trigger_deploy`, 21:52:38) | `dep-dce719umd7js73f9318g`, `queued` | 21:52:52 | 21:53:10 |
| REST `PATCH /v1/services/{id}/environment`, `MESSAGE` | `dep-dce71jv82oss738l9k3g` (REST, 21:53:18) | `dep-dce71jumd7js73f931a0`, `queued` | 21:53:32 | 21:54:02 |
| GraphQL `patchServiceEnvironment`, `CLICKME` | `dep-dce71vv82oss738l9k6g` (GraphQL `triggerDeploy`, 21:54:07) | `dep-dce7206md7js73f931bg`, `queued` | 21:54:24 | 21:54:39 |

Each save named its own waiting deploy and opened no other. Each waiting deploy went live on the served image `traefik/whoami` after the deploy in flight. The service's seven-row history has no canceled row, where w34-routine/409 saw a second deploy cancel the waiting one as "Superseded by …". `spec.Env` ended with `WHOAMI_PORT_NUMBER` and `KEEPME` only, and the three edited values read back from the store.

**DoD 3: a port or publish path set to its current value opens no deploy.**

- **Publish path:** GraphQL `setPublishPath` with `.` and with ` . `, REST `PATCH` with `serviceDetails.publishPath: "."` and MCP `update_service` with `publishPath: "."` each answered the static site. Its `updatedAt` stayed 21:44:54.064Z, and its history kept its create deploy alone.
- **Port, image port:** service a serves its image's port (`portConfigured: false`, reading 10000). The dashboard shows that row blank, and its blank is port 0. GraphQL `setPort` with 0, REST `PATCH` with `serviceDetails.port: 0` and MCP `update_service` with `port: 0` left its `updatedAt` at 21:44:28.456Z, with no deploy.
- **Port, configured:** service b had its port configured at 10000 (`portConfigured: true`). 10000 on all three surfaces left its `updatedAt` at 21:51:07.033Z, with no deploy.
- **The dashboard:** it was not walked in a browser, because the Playwright MCP server could not start on this host. Its Settings rows send the GraphQL `setPort` and `setPublishPath` checked above, and they enable Save only for a changed value (t005).

**Seen in passing:**

- Service b's port was configured by this run's first GraphQL `setPort` with 10000, sent while b still served its image's port. That call changed the port mode from `web-image-v1` to `web-image-configured-v1`, stamped `updatedAt` and opened the `settings_change` deploy `dep-dce70iv82oss738l9jqg` (live 21:51:28). t003 designed it that way: selecting the port the image already serves pins it (the "a web image's own port" case of `TestSettingAPortOrPublishPathToItsValueChangesNothing`). REST's `serviceDetails.port` reads 10000 for both modes, so a REST read-modify-write of the port pins it, saved for the next deploy. GraphQL tells the two modes apart with `portConfigured`.
- Services a and b were created while the build source's first build ran. Each create deploy waited, then the build's fan-out opened a `new_commit` deploy that canceled it as "Superseded by …". This is filed as [w37/031](../../031.md).

**Definition of done item 4:** `go test ./...` passes in `lego/backend` on `main` at `4a6bf2cc4e`.

**Cleanup:** the four services, the Blueprint and the build source were deleted (`DELETE` 204, by-id `GET` 404 for each). By 21:56:53 the cluster held no App, Deployment, Pod or Service of any of them. The run's key was revoked and the QA session logged out (its cookie then answered 401). The jar, the state file and the kubeconfig were deleted.
