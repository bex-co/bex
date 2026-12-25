# w6 · m1169 — The service, Postgres and Key Value creates answer their other refusals in Render's words and order

**Worker:** worker6 **Goal:** `POST /v1/services`, `/v1/postgres`, `/v1/key-value` and `/v1/redis` refuse a body Render refuses with Render's sentence, in the order Render judges its fields, so a client written against Render's API reads on bex what it reads on Render. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Finish the live read of the three creates' refusals and their order | 45m | — |
| [t002](t002.md) | The service create answers the owner, the type, the plan, `autoDeploy`, the runtime, the source, the name and a mistyped field in Render's words and order | 1h30m | t001 |
| [t003](t003.md) | The Postgres create answers the owner, the name, the allow list, the plan and the version in Render's words and order | 1h | t001 |
| [t004](t004.md) | The Key Value create answers the allow list, the plan, `maxmemoryPolicy`, `persistenceMode`, the owner and the name in Render's words and order | 45m | t001 |
| [t005](t005.md) | ADR018 § API contract and ADR006 record the read | 20m | t002, t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

## Definition of done

- `cd lego/backend && go test ./internal/api/... ./internal/apps/... ./internal/postgres/... ./internal/keyvalue/...` passes, and a test through the composed server pins, on `POST /v1/services`, `/v1/postgres`, `/v1/key-value` and `/v1/redis`:
  - each refusal the read below and t001 record, in Render's words, the value repeated only when it is made of an id's characters (`core.IDCharacters`, ADR006), otherwise the field named in its place;
  - each refusal's place, by a body that carries it beside a refusal Render judges after it.
- w6/400's `TestRenderServiceCreateAnswersARegionOutsideRendersInRendersWords` and `TestRenderDatastoreCreatesAnswerARegionOutsideRendersInRendersWords` keep passing.
- ADR018 § API contract records the read, and ADR006 § A refusal names the field lists the new sentences.
- t006 records what GraphQL and MCP answer for each refusal, and files any drift it leaves.

## Source + Goal linkage

- **Source:** promoted from [w6/416](../done/416.md) by `/loopx w6` on 2026-12-25. w6/400's live read met these refusals beside the region and filed them. Triage found about fifteen sentences in three handlers, an order that moves three of the gate's refusals into the handlers, and a read still to finish within Render's create budget, so the work is more than one sitting.
- **Render** (live, the reference account's Render CLI login, 2026-12-25 about 19:47 to 19:50 UTC, by the promoting worker, only on bodies Render refuses before it writes; list reads afterwards found nothing created since 19:40). Each service body carried `serviceDetails.region: mars` or no repo and no image:
  - **Plan.** `serviceDetails.plan: bogus` answers 400 `invalid plan: bogus. valid PaidPlans are [starter, standard, pro, pro_plus, pro_max, pro_ultra, 0.5c-512mb, 1c-2g, 2c-4g, 2c-8g, 2c-16g, 4c-8g, 4c-16g, 4c-32g, 8c-16g, 8c-32g, 8c-64g, 12c-24g, 12c-48g, 12c-96g]`. `free` is not in the list.
  - **Owner first.** A body with no `ownerId` answers `ownerID is a required field` beside `type: bogus` and beside `plan: bogus`, so the owner is judged before the type and the plan.
  - **Plan before `autoDeploy`.** `autoDeploy: bogus` beside `plan: bogus` answers the plan's sentence.
  - **Type left out.** A body with no `type` answers `invalid service type: . valid service types are: [static_site, web_service, private_service, background_worker, cron_job, workflow]`, before the region.
  - **Runtime and source before the name.** A web service with no name, no runtime and no repo answers `invalid runtime: . valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]`. The same with `runtime: node` answers `repo is required when using runtime: node`. So a name left out answers after the runtime and the missing repo.
  - Two more reads (`runtime: bogus`, and `name: 7` for the `invalid JSON` question) met `429 rate limit exceeded`. Render's creates allow 20 an hour, and other sessions had spent 13 of that hour's when the read began (`ratelimit-remaining: 6` after its first call).
  - **Earlier, w6/400's read** ([w6/416](../done/416.md), [ADR018 § API contract](../../../docs/ADR018/api-contract.md), Create `region` refusals): the service create answers `invalid autoDeploy: bogus. Valid values are: [yes, no]`, `invalid ownerID: <id>. valid owner IDs can be found using the /v1/owners API.` for an owner it cannot find, and `invalid JSON` for a region that is no string. The region answers after the type, the owner, the plan and `autoDeploy`, and before the runtime, the name, `environmentId`, `envVars`, `numInstances` and a missing repo or image. The Postgres create answers a body with no `ownerId` with 404 `not found` and one with no name with `name is required`, `invalid Postgres major version: 1`, `invalid ip allow list ("bogus" is an invalid CIDR)` and `unknown plan "bogus". valid PostgresPlans are [...]`, in the order owner, name, allow list, version, region, `databaseName`. The Key Value create answers `invalid max memory policy "bogus"`, `invalid persistence mode "bogus"` (w6/415's MCP relay), the same allow-list sentence and `unknown plan "bogus". valid RedisPlans are [...]`, in the order allow list, `maxmemoryPolicy`, region, `environmentId`.
- **bex** (`origin/main` at `7216d0bad0`, through the composed server):
  - **Service create.** The request gate answers `invalid request body at /type` for a bad or blank type, `invalid request body at /autoDeploy`, and `invalid request body at /name` for a name left out, all before the region (`lego/backend/internal/api/render_openapi.go`). A type left out reads as `web_service` (`apps.normalizeType`). A body with no `ownerId` answers `ownerId is required` (`ownerRequiredError`, w8/355's own sentence), and an owner the caller cannot reach 403 `forbidden` (`apps.Service.authorizeCreate`). A plan outside bex's answers `bad request: plan must be one of free|starter|standard|pro|pro_plus|pro_max` (`resolveTierForType`). A region that is no string answers `bad request: request body contains an invalid value for field "serviceDetails.region"` (`core.DecodeJSON`). A runtime left out with a repo creates a Docker service (201), and a bad one answers `bad request: runtime must be one of docker|image|elixir|go|node|python|ruby|rust` (`lego/backend/internal/apps/service.go`). A missing source answers `bad request: one of repo or image is required`, and a blank name `name must be a non-empty label without leading or trailing spaces`.
  - **Postgres create.** `ownerId is required` (400) and 403 `forbidden`; `invalid request body at /name`; `PostgreSQL version is not supported; choose one of 13|14|15|16|17|18|19` (`postgres.UnknownVersionError`); `plan must be one of free|basic-256mb|…` (`postgres.UnsupportedPlanError`, coded `POSTGRES_PLAN_UNSUPPORTED`); `bad request: ipAllowList[0] is not a valid CIDR block, such as 203.0.113.0/24` (`lego/backend/internal/core/cidr.go`).
  - **Key Value create.** `bad request: maxmemoryPolicy must be one of noeviction|…`, `bad request: persistenceMode must be one of journal_snapshot|snapshot|off` and `bad request: plan must be one of free|starter|…` (`keyValueEnumRefusals`, `keyvalue.Unknown*Error`), the same CIDR sentence, `ownerId is required` and `invalid request body at /name`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)): a client or agent written against Render's creates reads the same refusals in the same order on bex.
- **Expected outcome:** `POST /v1/services` with `plan: bogus` answers `invalid plan: bogus. valid PaidPlans are [...]`, with no `ownerId` `ownerID is a required field` before any other field, and with no name after the runtime and the source. `POST /v1/postgres` with `version: "1"` answers `invalid Postgres major version: 1`, and `POST /v1/key-value` with `maxmemoryPolicy: bogus` answers `invalid max memory policy "bogus"`, each in Render's place.
- **Why now:** w6/400 settled the region's sentence and place on the three creates, so the refusals beside it are the rest of the same contract. [w6/423](../423.md) (MCP's relay of `runtime`, `autoDeploy`, `maxmemoryPolicy` and `persistenceMode`) and [w6/424](../424.md) (a Postgres create with no version) depend on these REST sentences. Render parity is included as t006 because the change touches REST and the Service refusals GraphQL and MCP share.
