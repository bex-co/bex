# OpenAPI drift re-baseline round 10 (2026-12-03, w3-routine/m746)

Re-baseline of Render's live public API (`https://api-docs.render.com/openapi/render-public-api-1.json`) against round 9 (`d075b0cb…`, 265 operations, `w4/m596`). The Blueprint schema and the MCP tools pin moved in the same round; the webhook enum (68 values) is unchanged. `render-schema-drift.yml` had been red on `main` since 2026-11-27, and the other ledgers it checks were brought level with it ([surface pins § round 10](../ADR018/surface-pins-and-corrections.md)).

## Pin summary

- **OpenAPI digest:** `8965bb509e00aa540b5ab577fded9fb0dcbd67ab05024a623d7dc842d3b05d0c` (489,510 bytes)
- **Guard counts:** 168 paths, 170 schemas, 267 operations (+2 added, 0 removed), 75 request bodies (+1 extension)
- **Blueprint schema digest:** `cd87c5fb74d74772a590c0c540acf9d5d80f541c676d945b876bed61e92a25dc` (was `6c6721a6…`)
- **MCP tools pin:** `render-oss/render-mcp-server` `main@e67b4a073655` (2026-12-03), 51 tools (was `a18ef3ee`, 50)
- **CLI pin:** `render-oss/cli` v2.40.0 (2026-12-01 UTC) was newer than bex's v2.38.0 pin, the one line `scripts/render-schema-drift.sh` still reported; `w3-routine/m747` moved the pin to v2.40.0 on 2026-12-03.

## Operation and schema dispositions

### 1. Added operation: `POST /v1/flow-runs/{flowRunId}/signals/{channelName}` (`deliverFlowRunSignal`)

- **Render:** tag Workflow Flows, "Deliver a signal to an active flow run on the provided channel"; `201` with `{flowRunId, channelName, id}`, `404` for an unknown flow run and `409` for one that has finished.
- **bex:** Render Workflows are a recorded non-goal (`.pm/DO_NOT_DO.md`, Workflows & tasks). The operation is in `renderOperationOmissions` under "Render Workflows" and is not mounted, so it answers as `cancelFlowRun` and the other Workflow Flows operations do (`TestEveryRenderOperationMountedOrDocumented`).

### 2. Added operation: `POST /v1/sandboxes/{sandboxId}/execs/{execId}/stop` (`stop-sandbox-execution`)

- **Render:** `204`, "Stop a running command without terminating the sandbox. This operation is idempotent when the command has already finished. File-transfer executions cannot be stopped with this endpoint." The public OpenAPI is its only source: Render CLI v2.40.0, SDK v1.12.0 and render.com/docs/sandboxes-executing do not have it (read 2026-12-03).
- **bex:** a gap with an owner at the pin, when the call answered the router's 404 and `renderOperationOmissions` listed it under "Render sandbox execution stop (gap, w3-routine/m749)". **Served since `w3-routine/m749` (2026-12-03)** on REST, GraphQL (`stopSandboxExecution`) and MCP (`stop_sandbox_execution`), with that entry removed: [ADR018 § Render operation omissions](../ADR018/render-operation-omissions.md), [ADR104 D2 § How a command is stopped](../ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension).

### 3. `POST /v1/sandboxes` (`create-sandbox`): the `idleTimeoutSeconds` description

- **Render:** the description now reads "Positive values must be between 60 and 86400" where the round 9 pin read 300; `minimum` is still 0 and `maximum` 86400.
- **Render's other sources, read 2026-12-03:** render.com/docs/sandboxes-creating ("Supported range: `300` (5 minutes) to `86400` (24 hours), inclusive"), both SDK reference pages ("Other values must be between `300` (five minutes) and `86400` (24 hours)") and Render CLI v2.40.0 (`cmd/sandboxcreate.go`: "use 0 to disable, or 300 to 86400 seconds") still say 300.
- **bex:** keeps the 300-second floor (`lego/backend/internal/sandbox/idle.go`) and still answers `400 SANDBOX_IDLE_TIMEOUT_INVALID` for 1 to 299. The next round re-reads all four sources; a second source or a live answer saying 60 lowers the floor. This is the round's recommendation, not a user decision, and no Render API key was at hand to ask the live API.
- **Closed 2026-12-05 (w8-routine/m783):** Render CLI v2.41.0 is the second source. It lowered its own check to 60 (`afbc565`, "Lower the minimum sandbox idle timeout to 60 seconds"), so bex's floor is 60 and 1 to 59 is refused. Re-read the same day, the docs page and both SDK reference pages still say 300 ([ADR018 § Render operation omissions](../ADR018/render-operation-omissions.md), the `idleTimeoutSeconds` row).

### 4. No-new-behavior dispositions (all Render Workflows, omissions)

- `createWorkflowVersion` (`POST /v1/workflowversions`) answers `201` with the workflow version, which gained an optional `commitId`; it answered `202` with no body.
- `getWorkflowVersion` and the schema `workflowVersionWithCursor` now point at that response schema.
- `get-task-runs-completed` and `get-task-runs-queued` take a new `400TaskRunMetricsBadRequest` response naming the `multiple_regions` code, which stays in `notApplicableRenderErrorCodes` (bex runs one region).

## The Blueprint schema

- `postgresMajorVersion`'s enum gains `"19"`. bex provisions 13 through 18 until `w3-routine/m748`, so the value is classified `unsupported` in `lego/backend/internal/apps/schema/capabilities.json` and a Blueprint declaring it is refused at `databases[i].postgresMajorVersion` with the create API's sentence and list, on validate (REST, GraphQL, MCP) and on sync, with nothing created (the test of that name, now `TestBlueprintPostgres19CreatesADatabase`). Without that classification the file validated and priced, and failed only when the database was provisioned. **Since `w3-routine/m748` (2026-12-03)** bex provisions 19, the value is `translated`, and a Blueprint declaring it validates and creates the database on 19; one that raises an existing database to 19 is refused, as every change to an existing database's `postgresMajorVersion` is since w8-routine/422 (`TestBlueprintMoveToPostgres19IsRefused`).
- `dockerfilePath` ("relative to rootDir"), `dockerContext` ("relative to rootDir. Defaults to rootDir.") and `staticPublishPath` ("relative to rootDir") replace "relative to the repo root". bex already read all three that way ([ADR006](../ADR006-bex-api.md), w8-routine/m128): `TestBlueprintPathsAreRelativeToRootDir` pins the Blueprint half, and the operator's `TestDockerfileBuildContextIsItsRootDirectory`, `TestBuildJobDockerContextMovesOnlyTheContext` and `TestNativeBuildLogNamesAMissingPublishDirectory` the build half.

## The MCP tools

- `list_projects` (render-mcp-server #290) is new upstream. bex's same-named extension became the shared tool: Render's `cursor`, Render's text (a JSON array of `{id, name, ownerId, environmentIds, createdAt, updatedAt}`, at most 32 KB, then Render's sentence naming the next cursor), and Render's two sentences for an empty workspace and for a cursor with nothing after it. `limit` and each project's `serviceIds`, `databaseIds` and `keyValueIds` are bex's additions. The result form is recorded as `arrayMore` in `render-mcp-results.json`.
- `create_workflow`'s `runtime` enum narrowed to `node` and `python` (#283): a Workflows tool, declined.
- The commits in between, each with its disposition, are in [surface pins § round 10](../ADR018/surface-pins-and-corrections.md): empty lists as `[]` (matched), TLS for `query_render_postgres` (`w3-routine/178`), `submit_feedback` (n/a) and the sole-workspace default (matched).
