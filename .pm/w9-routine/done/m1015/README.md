# w9-routine · m1015 — A sandbox an API key creates is its creator's, and a sandbox's `owner` and an execution's `userId` name that person by `usr-` id, as Render's execution `userId` does

**Worker:** worker9 **Goal:** a person reaches every sandbox they created, through their session or any key of theirs, and every sandbox and execution read names them by the `usr-` id the members list and `GET /v1/users` give, on REST, GraphQL and MCP. **Status:** done (2026-12-12: observed live in `bex-canary` on pin `a4603109f310`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record the acting person: a key's sandbox and its executions name the key's creator — **DONE** | 60m | — |
| [t002](done/t002.md) | Reads name the person: `owner` and `userId` are `usr-` on REST, GraphQL and MCP, rows from before t001 included — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Ownership checks compare the person, so a Developer reaches what their own key created — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Live check on production (dev-9 has no StorageClass) — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

- On a live bex-api (production `bex-canary`, since dev-9 has no StorageClass), a Developer (not an Admin) creates a sandbox with their own API key, then lists it, runs a command in it and suspends it from a dashboard session; a sandbox the same Developer created from the dashboard is reachable through their key. Another Developer's sandbox is still refused, as today.
- REST `GET /v1/sandboxes` and `GET /v1/sandboxes/{id}`, GraphQL `sandboxes`/`sandbox` and MCP `list_sandboxes` read `owner` as that person's `usr-` id. Execution reads on REST, GraphQL and MCP give `userId` the same `usr-` id for a run made through the key and through the session. No response carries a 36-character UUID.
- A sandbox or execution recorded before this milestone by a live key reads its creator's `usr-` id; one whose key has no recorded creator, or is revoked, names no person (empty), never the client UUID.
- `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 1, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9-routine` 2026-12-10. Absorbs [w34-routine/141](../../../w34-routine/done/141.md), which carries a 2026-12-10 scope note.
- **Verified in code:** `ownerID(ctx)` (`lego/backend/internal/sandbox/service.go:550`) stores the caller's subject, an API key's Hydra client UUID for a key, as the `bex.co/owner` metadata, and `sandboxFromOpenSandbox` copies it into `Sandbox.Owner` (`service.go:881`). `ownerCheck` (`service.go:749`) compares that string with the caller's, so a non-Admin reaches a sandbox only through the credential that made it. The execution recorders (`connect.go:177`, `exec.go:365`, `file_connect.go:193`) record the caller's subject, and `executionViews` (`executions.go:422-434`) maps only subjects that have a user id, so a key-made execution reads the client UUID as `userId`.
- **Render:** the pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) requires an execution's `userId`, "The ID of the user the execution token was created for", example `usr-cph1rs3idesc73a2b2mg`. A Render API key belongs to a person.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR020](../../../docs/ADR020-identifiers.md) § User public aliases (one `usr-` id per person); [ADR104](../../../docs/ADR104-sandbox-render-parity.md).
- **Expected outcome:** Render SDK and CLI reads of executions carry a `usr-` user id, and a developer is never locked out of a sandbox they made with their own key.
- **Why now:** the only item of the brainstorm with a functional bug (the lockout); Render's contract requires the field; w34-routine/141 has waited since 2026-11-27 in a 251-note queue.
- **Render parity task:** included: the milestone changes REST, GraphQL and MCP sandbox and execution reads.
- **Collisions:** [w9-routine/151](../151.md) and [w22/m957](../../w22/done/m957/README.md) (both blocked) change the sandbox ports edge and execd, not these files. w6/253 (`6c5f840845`) changed `credentials_validate.go`, which this milestone does not touch.

## Outcome

Live check, 2026-12-12 (`/loopx w9-routine`, `/pm unblock w9-routine/m1015`: the gate cleared, production pin `a4603109f310` carries `9a1d12392d`, `git merge-base --is-ancestor` exits 0). Production `bex-canary`, as the QA user. dev-9 could not run it (no default StorageClass). A throwaway Kratos identity with a verified email was created through the Kratos admin API, invited as Developer by the QA user, and accepted at its first sign-in (the route of [w9-routine/m449](../m449/README.md) § Production replay). It minted its own all-permissions API key. A second throwaway Developer was made the same way.

| Check | Result |
| --- | --- |
| Developer creates a sandbox with their own key (`POST /v1/sandboxes`) | 201, `owner` = the Developer's `usr-` id (the one the members list shows for them) |
| Same sandbox, read through the key and through the Developer's session: REST list and get, GraphQL `sandboxes` and `sandbox`, MCP `list_sandboxes` | all read `owner` = that `usr-` id; the key and the session both list it |
| Run a command in it through the key and through the session (`POST /exec`) | both stream the output and exit 0 |
| Execution reads: REST `GET /execs`, GraphQL `sandboxExecutions`, MCP `list_sandbox_executions` | `userId` = the same `usr-` id for the key-made run and the session-made run, on all three |
| Suspend it from the Developer's session (`POST /suspend`) | 202, then `suspended`, `owner` unchanged |
| A sandbox the Developer created from the session, then reached through their key | created with the same `usr-` owner; the key lists it and runs a command in it |
| Another Developer (second throwaway, session) reads, execs and lists | get and exec answer 404 `sandbox not found`, list is empty, as before this milestone |
| Any 36-character UUID in those responses | none |

Not observed live: a row recorded before this milestone by a live key, or by a revoked key (no such sandbox was left in `bex-canary`); `TestActingOwner` and `owners_test.go` cover both. One related leak this run saw and this milestone does not own: the key-creation response and key listings carry the creator as a raw identity id in `createdBy`, which [w34-routine/143](../../../w34-routine/done/143.md) and [w9-routine/m1017](../../blocked/m1017/README.md) cover.

Cleanup: both sandboxes terminated (read `terminated`), the key revoked (then 401), both throwaway accounts deleted through `DELETE /v1/users` (their Kratos identities answer 404, `bex-canary`'s members list is the QA user alone), the QA session logged out.
