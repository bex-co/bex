# Render client vocabulary

Render's CLI and SDK are generated from a spec that runs ahead of its public OpenAPI, so an enum value, a field or a parameter their clients know can reach a bex user's code inside an operation bex already serves, before Render publishes it. The REST checks of `scripts/render-schema-drift.sh` compare operations and their published schemas, and the [client operations ledger](render-client-operations.md) covers whole operations only: SDK v1.14.0 (2026-12-09) added `session` to the execution operations and four sandbox credential events to the audit log, and nothing noticed for a week (w22/m904).

The script reads the types of the same two generated Go clients as the operations ledger: the pinned CLI's `pkg/client`, at the commit [`UPSTREAM_RENDER_CLI.md`](../../lego/cli/UPSTREAM_RENDER_CLI.md) names, and the `go/pkg/render/internal/client` of the Render SDK release with the newest commit. [`render_client_vocabulary.py`](../../scripts/lib/render_client_vocabulary.py) follows each operation bex serves (every operation of the pinned OpenAPI, [`render-public-api-1.json`](../../lego/backend/internal/api/openapi/render-public-api-1.json), outside `renderOperationOmissions`) from the client's Params, request body and Response types through every field, and pairs each enum and struct it reaches with the enum or object of the spec's operation that shares the most of its values or fields. Each enum value, field and query or header parameter the client knows and the pinned OpenAPI lacks needs a row below. The `render-schema` job in [`render-schema-drift.yml`](../../.github/workflows/render-schema-drift.yml) runs it every day and lists each one with its disposition and the clients that know it. It fails on:

- a value a client knows that is in neither the pinned OpenAPI nor this table, naming the client, its release, the Go type and the value;
- a row whose value the pinned OpenAPI now has, or that no client knows on an operation bex serves any more;
- a row whose disposition is not one of the three below, or that has no pointer.

A key is `<kind> <Go type> <value>`: `enum` for an enum value, `field` for a property by its JSON name, `parameter` for a query or header parameter of the operation whose `Params` type is named. The Go type is the clients' own name for the schema; a struct the spec has nowhere is new as a whole, and only the field that holds it gets a row.

Read 2026-12-10: render-oss/cli v2.43.0 and render-oss/sdk typescript/v1.15.0 know the same 17 values outside the pinned OpenAPI (round 10, 267 operations). Render's live OpenAPI of 2026-12-09 publishes the five `AuditLogEvent` and `ExecutionOperation` values, so w2/m910's re-pin removes those rows.

## Dispositions

- `served`: bex answers it. The pointer names the code or record that does.
- `omitted`: bex does not answer it. The pointer is the board item that will, or the ADR018 row that says why not.
- `non-goal`: bex declines the product it belongs to. The pointer cites the [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) line or ADR018's `—` row.

## Values

| Value | Disposition | Pointer |
| --- | --- | --- |
| `enum AuditLogEvent CreateSandboxCredentialEvent` | served | w22/m903: `lego/backend/internal/audit/service.go` records a group credential's create under Render's name |
| `enum AuditLogEvent DeleteSandboxCredentialEvent` | served | w22/m903: `lego/backend/internal/audit/service.go` records a group credential's delete under Render's name |
| `enum AuditLogEvent RestoreSandboxCredentialEvent` | served | w22/m903: `lego/backend/internal/audit/service.go` records a group credential's restore under Render's name |
| `enum AuditLogEvent UpdateSandboxCredentialEvent` | served | w22/m903: `lego/backend/internal/audit/service.go` records a group credential's update under Render's name |
| `enum ExecutionOperation session` | omitted | w22/057 builds sessions; until then the run operation `session` is refused by name (`checkRunOperation`, w22/053), so no execution record carries it (ADR018 § Render operation omissions: Render sandbox run operations `sync` and `session`) |
| `field PostgresDetail parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients (bex retired the field, w2/066, D2=A) |
| `field PostgresPATCHInput parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients; refused by name (`parameterOverridesRetiredError`) |
| `field PostgresPOSTInput parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients; refused by name (`parameterOverridesRetiredError`) |
| `field ReadReplica parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients (bex retired the field, w2/066, D2=A) |
| `field ReadReplicaInput parameterOverrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients (bex retired the field, w2/066, D2=A) |
| `field Sandbox sharedFilesystems` | omitted | ADR018 § Render operation omissions: Render shared filesystems (w6/m888) |
| `field SandboxDetailResponse exposedPorts` | omitted | ADR018 § Render operation omissions: Render sandbox ports at a public URL |
| `field SandboxDetailResponse sharedFilesystems` | omitted | ADR018 § Render operation omissions: Render shared filesystems (w6/m888) |
| `field SandboxPOST exposedPorts` | omitted | ADR018 § Render operation omissions: Render sandbox ports at a public URL; refused by name (`refuseNotOfferedCreateFields`) |
| `field SandboxPOST sharedFilesystems` | omitted | ADR018 § Render operation omissions: Render shared filesystems (w6/m888); refused by name (`refuseNotOfferedCreateFields`) |
| `field WebServiceDetails internalRouting` | omitted | w22/056: Render's `internalRouting` (`ipOnly`), granted per workspace |
| `field WebServiceDetailsPOST internalRouting` | omitted | w22/056: Render's `internalRouting` (`ipOnly`), granted per workspace |
