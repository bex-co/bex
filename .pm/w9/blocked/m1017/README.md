# w9 · m1017 — API keys, webhooks and S3 access keys name their creator by `usr-` id on every surface

**Worker:** worker9 **Goal:** every `createdBy` on an API key, a webhook endpoint and an object-storage access key is the creator's `usr-` id, the one the members list gives, on REST, GraphQL and MCP, and the dashboard still tells the caller's own keys apart. **Status:** blocked

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | API keys: `createdBy` is the creator's `usr-` id on REST, GraphQL and MCP — **DONE** | 45m | — |
| [t002](done/t002.md) | Webhooks and S3 access keys: `createdBy` is the creator's `usr-` id — **DONE** | 45m | — |
| [t003](done/t003.md) | Dashboard: own-key marks and creator labels read `usr-` — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | ADR020 and ADR018 name the creator fields — **DONE** | 15m | t001, t002 |
| [t005](t005.md) | Live check on dev-9 | 30m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

## Definition of done

- On dev-9, `createdBy` equals the creator's `usr-` id from the members list on REST `/v1/api-keys`, GraphQL `apiKeys`/`createApiKey`/`updateApiKeyPermissions`, MCP `list_api_keys`/`create_api_key`/`update_api_key_permissions`, GraphQL `WebhookEndpoint.createdBy`, REST `GET`/`POST /v1/object-storage/{ownerId}/access-keys` and GraphQL `objectAccessKeys`/`createObjectAccessKey`. An object an API key created names the key's creator; one that names no person reads empty. No response carries a 36-character UUID.
- The dashboard's API Keys page still marks the caller's own keys, and an Admin's all-members view names each key's creator; the webhooks page names each endpoint's creator.
- `go test ./...` passes in `lego/backend`, and `yarn lint && yarn test` in `dashboard/`.

## Outcome (2026-12-11)

- t001-t004, t007 and t008 shipped in `293b838ee4`: `createdBy` on an API key (REST, GraphQL, MCP), a webhook endpoint (REST, GraphQL) and an object-storage access key (REST, GraphQL) is the creator's `usr-` id, projected at the read boundary through the new `core.PersonUserIDs` (the sandbox owner projection of m1015 now calls it too); a live API key's client id resolves to its creator, and a creator that names no person reads empty. The stored subject still drives the own-key and grant-ceiling checks. The dashboard needed no code change: `useSelfSubjects` already carries the caller's `userId` and the creator labels match `userId`; its fixtures and a `useSelfSubjects` test now use `usr-` ids. ADR020 and the ADR018 API-key row say so. Self-review for Simplify: the three `nameCreators` projections differ only in the struct they patch, and share the one core helper.
- Gates: the real-DB backend suite (`go test -p 1 ./...`) and the dashboard's api-keys, webhooks and hooks suites passed. Live check (t005) waits for the production pin to carry the code; Render parity (t006) and Closeout (t009) follow it. Absorbed notes w34-routine/143 and 368 close with t009.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 3, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9` 2026-12-10. Absorbs [w34-routine/143](../../../w34-routine/143.md) and [w34-routine/368](../../../w34-routine/368.md), and the `createdBy` half of [w34-routine/165](../../../w34-routine/done/165.md): [w37/m947](../../../w37/done/m947/README.md) closed 165 with `70f21bdb8f`, which fixed only its audit half, so `keyWire` still copies `CreatedBy` verbatim. Each carries a 2026-12-10 scope note.
- **Verified in code:** `APIKey.CreatedBy` is the minting caller's subject from Hydra metadata (`lego/backend/internal/apikeys/service.go:51,978`), served as is (`apikeys/graphql.go:128`); `webhooks.toView` copies `e.CreatedBy` (`webhooks/service.go:478`, `webhooks/graphql.go:43`); `objectStorageAdmin.keyWire` copies `k.CreatedBy` (`api/object_storage_admin.go:80`), stored from `caller.Subject` (`:221`). None of the three projects through `core.PublicUserIDs`.
- **Render:** a person is `usr-…` on every Render surface (`userIdPathParam`, `auditLogActor.id`, `teamMember.userId`). Render's public API has no API-key routes (bex is ahead, ADR018 § bex ahead of Render) and its webhook object has no `createdBy`, so the comparison is one person, one id, not a field Render serves.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR020](../../../../docs/ADR020-identifiers.md) § User public aliases.
- **Expected outcome:** whoever reads a key, an endpoint or an access key sees the same `usr-` id the members list shows, never a Kratos UUID.
- **Why now:** 165's closure dropped its `createdBy` half from the board; unscheduled, it would stay open with no owner.
- **Render parity task:** included: the milestone changes REST, GraphQL, MCP and the dashboard.
- **Collision:** [w9/137](../137.md) (blocked on the user's decision about the Admin's view of every member's API keys) touches the same panel; this projection is needed whichever option the user picks.
