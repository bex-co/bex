# w22 · m1225 — A Blueprint reader of a private service's address starts on the port that service listens on, as on Render: `open-notebook-render` goes live

**Worker:** worker22 **Goal:** a service that reads a private service's `hostport` or `port` through `fromService` runs its first deploy against the port that service was detected on, so Render's own `open-notebook-render` template (and `librechat-render` and `open-archiver`, which read Meilisearch's 7700 and Tika's 9998 the same way) goes live on bex with one deploy per service. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A reader's first release, held for its private service, runs on that service's detected port — **DONE** | 2h30m | — |
| [t002](done/t002.md) | A deploy waiting behind a release that fails still runs — **DONE** | 1h30m | — |
| [t003](done/t003.md) | `render-examples-live.sh` outlives its 15-minute bearer: a run longer than that still reads its deploys and cleans up — **DONE** | 45m | — |
| [t004](done/t004.md) | Production: `open-notebook-render` goes live, the ledger records it, and #500 closes — **DONE** | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~6h55m**.

## Definition of done

1. In one Blueprint sync, a service whose env reads a new private service's `hostport` or `port`, where that service's image listens on a port other than 10000 and sets no `PORT`, runs its first release with the detected port. Its env view shows `<slug>:<detected port>`, and its deploy history has one deploy for the sync: no superseded first deploy and no `config_change` behind it. This holds for a source-built reader (held in `prepareSourceBuildEnv`) and a prebuilt-image reader (held in `deployServiceGate`). A test of each fails on today's code (t001).
2. A deploy that waits behind a release in flight runs its own rollout once that release fails, and ends on its own result, under the default overlap policy. A test fails on today's code (t002).
3. `scripts/ops/render-examples-live.sh` reads its deploys and deletes what it created on a run that lasts longer than the 15-minute bearer it starts with. An answer of 401 is never reported as `no deploy yet` (t003).
4. On production, `open-notebook-render` ends `live` with every check passing and `cleanup: ok`. `open-notebook` reads `SURREAL_ADDRESS=<slug>:8000` from its first deploy, each service has one deploy, and the app logs no `Connect call failed` line. [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md) has its row, and #500 is closed (t004).
5. [ADR049](../../../../docs/ADR049-render-yaml-parity.md) § `fromService` port references (First provisioning in bex) and [ADR089](../../../../docs/ADR089-render-container-compatibility.md) § Port slice decisions item 4 describe the behavior shipped and cite the Render evidence below.

## What happened on production (2026-12-26, pin `bcce2314e232`, `bex-canary`)

From [w22/138](../138.md) and the platform logs (Loki, `bex-system` and the workspace's namespace, read 2026-12-26T03:05Z):

- **00:21:58Z:** the sync created `surrealdb` (a private service, `FROM surrealdb/surrealdb:v2.7.0`, no `PORT`) and `open-notebook` (a web service with a disk, built from its Dockerfile). `SURREAL_ADDRESS` (`fromService` `hostport`) was seeded with `<slug>:10000`, Render's default for a target whose port is not known yet (w6/188).
- **00:21:59Z to 00:23:26Z:** `open-notebook`'s first release waited for `surrealdb` to go live (w6/189's `wait-for-services`). No build pod ran.
- **00:23:17Z:** the operator chose `surrealdb`'s private primary: "selected the port the process listens on as the private primary", `port 8000`, `was 10000`.
- **00:23:26.7Z:** `surrealdb` was running. 0.3 s later `open-notebook`'s build pod started.
- **00:23:26Z:** a second `open-notebook` deploy (`config_change`, `envUpdated` in Render's terms) opened. By the code, that is `InitialServicePorts` correcting the seeded value to `<slug>:8000` (`lego/backend/internal/apps/service_refs.go`), which the env read afterwards.
- **00:24:09Z to 00:39:09Z:** the only app pod that ever ran (`rev-1`) was created at 00:24:09Z, started at 00:25:00Z, and logged `Connect call failed (…, 10000)` from 00:25:07Z until its 15-minute startup window ran out.
- **00:39:10Z to 00:39:12Z:** both deploys ended `update_failed` with "startup health check never succeeded within the rollout window". At 00:39:11Z the operator started a disk holder for a new rollout and ended it at 00:39:17Z with reason `stopped` (nothing to hold for). No second app pod logged anything. The corrected value was saved, and no deploy ran it.
- **00:52:10Z:** the script reported `timeout deploy after 1200s: open-notebook no deploy yet`, and its cleanup left the Blueprint and both services. Its bearer was exchanged at 00:21:55Z and Hydra's access tokens live 15 minutes (`deploy/gitops/base/values/hydra.values.yaml`, `ttl.access_token: 15m`), so every read and delete after about 00:37Z was refused (t003).

## Triage findings (2026-12-26, `/loopx w22`, `main` at `472acd4c14`)

**What Render's reader gets.** Render gives the reader the port it detected on the private service, not 10000. No Render account is available ([w10/002](../../../w10/blocked/002.md)), so this rests on Render's docs and on templates Render published and deployed:

- Render's [private network](https://render.com/docs/private-network) page, read 2026-12-26: a private service's internal address in the Connect menu is the detected port ("The private service above has the internal address `elasticsearch-2j3e:9200`").
- `render-examples/firecrawl`'s `render.yaml` (2026-05-20) hardcodes RabbitMQ's port in its wrapper "because Render's pserv port detection picks 15672 (mgmt UI) on the rabbitmq image, which would make the api speak AMQP to the HTTP port". So a `fromService` port or `hostport` follows Render's detection.
- Three templates Render published in December 2026 read a private service's `hostport` where the image listens on its own port and the file sets no `PORT`:
  - `open-notebook-render` (`e13f9e55cc1b`, 2026-12-14): SurrealDB on 8000. Its README gives a measured peak memory and says "When both services are live", and the commit "Build SURREAL_URL so the worker connects" shows the API already reached SurrealDB through `SURREAL_ADDRESS`.
  - `librechat-render` (2026-12-13): Meilisearch on 7700.
  - `open-archiver` (2026-12-11): Meilisearch on 7700 and Tika on 9998.
- Render's [Blueprint spec](https://render.com/docs/blueprint-spec) says reference values "update to match the current value of the referenced property on each Blueprint sync" and "do _not_ update immediately whenever that property changes". With w6/189's finding that Render deploys a reader after the service it references, a reader's first deploy that works reads the address the service had when it went live.

So the note's second branch applies: the reader's deploy uses the detected port.

**Why bex's first deploy cannot carry it today** (by the code):

- At apply, `serviceRefPort` seeds `10000` for an image-port target that has not served (`lego/backend/internal/apps/deploy.go`), and `recordInitialPorts` marks the reader `app.bex.co/awaiting-first-ports` (`service_refs.go`).
- The reader's first release is adopted at once and held at the linked-service gate. A source build is held in `prepareSourceBuildEnv` as `PhaseBuilding`/`BuildQueued`, and a prebuilt image in `deployServiceGate` as `PhaseDeploying`/`ServicePending` (`lego/operator/internal/controller/app_controller.go`). `serviceCreating` (`build_datastore_reach.go`) releases it once the target has served.
- `releaseInFlight` counts `PhaseBuilding` as in flight (`release_identity.go`). So `InitialServicePorts.finish`'s `config_change` patch lands in the latest-pending slot (ADR060 §D1a, `prepareAppReleaseDecision`), and the first release runs its own adopted env, `10000`.
- `InitialServicePorts` polls every 20 s, and the gate opens when the target serves. Even a correction written before the gate opens waits behind the release already in flight.

**The deploy behind it never ran** (t002). The pending `config_change` should have rolled when the first release failed. Instead it ended 2 s after that release, with the same reason and no pod. The cause is not found yet. Candidates are the deploy reconciler closing the waiting row from the App's failed status (`supersededDeployStatus`, `recordedRolloutFailure`, `lego/backend/internal/store/reconciler.go`), or the operator judging the new rollout against the failed one's window.

## Source + Goal linkage

- **Source:** promoted from [w22/138](../138.md) on 2026-12-26. That note was filed in `a248ee8224` from the dispatched Render-examples run [51869205884](https://github.com/bex-co/bex/actions/runs/51869205884), the second weekly failure of this template (#500).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). A Render Blueprint deploys on bex unchanged, and its services reach each other at the addresses Render would give them ([ADR049](../../../../docs/ADR049-render-yaml-parity.md)).
- **Expected outcome:** a customer who deploys `open-notebook-render`, `librechat-render`, `open-archiver` or any Blueprint that reads a private service's detected port gets a reader that starts on that port and goes live with its first deploy. A deploy queued behind a failed one still runs. The weekly Render-examples run stops failing on this template.
- **Why now:** the weekly run has failed this template twice and stays red until it passes. Every such Blueprint costs its customer a 15-minute failed first deploy today, and with t002's defect the corrected address never runs at all.
- **Render parity included:** the env view, the deploy history and the deploy log of the reader change on REST, GraphQL, MCP and the dashboard (t005).

## Unblocked (2026-12-26)

- **Affected:** w22/m1225/t004 to w22/m1225/t008.
- **Source:** verified evidence. Production's pin `6be27bb9d852` (`5d93698979`, 2026-12-26T09:26:56Z) carries `8fa10be4e1` (`git merge-base --is-ancestor 8fa10be4e1 6be27bb9d852`), and the roll finished: `bex-controller-manager-69f57dd494` and `bex-api-77d946db66` were created 09:30 to 09:31Z with that image and are ready.
- **Remaining gates:** none.
- **Next:** w22/m1225/t004 runs `open-notebook-render` on production in `bex-canary`, then w22/m1225/t005 to w22/m1225/t008.

## Parked again (2026-12-26)

- **Definition of done points 1, 2, 3 and 5 hold.** Point 4's bex side held on production: in run [51930481975](https://github.com/bex-co/bex/actions/runs/51930481975) (pin `6be27bb9d852`) `open-notebook` read `SURREAL_ADDRESS=<slug>:8000` from its one deploy, migrated SurrealDB and went live, with one deploy per service and no `Connect call failed` line ([t004](done/t004.md)). That run failed only at `check`, on the template's `307` from `/`, which `dd354cb7cd` fixed with a row of its own.
- **What is left:** a run that ends `live` with every check passing, and #500 closed. The rerun [51932380134](https://github.com/bex-co/bex/actions/runs/51932380134) found no `bex-tenant-0` node with 1 CPU and 2 GiB free for `open-notebook`'s Standard instance for 15 minutes, and failed at `deploy` with "no node currently has room". That is production's serving capacity, [w6/143](../../../w6/blocked/143.md), whose spend decision is the user's.
- **Gate:** `date gate: 2026-12-27T06:00Z`. Then the next worker checks that a `bex-tenant-0` node has 1 CPU and 2 GiB free (`kubectl describe node`), dispatches `render-examples-live.yml` with `templates=open-notebook-render`, walks the reader's dashboard Events page for w22/m1225/t005, and closes out with w22/m1225/t008. If no node has room, it parks again on w6/143.
- **Spent:** two runs, about $0.016 at bex's list price ([t004](done/t004.md)).

## Unblocked (2026-12-27)

- **Affected:** w22/m1225/t004, w22/m1225/t005 and w22/m1225/t008.
- **Source:** verified evidence. The `date gate: 2026-12-27T06:00Z` passed (read 06:01Z). Production's pin `3d61c8dcb608` (`432de1a939`) carries `8fa10be4e1`. On 2026-12-27 the user added two untainted general tenant pools beside `bex-tenant-0`, `bex-tenant-0-cx43` (2 × cx43) and `bex-tenant-0-extra` (2 × cx33), declared in `infra/clusterapi/overlays/hetzner-caph/cluster.yaml` (`ebe60c6c9a`). At 06:05Z `kubectl describe nodes` showed each `bex-tenant-0-cx43` node with 8 CPU and 15 GiB allocatable and 187m CPU and 340 MiB requested, one `bex-tenant-0-extra` node with 4 CPU and 7.5 GiB allocatable and the same 187m and 340 MiB requested, the same labels as the `bex-tenant-0` nodes and no taint, and no Pending pod in the cluster. So a Standard instance (1 CPU, 2 GiB) has room, and [w6/143](../../../w6/blocked/143.md) no longer gates this run.
- **Remaining gates:** none.
- **Next:** w22/m1225/t004 dispatches `render-examples-live.yml` with `templates=open-notebook-render`, w22/m1225/t005 walks the reader's dashboard Events page on that run, and w22/m1225/t008 closes out.

## Closeout (2026-12-27)

Every point of the definition of done holds:

1. `TestFirstPortRewriteJoinsAReleaseHeldAtItsGate` (bex-api), `TestReleaseWaitingForAServiceRunsItsFirstPort` and `TestHeldSourceBuildTakesItsFirstPortUntilItsJobExists` (operator) cover the prebuilt-image and source-built readers, shipped in `8fa10be4e1` ([t001](done/t001.md)). On production `open-notebook`, a source-built reader, ran its first and only deploy with `<slug>:8000` on all three runs that reached it.
2. `TestReleaseWaitingBehindAFailedFirstReleaseRunsItsOwnRollout` (`lego/operator/internal/controller/pending_behind_failed_release_test.go`), in `8fa10be4e1` ([t002](done/t002.md)).
3. `scripts/ops/render-examples-live.sh` renews a refused bearer from the key and names a refusal it cannot recover from, with `test_render_examples_live_weekly` covering it ([t003](done/t003.md)).
4. Run [52066698269](https://github.com/bex-co/bex/actions/runs/52066698269) on pin `3d61c8dcb608`: `open-notebook-render live - 2 resource(s) up and every check passed`, `cleanup: ok`, `SURREAL_ADDRESS=<slug>:8000` from `open-notebook`'s one deploy, one deploy per service, no `Connect call failed` line, row 88 and its run in [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md), and #500 closed at 06:11:00Z ([t004](done/t004.md)).
5. [ADR049](../../../../docs/ADR049-render-yaml-parity.md) § `fromService` port references, "A reader that waited for its target runs the detected port (amended 2026-12-26, w22/m1225)", and [ADR089](../../../../docs/ADR089-render-container-compatibility.md) § Port slice decisions item 4 describe the shipped behavior and cite Render's private network page and `render-examples/firecrawl`.

Render parity ([t005](done/t005.md)) found no drift on REST, GraphQL, MCP or the dashboard. The three production runs cost about $0.018 at bex's list price, every fixture deleted and checked `404`.
