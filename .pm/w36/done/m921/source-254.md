# 254 — `envgroups` returns `envVars` keys, `secretFiles` names, and `revision` to scoped API keys lacking `env_group_values: read` across MCP, GraphQL, and REST write responses (`revealedOne`)

Why: On REST reads, `envgroups.Service.retrieved` (`lego/backend/internal/envgroups/render.go:138-151`, `view_only_read_test.go:56-89`) explicitly honors Render's 2026-11-16 contract and `w9-routine/m496`: when a scoped API key lacks `core.KeyEnvGroupsValues` (`env_group_values: read`), `GET /v1/env-groups/{id}` returns `envGroupMeta(group)` (`rest.go:83-93`), omitting `envVars` keys, `secretFiles` names, and `revision` (matching `GET /v1/env-groups` at `rest.go:123-127` and sibling `w34-routine/249` for service env keys). Yet three sibling paths in `lego/backend/internal/envgroups/` fail to apply the same redaction: (1) REST write responses in `revealedOne` (`render.go:224-231`, reached via `committedRevealed` on `PATCH /v1/env-groups/{id}`, `POST /v1/env-groups`, `POST /v1/env-groups/{id}/clone`, `PATCH /v1/env-groups/{id}/environment`, `PUT /v1/env-groups/{id}/{env-vars,secret-files}/*`, and service/build-source link routes) return `group` (`renderEnvGroup`, which keeps `envVars` keys, `secretFiles` names, and `revision`) instead of `envGroupMeta(group)` when `!KeyGrantAllows(ctx, core.KeyEnvGroupsValues)`; (2) MCP `list_env_groups`, `get_env_group`, `rename_env_group`, `move_env_group`, `create_env_group`, and `clone_env_group` (`mcp.go:122-192`) perform zero `KeyGrantAllows(ctx, core.KeyEnvGroupsValues)` check; and (3) GraphQL `Query.envGroups`, `Query.envGroup`, and `Mutation.{createEnvGroup,renameEnvGroup,moveEnvGroup,cloneEnvGroup}` (`graphql.go:210-227,250-287`) perform zero `KeyGrantAllows(ctx, core.KeyEnvGroupsValues)` check — letting an `env_groups: read` or `env_groups: read_write` scoped key with zero `env_group_values` grant enumerate every environment-group variable key, secret-file name, and content revision token across all three surfaces.

### Scoped `env_groups: read` / `env_groups: read_write` API keys bypass `envgroups.values.view` (`KeyEnvGroupsValues`) to read `envVars` keys, `secretFiles` names, and `revision` across MCP, GraphQL, and REST write responses

- **Severity:** major
- **Versions:** deployed pin `1fa5985cc2` (`a55c5c8850e2`, active on production during run; zero diff in `lego/backend/internal/envgroups/` and `lego/backend/internal/api/key_permission_ops.go` vs `origin/main` `032e71bb41`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`list_env_groups`, `get_env_group`, `rename_env_group`, `get_env_group_var`), REST (`GET /v1/env-groups`, `GET /v1/env-groups/{id}`, `PATCH /v1/env-groups/{id}`), and GraphQL (`Query.envGroups`, `Query.envGroup`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), read-only probe against pre-existing baseline env group `evg-dbeqqeho11ns7394187g` (`qa-20261025-b5p1-grp`, containing env var `GRP_A`), plus disposable env group `evg-dc5rpom2v89s739cbr30` (`qa-20261129-c9e4b1-eg`, containing env var `QA_SECRET` and secret file `qa.txt`; deleted after run and confirmed `404`), run-minted scoped API keys holding only `{"grants":[{"permission":"env_groups","level":"read"}]}` and `{"grants":[{"permission":"env_groups","level":"read_write"}]}` plus an all-permissions control key (all revoked after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g
  EVG_RO=evg-dbeqqeho11ns7394187g

  # 0. Mint scoped keys with ZERO env_group_values grant:
  python3 scripts/qa-mcp.py mint-key --jar <jar> --owner-id "$WS" \
    --name qa-egro --permissions '{"grants":[{"permission":"env_groups","level":"read"}]}' \
    --out <key-egro.json>
  python3 scripts/qa-mcp.py mint-key --jar <jar> --owner-id "$WS" \
    --name qa-egrw --permissions '{"grants":[{"permission":"env_groups","level":"read_write"}]}' \
    --out <key-egrw.json>

  # 1. Working controls — REST GET omits envVars, secretFiles, and revision; MCP value read denies:
  python3 scripts/qa-mcp.py --key-file <key-egro.json> rest GET "/v1/env-groups/${EVG_RO}"
  python3 scripts/qa-mcp.py --key-file <key-egro.json> rest GET "/v1/env-groups?ownerId=${WS}"
  python3 scripts/qa-mcp.py --key-file <key-egro.json> call get_env_group_var \
    "{\"workspaceId\":\"${WS}\",\"id\":\"${EVG_RO}\",\"key\":\"GRP_A\"}"

  # 2. Read bypasses (env_groups: read-only key) — MCP and GraphQL expose envVars keys, secretFiles, revision:
  python3 scripts/qa-mcp.py --key-file <key-egro.json> call get_env_group \
    "{\"workspaceId\":\"${WS}\",\"id\":\"${EVG_RO}\"}"
  python3 scripts/qa-mcp.py --key-file <key-egro.json> call list_env_groups \
    "{\"workspaceId\":\"${WS}\"}"
  python3 scripts/qa-mcp.py --key-file <key-egro.json> graphql \
    "query { envGroup(id: \"${EVG_RO}\") { id name revision envVars { key value } secretFiles { name content } } }"
  python3 scripts/qa-mcp.py --key-file <key-egro.json> graphql \
    "query { envGroups(ownerId: \"${WS}\") { id name revision envVars { key value } secretFiles { name content } } }"

  # 3. Write-response bypass (env_groups: read_write-only key) on a disposable group <EVG_DISP>
  #    containing env var QA_SECRET and secret file qa.txt:
  python3 scripts/qa-mcp.py --key-file <key-egrw.json> rest GET "/v1/env-groups/${EVG_DISP}"
  python3 scripts/qa-mcp.py --key-file <key-egrw.json> rest PATCH "/v1/env-groups/${EVG_DISP}" \
    '{"name":"qa-renamed-1"}'
  python3 scripts/qa-mcp.py --key-file <key-egrw.json> call rename_env_group \
    "{\"workspaceId\":\"${WS}\",\"id\":\"${EVG_DISP}\",\"name\":\"qa-renamed-2\"}"
  ```
- **Expected / actual:**
  - **Expected:** Matching REST `GET /v1/env-groups/{id}` (`envgroups/render.go:138-151`, `view_only_read_test.go:56-89`) and `w34-routine/249`'s scoped-key boundary on service env-var/secret-file metadata, a scoped API key lacking `core.KeyEnvGroupsValues` (`env_group_values: read`) must NOT receive `envVars` keys, `secretFiles` names, or content `revision` on:
    1. REST write responses routed through `committedRevealed` / `revealedOne` (`render.go:224-241`), which should return `envGroupMeta(group)` (matching `retrieved()` at `:145-149`);
    2. MCP env-group reads and metadata writes (`list_env_groups`, `get_env_group`, `rename_env_group`, `move_env_group`, `create_env_group`, `clone_env_group`), which should omit `envVars`, `secretFiles`, and `revision` (or return `envGroupMeta`); and
    3. GraphQL `Query.envGroups` / `Query.envGroup` (and `Mutation.{createEnvGroup,renameEnvGroup,moveEnvGroup,cloneEnvGroup}`), which should omit/redact `envVars`, `secretFiles`, and `revision` for scoped keys lacking `core.KeyEnvGroupsValues`.
  - **Actual:**
    - Controls worked as expected: REST `GET /v1/env-groups/{id}` (both `env_groups: read` and `env_groups: read_write`) and `GET /v1/env-groups` omitted `envVars`, `secretFiles`, and `revision`; MCP `get_env_group_var` failed with `api_key_permission_denied` (`View environment group variable and secret file values`).
    - On the exact same `env_groups: read`-only key, MCP `get_env_group` and `list_env_groups` and GraphQL `Query.envGroup` and `Query.envGroups` all returned `envVars: [{"key":"GRP_A"}]`, `secretFiles: []`, and `revision: "egr1_AAAAAAAAAAM"`.
    - On the disposable group `evg-dc5rpom2v89s739cbr30`, the `env_groups: read_write`-only key got metadata-only (no `envVars`, `secretFiles`, `revision`) from `REST GET /v1/env-groups/{id}`, then immediately received `"envVars":[{"key":"QA_SECRET"}]`, `"secretFiles":[{"name":"qa.txt"}]`, and `"revision":"egr1_AAAAAAAAAAE"` from both `REST PATCH /v1/env-groups/{id}` and `MCP rename_env_group`.
- **Wire evidence:**
  - Control 1 `GET /v1/env-groups/evg-dbeqqeho11ns7394187g` (`env_groups: read`, `rndr-id: f285a2d8-47a8-9b45`) → `200`, `{"id":"evg-dbeqqeho11ns7394187g","name":"qa-20261025-b5p1-grp","ownerId":"tea-daif693dqjvc73e7as3g","createdAt":"2026-10-25T07:18:18.538633Z","updatedAt":"2026-10-31T21:34:35.198063Z","serviceLinks":[]}` (`envVars`, `secretFiles`, `revision` omitted).
  - Control 2 `GET /v1/env-groups?ownerId=tea-daif693dqjvc73e7as3g` (`env_groups: read`, `rndr-id: 0ba331a2-f9bc-89a8`) → `200`, `envVars`, `secretFiles`, `revision` omitted.
  - Control 3 `POST /mcp` `get_env_group_var` (`env_groups: read`, `rndr-id: 6ccda288-067d-d129`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View environment group variable and secret file values"`.
  - Control 4 `GET /v1/env-groups/evg-dc5rpom2v89s739cbr30` (`env_groups: read_write`, `rndr-id: 901b1ce8-02dc-8484`) → `200`, `{"id":"evg-dc5rpom2v89s739cbr30","name":"qa-20261129-c9e4b1-eg","ownerId":"tea-daif693dqjvc73e7as3g","createdAt":"2026-11-29T05:49:22.296449Z","updatedAt":"2026-11-29T05:49:22.296449Z","serviceLinks":[]}` (`envVars`, `secretFiles`, `revision` omitted).
  - Bypass 1 `POST /mcp` `get_env_group` (`env_groups: read`, `rndr-id: e953a95d-aede-7dfd`) → `200`, returned `"envVars":[{"key":"GRP_A"}]`, `"secretFiles":[]`, `"revision":"egr1_AAAAAAAAAAM"`.
  - Bypass 2 `POST /mcp` `list_env_groups` (`env_groups: read`, `rndr-id: 10879166-cb9a-f915`) → `200`, returned `"envVars":[{"key":"GRP_A"}]`, `"secretFiles":[]`, `"revision":"egr1_AAAAAAAAAAM"`.
  - Bypass 3 `POST /graphql` `Query.envGroup` (`env_groups: read`, `rndr-id: 3c80ac07-71e5-97e6`) → `200`, returned `"envVars":[{"key":"GRP_A","value":""}]`, `"secretFiles":[]`, `"revision":"egr1_AAAAAAAAAAM"`.
  - Bypass 4 `POST /graphql` `Query.envGroups` (`env_groups: read`, `rndr-id: ab607cb3-27c8-75d9`) → `200`, returned `"envVars":[{"key":"GRP_A","value":""}]`, `"secretFiles":[]`, `"revision":"egr1_AAAAAAAAAAM"`.
  - Bypass 5 `PATCH /v1/env-groups/evg-dc5rpom2v89s739cbr30` (`env_groups: read_write`, `rndr-id: 50625a49-fa3f-7b9b`) → `200`, returned `"envVars":[{"key":"QA_SECRET"}]`, `"secretFiles":[{"name":"qa.txt"}]`, `"revision":"egr1_AAAAAAAAAAE"`.
  - Bypass 6 `POST /mcp` `rename_env_group` (`env_groups: read_write`, `rndr-id: f3685acc-f57c-b278`) → `200`, returned `"envVars":[{"key":"QA_SECRET"}]`, `"secretFiles":[{"name":"qa.txt"}]`, `"revision":"egr1_AAAAAAAAAAE"`.
  - Cleanup confirmation `GET /v1/env-groups/evg-dc5rpom2v89s739cbr30` (all-permissions key, `rndr-id: c9ccb64c-7a4f-fdad`) → `404 not_found`.
- **Attribution:** server (`lego/backend/internal/envgroups`)
- **Root cause:**
  - `lego/backend/internal/envgroups/render.go:138-151` (`retrieved`) checks `s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues)` (`:145-149`) and returns `envGroupMeta(group)` (`rest.go:83-93`, omitting `envVars`, `secretFiles`, and `revision`) when denied, matching `TestAViewOnlyReadOmitsTheValuesAndRecordsNothing` (`view_only_read_test.go:67-82`, which explicitly asserts `API_KEY` and `cert.pem` are absent).
  - `lego/backend/internal/envgroups/render.go:224-231` (`revealedOne`, called by `committedRevealed` on REST write routes `rest.go:134,150,160,176,208,226,242,259`) checks `s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues)` at `:228`, but on `!granted` returns `group` (`renderEnvGroup`, which embeds `EnvGroupView` populated by `viewOf(g)` at `service.go:1957-1967` with `EnvVars`, `SecretFiles`, and `Revision`) instead of `envGroupMeta(group)` — and `TestAScopedKeyReadsGroupValuesOnlyWhenGranted` (`view_only_read_test.go:135-156`) checked only for plaintext values (`s3cret-value`, `PEM-BODY`), not key/file names or `revision`.
  - `lego/backend/internal/envgroups/service.go:270-322,386-392` (`ListEnvGroups`, `GetEnvGroup`), `mcp.go:122-192` (`list_env_groups`, `get_env_group`, `create_env_group`, `rename_env_group`, `move_env_group`, `clone_env_group`), and `graphql.go:210-227,250-287` (`Query.{envGroups,envGroup}`, `Mutation.{createEnvGroup,renameEnvGroup,moveEnvGroup,cloneEnvGroup}`) check only `core.RelCanView` / `core.RelCanCreate` and never check `s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues)`, returning full `viewOf(g)` including `EnvVars` keys, `SecretFiles` names, and `Revision`.
- **Fix:**
  - In `lego/backend/internal/envgroups/render.go:227-231` (`revealedOne`): when `committed` and `granted, err := s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues); err != nil || !granted`, return `envGroupMeta(group), nil` instead of `group, nil` (and similarly when `s.CanDecisionOn(..., RelCanViewSensitive)` is denied or `s.valuesWithheld(ctx, group)` is true, return `envGroupMeta(group), nil` so write responses obey the exact same Render contract as `retrieved()`, while keeping the store-lag error fallback on `:234-237` masked for authorized readers).
  - Add a shared view-redaction helper on `envgroups.Service` (e.g. `redactForKeyGrant(ctx, view)` / `redactViewsForKeyGrant(ctx, views)`) that checks `granted, err := s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues)` and, whenever `err != nil || !granted`, clears `EnvVars`, `SecretFiles`, and `Revision` (on MCP, either returning `envGroupMeta` or using `omitempty` / nil slices when redacted; on GraphQL, returning `nil`/empty `EnvVars`, `SecretFiles`, and empty `Revision`).
  - Apply that helper to `ListEnvGroupsFiltered` / `GetEnvGroup` (or at the MCP `list_env_groups`/`get_env_group`/`create_env_group`/`rename_env_group`/`move_env_group`/`clone_env_group` and GraphQL `envGroups`/`envGroup`/`createEnvGroup`/`renameEnvGroup`/`moveEnvGroup`/`cloneEnvGroup` boundaries — being careful not to break `ExportEnvGroup`, which already checks `RelCanViewSensitive`, or internal callers).
  - Note on human dashboard sessions: `KeyGrantAllows(ctx, core.KeyEnvGroupsValues)` returns `true` for human dashboard sessions, OAuth callers, `All`-permission keys, and keys granted `env_group_values: read`, so dashboard `EnvGroupEditors` (`dashboard/src/features/env-groups/components/env-group-editors.tsx:32-52`, which renders key names with `revealBlockedReason={adminOnly("view_env_vars")}` for human sessions) continues working unchanged while every scoped API key lacking `env_group_values: read` is consistently stripped across REST, MCP, and GraphQL.
- **Blast radius:** `lego/backend/internal/envgroups/{render,service,mcp,graphql}.go` and tests in `lego/backend/internal/envgroups/` (`view_only_read_test.go`, `write_response_test.go`, `envgroups_test.go`). Human dashboard sessions, `All`-permission keys, and scoped keys holding `env_group_values: read` are unaffected.
- **Regression checks:**
  - Extend `lego/backend/internal/envgroups/view_only_read_test.go` (`TestAScopedKeyReadsGroupValuesOnlyWhenGranted`) and MCP/GraphQL tests to assert:
    1. A scoped API key holding only `env_groups: read` receives zero `envVars` keys, `secretFiles` names, or `revision` from `REST GET /v1/env-groups/{id}`, `MCP list_env_groups`, `MCP get_env_group`, `GQL Query.envGroups`, and `GQL Query.envGroup`.
    2. A scoped API key holding only `env_groups: read_write` (no `env_group_values: read`) receives zero `envVars` keys, `secretFiles` names, or `revision` from `REST PATCH /v1/env-groups/{id}` (and `POST /v1/env-groups`, `PATCH .../environment`, `POST .../services/{serviceId}`), `MCP rename_env_group` / `move_env_group`, and `GQL Mutation.{renameEnvGroup,moveEnvGroup}`.
    3. Once `env_group_values: read` is added (or for an `All` key / human session), `envVars`, `secretFiles`, and `revision` are returned as before.
    4. A `KeyGrants` resolver error fails closed (omits `envVars`, `secretFiles`, and `revision`).
  - `cd lego/backend && go test ./internal/envgroups/... ./internal/api/...` passes.
  - Post-deploy live check: replay Bypasses 1–6 above with `env_groups: read` and `env_groups: read_write` keys and confirm none returns `envVars` keys, `secretFiles` names, or `revision`.
- **Unverified:** `MCP move_env_group`/`create_env_group`/`clone_env_group`, `GQL Mutation.{createEnvGroup,renameEnvGroup,moveEnvGroup,cloneEnvGroup}`, and the remaining `committedRevealed` REST write routes (`POST /v1/env-groups`, `POST .../clone`, `PATCH .../environment`, `POST .../services/{serviceId}`, `POST /v1/build-sources/{id}/env-groups/{gid}`) were verified by code inspection (`mcp.go:142-192`, `graphql.go:250-287`, `rest.go:134,160,176,208,226,242,259`) sharing the exact `committed`/`committedRevealed`/`EnvGroupView` paths proved live on `MCP list_env_groups`, `MCP get_env_group`, `MCP rename_env_group`, `GQL Query.envGroups`, `GQL Query.envGroup`, and `REST PATCH /v1/env-groups/{id}`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `KeyEnvGroupsValues`, `envGroupMeta`, `revealedOne`, `list_env_groups`, and `get_env_group` — `w34-routine/038` covers `envGroupActions` capability projections, `w34-routine/050` covers `patch_env_group_environment` mapped to `KeyProjectsMove`, `w34-routine/056` covers `create_env_group`/`clone_env_group` bypassing write/link/move grants, `w34-routine/078` covers `SaveModeRebuild` lacking `KeyDeploysRun`, `w31/209` covers `GenerateBlueprint`/`ExportEnvGroup` protected-env Admin checks, and `w34-routine/249` covers `secrets.Service.{EnvVarKeys,SecretFileNames}` for services only; zero open or closed items cover `envgroups` exposing `envVars` keys, `secretFiles` names, and `revision` to scoped keys lacking `KeyEnvGroupsValues` via MCP, GraphQL, and REST `revealedOne`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/envgroups/` between deployed pin `a55c5c8850e2` and `origin/main` `032e71bb41`).
- **Estimate:** ~25m
