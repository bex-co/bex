# 310 — `apps.Service.DeployStack` (`upsertBlueprint`) auto-registers a Blueprint without stamping ownership claims or `app.bex.co/blueprint` labels, leaving `get_blueprint` missing all deployed services, datastores, and build sources across MCP, REST, and GraphQL

Why: When a caller runs MCP `deploy` or REST `POST /v1/blueprints/deploy` with `repo` set (`req.Repo != "" && req.BlueprintID == ""`), `deployParsedStack` (`lego/backend/internal/apps/deploy.go:1188-1196`) calls `s.upsertBlueprint(ctx, req)` (`lego/backend/internal/apps/blueprint.go:2468-2518`), which returns nothing and leaves `req.BlueprintID == ""`. Line `:1194` then calls `s.stampBlueprintOwnership(ctx, req.BlueprintID, ...)` with an empty ID, which immediately returns `nil` (`blueprint_ownership.go:350-352`). As a result, the auto-registered Blueprint row records `status: paused`/`in_sync`, a `success` sync run, `lastSync`, and the full `manifest`, yet owns zero `blueprint_resource_claims`, zero `blueprint_env_group_claims`, and zero `app.bex.co/blueprint` CR labels. Reading that Blueprint on MCP `get_blueprint`, REST `GET /v1/blueprints/{id}`, or GraphQL `blueprint` omits every service, Postgres database, Key Value store, and build source it just deployed (`resolveBlueprintResourcesFromIR`, `blueprint.go:2688,2701,2710,2722` require ownership), while returning unclaimed `env_var_group`s (`:2714-2719` skip any claim check); every deployed resource omits `blueprintId`; and Blueprint ownership conflict protection (`BLUEPRINT_RESOURCE_CONFLICT`) is bypassed until a separate `sync_blueprint` runs.

### Repo-backed `deploy` auto-registers a Blueprint whose `resources` omits every deployed service, datastore, and build source (while returning unclaimed `env_var_group`s) and leaves `blueprintId` unset across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `1f9f8125e197` (`5c6ba01912`, active on production during run; zero diff in `lego/backend/internal/apps/{deploy,blueprint,blueprint_ownership}.go` vs `origin/main` `4c95e5e748`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-30, endpoints `POST /mcp` (`deploy`, `list_blueprints`, `get_blueprint`, `get_service`, `get_build_source`, `sync_blueprint`, `create_blueprint`, `approve_blueprint`), REST `GET /v1/blueprints/{id}` and `GET /v1/services/{id}`, and GraphQL `Query.blueprint`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free fixtures (`exs-dc6f5n0dmphc738qbpbg`, `srv-dc6f5dodmphc738qbp50`, `bds-dc6f5dgdmphc738qbp30`, `evg-dc6f5dgdmphc738qbp2g`, plus control `exs-dc6f5mqqemrc73bhg290` / `srv-dc6f790dmphc738qbq40` — all disconnected/deleted and confirmed `404` after run), run-minted all-permissions API key (revoked after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g
  YAML_DP='envVarGroups:
    - name: qa-20261129-r7m2-dpevg
      envVars:
        - key: K1
          value: v1
  buildSources:
    - name: qa-20261129-r7m2-dpbds
      image:
        url: docker.io/traefik/whoami:v1.10.3
  services:
    - name: qa-20261129-r7m2-dpweb
      type: web
      runtime: image
      plan: free
      image:
        url: docker.io/traefik/whoami:v1.10.3
  '

  # 1. Deploy with a repo URL (auto-registers Blueprint $BP):
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "{\"workspaceId\":\"${WS}\",\"repo\":\"https://github.com/bex-co/qa-20261129-r7m2-dummy\",\"branch\":\"main\",\"bexYaml\":$(jq -Rs . <<< "$YAML_DP")}"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_blueprints "{\"workspaceId\":\"${WS}\"}"
  # -> $BP = exs-dc6f5n0dmphc738qbpbg (status: "paused", lastSync set, full manifest saved)

  # 2. Bug: MCP, REST, and GraphQL all omit srv- and bds- from resources (showing only evg-):
  python3 scripts/qa-mcp.py --key-file <key.json> call get_blueprint \
    "{\"workspaceId\":\"${WS}\",\"blueprintId\":\"${BP}\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET "/v1/blueprints/${BP}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!,$o:String!){ blueprint(id:$id,ownerId:$o){ id name status resources { id name type } } }' \
    "{\"id\":\"${BP}\",\"o\":\"${WS}\"}"

  # 3. Bug: deployed service and build source omit blueprintId:
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET "/v1/services/srv-dc6f5dodmphc738qbp50"

  # 4. Control A (approve_blueprint on examples/static-site/render.yaml):
  #    get_blueprint lists srv-dc6f790dmphc738qbq40 and GET /v1/services/{id} carries blueprintId.
  # 5. Control B (running sync_blueprint on $BP with the same YAML):
  #    get_blueprint immediately lists all three resources (evg-, bds-, srv-).
  ```
- **Expected / actual:**
  - **Expected:** When a repo-backed `DeployStack` auto-registers (or refreshes an active, unfenced) Blueprint via `upsertBlueprint`, ownership claims (`blueprint_resource_claims` + `blueprint_env_group_claims`) and `app.bex.co/blueprint` CR labels are stamped for that Blueprint (after respecting existing ownership conflict rules against other Blueprints), so `get_blueprint` / `GET /v1/blueprints/{id}` / GraphQL `blueprint` immediately list all deployed resources (`services`, `databases`, `keyValues`, `buildSources`, `envVarGroups`) and each resource carries `blueprintId`, matching `create_blueprint` + `approve_blueprint` and `sync_blueprint`. In addition, `resolveBlueprintResourcesFromIR` should check `blueprint_env_group_claims` consistently rather than displaying arbitrary same-named workspace env groups for a Blueprint that never claimed them.
  - **Actual:**
    - `MCP deploy` (`rndr-id: cc80753e-1e8f-24d4`) created `evg-dc6f5dgdmphc738qbp2g`, `bds-dc6f5dgdmphc738qbp30`, and `srv-dc6f5dodmphc738qbp50` and auto-registered `exs-dc6f5n0dmphc738qbpbg` (`status: "paused"`, `lastSync: "2026-11-30T03:51:56Z"`).
    - Immediately afterwards, MCP `get_blueprint` (`rndr-id: 7df958a6-95e5-f6a4`), REST `GET /v1/blueprints/exs-dc6f5n0dmphc738qbpbg` (`rndr-id: 48b1980c-7774-2c85`), and GraphQL `Query.blueprint` (`rndr-id: 1ec43952-b38d-e29a`) all returned `resources: [{"id":"evg-dc6f5dgdmphc738qbp2g","name":"qa-20261129-r7m2-dpevg","type":"environment_group"}]`, omitting both `srv-dc6f5dodmphc738qbp50` and `bds-dc6f5dgdmphc738qbp30`.
    - REST `GET /v1/services/srv-dc6f5dodmphc738qbp50` (`rndr-id: dcca779f-9b83-f806`), MCP `get_service`, and MCP `get_build_source` omitted `blueprintId`.
    - Control A: `create_blueprint` (`rndr-id: 8d466989-d3db-7efa`) + `approve_blueprint` (`rndr-id: 42d2d57a-faca-8d73`) on `exs-dc6f5mqqemrc73bhg290` listed `srv-dc6f790dmphc738qbq40` in `get_blueprint` (`rndr-id: 8f785b1f-26f6-9d7f`) and set `"blueprintId": "exs-dc6f5mqqemrc73bhg290"` on `get_service` (`rndr-id: cf83b5a7-2358-b320`) and REST `GET /v1/services/srv-dc6f790dmphc738qbq40` (`rndr-id: 7c22792c-70d5-8167`).
    - Control B: calling `sync_blueprint` (`rndr-id: 15e86615-268c-fede`) on `exs-dc6f5n0dmphc738qbpbg` with the same YAML stamped claims so `get_blueprint` (`rndr-id: d0f58cbb-9a4f-7c57`) immediately returned all three resources (`evg-dc6f5dgdmphc738qbp2g`, `bds-dc6f5dgdmphc738qbp30`, `srv-dc6f5dodmphc738qbp50`).
- **Wire evidence:**
  - `POST /mcp` `deploy` (`rndr-id: cc80753e-1e8f-24d4`) → `200`, created `evg-dc6f5dgdmphc738qbp2g`, `bds-dc6f5dgdmphc738qbp30`, `srv-dc6f5dodmphc738qbp50` and auto-registered `exs-dc6f5n0dmphc738qbpbg`.
  - `POST /mcp` `get_blueprint` (`rndr-id: 7df958a6-95e5-f6a4`), `GET /v1/blueprints/exs-dc6f5n0dmphc738qbpbg` (`rndr-id: 48b1980c-7774-2c85`), and `POST /graphql` `blueprint` (`rndr-id: 1ec43952-b38d-e29a`) → all `200` with `resources` containing only `evg-dc6f5dgdmphc738qbp2g` (`srv-` and `bds-` absent).
  - `GET /v1/services/srv-dc6f5dodmphc738qbp50` (`rndr-id: dcca779f-9b83-f806`) → `200`, `blueprintId` absent; control `GET /v1/services/srv-dc6f790dmphc738qbq40` (`rndr-id: 7c22792c-70d5-8167`) → `200`, `"blueprintId": "exs-dc6f5mqqemrc73bhg290"`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  1. `lego/backend/internal/apps/blueprint.go:2468-2518` (`upsertBlueprint`) returns `void` and discards the upserted `store.Blueprint` (`b.ID`, `b.ExecutionGeneration`, `b.ActiveRunID`).
  2. `lego/backend/internal/apps/deploy.go:1188-1196` calls `s.upsertBlueprint(ctx, req)` when `req.Repo != "" && req.BlueprintID == ""`, then calls `s.stampBlueprintOwnership(ctx, req.BlueprintID, req.BlueprintGeneration, req.BlueprintRunID, st, snap)` with `req.BlueprintID == ""`, which immediately returns `nil` at `lego/backend/internal/apps/blueprint_ownership.go:350-352`.
  3. `lego/backend/internal/apps/blueprint.go:2659-2728` (`resolveBlueprintResourcesFromIR`) checks `owned(...)` for services (`:2688`), Postgres (`:2701`), Key Value (`:2710`), and build sources (`:2722`), hiding all four when claims/labels are missing, whereas `BlueprintResourceEnvVarGroup` (`:2714-2719`) looks up `envGroupByName[resource.Name]` populated from all workspace env groups (`:2661-2663`) without checking `claims`.
- **Fix:**
  1. Have `upsertBlueprint` (`lego/backend/internal/apps/blueprint.go:2468-2518`) return the active `store.Blueprint` (when `err == nil && b.ID != "" && b.Status != "disconnected"`).
  2. In `deployParsedStack` (`lego/backend/internal/apps/deploy.go:1188-1196`), when `upsertBlueprint` returns an active Blueprint `b` with no concurrent admitted run (`b.ActiveRunID == ""`), pass `b.ID` into `stampBlueprintOwnership` (with `generation = b.ExecutionGeneration` or guarded against conflicting owners so a repo-backed `deploy` never silently steals another Blueprint's resources — preflighting `refuseUnconfirmedTakeover` when `req.Repo != ""` resolves to a Blueprint or skips stamping conflicting resources if already owned by another Blueprint; note `preflightBlueprintOwnership` at `blueprint_ownership.go:185-190` currently skips `req.BlueprintID == ""`).
  3. In `resolveBlueprintResourcesFromIR` (`lego/backend/internal/apps/blueprint.go:2659-2728`), gate `BlueprintResourceEnvVarGroup` on `blueprint_env_group_claims` when `s.Blueprints != nil` (falling back to workspace lookup only when `s.Blueprints == nil`), matching the other four resource kinds so an unclaimed env group is not falsely presented as managed.
  4. Surface impact: fixes MCP (`deploy`, `get_blueprint`), REST (`POST /v1/blueprints/deploy`, `GET /v1/blueprints/{id}`, `GET /v1/services/{id}`), GraphQL (`blueprint`, `service`), and the dashboard Blueprint Resources page from one shared service layer.
- **Blast radius:** `lego/backend/internal/apps/deploy.go`, `lego/backend/internal/apps/blueprint.go`, `lego/backend/internal/apps/blueprint_ownership.go`, and Blueprint auto-registration / ownership tests (`blueprint_test.go`, `blueprint_ownership_test.go`). Keep `UpsertBlueprint`'s racing-sync safety invariant (`w8-routine/m37 t005`: never overwrite an active admitted run's generation or fence it).
- **Regression checks:**
  - Unit / real-PG tests in `lego/backend/internal/apps/` verifying:
    1. Repo-backed `DeployStack` (`req.Repo != ""`, `req.BlueprintID == ""`) stamps `blueprint_resource_claims`, `blueprint_env_group_claims`, and `core.LabelBlueprint` onto deployed services, Postgres, Key Value, build sources, and env groups, so `GetBlueprintByID` immediately lists all of them in `Resources` and `Get` returns `BlueprintID`.
    2. A subsequent `DeployStack` with a different repo does not silently steal resources already claimed by the first Blueprint without `Confirm`.
    3. `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay the repo-backed MCP `deploy` repro on a disposable stack and confirm `get_blueprint` (MCP/REST/GraphQL) lists all three resources (`evg-`, `bds-`, `srv-`) and `get_service` carries `blueprintId`.
- **Unverified:** REST `POST /v1/blueprints/deploy` was verified by code inspection (`lego/backend/internal/apps/rest.go` delegates directly to `s.DeployStack`, the exact method verified live via MCP `deploy`). Postgres and Key Value ownership omission on `upsertBlueprint` shares the identical `req.BlueprintID == ""` short-circuit at `blueprint_ownership.go:350`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `upsertBlueprint` and `stampBlueprintOwnership`: `w4/done/368` fixed `upsertBlueprint` missing a sync row and `lastSyncAt` (2026-10-19), and `w34-routine/304` covers `create_blueprint` (`existingResources: "adopt"`) settling `no_changes` without claiming adopted resources. Zero items cover `DeployStack`/`upsertBlueprint` skipping `stampBlueprintOwnership` on repo-backed deploys. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `1f9f8125e197` and `origin/main` `4c95e5e748`).
- **Estimate:** ~35m
