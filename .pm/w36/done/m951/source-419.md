# 419 — `apps.hostReferenceProblems` skips declared services unconditionally, letting Blueprints omitting `plan:` on an existing Free web service bypass the `serviceRefFreePlan` private-network refusal across MCP, REST, and GraphQL

Why: When a Blueprint re-declares an existing Free `web_service` while omitting `plan:`, `parseCompiledStack` ([lego/backend/internal/apps/deploy.go:3067-3072](../../../../lego/backend/internal/apps/deploy.go#L3067-L3072)) evaluates `resolveTierForType(effectiveType(req.Type), "")` as `"starter"` (paid), so `idx.freeServices[req.Name]` is `false` and `classifyRef` ([lego/backend/internal/apps/deploy.go:3310-3313](../../../../lego/backend/internal/apps/deploy.go#L3310-L3313)) does not refuse `fromService` `host`/`hostport` references to it. Then `hostReferenceProblems` ([lego/backend/internal/apps/blueprint_ownership.go:763-780](../../../../lego/backend/internal/apps/blueprint_ownership.go#L763-L780)) unconditionally skips every declared service (`if declared[ref.target] { continue }`, `:771-773`), even though `ApplyBlueprintServiceSpec` ([lego/backend/internal/apps/blueprint_plan.go:260](../../../../lego/backend/internal/apps/blueprint_plan.go#L260)) preserves the existing service's `Tier: "free"` when `plan` is omitted. Every Blueprint validation and apply surface (`validate_bex_yml`, `deploy`, `preview_blueprint`, `POST /v1/blueprints/validate`, `Query.validateBlueprint`, Blueprint sync/approve) therefore accepts and materializes unreachable private-network addresses (`<slug>`, `<slug>:<port>`) pointing at a Free web service whose pods drop all private-network ingress under `deny-send-only-private-ingress` ([lego/types/v1alpha1/app_types.go:1280-1289](../../../../lego/types/v1alpha1/app_types.go#L1280-L1289)).

### Blueprint re-declaring an existing Free `web_service` without `plan:` bypasses `serviceRefFreePlan` on `fromService` `host` / `hostport` across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `97dadfd94331` (`03e7b9f5e1` active on production during run; zero diff in `lego/backend/internal/apps/{deploy,blueprint_ownership,blueprint}.go` vs `origin/main` `d1382efb9c`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-03, endpoints `/mcp` (`https://api.bex.co/mcp`), REST `/v1/blueprints/validate`, and GraphQL `/graphql` (`Query.validateBlueprint`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free web services `qa-20261203-fddcb7-web` (`srv-dc8ijr4ucr9c739l403g`) and `qa-20261203-fddcb7-caller` (`srv-dc8ipbgmvadc73bghnj0`), both deleted and verified `404` after run; run-minted API keys (`04e1e5b5-…`, `e03b4511-…`, both revoked after run). Zero baseline resources touched.
- **Repro:**
  ```sh
  # Prerequisite: an existing Free web service in workspace tea-daif693dqjvc73e7as3g,
  # e.g. qa-20261203-fddcb7-web (plan: "free", runtime: image, image: nginx:1.27-alpine).

  # 1. Repro Blueprint: re-declares the existing Free web service WITHOUT `plan:`,
  #    plus a sibling referencing its private `hostport` and `host`:
  cat <<'YAML' > /tmp/repro.yaml
  services:
    - type: web
      name: qa-20261203-fddcb7-web
      runtime: image
      image:
        url: nginx:1.27-alpine
    - type: web
      name: qa-20261203-fddcb7-caller
      runtime: image
      plan: free
      image:
        url: nginx:1.27-alpine
      envVars:
        - key: UPSTREAM_HP
          fromService:
            type: web
            name: qa-20261203-fddcb7-web
            property: hostport
        - key: UPSTREAM_HOST
          fromService:
            type: web
            name: qa-20261203-fddcb7-web
            property: host
  YAML

  # 2. MCP validate_bex_yml -> wrongly returns valid: true (estimatedPricing.totalUsd: "0.00"):
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{workspaceId:$w, bexYaml:.}' /tmp/repro.yaml)"

  # 3. REST POST /v1/blueprints/validate -> wrongly returns valid: true (operation: "noop"):
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{ownerId:$w, yaml:.}' /tmp/repro.yaml)"

  # 4. GraphQL Query.validateBlueprint -> wrongly returns {valid: true, errors: []}:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($w:String!,$y:String!){validateBlueprint(workspaceId:$w,bexYaml:$y){valid errors}}' \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{w:$w, y:.}' /tmp/repro.yaml)"

  # 5. MCP deploy -> succeeds, keeps qa-20261203-fddcb7-web on plan: "free", and
  #    materializes UPSTREAM_HP="qa-20261203-fddcb7-web:80" and UPSTREAM_HOST="qa-20261203-fddcb7-web":
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{workspaceId:$w, bexYaml:.}' /tmp/repro.yaml)"

  # 6. Working controls (same existing Free service):
  #    - adding `plan: free` explicitly to qa-20261203-fddcb7-web -> valid: false (serviceRefFreePlan)
  #    - omitting qa-20261203-fddcb7-web from services: (undeclared) -> valid: false (serviceRefFreePlan)
  ```
- **Expected / actual:**
  - **Expected:** Because omitting `plan:` on an existing Free web service preserves `plan: "free"` (no upgrade to a paid plan), every Blueprint validate, preview, plan, and apply path refuses sibling `fromService` `host` and `hostport` references to it with `serviceRefFreePlan` (`service "qa-20261203-fddcb7-caller": envVars["UPSTREAM_HP"] fromService hostport references "qa-20261203-fddcb7-web": free web services can't receive private network traffic; upgrade to a paid plan to use the internal address`), matching both explicit `plan: free` and undeclared existing Free-service controls. Self-references (`ref.target == svc.req.Name`), `port`-only references (`!refersToPrivateAddress(ref.property)`), and manifests that explicitly declare a paid plan (e.g. `plan: starter`) to upgrade the existing Free service remain valid.
  - **Actual:**
    - MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint` all returned `valid: true` with zero errors (and `estimatedPricing.totalUsd: "0.00"` / `operation: "noop"` confirming no plan upgrade).
    - MCP `deploy` succeeded, left `qa-20261203-fddcb7-web` (`srv-dc8ijr4ucr9c739l403g`) on `plan: "free"`, created `qa-20261203-fddcb7-caller` (`srv-dc8ipbgmvadc73bghnj0`), and materialized unreachable private-network env vars `UPSTREAM_HP="qa-20261203-fddcb7-web:80"` and `UPSTREAM_HOST="qa-20261203-fddcb7-web"` (`managedBy: "blueprint"`).
- **Wire evidence:**
  - Repro `POST /mcp` `validate_bex_yml` (`rndr-id: dc2043c4-a918-facf`) → `200`, `valid: true`, `estimatedPricing.totalUsd: "0.00"`.
  - Repro `POST /v1/blueprints/validate` (`rndr-id: edc4ec4f-679a-de19`) → `200`, `valid: true`, `qa-20261203-fddcb7-web` planned as `operation: "noop"`, `estimatedPricing.totalUsd: "0.00"`.
  - Repro `POST /graphql` `Query.validateBlueprint` (`rndr-id: 7fc97d0b-fc69-fcba`) → `200`, `{"data":{"validateBlueprint":{"errors":[],"valid":true}}}`.
  - Repro `POST /mcp` `deploy` (`rndr-id: bc3986c8-ca2a-6a72`) → `200`, kept `srv-dc8ijr4ucr9c739l403g` on `plan: "free"` and created `srv-dc8ipbgmvadc73bghnj0` (`qa-20261203-fddcb7-caller`).
  - Materialized env vars on `srv-dc8ipbgmvadc73bghnj0`:
    - `POST /mcp` `get_env_var("UPSTREAM_HP")` (`rndr-id: 34eb0d34-6910-d1f5`) → `200`, `value: "qa-20261203-fddcb7-web:80"`, `managedBy: "blueprint"`.
    - `POST /mcp` `get_env_var("UPSTREAM_HOST")` (`rndr-id: 6feae628-b220-6e8b`) → `200`, `value: "qa-20261203-fddcb7-web"`, `managedBy: "blueprint"`.
  - Working control 1 — `POST /mcp` `validate_bex_yml` with explicit `plan: free` (`rndr-id: 7a911faa-bb49-46ac`) → `200`, `valid: false`: `service "qa-20261203-fddcb7-caller": envVars["UPSTREAM"] fromService hostport references "qa-20261203-fddcb7-web": free web services can't receive private network traffic; upgrade to a paid plan to use the internal address` (`services[1].envVars[0]`).
  - Working control 2 — `POST /mcp` `validate_bex_yml` with `qa-20261203-fddcb7-web` undeclared (`rndr-id: 6efe66c1-37df-0bbc`) → `200`, `valid: false`, identical `serviceRefFreePlan` error (`services[0].envVars[0]`).
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `parseCompiledStack` ([lego/backend/internal/apps/deploy.go:3067-3072](../../../../lego/backend/internal/apps/deploy.go#L3067-L3072)) populates `idx.freeServices[req.Name]` at parse time (before cluster state is loaded) using `resolveTierForType(effectiveType(req.Type), req.Plan)`. When `plan:` is omitted (`req.Plan == ""`), `resolveTierForType` returns the create default `"starter"`, so `idx.freeServices[req.Name]` stays `false` and `classifyRef` ([lego/backend/internal/apps/deploy.go:3310-3313](../../../../lego/backend/internal/apps/deploy.go#L3310-L3313)) lets the `host`/`hostport` reference pass and appends a `hostRef` onto `svc.hostRefs`.
  - When updating an existing service, however, `updateStackService` ([lego/backend/internal/apps/deploy.go:4523](../../../../lego/backend/internal/apps/deploy.go#L4523)) applies `plan` only when present in `fields` ([lego/backend/internal/apps/blueprint_plan.go:260](../../../../lego/backend/internal/apps/blueprint_plan.go#L260)), preserving `existing.Spec.Tier` (`"free"`).
  - Both validation (`validateWorkspaceReferences` at [lego/backend/internal/apps/blueprint_ownership.go:750](../../../../lego/backend/internal/apps/blueprint_ownership.go#L750)) and apply (`deployParsedStack` at [lego/backend/internal/apps/deploy.go:1056](../../../../lego/backend/internal/apps/deploy.go#L1056)) call `hostReferenceProblems(st, existingServices)` ([lego/backend/internal/apps/blueprint_ownership.go:763-780](../../../../lego/backend/internal/apps/blueprint_ownership.go#L763-L780)), which unconditionally skips every declared service (`if declared[ref.target] { continue }`, `:771-773`) assuming `classifyRef` already validated its effective plan.
  - Because neither `classifyRef` nor `hostReferenceProblems` checks the preserved plan of a declared existing service with omitted `plan:`, both direct `fromService` `host`/`hostport` references and transitive `fromService.envVarKey` copies mirrored via `classifyMirroredRef` ([lego/backend/internal/apps/deploy.go:3332-3334](../../../../lego/backend/internal/apps/deploy.go#L3332-L3334)) slip through validation and apply.
- **Fix:**
  - In `hostReferenceProblems` ([lego/backend/internal/apps/blueprint_ownership.go:763-780](../../../../lego/backend/internal/apps/blueprint_ownership.go#L763-L780)), map `declared := make(map[string]parsedService, len(st.services))` instead of `map[string]bool`.
  - When `targetSvc, isDeclared := declared[ref.target]; isDeclared`:
    - Keep skipping declared services when `ref.target == svc.req.Name` (self-reference exemption matching `classifyRef`), `!refersToPrivateAddress(ref.property)` (`port`-only, static-site public `host`, or platform-var copy), or `targetSvc.req.Plan != ""` (an explicit plan — whether `free` already refused by `classifyRef`, or a paid plan upgrading the existing Free service in this apply).
    - When `targetSvc.req.Plan == ""` (plan omitted, so an existing service keeps its current tier) and `cur := existing[ref.target]; cur != nil && !cur.Spec.ReceivesPrivateTraffic()` (guarding that `effectiveType(cur.Spec.Type) == effectiveType(targetSvc.req.Type)` so an immutable type-change mismatch isn't misreported as a free-plan error), append `blueprintResourceError{kind: BlueprintResourceService, name: svc.req.Name, err: atEnvEntry(ref.index, serviceRefFreePlan(svc.req.Name, ref.key, ref.property, ref.target))}`.
  - Surface impact: fixing `hostReferenceProblems` closes the gap uniformly across MCP (`validate_bex_yml`, `preview_blueprint`, `deploy`, `create_blueprint`, `sync_blueprint`, `approve_blueprint`), REST (`/v1/blueprints/validate`, `/v1/blueprints`), and GraphQL (`validateBlueprint`, `previewBlueprint`, `planBlueprint`, `deployStack`, Blueprint sync/approve) from one shared helper.
- **Blast radius:** `lego/backend/internal/apps/blueprint_ownership.go` (`hostReferenceProblems`) and `lego/backend/internal/apps/blueprint_host_refs_test.go` (`TestBlueprintRefusesPrivateAddressOfFreeServices`). New services declared without `plan:` (where `existing[ref.target] == nil`) still default to `"starter"` and stay valid; existing Free services explicitly upgraded with `plan: starter` stay valid; self-references and `port`-only references stay valid.
- **Regression checks:**
  - Extend `TestBlueprintRefusesPrivateAddressOfFreeServices` ([lego/backend/internal/apps/blueprint_host_refs_test.go:742-795](../../../../lego/backend/internal/apps/blueprint_host_refs_test.go#L742-L795)) with cases for a declared existing Free web service (`ex-free`) where `plan:` is omitted:
    - sibling `fromService` `host` and `hostport` → refused by both `ValidateBlueprint` (located at `envVars["UPSTREAM"]`) and `DeployStack` (`400`) with `serviceRefFreePlan`;
    - transitive `fromService.envVarKey` copy of a sibling's `hostport` reference to `ex-free` → refused;
    - sibling `fromService` `port` only → stays valid;
    - self-reference (`ex-free` referencing its own `host`/`hostport` with `plan:` omitted) → stays valid;
    - declared existing Free service explicitly setting `plan: starter` alongside sibling `host`/`hostport` → stays valid (upgrade case);
    - newly declared (non-existing) service omitting `plan:` alongside sibling `host`/`hostport` → stays valid (defaults to `starter`).
  - `cd lego/backend && go test ./internal/apps/... -run TestBlueprintRefusesPrivateAddressOfFreeServices` (and full `./internal/apps/...`) passes.
  - Post-deploy live check: replay `validate_bex_yml`, `POST /v1/blueprints/validate`, `Query.validateBlueprint`, and `deploy` against a disposable Free web service re-declared without `plan:` and confirm all four refuse with `serviceRefFreePlan`.
- **Unverified:** None; MCP `validate_bex_yml`, MCP `deploy` + `get_env_var`, REST `POST /v1/blueprints/validate`, GraphQL `Query.validateBlueprint`, and both working controls (`plan: free` explicit and undeclared existing Free service) were all verified live on production.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `serviceRefFreePlan`, `freeServices`, `hostReferenceProblems`, `existingHostTargetError`, `ReceivesPrivateTraffic`, and `freePrivateRef` — zero existing items (`w8-routine/done/m130` introduced `serviceRefFreePlan` for declared `plan: free` and undeclared existing Free services, leaving declared-existing omitted-`plan:` uncovered). Not in `.pm/DO_NOT_DO.md`. Not deploy lag (zero diff in `lego/backend/internal/apps/{deploy,blueprint_ownership,blueprint}.go` between deployed pin `97dadfd94331` and `origin/main` `d1382efb9c`).
- **Estimate:** ~25m
