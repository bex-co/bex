# Render client-only operations

Render's CLI and SDK are generated from a spec that runs ahead of its public OpenAPI, so an operation their clients send can reach a bex user's code before Render publishes it, and the REST operation drift check, which reads only the public spec, never sees it (w22/027). SDK v1.10.0 sent Render Hosted Git (`/hosted-repos`) while neither the public OpenAPI nor Render's docs had it.

`scripts/render-schema-drift.sh` reads the operations two generated Go clients send: the pinned CLI's `pkg/client/client_gen.go`, at the commit [`UPSTREAM_RENDER_CLI.md`](../../lego/cli/UPSTREAM_RENDER_CLI.md) names, and the `go/pkg/render/internal/client/client_gen.go` of the Render SDK release with the newest commit. Each one the pinned OpenAPI ([`render-public-api-1.json`](../../lego/backend/internal/api/openapi/render-public-api-1.json)) lacks needs a row below. The `render-schema` job in [`render-schema-drift.yml`](../../.github/workflows/render-schema-drift.yml) runs it every day and lists every such operation with its disposition and the clients that send it. It fails on:

- an operation a client sends that is in neither the pinned OpenAPI nor this table, naming the client and version that sends it;
- a row that no client sends any more, or that the pinned OpenAPI now has;
- a `served` row that is not in `renderCLIOperationsOutsideSpec` ([`render_openapi.go`](../../lego/backend/internal/api/render_openapi.go)), an entry of that map whose row is not `served`, and an entry the pinned CLI's client no longer sends.

Path parameters are compared by position, not by name, so bex's `{id}` matches Render's `{postgresId}`.

The enum values, fields and parameters the same clients know inside the operations bex serves have their own ledger, [render-client-vocabulary.md](render-client-vocabulary.md) (w22/m904).

Read 2026-12-04: render-oss/cli v2.40.0 and render-oss/sdk v1.13.0 send 27 operations outside the pinned OpenAPI. Re-read 2026-12-05 at the v2.41.1 pin (w8-routine/m783): the same 27, with `POST /shared-filesystems` now sent by the CLI too (`shared-filesystems create`); its other new operation, `stop-sandbox-execution`, is in the pinned OpenAPI. Re-read 2026-12-22 (w8-routine/m986): render-oss/sdk python/v1.17.0 and typescript/v1.18.0, and render-oss/cli v2.46.0, send `DELETE /shared-filesystems/{sharedFilesystemId}` (`sharedFilesystems.delete`, `shared-filesystems delete`). bex serves it, and the shared-filesystem list and create, on routes of their own; the three rows stay `omitted` because none is in `renderCLIOperationsOutsideSpec` yet: the pinned CLI (v2.44.0) does not send the delete, which the drift check requires of that map, and the list and create keep bex's own error codes, which that map would drop. ADR018's row says what bex answers. Re-read 2026-12-22 at the v2.46.0 pin (w6/m1159): render-oss/cli v2.46.0 and render-oss/sdk python/v1.17.0 also send the five workflow `/schedules` operations and `POST` and `PUT /hosted-repos/{hostedRepoId}/source`, and the pinned CLI now sends the shared-filesystem delete, whose row stays `omitted` until the route joins `renderCLIOperationsOutsideSpec`; the client's other new operation, `POST /build-sources/{buildSourceId}/services`, is in the pinned OpenAPI.

## Dispositions

- `served`: bex-api answers it on a route of its own, and it is in `renderCLIOperationsOutsideSpec`, which holds its errors to Render's vocabulary. The pointer names the record of what bex answers.
- `omitted`: bex-api does not serve it. The pointer is the ADR018 row that says why. An operation Render has not announced gets a row of its own there, and becomes a parity decision when Render publishes it.
- `non-goal`: bex declines the product it belongs to. The pointer cites the [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) line or ADR018's `—` row.

## Operations

| Operation | Disposition | Pointer |
| --- | --- | --- |
| `POST /blueprints` | served | [ADR049](../ADR049-render-yaml-parity.md): `ea blueprints create` |
| `POST /blueprints/{blueprintId}/approve` | served | [ADR049](../ADR049-render-yaml-parity.md): `ea blueprints approve` |
| `POST /blueprints/{blueprintId}/syncs` | served | [ADR049](../ADR049-render-yaml-parity.md): `ea blueprints plan`, and `update` when it asks for a sync |
| `POST /cli-telemetry-events` | served | [ADR113](../ADR113-cli-usage-telemetry.md) D1: the CLI's usage events |
| `DELETE /sandbox-groups/{sandboxGroupId}` | served | [ADR104](../ADR104-sandbox-render-parity.md) (w2/m359): `sandbox-groups delete` |
| `POST /sandbox-groups/{sandboxGroupId}/set-default` | served | [ADR104](../ADR104-sandbox-render-parity.md) (w2/m359): `sandbox-groups default set` |
| `GET /objects/{ownerId}/{region}` | served | [ADR112](../ADR112-object-storage.md) D2: `ea objects list` |
| `GET /objects/{ownerId}/{region}/{key}` | served | [ADR112](../ADR112-object-storage.md) D2: `ea objects get` |
| `PUT /objects/{ownerId}/{region}/{key}` | served | [ADR112](../ADR112-object-storage.md) D2: `ea objects put` |
| `DELETE /objects/{ownerId}/{region}/{key}` | served | [ADR112](../ADR112-object-storage.md) D2: `ea objects delete` |
| `GET /postgres/{postgresId}/parameter-overrides` | served | ADR018 § Managed Postgres: Postgres observability (Render's own `400` "parameter overrides not allowed", w6/319) |
| `GET /postgres/{postgresId}/parameter-overrides/available` | served | ADR018 § Managed Postgres: Postgres observability (Render's own `400` "parameter overrides not allowed", w6/319) |
| `POST /services/{serviceId}/ephemeral-shell` | served | [cli-compatibility-checklist.md](../cli-compatibility-checklist.md) `ssh --ephemeral`: a named 410, a deliberate non-goal |
| `PUT /postgres/{postgresId}/parameter-overrides` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients |
| `POST /postgres/{postgresId}/promote` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients |
| `POST /postgres/{postgresId}/replication` | omitted | ADR018 § Render operation omissions: Render Postgres operations only in its generated clients |
| `GET /hosted-repos` | omitted | ADR018 § Render operation omissions: Render Hosted Git |
| `POST /hosted-repos` | omitted | ADR018 § Render operation omissions: Render Hosted Git |
| `GET /hosted-repos/{hostedRepoId}` | omitted | ADR018 § Render operation omissions: Render Hosted Git |
| `DELETE /hosted-repos/{hostedRepoId}` | omitted | ADR018 § Render operation omissions: Render Hosted Git |
| `POST /hosted-repos/{hostedRepoId}/git-credentials` | omitted | ADR018 § Render operation omissions: Render Hosted Git |
| `POST /hosted-repos/{hostedRepoId}/source` | omitted | ADR018 § Render operation omissions: Render Hosted Git (an upload URL for a repository's source, CLI v2.45.0, w6/m1159) |
| `PUT /hosted-repos/{hostedRepoId}/source` | omitted | ADR018 § Render operation omissions: Render Hosted Git (the source upload, CLI v2.45.0, w6/m1159) |
| `GET /shared-filesystems` | omitted | ADR018 § Render operation omissions: Render shared filesystems |
| `POST /shared-filesystems` | omitted | ADR018 § Render operation omissions: Render shared filesystems |
| `DELETE /shared-filesystems/{sharedFilesystemId}` | omitted | ADR018 § Render operation omissions: Render shared filesystems |
| `GET /schedules` | non-goal | [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) Workflows & tasks: a schedule starts a workflow task (`pkg/client/workflows`, CLI v2.45.0) |
| `POST /schedules` | non-goal | [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) Workflows & tasks: a schedule starts a workflow task (`pkg/client/workflows`, CLI v2.45.0) |
| `GET /schedules/{scheduleId}` | non-goal | [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) Workflows & tasks: a schedule starts a workflow task (`pkg/client/workflows`, CLI v2.45.0) |
| `PATCH /schedules/{scheduleId}` | non-goal | [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) Workflows & tasks: a schedule starts a workflow task (`pkg/client/workflows`, CLI v2.45.0) |
| `DELETE /schedules/{scheduleId}` | non-goal | [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) Workflows & tasks: a schedule starts a workflow task (`pkg/client/workflows`, CLI v2.45.0) |
