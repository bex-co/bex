# Render client vocabulary

Render's CLI and SDK are generated from a spec that runs ahead of its public OpenAPI, so an enum value, a field or a parameter their clients know can reach a bex user's code inside an operation bex already serves, before Render publishes it. The REST checks of `scripts/render-schema-drift.sh` compare operations and their published schemas, and the [client operations ledger](render-client-operations.md) covers whole operations only: SDK v1.14.0 (2026-12-09) added `session` to the execution operations and four sandbox credential events to the audit log, and nothing noticed for a week (w22/m904).

The script reads the types of the same two generated Go clients as the operations ledger: the pinned CLI's `pkg/client`, at the commit [`UPSTREAM_RENDER_CLI.md`](../../lego/cli/UPSTREAM_RENDER_CLI.md) names, and the `go/pkg/render/internal/client` of the Render SDK release with the newest commit. [`render_client_vocabulary.py`](../../scripts/lib/render_client_vocabulary.py) follows each operation bex serves (every operation of the pinned OpenAPI, [`render-public-api-1.json`](../../lego/backend/internal/api/openapi/render-public-api-1.json), outside `renderOperationOmissions`) from the client's Params, request body and Response types through every field, and pairs each enum and struct it reaches with the enum or object of the spec's operation that shares the most of its values or fields. Each enum value, field and query or header parameter the client knows and the pinned OpenAPI lacks needs a row below. The `render-schema` job in [`render-schema-drift.yml`](../../.github/workflows/render-schema-drift.yml) runs it every day and lists each one with its disposition and the clients that know it. It fails on:

- a value a client knows that is in neither the pinned OpenAPI nor this table, naming the client, its release, the Go type and the value;
- a row whose value the pinned OpenAPI now has, or that no client knows on an operation bex serves any more;
- a row whose disposition is not one of the three below, or that has no pointer.

A key is `<kind> <Go type> <value>`: `enum` for an enum value, `field` for a property by its JSON name, `parameter` for a query or header parameter of the operation whose `Params` type is named. The Go type is the clients' own name for the schema; a struct the spec has nowhere is new as a whole, and only the field that holds it gets a row.

Read 2026-12-10: render-oss/cli v2.43.0 and render-oss/sdk typescript/v1.15.0 know the same 17 values outside the pinned OpenAPI (round 10, 267 operations). Render's live OpenAPI of 2026-12-09 publishes the five `AuditLogEvent` and `ExecutionOperation` values, so w2/m910's re-pin removes those rows. Re-read 2026-12-21 at render-oss/cli v2.44.0 and render-oss/sdk python/v1.16.0 (round 15, w41/m1): the pin now has `exposedPorts` and `commitId`, so the `exposedPorts` rows go, and `connectHost` and the three `/metrics/filters/path` window parameters get rows.

## Dispositions

- `served`: bex answers it. The pointer names the code or record that does.
- `omitted`: bex does not answer it. The pointer is the board item that will, or the ADR018 row that says why not.
- `non-goal`: bex declines the product it belongs to. The pointer cites the [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) line or ADR018's `—` row.

## Values

| Value | Disposition | Pointer |
| --- | --- | --- |
| `field PostgresDetail parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients (bex retired the field, w2/066, D2=A) |
| `field PostgresPATCHInput parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients; refused by name (`parameterOverridesRetiredError`) |
| `field PostgresPOSTInput parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients; refused by name (`parameterOverridesRetiredError`) |
| `field ReadReplica parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients (bex retired the field, w2/066, D2=A) |
| `field ReadReplicaInput parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients (bex retired the field, w2/066, D2=A) |
| `field Sandbox sharedFilesystems` | served | [ADR104 § Shared filesystems](../ADR104-sandbox-render-parity.md#shared-filesystems-w6m888) (w6/m888; each mount's `readOnly` since w8-routine/m986): a sandbox list item answers its mounts (`RESTSandbox.SharedFilesystems`, `lego/backend/internal/sandbox/models.go`) |
| `field SandboxDetailResponse connectHost` | served | [ADR104 § D9](../ADR104-sandbox-render-parity.md#d9--the-sdk-is-part-of-the-contract) (w2/m1159): a sandbox's create and detail answer the API origin's host (`RESTSandbox.ConnectHost`, `lego/backend/internal/sandbox/models.go`) |
| `field SandboxDetailResponse sharedFilesystems` | served | [ADR104 § Shared filesystems](../ADR104-sandbox-render-parity.md#shared-filesystems-w6m888) (w6/m888; each mount's `readOnly` since w8-routine/m986): a sandbox's create and detail answer its mounts (`RESTSandbox.SharedFilesystems`, `lego/backend/internal/sandbox/models.go`) |
| `field SandboxPOST sharedFilesystems` | served | [ADR104 § Shared filesystems](../ADR104-sandbox-render-parity.md#shared-filesystems-w6m888) (w6/m888 and w2/m1160; each mount's `readOnly` since w8-routine/m986): a create mounts up to four (`validateSharedFilesystemMounts`, `lego/backend/internal/sandbox/sharedfs_mount.go`) |
| `field WebServiceDetails internalRouting` | omitted | ADR018 § Render operation omissions: Render internal routing on a web service (granted per workspace); a read carries none, Render's answer for standard routing |
| `field WebServiceDetailsPOST internalRouting` | omitted | ADR018 § Render operation omissions: Render internal routing on a web service (granted per workspace); refused by name (`internalRoutingRefusal`) |
| `parameter ListPathFilterValuesParams endTime` | served | accepted on `GET /v1/metrics/filters/path` (`renderRestoredQueryCompatibility`, `lego/backend/internal/api/render_openapi.go`; round 14, w2/m1156) |
| `parameter ListPathFilterValuesParams resolutionSeconds` | served | accepted on `GET /v1/metrics/filters/path` (`renderRestoredQueryCompatibility`, `lego/backend/internal/api/render_openapi.go`; round 14, w2/m1156) |
| `parameter ListPathFilterValuesParams startTime` | served | accepted on `GET /v1/metrics/filters/path` (`renderRestoredQueryCompatibility`, `lego/backend/internal/api/render_openapi.go`; round 14, w2/m1156) |
