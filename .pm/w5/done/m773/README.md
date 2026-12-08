# w5 · m773 — A resume comes back through a new deploy, as on Render

**Worker:** worker5 **Goal:** resuming a suspended service on REST, GraphQL, MCP or the dashboard brings it back as Render's API does: a service built from a Git repo comes back through a new deploy of the latest commit on its branch (saved changes apply), it serves again only once that deploy is live, and a service on the free plan resumes without a deploy. **Status:** done (2026-12-05: t001–t006, t009 and t010 shipped in `5f27ba08ba`; the three resume paths held on production pin `34931b9411e2` over REST, GraphQL, MCP and the dashboard; follow-up w5/203)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Amend ADR018's Suspend / Resume row with what Render's resume deploys — **DONE** | 30m | — |
| [t002](done/t002.md) | A resume opens a `service_resumed` deploy of the branch's latest commit, or of an image service's saved image reference — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A Free web service resumes without a deploy — **DONE** | 30m | t002 |
| [t004](done/t004.md) | A resumed service serves again only once its resume deploy is live — **DONE** | 1h | t002 |
| [t005](done/t005.md) | GraphQL, the dashboard and cron jobs follow the resume's deploy — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | REST and MCP descriptions and the resume's events say what a resume deploys — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Production check: a Git service with a commit pushed while suspended, a Free web service, an image service — **DONE** | 45m | t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008, t009 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

Total: **11 tasks, about 6h15m**.

## Definition of done

1. On production, resuming a suspended paid Git-backed service (REST `POST /v1/services/{id}/resume`, GraphQL `resumeService`, MCP `resume_service`, the dashboard's Resume Service) opens a deploy with trigger `service_resumed` that builds the latest commit on its branch, including one pushed while it was suspended, and applies saved changes; `undeployedChanges` reads false once it is live.
2. The service answers no traffic until that deploy is live; a failed resume deploy leaves it suspended with the failed deploy as its latest.
3. Resuming a Free web service opens no deploy and the service serves again from its last release.
4. An image-backed service resumes through a new deploy of its saved image reference, so a moved tag resolves to its current digest.
5. ADR018's Suspend / Resume row cites #291 and no longer lists the resume deploy among "bex's choices where Render is unverified".
6. `cd lego/backend && go test ./...`, `make test` (operator), `make lint` and `dashboard` `yarn test` pass.

## Production check (2026-12-05, t007, pin `34931b9411e2`)

Pin `34931b9411e2` (`d5946b6034`, carries `5f27ba08ba`): `bex-api`, the controller and the activator ran `bex-operator@sha256:3e23c632f84b…` and the dashboard `bex-dashboard@sha256:fb25de853354…`. Walked 05:17–05:31 UTC as the QA user (`scripts/qa-login.sh`) with a run-minted key (`scripts/qa-mcp.py`) in `bex-canary`, on three web services created for it over REST (all disposable):

- `qa-20261205-m773-git` (`srv-dc9pt0g8a4ks738emdgg`, Starter, Node, built from the branch `qa-20261205-m773` of the public fixture repo `bex-co/bex-canary-static`, made for this check and deleted after it; `autoDeploy: no`). Its server answers `marker=<marker.txt> env=<M773_ENV>`, so the URL shows which commit and which saved environment a deploy shipped.
- `qa-20261205-m773-free` (`srv-dc9pt25mr0hc7393ibvg`, Free, `docker.io/traefik/whoami:v1.10.3`).
- `qa-20261205-m773-image` (`srv-dc9pt2dmr0hc7393ic1g`, Starter, `ttl.sh/bex-m773-2e9d90c8:2h`, first pushed as a copy of `traefik/whoami:v1.10.3`, index `sha256:43a68d10b9df…`).

The URL was read every 3–5 s through each resume.

| Path | What happened | Verdict |
| --- | --- | --- |
| Git, REST | First deploy live at 05:19:58 serving `marker=m773-v1 env=before`. REST suspend (202), the URL answered `503 This service is suspended.` Pushed `d46613f` (`m773-v2`) and saved `M773_ENV=after` over REST: no deploy opened, and `undeployedChanges` read `true` (`saved`). REST resume at 05:20:55 answered 202 with an empty body and opened `dep-dc9pue08a4ks738emdkg`, trigger `service_resumed`, commit `d46613f`. Through its build (05:21:03) and rollout (05:22:12) the service read `suspended` with `suspenders: ["user"]` and the URL kept the suspended answer. At 05:22:22 the deploy was live, the service `not_suspended`, the URL answered `200 marker=m773-v2 env=after`, the first deploy `deactivated`, and `undeployedChanges` was false on REST and GraphQL. GraphQL `deploys` and MCP `get_deploy` read trigger `service_resumed`. Events: `suspender_removed` and `deploy_started` at the resume, `service_resumed` at 05:22:17 with the lift | holds |
| Git, MCP, failed deploy | MCP `suspend_service` answered `suspended`. Pushed `436cb3c`, a `package.json` that does not parse. MCP `resume_service` at 05:22:59 answered `resume_started` with #291's message and opened `dep-dc9pvd5mr0hc7393ic80` (`service_resumed`, `436cb3c`), which ended `build_failed` at 05:23:54 (`npm error code EJSONPARSE`). The service stayed `suspended` with `suspenders: ["user"]`, the URL kept the suspended answer, no `service_resumed` was logged, and the dashboard header read Suspended, Latest deploy **Build Failed** | holds; the feed still shows the resume's `suspender_removed` (w5/203) |
| Git, dashboard | Pushed `2a954be` (`m773-v4`, the build fixed). In headless Chrome at 1440, Resume service in the suspended notice toasted "qa-20261205-m773-git has been resumed." after 1.3 s and opened `/services/<id>/deploys/dep-dc9q0blmr0hc7393ic9g`, which read Trigger **Service Resumed** and source `2a954be`, with no page error. The URL kept the suspended answer until the deploy was live at 05:26:28, then answered `200 marker=m773-v4 env=after` | holds |
| Free, REST | REST suspend, then REST resume at 05:27:08 (202): the service read `not_suspended` at once, and REST and GraphQL listed only the first deploy, still `live`. The URL answered the activator's `503 {"error":"service not ready","retryAfter":5}` while the instance started, then `200` from a new pod by 05:27:23. Events: `suspender_removed`, then `service_resumed`, and no deploy event | holds |
| Image, GraphQL | REST suspend, then the tag was moved to a copy of `traefik/whoami:v1.11.0` (`sha256:200689790a0a…`). GraphQL `resumeService` at 05:28:35 answered `suspended: "suspended"` with `latestDeployId` `dep-dc9q20tmr0hc7393icgg`, trigger `service_resumed`. The service kept the suspended answer until that deploy was live at 05:29:09. The deploy's `image.sha` and the running pod's image were `ttl.sh/bex-m773-2e9d90c8@sha256:200689790a0a…`, the moved tag's current digest, not the `43a68d10b9df…` it served before | holds |

Each suspend answered Traefik's `503 no available server` for 1–5 s before the suspended answer appeared, on the Git and the Free service. That is the no-endpoint answer w8-routine/282 covers, not the resume path.

**Cleanup:** the three services were deleted (`DELETE` 204, by-id `GET` 404), and within a minute the cluster held no App, Deployment or Pod of them. The fixture branch was deleted from `bex-co/bex-canary-static`, whose `main` was not touched, and the `ttl.sh` tag expires by itself at about 07:28 UTC. The run's key was revoked, the QA session logged out (its cookie then answered 401), and the jar, the state file and the kubeconfig were deleted.

## Render parity (2026-12-05, t008)

Every surface agrees, and with #291's `resume_service` (`render-oss/render-mcp-server@e293e857`):

- **REST:** `POST …/resume` answers 202 with an empty body. `GET /v1/services/{id}` reads `suspended` with the user's suspender until the resume's deploy is live, and `GET …/deploys` reports `service_resumed`.
- **GraphQL:** `resumeService` answers the service, still `suspended`, with the resume's deploy as `latestDeployId`. `deploys` reports `service_resumed`, and `undeployedChanges` reads false once it is live.
- **MCP:** `resume_service` answers `resume_started` with #291's message, and its served description is #291's with bex's product names. `get_deploy` reports `service_resumed`.
- **Dashboard:** Resume service toasts Render's "**`<name>`** has been resumed." and opens the deploy, labeled **Service Resumed**.
- **Free web service:** no surface lists a deploy.

[ADR018's Suspend / Resume row](../../../../docs/ADR018/services-lifecycle.md) cites #291 and this milestone, and it now records the production check in place of "◐ until the production check (w5/m773 t007)". Its marks stay ◐ for w5/m774 t005 and w5/m775 t004.

Gaps recorded with an owner:

- w5/203: after a failed resume deploy, the feed keeps the resume's `suspender_removed` while the service still lists the user's suspender.
- Open since the shipped commit: w34-routine/486, where a Resume made before the reconciler ends a deploy a Suspend ended lifts the suspension at once, and w34-routine/487, where a resume clears a crash-loop or billing hold when it opens its deploy rather than when it goes live.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, service suspend & resume, item 1), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03): `resume_service`'s description (`pkg/service/tools.go`), the `resume_started` message (`pkg/service/repo.go`) and the commit message, which says the API behavior was read from Render's API source at `f9b84d6ff5`, not observed live. bex: `deploys.Service.ResumeRelease` (`lego/backend/internal/deploys/rollback_config.go:335-403`, wired at `lego/backend/internal/api/server.go:1343`) re-releases the serving release "so nothing builds and saved changes wait for the next deploy", and opens one for a Free web service too; [ADR018's Suspend / Resume row](../../../../docs/ADR018/services-lifecycle.md) records that as bex's choice "where Render is unverified" (w3-routine/m643).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): customer-facing behavior matches render.com, and an earlier choice is amended once Render's behavior is known.
- **Expected outcome:** a user who pushes a fix while a service is suspended gets it on resume, as on Render; a Free web service is back at once; an agent that follows Render's advice ("follow it with list_deploys") finds the deploy.
- **Why now:** the ledger's only reason for the divergence ("Render unverified") went away on 2026-12-03. The resume half of [w34-routine/074](../../../w34-routine/done/074.md) (stale image digest after a resume) stops applying once this ships; its restart half stays with w34-routine/074.
- **Recommendations recorded (not user decisions):** Render does not say what happens when the resume's deploy fails: the tasks keep the service suspended with the failed deploy shown, the literal reading of "not serving again until that deploy is live". Render's text names only Git-built services: an image-backed service taking the new-deploy path is the proposal's reading of "most services come back through a new deploy". Both rest on ADR008 Render parity first and are recorded in ADR018 by t001 as bex's choices where Render is silent.
- **Render parity:** included (t008): the change touches REST, GraphQL, MCP and the dashboard.

## Decisions

- **2026-12-05, `/loopx w5` (verified evidence, no user decision):** the gate, pin must carry `5f27ba08ba`, holds. The newest pin on `origin/main` is `d5946b6034` `chore(deploy): pin platform images to 34931b9411e2`, and `git merge-base --is-ancestor 5f27ba08ba 34931b9411e2` exits 0. Affects t007, t008 and t011. Next: t007 walks the three resume paths on production in `bex-canary` with services created for it (disposable): a Starter service built from `bex-co/bex-hello-go-live` resumed over REST after a commit pushed while suspended, a Free web service, and an image service whose tag moved; one resume is repeated over MCP and the dashboard. t008 compares the surfaces with #291 and the ADR018 row, and t011 closes the milestone if every point of the definition of done holds. No gate remains.
- **2026-12-05, `/loopx w5`, closed:** t007's production check held on pin `34931b9411e2` for every path the definition of done names (§ Production check): a Git service resumed over REST built the commit pushed while it was suspended with the saved change, a resume over MCP whose deploy failed left the service suspended with that deploy as its latest, a resume from the dashboard went live, a Free web service resumed with no deploy, and an image service resumed onto its moved tag's digest. ADR018's row records it. The m773 commit's CI ran `test (backend)`, `test (operator)`, `go lint` and `test (dashboard)` green. t008 filed w5/203, and t011 moved the milestone to `done/`.
