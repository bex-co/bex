# Render OpenAPI request validation

This artifact defines the REST request boundary introduced in w7/m49. It is the review checklist for changing either bex routes or the pinned Render contract; it is not a claim that render.com rejects every input bex rejects.

## Pinned contract

| property | value |
| --- | --- |
| upstream | `https://api-docs.render.com/openapi/render-public-api-1.json` |
| fetched | 2026-09-11 (refresh of the 2026-07-20 pin — w6/073) |
| checked-in asset | `lego/backend/internal/api/openapi/render-public-api-1.json` |
| OpenAPI / info version | 3.0.2 / 1.0.0 |
| size | 345,074 bytes |
| SHA-256 | `c6851bc830fa0f01fa58face22c8cf46d4762054c6fe879d724fae5ade72a520` |
| coverage | 131 paths · 208 operations · 58 request bodies · 164 component schemas |
| validator | `github.com/getkin/kin-openapi` v0.142.0 |

The API embeds this file and verifies its digest while constructing `Server.Handler()`. Loading and document validation happen once, offline. External references are disabled. The only upstream document compatibility option is `AllowExtraSiblingFields("description", "default")`; a guard test pins the three exact `$ref` objects that need it. The in-memory server list is cleared so validation accepts bex hosts, and a cloned request loses exactly one leading `/v1` before kin routing. The request delivered to the handler is not rewritten.

There is one contract asset and one loader. The response conformance suite uses the same parsed document through kin; response validation remains test-only and never buffers production responses or SSE.

## Request path and ownership

The production order is:

`body limit → OAuth/API-key authentication → caller rate limit → actual bex mux match → Render OpenAPI match → declared-constraint validation → strict Go decode → existing Core/domain validation`

Only the intersection of an actual authenticated bex mux match and a pinned Render operation is enforced. `http.ServeMux.Handler` proves bex owns the method/path first; kin then resolves the cloned `/v1`-adjusted request. This preserves two important boundaries:

- A Render operation bex does not implement keeps bex's existing 404/405 instead of becoming an OpenAPI 400.
- A bex route or alias absent from Render passes through unchanged and does not receive strict JSON context.

The operation-ID inventory guard currently finds exactly 120 enforced operations. `TestRenderRouteIntersectionInventory` pins the complete sorted list, so a route or upstream-spec refresh cannot silently enter or leave the boundary.

### Route-family classification

| Render family | classification | current boundary |
| --- | --- | --- |
| Services, service instances, autoscaling, one-off jobs, cron current-run verbs, static routes/headers, notification overrides, outbound IPs | enforce where implemented | CRUD, lifecycle, scale, instances, jobs, current cron run, route/header, per-service notification, and outbound-IPs read operations in the 120-operation guard |
| Deploys | enforce where implemented | list/get/create/cancel/rollback |
| Environment variables, secret files, environment groups | enforce where implemented | service and group CRUD/link operations |
| Custom Domains | enforce where implemented | create/list/get/delete/refresh |
| Events, Logs, Metrics | enforce where implemented | service events; log query/value/SSE subscription; implemented metrics selected by the `/v1/metrics/` handler |
| Postgres | enforce where implemented | CRUD, suspend/resume/restart/failover, connection info, and exports |
| Key Value | enforce where implemented | canonical Key Value CRUD, suspend/resume, and connection info |
| Projects & Environments | enforce where implemented | CRUD and official service/environment-group association operations |
| Registry Credentials | enforce canonical spelling | `/v1/registrycredentials`; the retired hyphenated spelling returns 404 |
| Webhooks | enforce where implemented | endpoint CRUD plus event reads; the inbound git webhook is public/HMAC and outside the gate |
| Blueprints | enforce where implemented | list/get/validate; bex-only sync spelling remains pass-through |
| Users and Workspaces | enforce where paths overlap | user, owner/workspace list/get/member reads; bex member/invite management routes remain pass-through |
| Workflows | enforce list stub only | the official CLI probe receives `[]`; workflow details/tasks remain unsupported |
| Audit Logs, Dedicated IPs, Disks, Maintenance, general Notification Settings, unsupported Postgres/Key Value/Blueprint/Workflow operations, deprecated Redis operations | Render operation not implemented | existing 404/405 or existing bex route behavior; no spec-only validation |
| Retired `/v1/apps`, `/v1/databases`, `/v1/registry-credentials`, `/v1/webhooks/endpoints`, Postgres `/exports`, and GET recovery-info | retired public alias | rejected with 404 before dispatch; the private port-8091 control-plane `/v1/apps` API is separate and unchanged |
| Datastore-specific logs/IP-allowlist/users/query routes, API keys, usage, tenant/workspace management, GitHub connect, shell tickets, cron history, deploy-hook management, and other bex extensions | bex extension pass-through | handler behavior remains byte-compatible; strictness is not inferred from a similar Render noun |
| CLI device grant/token/refresh, inbound HMAC git webhook, tokenized deploy hooks | public credential-specific route | mounted outside OAuth and outside this validator |
| GraphQL, MCP, health/discovery, SSE response stream | non-REST or response boundary | GraphQL/MCP are not checked with the REST contract; the SSE request is checked but its stream is never response-validated |

The table is family-level documentation; the exact method/path/operation-ID truth is executable in `render_openapi_test.go`.

## Compatibility policy

### Requiredness preserved from existing bex behavior

All fields remain type- and constraint-checked when supplied. Only these official required fields are made optional in the in-memory request document:

| operation ID | optional in bex | reason |
| --- | --- | --- |
| `create-service` | `type` | `web_service` default |
| `create-postgres` | `plan`, `version` | platform defaults |
| `create-key-value` | `plan` | platform default plan |
| `create-env-group` | `envVars` | empty-group creation |
| `create-project` | `environments` | empty project creation |
| `create-webhook` | `ownerId`, `enabled`, `eventFilter` | the handler refuses each by name (`WEBHOOK_OWNER_REQUIRED`, …) |
| `create-registry-credential` | `registry` | bex names a registry by `host` (w8-routine/135) |
| `update-registry-credential` | `name`, `registry`, `username`, `authToken` | per-field partial PATCH (w8-routine/135) |
| `list-logs`, `list-logs-values`, `subscribe-logs` | query `ownerId` | judged outside the document in Render's words and order: `ownerId is required` after a time or `limit` that does not convert and the label, before the rest (`judgeLogOwner`, [w6/354](../../.pm/w6/done/354.md)) |
| `list-logs-values` | query `label` | judged before the gate in Render's words and order (`judgeLogLabel`, [w6/348](../../.pm/w6/done/348.md)) |

No other create relaxes `ownerId` (w8-routine/355). Every body that requires it also refuses a blank one (`minLength: 1`), because a generated Render client serializes the field even when the caller never set it. Either way the gate answers 400 `OWNER_REQUIRED` (`ownerId is required`, `params.field: ownerId`) before the handler runs. Until 2026-11-20 these creates landed in the caller's default workspace.

The sandbox lists keep the query `ownerId` Render requires. `list-sandboxes`, `list-sandbox-groups` and `list-sandbox-snapshots` read it before the document, in Render's words and order: no value, or only blank ones, answers 400 `ownerId is required` and two answer `ownerId accepts at most one value`, both `invalid_owner_id`, before every other parameter; a blank value beside the workspace is dropped and the one left is trimmed, and that one is what the document and the handler read (`renderSandboxListOwners`, `sandbox.RequireOwnerID`, [w6/366](../../.pm/w6/done/366.md)). Until 2026-12-24 `list-sandboxes` made it optional and listed the caller's selected or default workspace's sandboxes.

A malformed sandbox group id in a path is refused before everything else the route reads, the workspace included, with Render's `invalid sandbox group ID` (`invalid_sandbox_group_id`), and then a malformed snapshot or build id with `invalid snapshot ID` (`invalid_snapshot_id`) or `invalid build ID` (no code); each id is decoded as an xid, as Render decodes it (`judgeSandboxPathIDs`, [w6/410](../../.pm/w6/done/410.md)). Once the workspace is read, `list-sandboxes` judges its `sandboxGroupId` (`invalid sandboxGroupId`, or `sandboxGroupId accepts at most one value`) and the sandbox, snapshot and build lists their `status` (`invalid status "<v>"`, the Service's own check), before a `limit` and a cursor; a blank value is dropped and the others are read trimmed (`judgeSandboxListFilters`, [w6/378](../../.pm/w6/done/378.md)).

Render's overlapping `serviceDetails` request `oneOf` branches are evaluated as `anyOf` for service create/update; every branch constraint remains active. Bex's hyphenated Postgres plan IDs are added to only the create/update plan enums. A missing `Content-Type` on a request with a body is treated as JSON for compatibility with existing clients; an explicitly wrong media type is rejected.

### Bex request extensions on enforced operations

Render leaves its object schemas open, so the existing Go request structs remain the authoritative accepted body shape. Strict decoding therefore accepts these reviewed extensions while rejecting everything else:

| operation family | accepted extension |
| --- | --- |
| service create | `builder`, `port`, top-level `plan`, `domains`, top-level `publishPath`, top-level `preDeployCommand`, `routes`, `headers`, body `dryRun` |
| service update | `displayName`, top-level notification/subdomain/cron/health/pre-deploy conveniences, body `dryRun`, `serviceDetails.idleTTLSeconds` (only `0` is accepted since w1/m1124) |
| Postgres create | `public`, `pooler`, body `dryRun`; bex hyphenated plan IDs |
| Postgres update | `version`, body `dryRun`; bex hyphenated plan IDs |
| Postgres recovery | `environmentId` honored identically to `create-postgres` (w5/m582); `datadogApiKey`/`datadogSite` honored: each defaults to the source's, and an empty key copies none (w6/m1097) |
| Key Value create | `storageGB`, `public`, body `dryRun` (no `version`: a new instance always runs Valkey 8, as on Render, w4/743) |
| Key Value update | body `dryRun` |
| Sandbox group create | `environmentId` (nullable, w22/m412) |
| Sandbox run connect | optional JSON body `{command, ownerId}` (`renderRequestBodyExtensions`, w3-routine/065) |
| Blueprint validate | JSON adapter `{bexYaml, ownerId, blueprintId}` alongside Render's multipart upload |
| service, Postgres, Key Value create/update query | `dryRun` |
| protected service/Postgres/Key Value update, delete, lifecycle and failover query | `confirm` on the operation IDs listed in `renderQueryExtensions`, including `update-key-value`, `update-postgres` and `failover-postgres` (w4/362). `TestRenderValidatorAdmitsProtectedConfirm` routes every handler that reads `confirm` through the validator and cross-checks the allowlist; `TestEveryConfirmReaderIsListed` counts the call sites that read it, so a new one must join that table |

Declared Render fields that bex cannot honor are rejected by the existing Go/domain layer rather than silently accepted. Adding an extension requires all three: an accepting Go request field, this table, and a positive boundary test. Adding a query extension additionally requires an operation-ID entry in `renderQueryExtensions`.

### Exhaustive body-gate and declared-field guards (w5/m582)

Two OpenAPI-inventory-guarded tests prevent schema-vs-struct drift and validator/decoder deadlocks across every served JSON-body operation:

- **`TestRenderDeclaredRequestFieldsAreHandledOrRefusedByName`** (`lego/backend/internal/api/render_declared_fields_test.go`): derives the served pinned JSON-body operation set (`renderOpenAPISource` minus `renderOperationOmissions`, currently 60 operations), probes every declared property plus all five `serviceDetailsPOST` and all five `serviceDetailsPATCH` variants and key nested objects, runs a strict-decoder unknown-field canary on every probe to guarantee each handler decodes strictly, and enforces `unprobed == 0` with an empty `declaredFieldAllowlist`.
- **`TestRenderGatedBexBodiesReachTheirHandlers`** (`lego/backend/internal/api/render_gated_bodies_test.go`): derives the served runtime JSON-body operation set (`contract.document` minus `renderOperationOmissions`, currently 62 operations including `validate-blueprint` JSON and `connect-sandbox-run`), and proves bex-shaped bodies clear both the OpenAPI validator and each handler's strict decoder without schema or unknown-field refusals.

## Rejection and secrecy rules

Kin validates declared path/query/body types, required fields, enums, formats, patterns, ranges, and media types with format validation enabled, default injection disabled, and fail-fast errors. Because kin's `explode=false` query decoder validates only the first repeated key, the gate precomputes every operation's `form`/`explode=false` array query parameters (`name` included since w6/414, and `renderCommaListQueryCompatibility` rewrites) and joins repeated keys on the validation clone before calling kin so every repeated value is checked while the handler receives the unmodified request (w5/199). Render splits a repeated-key (`explode`) array filter's values at commas too on `list-deploys`' `status`, `list-disks`' `diskId` and `serviceId` and `list-resource-log-streams`' filters, so the gate sends each piece there to kin as a value of its own (`renderExplodedCommaLists`, w6/414). The wrapper separately rejects:

- a body on an operation with no request body (a chunked body of zero bytes is no body, and reaches the handler as `http.NoBody`);
- query names absent from the path/operation parameters and reviewed query-extension map;
- top-level or nested JSON fields absent from the existing typed Go request;
- a JSON key, at any depth, that spells a property its schema declares in another letter case (`request body field "ROLE" must be spelled "role"`), since Go's decoder would take it for that property: a handler decodes only values kin checked;
- a second JSON value or trailing JSON token.

The validator never returns or logs kin's raw error string. Those errors can contain submitted values and a full schema dump. A rejection uses the shared Render-shaped `{id,error,message}` 400 envelope and names at most the parameter or JSON pointer. Strict decode errors may name a bounded safe field name, never its value. Validation does not trim, normalize, default, or otherwise rewrite input, and the handler receives the exact bounded body bytes kin read.

Unknown-field and letter-case rejection are deliberate bex security extensions. Render's public schemas mostly omit `additionalProperties:false`, and this document does not claim render.com's live API makes the same rejection.

## Refresh history

| date | SHA-256 | ops | change |
| --- | --- | --- | --- |
| 2026-07-20 | `2d27d583…` | 207 | initial pin (w7/m49) |
| 2026-09-11 | `c6851bc8…` | 208 | w6/073 — see below |
| 2026-11-13 | `6229bc62…` | 263 | w3-routine/m367 — round 7 ([ADR018](../ADR018-render-parity.md)) |
| 2026-11-16 | `77508de0…` | 264 | w8-routine/m442 — round 8 ([ADR018](../ADR018-render-parity.md)) |

### 2026-09-11 (w6/073)

Live-vs-pin diff reviewed in full before the swap; no loader exception was broadened. One new operation: `GET /services/{serviceId}/outbound-ips` (`retrieve-service-outbound-ips`, new `outboundIps` component schema). bex has served that route since w2/023, so it moves from an ungated bex extension into the enforced intersection (119 → 120); `TestOutboundIPsThroughComposedServer` proves a valid read still reaches the handler with a schema-conformant body while an undeclared query is now a 400. No operation was removed or renamed. Other deltas, none of which change bex behavior beyond what the gate now admits:

- Plan enums grew by pure addition — `plan`/`paidPlan` (+14 spec-based compute names such as `0.5c-512mb`), `keyValuePlan`/`redisPlan` (+6, e.g. `256mb`, `1g`), Postgres plan (+23, e.g. `0.1c-256mb`). No legacy name was dropped, so bex's own plan spellings still round-trip through response conformance. Consequence: the w8-routine/011 input aliases, which the datastore handlers already accepted, now also clear the REST gate (`TestRenderRequestValidatorAdmitsRefreshedPlanSpellings`); every other spec-based name still fails bex's tier catalog with a named 400, as before.
- `$ref` targets were restructured upstream (autoscaling, secret files, Postgres plan, env vars now point at component schemas; several path refs use percent-encoded `%7B`/`%7D` braces). kin resolves both spellings. The non-extension `$ref` sibling set is still exactly three objects; only the `newTrigger` entry's pointer moved, and the guard test was updated to the new pointer.
- Additive response/schema changes: `413RequestEntityTooLarge` on Blueprint validate, `errorCode` component + `error.code`, `user.id`, four new event types, two new audit-log events, one more log-stream label and Blueprint resource type, an extra `dedicated-ips` list parameter; the `secretFileInput` component was inlined; Workflows tags dropped their "(Beta)" suffix. Blueprint `blp-`/`exs-` widening and the five-parameter ID-pattern inventory from w6/m96 are unchanged and green.

## Manual pin refresh

Render describes the source as unversioned, so refresh is deliberate and review-gated. Never fetch it at API startup or in ordinary CI.

1. Fetch to a disposable directory and record provenance:

   ```sh
   render_spec_tmp="$(mktemp -d)"
   curl -fsS https://api-docs.render.com/openapi/render-public-api-1.json \
     -o "$render_spec_tmp/render-public-api-1.json"
   wc -c "$render_spec_tmp/render-public-api-1.json"
   shasum -a 256 "$render_spec_tmp/render-public-api-1.json"
   jq -r '[.openapi, .info.version, (.paths|length), (.components.schemas|length)] | @tsv' \
     "$render_spec_tmp/render-public-api-1.json"
   ```

2. Review the full diff against `lego/backend/internal/api/openapi/render-public-api-1.json`. Recount operations/request bodies, external `$ref` values, and non-extension `$ref` siblings. Do not broaden loader exceptions to make an unexplained change pass.
3. Review the 120-operation intersection, requiredness compatibility map, query-extension map, accepted body table, newly implemented/unsupported operations, and official CLI request shapes.
4. Deliberately replace the asset, then update the source date, byte count, SHA constant, exact guard counts/sibling list, and this artifact in the same change.
5. From `lego/backend`, run:

   ```sh
   go test ./internal/api -run 'TestRender(OpenAPI|Route|Request|Conformance)' -count=1
   go test ./...
   ```

6. Run the relevant lint target and the official CLI compatibility fixtures. Every Render-shaped response the `internal/api` and `internal/apps` suites produce is validated against the new pin (`internal/rendertest`, w3-routine/m272): fix each new response failure. The allowlist only shrinks, each entry citing a row of ADR018's "Allowlisted response-schema divergences" table, and a full `go test ./...` with the test database fails a stale entry. Do not add runtime response validation.

The digest/count/ref/intersection tests intentionally fail after replacement until the review metadata is updated. That failure is the refresh gate, not a reason to loosen the tests.
