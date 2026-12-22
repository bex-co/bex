# 255 — `apps.Service.{UpdateBlueprint,SyncBlueprint,CreateBlueprint}` omit `canReadManifest(ctx)`, leaking stored Blueprint manifests (and literal `envVars`) across MCP, REST, and GraphQL

Why: `apps.Service.GetBlueprintByID` (`lego/backend/internal/apps/blueprint.go:1680-1683`) and `apps.Service.ListBlueprints` (`:1709-1715`) enforce the codex round-7 #11 / `w9-routine/m496` sensitivity boundary via `canReadManifest(ctx)` (`:1719-1734`): a Blueprint's stored `manifest` carries private repository content and literal `envVars` values, so callers lacking either `core.KeyServicesEnv` (`services_env: read`) or an uncached `core.RelCanViewSensitive` (`bex.sensitive`) receive `manifest: ""` while metadata stays readable (`TestBlueprintManifestGatedOnSensitiveRead`). Yet all three Blueprint write verbs in the same file — `UpdateBlueprint` (`:2235`), `runSync` / `SyncBlueprint` (`:2095`), and `CreateBlueprint` (`:1568`) — return `toBlueprintView(...)` directly without calling `canReadManifest(ctx)`. As a result: (1) a scoped `blueprints: read_write`-only API key (zero `services_env` grant) that receives `manifest: ""` on `MCP get_blueprint`, `REST GET /v1/blueprints/{id}`, and `GQL Query.blueprint` immediately receives the full unredacted `manifest` via `REST PATCH /v1/blueprints/{id}` and `GQL Mutation.updateBlueprint`; (2) a scoped API key with write-only `services_env: write` (zero `services_env: read`) receives the full unredacted `blueprint.manifest` via `MCP sync_blueprint`, `REST POST /v1/blueprints/{id}/sync`, and `GQL Mutation.syncBlueprint` (plus `CreateBlueprint` on `REST POST /v1/blueprints` and `GQL Mutation.createBlueprint`); and (3) a delegated third-party OAuth token carrying `bex.write` without `bex.sensitive` (or a recently demoted member inside OpenFGA's `PositiveTTL` cache window) bypasses `AuthorizeFresh(ctx, core.RelCanViewSensitive)` through those same `OpClassWrite` mutations.

### Blueprint write verbs (`UpdateBlueprint`, `SyncBlueprint`, `CreateBlueprint`) bypass `canReadManifest(ctx)` and return unredacted `manifest` YAML across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `1fa5985cc2` (`a55c5c8850e2`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint.go` vs `origin/main` `671c327837`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`get_blueprint`, `update_blueprint`, `sync_blueprint`), REST (`GET`/`PATCH /v1/blueprints/{id}`, `POST /v1/blueprints/{id}/sync`), and GraphQL (`Query.blueprint`, `Mutation.updateBlueprint`, `Mutation.syncBlueprint`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable Blueprint `exs-dc5se3a15rps73a1fe50` (created from public `https://github.com/render-examples/express-hello-world` with `existingResources: "create_new"`, `autoSync: false`, approved once to populate its stored `manifest` containing `NODE_ENV: production` and creating free child service `srv-dc5semi15rps73a1fe8g`; both disconnected/deleted after run and confirmed `404`), run-minted scoped API keys holding (a) `{"grants":[{"permission":"blueprints","level":"read_write"}]}` (zero `services_env` grant) and (b) `blueprints`/`services`/`postgres`/`key_value`/`env_groups`/`projects: read_write` + write-only `services_env: write` + `env_group_values: write` (zero `services_env: read` grant), plus an `All` control key (all revoked after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 0. Mint scoped keys with ZERO services_env: read grant:
  python3 scripts/qa-mcp.py mint-key --jar <jar> --owner-id "$WS" \
    --name qa-bprw --permissions '{"grants":[{"permission":"blueprints","level":"read_write"}]}' \
    --out <key-bprw.json>
  python3 scripts/qa-mcp.py mint-key --jar <jar> --owner-id "$WS" \
    --name qa-bpsync \
    --permissions '{"grants":[{"permission":"blueprints","level":"read_write"},{"permission":"services","level":"read_write"},{"permission":"services_env","level":"write"},{"permission":"postgres","level":"read_write"},{"permission":"key_value","level":"read_write"},{"permission":"env_groups","level":"read_write"},{"permission":"env_group_values","level":"write"},{"permission":"projects","level":"read_write"}]}' \
    --out <key-bpsync.json>

  # 1. With a disposable approved Blueprint <BP> whose stored manifest contains literal envVars:
  #    Working read controls — all three surfaces redact manifest to "":
  python3 scripts/qa-mcp.py --key-file <key-bprw.json> call get_blueprint \
    "{\"workspaceId\":\"${WS}\",\"blueprintId\":\"${BP}\"}"
  python3 scripts/qa-mcp.py --key-file <key-bprw.json> rest GET "/v1/blueprints/${BP}"
  python3 scripts/qa-mcp.py --key-file <key-bprw.json> graphql \
    "query { blueprint(id: \"${BP}\") { id name manifest } }"
  python3 scripts/qa-mcp.py --key-file <key-bpsync.json> call get_blueprint \
    "{\"workspaceId\":\"${WS}\",\"blueprintId\":\"${BP}\"}"

  # 2. UpdateBlueprint bypasses (blueprints: read_write-only key, ZERO services_env grant):
  python3 scripts/qa-mcp.py --key-file <key-bprw.json> rest PATCH "/v1/blueprints/${BP}" \
    '{"name":"qa-bp-r1"}'
  python3 scripts/qa-mcp.py --key-file <key-bprw.json> graphql \
    "mutation { updateBlueprint(id: \"${BP}\", name: \"qa-bp-r2\") { id name manifest } }"

  # 3. SyncBlueprint bypasses (write-only services_env: write key, ZERO services_env: read grant):
  python3 scripts/qa-mcp.py --key-file <key-bpsync.json> call sync_blueprint \
    "{\"workspaceId\":\"${WS}\",\"id\":\"${BP}\"}"
  python3 scripts/qa-mcp.py --key-file <key-bpsync.json> rest POST "/v1/blueprints/${BP}/sync" '{}'
  python3 scripts/qa-mcp.py --key-file <key-bpsync.json> graphql \
    "mutation { syncBlueprint(id: \"${BP}\") { blueprint { id name manifest } } }"
  ```
- **Expected / actual:**
  - **Expected:** Matching `GetBlueprintByID` (`blueprint.go:1680-1683`), `ListBlueprints` (`:1711-1715`), and `canReadManifest(ctx)` (`:1719-1734`), every `BlueprintView` returned by `UpdateBlueprint`, `SyncBlueprint` (`runSync`), and `CreateBlueprint` must blank `v.Manifest = ""` whenever `!s.canReadManifest(ctx)` (missing `core.KeyServicesEnv`, missing `bex.sensitive`, or lacking fresh `core.RelCanViewSensitive`).
  - **Actual:**
    - Read controls worked as expected: `MCP get_blueprint`, `REST GET /v1/blueprints/{id}`, and `GQL Query.blueprint` all returned `"manifest": ""` for both `key-bprw` and `key-bpsync` (while the `All` key received the full stored YAML).
    - On the exact same `blueprints: read_write`-only key (`key-bprw`, zero `services_env` grant), both `REST PATCH /v1/blueprints/{id}` and `GQL Mutation.updateBlueprint` returned the complete stored `manifest` YAML verbatim (`"services:\n  - type: web\n...      - key: NODE_ENV\n        value: production\n"`). (`MCP update_blueprint` avoided the leak only because `toRenderBlueprint` in `blueprint_onboarding.go:938-941` omits `manifest`.)
    - On the write-only `services_env: write` key (`key-bpsync`, zero `services_env: read` grant), `MCP sync_blueprint`, `REST POST /v1/blueprints/{id}/sync`, and `GQL Mutation.syncBlueprint` all returned the complete stored `blueprint.manifest` YAML verbatim.
- **Wire evidence:**
  - Positive control (`All` key) `POST /mcp` `get_blueprint` (`rndr-id: 9b286fae-2ad0-7454`) → `200`, `"manifest": "services:\n  - type: web\n    name: express-hello-world\n    runtime: node\n    plan: free\n    buildCommand: yarn install --frozen-lockfile\n    startCommand: node app.js\n    envVars:\n      - key: NODE_ENV\n        value: production\n"`.
  - Read control 1 (`key-bprw`) `POST /mcp` `get_blueprint` (`rndr-id: 7339bf80-a91a-03a5`) → `200`, `"manifest": ""`.
  - Read control 2 (`key-bprw`) `GET /v1/blueprints/exs-dc5se3a15rps73a1fe50` (`rndr-id: f54bf0f0-f537-2ecb`) → `200`, `"manifest": ""`.
  - Read control 3 (`key-bprw`) `POST /graphql` `Query.blueprint` (`rndr-id: 25e0cb27-7b39-a667`) → `200`, `"manifest": ""`.
  - Read control 4 (`key-bpsync`) `POST /mcp` `get_blueprint` (`rndr-id: d084ce8b-f5ab-ab31`) → `200`, `"manifest": ""`.
  - Bypass 1 (`key-bprw`) `PATCH /v1/blueprints/exs-dc5se3a15rps73a1fe50` (`rndr-id: 341170fe-bbfa-840e`) → `200`, returned full `"manifest"` including `NODE_ENV: production`.
  - Bypass 2 (`key-bprw`) `POST /graphql` `Mutation.updateBlueprint` (`rndr-id: 44182f31-d2ea-de3d`) → `200`, returned full `"manifest"` including `NODE_ENV: production`.
  - Control (`key-bprw`) `POST /mcp` `update_blueprint` (`rndr-id: 3ec24048-36ec-6e28`) → `200`, `toRenderBlueprint` omits `manifest`.
  - Bypass 3 (`key-bpsync`) `POST /mcp` `sync_blueprint` (`rndr-id: c6b7595e-9374-4c22`) → `200`, returned full `"blueprint.manifest"` including `NODE_ENV: production`.
  - Bypass 4 (`key-bpsync`) `POST /v1/blueprints/exs-dc5se3a15rps73a1fe50/sync` (`rndr-id: 924ff9e0-64f2-8342`) → `200`, returned full `"blueprint.manifest"` including `NODE_ENV: production`.
  - Bypass 5 (`key-bpsync`) `POST /graphql` `Mutation.syncBlueprint` (`rndr-id: 7087d884-aca1-47d4`) → `200`, returned full `"blueprint.manifest"` including `NODE_ENV: production`.
  - Cleanup confirmation (`All` key): `GET /v1/blueprints/exs-dc5se3a15rps73a1fe50` (`rndr-id: 98026280-f2ba-c11b`) → `404 blueprint not found`; `GET /v1/services/srv-dc5semi15rps73a1fe8g` (`rndr-id: 25bf3e11-a250-1c46`) → `404 not found`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `lego/backend/internal/apps/blueprint.go:1719-1734` (`canReadManifest`) checks both `s.KeyGrantAllows(ctx, core.KeyServicesEnv)` and `s.AuthorizeFresh(ctx, core.RelCanViewSensitive) == nil`, and `GetBlueprintByID` (`:1680-1683`) and `ListBlueprints` (`:1711-1715`) blank `v.Manifest = ""` when it returns `false`.
  - `toBlueprintView(b)` (`blueprint.go:2770-2797`) always copies `Manifest: b.Manifest`, and the three write verbs return `toBlueprintView(...)` without checking `canReadManifest(ctx)`:
    - `UpdateBlueprint` (`blueprint.go:2235`, backing `REST PATCH /v1/blueprints/{id}` at `rest.go:1770` and `GQL Mutation.updateBlueprint` at `graphql.go:2262`);
    - `runSync` / `SyncBlueprint` (`blueprint.go:2095`, backing `MCP sync_blueprint` at `mcp.go:1227`, `REST POST /v1/blueprints/{id}/sync` at `rest.go:1890`, and `GQL Mutation.syncBlueprint` at `graphql.go:2232`);
    - `CreateBlueprint` (`blueprint.go:1568`, backing legacy `REST POST /v1/blueprints` at `rest.go:1705` and `GQL Mutation.createBlueprint` at `graphql.go:2199`).
  - All three verbs are `OpClassWrite` in `scope_matrix_ops.go` (`:51,249,263,734,747,1016,1060,1066`) and authorize `core.RelCanCreate` (`ScopeWrite`) rather than `core.RelCanViewSensitive` (`ScopeSensitive`), and none requires `core.KeyServicesEnv` (`key_permission_ops.go:93,286,299,770,1042,1086,1092`), so the omitted `canReadManifest(ctx)` redaction exposes the stored/fetched YAML to scoped API keys without `services_env: read`, to delegated `bex.write`-without-`bex.sensitive` OAuth tokens, and to recently demoted members inside OpenFGA's `PositiveTTL` cache window.
- **Fix:**
  - Add a small helper on `apps.Service` (e.g., `blueprintView(ctx context.Context, b store.Blueprint) BlueprintView`) that constructs `toBlueprintView(b)` and clears `v.Manifest = ""` whenever `!s.canReadManifest(ctx)` (keeping the batch `canReadManifest` check in `ListBlueprints` so list pages pay one check).
  - Route `GetBlueprintByID` (`blueprint.go:1680`), `CreateBlueprint` (`:1568`), `runSync` / `SyncBlueprint` (`:2095`), and `UpdateBlueprint` (`:2235`) through `s.blueprintView(ctx, b)` (and check `blueprint_onboarding.go:1035` if any future consumer reads `current.Manifest`; it currently projects through `toRenderBlueprint`, which omits `manifest`).
  - Note: in `CreateBlueprint` and `SyncBlueprint`, a caller supplying an inline `Manifest`/`BexYAML` vs fetching a remote private-repo file both end with `b.Manifest` persisted on the row; redacting uniformly via `s.blueprintView(ctx, b)` guarantees that a write-only caller (`services_env: write` or `bex.write` without `bex.sensitive`) can never use a repo-backed create/sync or metadata update to read back a private repository's `render.yaml` or previously stored literal env vars.
- **Blast radius:** `lego/backend/internal/apps/blueprint.go` and unit tests in `lego/backend/internal/apps/blueprint_test.go`. Authorized callers holding `KeyServicesEnv` (or an `All` key / human session) and fresh `RelCanViewSensitive` continue receiving `manifest` unchanged across MCP, REST, and GraphQL.
- **Regression checks:**
  - Extend `TestBlueprintManifestGatedOnSensitiveRead` in `lego/backend/internal/apps/blueprint_test.go:2048-2077` (plus REST/GraphQL/MCP handler tests) to assert:
    1. A scoped API key holding only `blueprints: read_write` (no `services_env: read`) receives `manifest == ""` from `UpdateBlueprint` (`REST PATCH /v1/blueprints/{id}`, `GQL Mutation.updateBlueprint`) as well as `GetBlueprintByID`/`ListBlueprints`.
    2. A scoped API key holding write-only `services_env: write` (no `services_env: read`) receives `manifest == ""` from `SyncBlueprint` (`MCP sync_blueprint`, `REST POST /v1/blueprints/{id}/sync`, `GQL Mutation.syncBlueprint`) and `CreateBlueprint` (`REST POST /v1/blueprints`, `GQL Mutation.createBlueprint`).
    3. A delegated OAuth caller holding `bex.write` without `bex.sensitive` (or a caller denied fresh `RelCanViewSensitive`) receives `manifest == ""` from `UpdateBlueprint`, `SyncBlueprint`, and `CreateBlueprint`.
    4. A caller holding both `services_env: read` (or an `All` key / human session) and fresh `RelCanViewSensitive` still receives the stored `manifest` on all three write verbs.
  - `cd lego/backend && go test ./internal/apps/... ./internal/api/...` passes.
  - Post-deploy live check: replay Bypasses 1–5 above with `blueprints: read_write` and `services_env: write` keys and confirm every response returns `"manifest": ""`.
- **Unverified:** `CreateBlueprint` (`REST POST /v1/blueprints` legacy body and `GQL Mutation.createBlueprint`) and delegated `bex.write`-without-`bex.sensitive` OAuth tokens were verified by code inspection (`blueprint.go:1568`, `scope_matrix_ops.go:51,249,263,734,1016,1060,1066`), sharing the exact unredacted `toBlueprintView(b)` return path proven live on `REST PATCH /v1/blueprints/{id}`, `GQL Mutation.updateBlueprint`, `MCP sync_blueprint`, `REST POST /v1/blueprints/{id}/sync`, and `GQL Mutation.syncBlueprint`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `canReadManifest`, `toBlueprintView`, `UpdateBlueprint`, `SyncBlueprint`, and `CreateBlueprint` — `w34-routine/049` covers `MCP update_blueprint` no-op trimming, `w34-routine/052` / `w34-routine/065` / `w34-routine/066` cover Blueprint key-permission mappings, `w34-routine/087` covers repo URL userinfo redaction, `w34-routine/120` / `w34-routine/187` cover Blueprint deferred audit and pre-authz validation, `w31/209` / `w34-routine/215` / `w34-routine/219` / `w31/220` cover `GenerateBlueprint`/validator/deploy protected-env checks, and `w34-routine/254` covers `envgroups` write-response redaction (`revealedOne`); zero open or closed items cover `apps.Service.{UpdateBlueprint,SyncBlueprint,CreateBlueprint}` omitting `canReadManifest(ctx)`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/apps/blueprint.go` between deployed pin `a55c5c8850e2` and `origin/main` `671c327837`).
- **Estimate:** ~20m
