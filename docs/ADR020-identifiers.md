# Resource identifiers (ADR): typed, opaque, hyphenated `<prefix>-<xid>`

**Status: decided + enforced.** Every bex-minted resource id is a **typed opaque string** of the form `<prefix>-<xid>` — e.g. `srv-c185th5c2rvvnhbfiltg`. One package mints and validates them (`lego/backend/internal/id`), one guard test pins the format, and this ADR is the rationale. The decision this file records: **the separator is a hyphen, never an underscore**, and ids are minted, never hand-built.

## The id shape

```
srv-c185th5c2rvvnhbfiltg
└┬┘ └────────┬─────────┘
 │           └ 20-char xid: k-sortable (time-ordered), non-guessable, lowercase base32-hex (0-9a-v)
 └ 2-4 char type prefix (a letter, then letters or digits), Render-style
```

Registered prefixes (the `id.Kind` registry — Render's public-API spellings, so bex ids are drop-in for Render-shaped clients):

| Prefix | Resource                           | Render |
| ------ | ---------------------------------- | ------ |
| `tea-` | workspace (tenant)                 | teams  |
| `srv-` | service (app)                      | srv    |
| `dpg-` | managed Postgres database          | dpg    |
| `red-` | managed key-value store            | red    |
| `cdm-` | custom domain                      | cdm    |
| `evm-` | project environment (public alias) | evm    |
| `exs-` | Blueprint (public alias)           | exs    |
| `exe-` | Blueprint sync (public alias)      | exe    |
| `evt-` | service event (**derived**)        | evt    |
| `crr-` | cron-job run (**derived**)         | —      |

Service **instances** are not a top-level Kind. They are compound ids `<service-id>-<slug>` from `id.ServiceInstanceID` / `id.ServiceInstanceIDs` (see [ADR035 § Instance ids](ADR035-ssh.md#instance-ids-w4m736-2026-12-01)): the slug is the first 5 characters of a name-derived hash, as Render's is 5 characters, lengthened only where two pods of one answer would share it, so live listing, metrics, and logs agree without exposing Kubernetes pod names. The 20-character hash bex issued before w4/m736 (`id.LegacyNameInstanceID`) and any 5-to-19-character prefix of it still resolve. Pre-m87 live SSH selectors hashed the Pod UID; `id.MatchServiceInstance` still accepts those for the same Ready pod. **In-pod `RENDER_INSTANCE_ID` (w4/386):** a container cannot hash its own name, so the operator's mutating admission webhook (`/mutate-v1-pod-instance-id`, failurePolicy Ignore) stamps every tenant pod (label `app.bex.co/app`) with the annotation `app.bex.co/instance-id` = `renderenv.PublicInstanceID(RENDER_SERVICE_ID, podName)`, choosing the pod name itself when only `generateName` is set (the API server fills a missing name only after mutating admission). It also names a pod with no `RENDER_SERVICE_ID`, such as a build Job's, when the API server would cut its `generateName` to 58 characters, and stamps nothing else on it: the cut drops a long Job name's separating dash, and bex-api ties a build pod's lines to its build by the whole `<Job>-<suffix>` name (w32/125). `RENDER_INSTANCE_ID` reads that annotation through the downward API, so it equals the id the API, logs and metrics report; a backend test pins the derivation to `id.ServiceInstanceID`. When the webhook picks the name, it draws again while a live pod of the same service already holds the drawn 5-character id (w4/m736). A webhook outage leaves the variable empty rather than blocking pods.

## Environment public aliases (2026-10-02, w2/m165)

Environment discovery and every exposed environment reference use `evm-<xid>`, matching the [pinned Render CLI discriminator](https://github.com/render-oss/cli/blob/a764810a768202704e7206eb7b87a47211fcd98e/pkg/validate/id.go). The original `env-<xid>` remains the durable identity in SQL primary/foreign keys, App/Database/KeyValue labels, environment-group metadata, Blueprint grouping, network policy selectors, and audit storage. No row, resource, or membership is moved or recreated.

`id.New(id.Environment)` mints the public spelling; the shared grouping insert uses `id.EnvironmentStorageID` before persistence. The same helper normalizes inputs before ordinary authorization, workspace/project binding, and protection checks. Environment-group create/clone/move normalize before writing metadata. `id.EnvironmentPublicID` projects IDs in domain views, project membership, resource references, and event placement details; all three transports consume those views. The dashboard also upgrades legacy environment IDs at its two URL search parsers, so saved project and create links retain their selection.

This is a bijection over exact `env-`/`evm-` plus 20 lowercase base32-hex characters (`0-9a-v`), not a name lookup or existence-dependent fallback. Malformed aliases, other resource kinds, and ordinary names are unchanged. ID filters and environment cursors accept either spelling; name filters retain exact name semantics. The SQL `environments_storage_id_namespace` constraint reserves the entire `evm-` prefix against insertion. An imported row in that namespace fails the validating migration rather than silently shadowing another identity.

Legacy API links still resolve. An unchanged Render CLI continues to interpret a literal old `env-*` selector as a name; callers must rediscover the canonical `evm-*` ID. The [environment detail API](https://api-docs.render.com/reference/retrieve-environment) remains the lookup endpoint; neither the launcher nor upstream CLI is patched.

## User public aliases (2026-11-05, w5/m277)

Render identifies a user as `usr-…` (`userIdPathParam`, `^usr-[0-9a-v]{20}$`). bex mints an opaque per-subject `own-…` key (`id.Owner`, w6/m7) so the raw Kratos subject never leaves the server; storage keeps it. Every client-read user id is its `usr-` spelling (`id.UserPublicID`, the same `respell` the Blueprint and Environment aliases use): the members list on REST and bex's own GraphQL/REST members views, `GET /v1/users` (which answered the raw subject before), and the Render REST audit log's `user` actors. Inputs resolve through `id.UserStorageID`, so the `own-` ids handed out earlier still address the same person, and the member-mutation `userId` path pattern accepts both spellings. **Members (w9/m1016, 2026-12-11):** a member is named by `usr-` on every bex member surface. REST `PATCH`/`DELETE /v1/workspaces/{workspaceId}/members/{userId}`, GraphQL `changeWorkspaceMemberRole`, `removeWorkspaceMember`, `changeOrganizationMemberRole` and `removeOrganizationMember` (`userId`), and MCP `change_workspace_member_role`, `remove_workspace_member` and the organization pair (`userId`) take it; a raw subject or an `own-` id still resolves to the same person (the GraphQL `subject` argument and the MCP `subject` parameter stay as deprecated spellings), and an id that resolves to nobody is an unknown member, so the answer reveals nothing. The REST and MCP member reads carry no `subject`. GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject`, and the deprecated `subject` argument and MCP parameter, were retired by w9/m1019 (below): a member is named by `userId` only. The login-requirement lists (`workspaceNonCompliantMembers`, `workspaceLoginRequirementImpact`, `organizationLoginRequirementImpact`) answer the same `usr-` ids as the members list. One person therefore has one id across whoami, members, audit logs and the service events feed (triggering, suspending and resuming users). The audit and events reads use a non-minting lookup (`store.LookupOwnerIDs` via `core.PublicUserIDs`), so machine callers never acquire user ids; every workspace member has one, because the members list mints it. **Audit log (w9/130, w37/m948):** a person's row, through their session or their own OAuth token (for example a CLI login), answers their `usr-` id on REST `actor.id` and GraphQL `actorId` and `actor`, whatever the reading key may see; only the email depends on the key's View workspace members permission. An API key's row keeps its client id, as Render's log names the key. **Events feed (w37/m948):** a user object or `triggeredByUser` names a person. An event built from an audit row, or a deploy recorded before w1/m805, that an API key caused names the key's creator, resolved at read time (`core.KeyCreatorSubjects`) as a deploy the key opens records it at write time (`core.ActingSubject`, w1/m805). A subject that names no person once the user ids are read (a key with no recorded creator, a revoked key, a key whose creator is gone, any other client) names nobody, so no event answers a raw client or identity UUID as a user. Only when the user ids cannot be read does the feed keep what it stored. **Creators of keys and endpoints (w9/m1017, 2026-12-11):** `createdBy` on an API key (REST `/v1/api-keys`, GraphQL `apiKeys`, `createApiKey` and `updateApiKeyPermissions`, MCP `list_api_keys`, `create_api_key` and `update_api_key_permissions`), on a webhook endpoint (GraphQL `WebhookEndpoint`, REST webhooks) and on an object-storage access key (REST and GraphQL) names the creator by `usr-` id, the one the members list shows. The stored subject stays the input to each service's own checks (own-key match, grant ceiling); `core.PersonUserIDs` projects it at the read boundary, resolving a live API key's client id to its creator (`core.KeyCreatorSubjects`). A creator that names no person (a key with no recorded creator, a revoked key, a person never listed) reads empty, never a Kratos subject or a client UUID. Render serves no API-key routes and no `createdBy` on its webhook object (bex is ahead there), so the contract is one person, one id. Cloud-agent surfaces follow it (w9/m1018, Devin as the reference): a session's and an automation's `createdBy`, a queued message's `author` and an environment's data-use `acknowledgedBy` read the person's `usr-` id (a live API key's rows read its creator; a subject that names no one reads empty), and `createdBy` filters on session lists accept a `usr-` id beside a raw subject.

## Where a person is named (2026-12-11, w9/m1019)

A person is `usr-…` on every client-read surface, and the stored subject, an API key's client id and an `own-` id never leave the server. Eleven w34-routine reports found a field that broke this one field at a time, so naming a person is one function and a test lists every field that does it.

**The functions.** `core.PersonUserIDs` maps a stored subject to the person's `usr-` id: a live API key reads as its creator, a person as their `usr-` id, anyone else is absent (reads empty). `core.ActorIDs` is the same for rows that may predate attribution (an agent skill's `updatedBy`, a sandbox credential version's `updatedBy`): an internal UUID that names no one reads empty, and a deleted person's `deleted:own-…` marker or a name such as `system` stays as stored. `core.ResolveUserRefs` fills Render's `{id, email}` user object. All three read through `core.PublicUserIDs`. The inverse, an id a caller sends, resolves through `store.PersonSubject` (a `usr-` id, an `own-` id or a raw subject; one naming nobody is an unknown person).

**The inventory** (every field a backend type or a GraphQL object serves under a person-shaped name; REST, GraphQL and MCP share the view types):

| Field | Surfaces | Reads as |
| --- | --- | --- |
| `createdBy` on an API key, webhook endpoint, object-storage access key | REST, GraphQL, MCP | `usr-` (`PersonUserIDs`) |
| `createdBy` on an agent session and an automation; `author` on a queued message; `acknowledgedBy` on data use | REST, GraphQL, MCP | `usr-` |
| `updatedBy` on an agent skill, `createdBy` on a skill version, `updatedBy` on a sandbox credential version | REST, GraphQL, MCP | `usr-` (`ActorIDs`) |
| `owner` and `userId` on a sandbox and an execution | REST, GraphQL, MCP | `usr-` |
| `userId` on a workspace or organization member and the login-requirement lists | REST, GraphQL, MCP | `usr-` |
| `actor.id` / `actorId` / `actor` on the audit log | REST, GraphQL | `usr-` for a person; an API key's row keeps its client id, as Render's log names the key (the one exception) |
| `triggeredByUser`, `suspendedByUser`, `resumedByUser`, `canceledBy` user objects | REST, GraphQL | `usr-` (`ResolveUserRefs`) |
| `triggeredBy`, `canceledBy` on a cron run | REST, GraphQL | the person's email, Render's shape |
| `TurnOrigin.author`, `enabledBy` (auto-merge) | REST, GraphQL, MCP | not a person: a GitHub login |
| `owner` on a service, database or key value | REST, GraphQL | not a person: the workspace |
| `actor` on a service event's details, `managedBy` on an env var, `databaseUser` | REST, GraphQL | not a person: a kind or a role name |
| `userId` argument of a member mutation, MCP `userId` | GraphQL, MCP | an input: `store.PersonSubject` |

**Enforcement.** `internal/core/person_fields_guard_test.go` walks the backend's sources (the `store` package holds stored subjects by design and is skipped) and fails, naming the field, when a string field with one of these JSON names or a GraphQL field of that name is not in its list; every entry that is not a person carries a reason, and an entry whose field is gone fails too. `coretest.AssertNoIdentityLeak` runs the REST, GraphQL and MCP replies of the contract tests that seed known UUIDs (the agent skills attribution test and the audit log test) and fails if an identity subject, a client id or any `own-` id appears in a body.

**Retired.** GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject`, the GraphQL `subject` argument of the four member mutations and the MCP `subject` parameter of the member tools. The dashboard matches people by `usr-` id only.

## Blueprint public aliases (2026-11-05, w2/m269)

Every client-read surface shows a Blueprint as `exs-<xid>`, Render's spelling. The pinned Render CLI v2.35.0 validates Blueprint ids client-side (`pkg/validate/id.go` `IsBlueprintID`, called from `ea blueprints approve|plan|update` and the manual-env-var prompt) and refuses anything but `exs-` plus 20 lowercase letters or digits, so a `blp-` id failed before any request reached bex. This follows the environments precedent above (`evm-` public, `env-` durable). The original `blp-<xid>` stays the durable identity: SQL primary and foreign keys (`blueprints`, `blueprint_syncs`, `blueprint_resource_claims`, planned syncs, auto-sync intents), the `bex.co/blueprint-id` CR label, alert-email stream rows, and `id.New(id.Blueprint)` itself. Nothing is migrated or recreated.

`id.BlueprintPublicID` projects the id in `BlueprintView` (REST, Render-shaped list and create bodies, GraphQL, MCP), the `blueprintId` field on service, Postgres and Key Value views, `dashboardUrl` on planned and approved syncs, conflict-error details (`blueprintId`, `owningBlueprintId`), the takeover phrase, sync notes, and the failed-sync email link. `id.BlueprintStorageID` normalizes every client-supplied Blueprint id before authorization, lookup, comparison or persistence: path parameters, `blueprintId` on validate and preview, GraphQL and MCP arguments, list cursors, and the id inside a `takeover blueprint …` confirmation. The PG store's by-id reads normalize too. Deterministic derivations and labels keep hashing and writing the durable form.

The mapping is the same bijection as environments: exact `blp-`/`exs-` plus 20 base32-hex characters; names, malformed ids and other kinds are unchanged. `exs` is not a registered `id.Kind`, so no minted id can collide with an alias. The OpenAPI path gate keeps `^(?:blp|exs)-[0-9a-z]{20}$`, so links and scripts holding a `blp-` id still resolve. The dashboard routes by the API's `exs-` id and upgrades a bookmarked `/blueprints/blp-…` URL before it queries.

## Blueprint sync public aliases (2026-11-08, w2/m288)

Every client-read surface shows a Blueprint sync as `exe-<xid>`, Render's spelling (the pinned OpenAPI's `blueprintSync.id`, `^exe-[0-9a-z]{20}$`). Before this, the sync was the one Blueprint id still answering in bex's spelling. It was safe only because no pinned path parameter names a sync yet. A Render client or CLI that validates sync ids client-side would refuse `bsr-`, as CLI v2.35 refused `blp-` Blueprint ids (w2/m269). The original `bsr-<xid>` stays the durable identity: the `blueprint_syncs` primary key, `blueprints.active_run_id`, the admitted-run fence on every apply, alert-email source keys and watermarks, and `id.New(id.BlueprintSync)` itself. Nothing is migrated.

`id.BlueprintSyncPublicID` projects the id in `BlueprintSyncView` (REST `list-blueprint-syncs` rows and their `cursor`, GraphQL `blueprintSyncs`, MCP `list_blueprint_syncs`) and in `sync.id` on the Render-shaped create and plan results (REST, GraphQL and MCP) and MCP `update_blueprint`. It also projects the planned sync GraphQL `blueprintPlannedSync` returns, the approved sync's `id`, and the `syncId` detail and message of an approval refusal. `id.BlueprintSyncStorageID` normalizes the one sync-id input clients send, the history `cursor` on all three transports, before the store pages past it. Approval names the Blueprint, never a sync, so no other input carries a sync id.

The mapping is the same bijection as the other aliases: exact `bsr-`/`exe-` plus 20 base32-hex characters; names, malformed ids and other kinds are unchanged. Unlike `exs-`, `exe-` is a registered kind: Render spells its sandbox execution ids `exe-` too, and so does `id.SandboxExecution`. The two cannot be confused, because only sync-id inputs are respelled, and a sandbox execution's xid names no sync. The dashboard reads and keys Sync History by the id the API returns and builds no sync links, so it needs no link upgrade.

## Why this shape

- **Render parity.** bex-api is Render-compatible ([ADR006-bex-api.md](ADR006-bex-api.md)); a Render-targeting client expects `srv-…`, `tea-…`. Matching the prefixes is free compatibility.
- **DNS-/k8s-name safe → hyphen, not underscore.** bex ids flow into URLs, hostnames, and Kubernetes object names. A hyphen is legal in a DNS-1123 label; an **underscore is not** (RFC 952/1123 forbid `_` in hostnames, and k8s object names are DNS-1123). This is the decisive reason bex does **not** use Stripe's `tea_…` form — however nice underscores are for double-click-to-select, an underscore id cannot be a hostname or a k8s name. The guard test asserts every minted id is a valid DNS-1123 label, so this can't regress.
- **Typed + greppable.** The prefix says what an id refers to at a glance and in logs (`grep srv-`), and lets an adapter route or reject by kind (`id.KindOf`).
- **xid, not UUID.** [xid](https://github.com/rs/xid) is k-sortable (embeds a timestamp, so ids sort by creation time — friendly to Postgres b-tree locality), non-guessable, URL-safe (lowercase base32-hex, no padding), and 20 chars (vs UUID's 36 with hyphens). A random UUID is none of typed, sortable, or Render-shaped.

## Minted vs derived ids

Most ids are **minted**: `id.New(kind)` draws a fresh xid, and the id is stored alongside the row it names. A few resources have no row to store an id in — they are **projections**, computed at read time from rows the store already holds. The service-events feed is the first ([ADR006-bex-api.md](ADR006-bex-api.md) § Service events): an event is a view over a `deploys` or `audit_events` row, never a table of its own.

For those, `id.Derive(kind, parts…)` mints the id as a **deterministic function of the source row or mechanism identity** — same parts in, same id out, forever — instead of a fresh xid:

```go
id.Derive(id.Event, "dep-c185th5c2rvvnhbfiltg:started") // → evt-… , identical on every read
id.Derive(id.CronRun, "nightly-run-a1b2c3d4")             // → crr-… , identical on every read
```

Determinism is the requirement, not a nicety: a client pages with an event/run cursor, re-fetches it, and dedupes on its id. `id.New` would hand out a different id for the same projection on every request, which is exactly wrong. Cron runs use the backing Job name as the derivation input so the ID survives Job deletion without exposing that mechanism name. The output is 100 bits of SHA-256 in base32-hex, so a derived id is **shape-identical to a minted one** (`WellFormed`/`KindOf` accept it and it is a valid DNS-1123 label) — the distinction is where the entropy comes from, not what the id looks like. `Derive` lives in the same closed registry as `New` and panics the same way on an unregistered kind, so this is a second mint path, not a bypass of the one place ids are made.

## id ≠ name

An **id** and a **name** are different things and must not be conflated:

- **ids** (`tea-…`/`srv-…`/`dpg-…`/`red-…`) are stable, opaque **keys** — the primary key in Postgres and the identifier in API URLs. A rename never changes an id, so references never break ([ADR009-postgresql-management.md](ADR009-postgresql-management.md) §4).
- **names** (a workspace's slug, an app's name) are **user-chosen DNS labels** (`[a-z0-9-]`, ≤30 chars). An app's name becomes part of its CR name (`<workspace id>-<app>`); a workspace slug is a unique, typable key (CLI `BEX_WORKSPACE`, `X-Bex-Workspace`, `?name=`) and is not part of any object name — CR names, namespaces and labels use the workspace **id**.

Render's own workspace names are freeform: bex carries that as the workspace's **display name** (`tenants.display_name`, w3-routine/m246), which Render-shaped surfaces show, while the slug keeps the DNS-label rule (enforced in `internal/workspaces`, `internal/store/api.go`).

## Enforcement (why this won't drift)

Prose rules rot; these don't — the enforcement is layered, compiler first:

1. **The registry is closed at COMPILE TIME.** `id.Kind`'s fields are unexported, so no code outside `internal/id` can fabricate a kind — `id.Kind{prefix: "zz"}` is a compile error ("cannot refer to unexported field"). The only kinds that exist are the package's registered vars (`id.Workspace`, …); a new one is added there and nowhere else. `id.New` additionally panics fail-fast on the one thing a caller _can_ pass — the zero `Kind{}` — rather than minting a malformed id.
2. **One mint path.** `id.New(kind)` is the only way to make an id — nothing concatenates a prefix by hand. The store delegates to it.
3. **Lint forbids the bypass** (`lego/backend/.golangci.yml`, depguard). Only `internal/id` may import `github.com/rs/xid` — the sole source of the random suffix. Import xid anywhere else (i.e. hand-roll an id like `"tea-" + xid.New()...`) and `make lint-backend` fails. This is the layer the compiler and the guard test can't reach: a hand-rolled id at some other call site. Run via `make lint` (both modules) or `make lint-backend` (backend only).
4. **A guard test** (`internal/id/id_test.go`, in the spirit of `TestAuthzGuardsEveryVerb`) machine-checks, for every registered kind: the format, prefix uniqueness, **DNS-1123 label safety**, and that the **underscore form is rejected**. This catches what neither the compiler nor lint can — editing the separator literal in `New` from `-` to `_`: flip it and the suite goes red.
5. **Boundary validation.** `id.WellFormed` / `id.KindOf` let adapters reject a malformed id as a 400 and parse a kind back out, instead of string-slicing prefixes ad hoc. This is the only layer that sees runtime id _values_ (from a client, the DB, another service) — lint and the compiler see code, not data.

## Known deviations (deliberate, documented)

- ~~Legacy Postgres and Key Value ids are grandfathered~~ — **closed by w1/m56 t009 (2026-07-28)**: production and maintained dev reported zero non-`dpg-`/`red-` ids and zero missing display names. Their CRDs now require `spec.name`, readers no longer substitute `metadata.name`, and the one-time backfill scripts are gone. A restored pre-normalization snapshot must be upgraded through the preceding release before the current CRD/code is applied.
- **API keys carry Hydra's `client_id`, not a bex id.** OAuth2 clients are minted by Ory Hydra ([ADR012-auth.md](ADR012-auth.md)); their id format is Hydra's, outside this convention by design.
- ~~GraphQL `Service.id` returns the App name~~ — **closed by w1/m46 (2026-07-16)**: GraphQL now emits the minted `srv-…` id like REST/MCP (`internal/apps/graphql.go`), and dashboard URLs follow (`/services/srv-…`). No verb-layer change was needed — `core.Base.AuthorizeApp`/`GetApp` already resolve `LabelAppID` first with a `LabelServiceName` fallback, so name-shaped args and pre-flip URLs keep resolving. Legacy hand-applied CRs without `LabelAppID` keep their name as id (`publicID` fallback).
- ~~**Blueprint ids are `blp-…`, where Render's are `exs-…`**~~ — **closed for the public surface by w2/m269 (2026-11-05)**: clients see `exs-…`; `blp-…` is the durable storage key. Blueprint syncs followed in w2/m288 (2026-11-08): clients see `exe-…` over the durable `bsr-…`. Minted with bex's own mnemonic in `w2/m15`, before the Render OpenAPI compatibility gate existed, so this was never a considered divergence — it was an unrecorded gap, and it had a live cost. `internal/api/render_openapi.go` validates every `/v1/*` request against the embedded copy of Render's spec, which pins `blueprintId` to `^exs-[0-9a-z]{20}$`; no bex id has ever matched that and none can, so from the day the gate shipped until **w6/m96 (2026-08-26)** every REST call to `GET`/`PATCH`/`DELETE /v1/blueprints/{id}` and `GET /v1/blueprints/{id}/syncs` was rejected `400 invalid path parameter "blueprintId"` before authz or lookup ran. At the time the prefix was kept: ids are durable and the stored ones are `blp-`. **Amended 2026-11-05 (w2/m269):** under the Render-parity rule every surface now answers with the `exs-` public alias and accepts both spellings, while storage stays `blp-` (see "Blueprint public aliases" above). `renderPathParameterPatternCompatibility` widens that one parameter to `^(?:blp|exs)-[0-9a-z]{20}$`, alongside the file's three existing compatibility maps; a Render-shaped `exs-` id therefore still passes the gate and gets an honest 404 rather than a syntax error about Render's own spelling. `TestEveryConstrainedIDPathParameterAcceptsItsBexID` now checks every pattern-constrained id path parameter on a bex-served route against the prefix that addresses it, so this class of mismatch fails CI instead of shipping silently — the other four in the intersected surface (`dsk-`, `whk-`, `evt-`, `job-`) all match Render's patterns today and are locked in by that test. **Auto-sync intents are `asi-…` (w8-routine/m38)** — bex-native durable acceptance rows; Render exposes no public intent id.

  ~~The sync id (`bsr-` vs Render's `exe-`) is unverified rather than confirmed safe~~ — **closed by w2/m288 (2026-11-08)**: every surface answers `exe-` and the history cursor accepts both spellings (see "Blueprint sync public aliases" above). Still no path parameter in the embedded spec names a sync id. If a spec refresh adds one on a route bex serves, `TestEveryConstrainedIDPathParameterAcceptsItsBexID` fails until it is classified, and `bexIDSpellings` already checks both sync spellings against it.

- ~~REST and GraphQL `Domain.id` return the hostname~~ — **closed by w4/389 (2026-10-31)**: the hostname id was never signed off in ADR018, so for Render parity REST, GraphQL and MCP now return the claim's minted `cdm-…` id (`DomainView.ID`). Get, verify and delete take Render's `{customDomainIdOrName}`: a `cdm-` id resolves to its claim on that service, anything else is a hostname (`internal/apps/domains.go::domainHost`). A legacy storeless domain with no claim row keeps its hostname as id.

## Alternatives considered

- **Underscore (`tea_…`, Stripe/GitHub style).** Rejected: illegal in hostnames and k8s names, and off-parity with Render. Its one real win (double-click-to-select) doesn't outweigh losing DNS-safety.
- **Bare UUIDs.** Rejected: untyped, not k-sortable, longer, not Render-shaped.
- **Sequential integer ids.** Rejected: guessable/enumerable (an information leak in URLs) and leaks row counts.

## Resource names from free-form names (w4/385)

A Render create or Blueprint takes a free-form service `name`; bex derives the resource name (the slug in the host and the workspace-unique key) with `blueprintResourceSlug` (`lego/backend/internal/apps/blueprint_names.go`), mirrored by the dashboard's `resource-slug.ts`. The mapping lowercases, folds accented Latin letters onto their base letters (NFKD, combining marks dropped, so `Ünï` is `uni`), turns every other run into one hyphen, and keeps the start plus a short sha256 of the name when the result passes 30 characters. A name with nothing left in `a–z`/`0–9` (Chinese, Japanese, Cyrillic, Arabic, emoji) takes `resource-<6 hex of sha256(name)>`: stable per name and distinct between names. Before this, every such name took the one fixed name `resource`, so a workspace could hold one, and accents were dropped. A conflict names the typed name as well as the resource name it maps to. Services created under the old mapping keep their name; the Blueprint plan finds them through their display name (`workspaceSnapshot.services` aliases the legacy name), so a re-sync updates them instead of creating a second service.
