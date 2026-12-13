# w22 · m1041 — Render's Terraform provider manages log streams, the metrics stream and `log_stream_override` on bex: a default stream with no endpoint and a read replica's override answer as on Render

**Worker:** worker22 **Goal:** the pinned `render-oss/render` provider's `render_log_stream`, `render_metrics_stream` and every resource's `log_stream_override` apply, refresh with an empty plan, and destroy against bex, as the provider's own recordings show them doing against Render. **Status:** done (2026-12-13)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The default log stream takes `preview` alone: an owner `PUT` with an empty or absent `endpoint` answers 200 when none is stored, as on Render — **DONE** | 1h | — |
| [t002](done/t002.md) | A Postgres read replica's id is a log stream override target on REST and GraphQL, and the forwarder drops a dropped replica's lines — **DONE** | 1h30m | — |
| [t003](done/t003.md) | Replay the provider's recorded log stream and metrics stream bodies through the composed server — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Re-record on `dev-10`: `logstreams`, `metricstream` and the five tests that stop at `log_stream_override`, plus the packages that pass today — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | The ledgers: the Terraform checklist's rows and omission list, ADR018's Terraform row, ADR129 — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~6h40m**.

## Definition of done

1. `PUT /v1/logs/streams/owner/{ownerId}` with `{"endpoint":"","preview":"drop","token":""}` (the provider's body for `render_log_stream { preview = "drop" }`) answers 200 for a workspace with no stored stream, and `GET` then reads `{"ownerId":…,"endpoint":"","preview":"drop"}`, as Render's recording shows. GraphQL accepts the same. The forwarder sends nothing for it.
2. `PUT /v1/logs/streams/resource/{id}` with `{"setting":"drop"}` answers 200 for a Postgres read replica's id, `GET` reads it back, `DELETE` removes it, and GraphQL agrees. `GET` for a resource with no override still answers 404, which the provider reads as "no override" (`common.GetLogStreamOverrides`).
3. A test in `lego/backend` replays the provider's recorded request bodies for the owner stream, a resource override (service, Key Value, Postgres, read replica) and the metrics stream, and asserts Render's status codes and response fields.
4. On `dev-10`, at one commit carrying t001–t003, in a Scale workspace:
   - `TestNotificationResource` (the `logstreams` package's one test, named so upstream) and `TestMetricStreamResource` pass;
   - `TestKeyValueResource`, `TestRedisResource`, `TestWebServiceResource`, `TestAccPostgresDataSource` and `TestAccPostgresResource` pass `log_stream_override`. Each one passes, or stops at a later step that links its own board item;
   - every test that passed in Runs K–N still passes.
5. `docs/terraform-compatibility-checklist.md` and [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md)'s Terraform row no longer list log streams, the metrics stream or `log_stream_override` among the omissions.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-11 (Terraform provider run), item 1. Checked again and filed by `/pm them to w22` on 2026-12-12 at `origin/main` `5f66615a4b`. Between the brainstorm and the filing, w6/m1002 (`12136bfc4c`) and w6/m1003 (`83f7edd59c`) shipped the routes, and production's pin `f671026b8f` carries both. The check found two answers that differ from the provider's recordings of Render:
  - **The default stream with no endpoint.** The provider sends `endpoint` and `token` as empty strings when the configuration leaves them out (`logstreams/resource/resource.go:136–144`). Its own test configuration is `render_log_stream { preview = "drop" }`, and Render answered 200 (`log_streams_resource_cassette.yaml`). Render's pinned OpenAPI requires only `preview` on this `PUT`. bex answers 400 `endpoint is required` unless an endpoint is already stored (`lego/backend/internal/logstreams/service.go:173`). ADR129 D7 requires `preview` only, "as in Render's schema", so no recorded choice is behind the refusal.
  - **A read replica's override.** For every read replica, the provider reads and writes `/logs/streams/resource/{replicaId}` (`postgres/logstream.go`, `GetReplicaLogStreamOverrides`). Render's recording `postgres_datasource_cassette.yaml` answers 200 to `{"setting":"drop"}` for both the primary and the replica. bex's `resolveResource` sends a `dpg-` id to `AuthorizeDatabaseAs`, which looks up a primary by name only (`service.go:251`, `core/base.go:2072`). So a replica id (`dpg-…-ro-<name>`, `core.ReadReplicaID`) answers 404, and `TestAccPostgresDataSource` sets one (`read_replicas.0.log_stream_override.setting = "drop"`).
  - **Already as on Render:** a resource `GET` with no override answers 404, and `{"setting":"drop"}` with empty `endpoint` and `token` is accepted. The metrics stream's body and answer (`ownerId`, `provider`, `url`; no token) match `metric_streams_resource_cassette.yaml`. t003 pins these so they cannot drift.
  - **Stops in the checklist (Run K–N):** `logstreams` 0/1 and `metricstream` 0/1 (404 before w6). Five tests stop at `log_stream_override`: the keyvalue, redis, webservice and postgres resources and the postgres data source. The checklist's `logstreams` row already says "rerun the provider's acceptance test to move this row", and w6/m1002 t007 says "w22 tracks the provider". `python3 scripts/pm-search.py log_stream_override` finds no open item.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). The user reopened external log and metric drains on 2026-12-10 ([`.pm/DO_NOT_DO.md`](../../../DO_NOT_DO.md), [ADR129](../../../../docs/ADR129-telemetry-streams.md)), and Render's Terraform provider is a client bex is verified against ([ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md)).
- **Expected outcome:** seven provider tests move from omission to pass, or to a later stop with its own item. A Render user's Terraform configuration with a `render_log_stream`, a `render_metrics_stream` or a `log_stream_override` (including a replica's) applies on bex unchanged.
- **Why now:** production has served these routes since `f671026b8f`, so a Render user's configuration now reaches them. It fails on the first `apply` of the provider's documented minimal `render_log_stream` and of any Postgres with a replica override. The checklist still grades the routes as missing.
- **Render parity task:** included (t006). t001 and t002 change REST and GraphQL answers.
- **Ship gate:** t001–t003 change `lego/backend`, so `/land` runs the real-DB backend suite, which needs at least 6 GiB free on the shared colima VM's `/var/lib/docker` (2.3 GiB on 2026-12-12).

## Progress

Worked on 2026-12-12 by the `/loopx w22` worker at `origin/main` `463d88b5d0`; parked because `/land` runs the real-DB backend suite for a `lego/backend` change and the shared colima VM had 2.3 GiB of the 6 GiB it needs free on `/var/lib/docker`.

- **In the stash `loopx/w22/m1041`** (15 files, applies on `4e7047a1a1`): t001, t002 and t003 with their tests, t007's `core.HasReadReplica`, and ADR129 D7a and D8c. Each task's `## Progress` says what changed and which test pins it.
- **Verified locally:** `go test ./...` in `lego/backend` (the real-DB tests skip without their dependencies), `make lint` with 0 issues, and t008's six mutations each failing a test.
- **Next, once the VM has room:** `git stash apply` the stash, run `bash scripts/ship-gates.sh origin/main`, and `/land` t001–t003. Then t004 on `dev-10` at the landed commit, t005's ledgers, t006's walk, t007 again if t006 changed code, and t009.
- **For t006,** read from the dashboard's code (`log-streams-panel.tsx`), not yet walked: the Observability page treats a default with no endpoint as no default (`hasDefault` is `endpoint !== ""`), and it names an override by the service list only, so a Postgres's, Key Value's or read replica's override shows its raw id. Render's dashboard for either case is not documented.
- **Not done here:** t004's live run. The shared VM is nearly full, and the five datastore tests create Postgres and Key Value volumes there.

## Unblock 2026-12-13

- **Affected:** w22/m1041, every task. The only gate was disk space for `/land`'s real-DB backend suite.
- **Source:** verified evidence. `colima ssh -- df -m /var/lib/docker` on 2026-12-13 reports 45039 MiB free on the shared colima VM, above the 6144 MiB `scripts/backend-test-deps.sh` requires (2.3 GiB on 2026-12-12).
- **Chosen behavior:** unchanged from the filing and t001–t002's progress (ADR129 D7a, D8c). No new decision.
- **Remaining gates:** none.
- **Next:** `git stash apply` `loopx/w22/m1041` onto current `main`, resolve what landed since, run the suites and `bash scripts/ship-gates.sh origin/main`, and `/land` t001–t003 with t007 and t008. Then t004 on `dev-10` at the landed commit (production's bex-canary once its pin carries the commit, if `dev-10` cannot take a deploy live, as w22/m1042 found), t005's ledgers, t006's walk and t009. Acceptance: the definition of done above.
