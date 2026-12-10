# 420 — `apps.dropServedPortEnv` checks private-only `UsesImagePorts()` and `ServingPort()`, silently dropping Blueprint `PORT: "10000"` on image/Docker web services (and configured `PORT` values) across MCP, REST, and GraphQL

Why: `dropServedPortEnv` ([lego/backend/internal/apps/blueprint_generate.go:802-810](../../../../lego/backend/internal/apps/blueprint_generate.go#L802-L810)), called by both the Blueprint planner ([lego/backend/internal/apps/blueprint_state_plan.go:459](../../../../lego/backend/internal/apps/blueprint_state_plan.go#L459)) and `updateStackService` ([lego/backend/internal/apps/deploy.go:4520](../../../../lego/backend/internal/apps/deploy.go#L4520)), guards only against `app.Spec.UsesImagePorts()` — which is true **only** for `TypePrivateService` ([lego/types/v1alpha1/image_network.go:235-237](../../../../lego/types/v1alpha1/image_network.go#L235-L237)), never for Docker or prebuilt-image `TypeWebService` (`PortModeWebImageV1`, `UsesWebImagePorts()`). It then compares `PORT` against `app.ServingPort()` ([lego/types/v1alpha1/image_network.go:311-316](../../../../lego/types/v1alpha1/image_network.go#L311-L316)), which returns `10000` (`DefaultPort`) for any unconfigured `PortModeWebImageV1` web service even when the service is actually serving image port `80` (or `3000`, etc.). As a result, declaring `envVars: [{key: PORT, value: "10000"}]` in a Blueprint targeting an existing image or Docker web service is silently stripped as `operation: "noop"` across MCP (`validate_bex_yml`, `deploy`), REST (`POST /v1/blueprints/validate`), GraphQL (`Query.validateBlueprint`), and Blueprint syncs — leaving `PORT` unwritten and the service stuck on port `80`. Moreover, `w4/m741` changed `generatedPortEnv` to emit `sync: false` (no literal value), making `dropServedPortEnv` wholly obsolete while it also silently strips explicit `PORT: "<spec.port>"` declarations on configured-port services.

### `apps.dropServedPortEnv` silently drops Blueprint `PORT: "10000"` on image/Docker web services (and configured `PORT` values) across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `97dadfd94331` (`03e7b9f5e1` active on production during run; zero diff in `lego/backend/internal/apps/{blueprint_generate,blueprint_state_plan,deploy}.go` and `lego/types/v1alpha1/image_network.go` vs `origin/main` `407d09e4d2`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-03, endpoints `/mcp` (`https://api.bex.co/mcp`), REST `/v1/blueprints/validate`, and GraphQL `/graphql` (`Query.validateBlueprint`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free image web service `qa-20261203-1c0cdc-web` (`srv-dc8jdkomvadc73bghr8g`, `traefik/whoami:v1.10`, serving discovered image port `80`), deleted and verified `404` after run alongside all other hunt fixtures (`exs-dc8jfkomvadc73bghrkg`, `srv-dc8jg1cucr9c739l4380`, `evg-dc8jencucr9c739l430g`, `dpg-dc8jdl0mvadc73bghra0`, `red-dc8jdlcucr9c739l42tg`); run-minted API keys (`e735712d-…`, `4286c367-…`, both revoked) and Kratos session logged out. Zero baseline resources touched.
- **Repro:**
  ```sh
  # Prerequisite: an existing prebuilt-image (or Docker) web service in workspace
  # tea-daif693dqjvc73e7as3g whose image exposes a non-10000 port, e.g.
  # qa-20261203-1c0cdc-web (image: traefik/whoami:v1.10, serving image port 80,
  # PortModeWebImageV1, no PORT env var).

  cat <<'YAML' > /tmp/port10000.yaml
  services:
    - type: web
      name: qa-20261203-1c0cdc-web
      runtime: image
      image:
        url: traefik/whoami:v1.10
      plan: free
      envVars:
        - key: PORT
          value: "10000"
  YAML

  # 1. MCP validate_bex_yml -> wrongly returns operation: "noop" (drops PORT: "10000"):
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{workspaceId:$w, bexYaml:.}' /tmp/port10000.yaml)"

  # 2. REST POST /v1/blueprints/validate -> wrongly returns operation: "noop":
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{ownerId:$w, bexYaml:.}' /tmp/port10000.yaml)"

  # 3. GraphQL Query.validateBlueprint -> wrongly returns operation: "noop":
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($w:String,$y:String!){validateBlueprint(ownerId:$w,bexYaml:$y){valid plan{actions{name operation changedFields{path}}}}}' \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{w:$w, y:.}' /tmp/port10000.yaml)"

  # 4. MCP deploy -> returns 200 OK, but list_env_vars shows PORT was never written
  #    and the service continues serving port 80:
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{workspaceId:$w, bexYaml:.}' /tmp/port10000.yaml)"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_vars \
    '{"serviceId":"<srv-id>"}'

  # 5. Working control: changing value from "10000" to "9090" on the exact same
  #    service returns operation: "update", changedFields: [{"path": "envVars"}]
  #    across MCP, REST, and GraphQL.
  ```
- **Expected / actual:**
  - **Expected:** Declaring `envVars: [{key: PORT, value: "10000"}]` in a Blueprint targeting an existing image/Docker web service serving port `80` (or declaring any explicit literal `PORT` that is not already set to that value in the service's env vars) must plan as `operation: "update"` with `changedFields: [{"path": "envVars"}]` across MCP, REST, and GraphQL, and applying/syncing the Blueprint must write `PORT="10000"` into the service's environment variables so the operator switches routing from the image's `EXPOSE 80` to `PORT=10000` (matching Render's `PORT` override contract and `PORT: "9090"`).
  - **Actual:**
    - MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint` all returned `valid: true` with `operation: "noop"` and `changedFields: []` for `PORT: "10000"`, while returning `operation: "update"` (`changedFields: [{"path": "envVars"}]`) for `PORT: "9090"` on the exact same service.
    - MCP `deploy` with `PORT: "10000"` succeeded (`200 OK`) without writing `PORT`; `list_env_vars` returned only `QA_MARKER` and `QA_MARKER_2` and the service stayed on port `80`.
    - After `update_service({"serviceId": "srv-dc8jdkomvadc73bghr8g", "port": 8080})` set `configuredPort: 8080` (with no `PORT` env var), `validate_bex_yml` flipped: `PORT: "8080"` became `operation: "noop"` (silently dropped) while `PORT: "10000"` flipped to `operation: "update"`.
- **Wire evidence:**
  - Service state: `GET /v1/services/srv-dc8jdkomvadc73bghr8g` (`rndr-id: faeaeda0-bb51-07b3`) → `200`, `serviceDetails.runtime: "image"`, `serviceDetails.port: 80`, `serviceDetails.openPorts: [{"port": 80, "protocol": "TCP"}]`, `serviceDetails.internalAddress: "qa-20261203-1c0cdc-web:80"`.
  - Repro (`PORT: "10000"`):
    - `POST /mcp` `validate_bex_yml` (`rndr-id: a499e21f-2f50-7f3a`) → `200`, `valid: true`, `actions[0].operation: "noop"`.
    - `POST /v1/blueprints/validate` (`rndr-id: 68ff6b7c-b12f-6bbd`) → `200`, `valid: true`, `actions[0].operation: "noop"`.
    - `POST /graphql` `Query.validateBlueprint` (`rndr-id: 57016405-5bff-6ef2`) → `200`, `{"data":{"validateBlueprint":{"plan":{"actions":[{"changedFields":[],"name":"qa-20261203-1c0cdc-web","operation":"noop"}]},"valid":true}}}`.
    - `POST /mcp` `deploy` (`rndr-id: c178dd7f-d9f9-8a69`) → `200`, followed by `POST /mcp` `list_env_vars` (`rndr-id: 4964ad5c-4be7-5a4d`) → only `QA_MARKER` and `QA_MARKER_2` (`PORT` absent).
  - Working control (`PORT: "9090"` on the exact same service):
    - `POST /mcp` `validate_bex_yml` (`rndr-id: 232c2209-ae1d-7df1`) → `200`, `valid: true`, `actions[0].operation: "update"`, `changedFields: [{"path": "envVars"}]`.
    - `POST /v1/blueprints/validate` (`rndr-id: 6352d3f1-4e71-86c9`) → `200`, `valid: true`, `actions[0].operation: "update"`, `changedFields: [{"path": "envVars"}]`.
    - `POST /graphql` `Query.validateBlueprint` (`rndr-id: 9d4aeed2-8353-0135`) → `200`, `actions[0].operation: "update"`, `changedFields: [{"path": "envVars"}]`.
  - Configured-port confirmation (`port: 8080` saved via `update_service`, `rndr-id: 804abe70-431d-6a95`; GQL `service` confirmed `configuredPort: 8080`, `rndr-id: 095f911a-d05c-8aad`, no `PORT` env var):
    - `POST /mcp` `validate_bex_yml` with `PORT: "8080"` (`rndr-id: 1e561e82-fba5-2f18`) → `200`, `operation: "noop"`.
    - `POST /mcp` `validate_bex_yml` with `PORT: "10000"` (`rndr-id: 950df266-c823-0c72`) → `200`, `operation: "update"`, `changedFields: [{"path": "envVars"}]`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `dropServedPortEnv` ([lego/backend/internal/apps/blueprint_generate.go:802-810](../../../../lego/backend/internal/apps/blueprint_generate.go#L802-L810)), called by `planServiceResource` ([lego/backend/internal/apps/blueprint_state_plan.go:459](../../../../lego/backend/internal/apps/blueprint_state_plan.go#L459)) and `updateStackService` ([lego/backend/internal/apps/deploy.go:4520](../../../../lego/backend/internal/apps/deploy.go#L4520)), deletes any literal `PORT` env var matching `strconv.Itoa(int(app.ServingPort()))` whenever `!app.Spec.UsesImagePorts()`.
  - Three compounding defects:
    1. **Private-only guard (`UsesImagePorts` vs `HasImagePorts`):** `AppSpec.UsesImagePorts()` ([lego/types/v1alpha1/image_network.go:235-237](../../../../lego/types/v1alpha1/image_network.go#L235-L237)) returns `true` only for `TypePrivateService` (`PortModeImageV1` / `PortModeImageConfiguredV1`). Every Docker or prebuilt-image `TypeWebService` uses `PortModeWebImageV1` / `PortModeWebImageConfiguredV1` (`UsesWebImagePorts()`, `:242-244`), so `UsesImagePorts()` is `false`. Then `app.ServingPort()` (`:307-324`) takes the `if spec.HasImagePorts() { return spec.EffectivePort() }` branch (`:314-316`), returning `10000` (`DefaultPort`) for an unconfigured `PortModeWebImageV1` service whose actual serving port is the image's `EXPOSE` / detected HTTP port (e.g. `80`). `dropServedPortEnv` therefore treats `PORT: "10000"` as already served and silently removes it from `want.Env`.
    2. **Obsolete after `w4/m741` (and silently drops explicit `PORT` env vars):** `dropServedPortEnv` was added in `w4/411` solely because `generatedPortEnv` originally exported a literal `{key: "PORT", value: "<port>"}`, which would have re-planned as an `envVars` update against a service that set its port via `spec.port` without a `PORT` env var. `w4/m741` (`706e468f8c`) changed `generatedPortEnv` ([lego/backend/internal/apps/blueprint_generate.go:794](../../../../lego/backend/internal/apps/blueprint_generate.go#L794)) to emit `{key: "PORT", sync: false}` (which parses into `promptKeys`, never `want.Env`, and never modifies an existing service). Keeping `dropServedPortEnv` no longer serves generated Blueprints; instead it silently drops user-authored `PORT` declarations — both `PORT: "10000"` on every `PortModeWebImageV1` web service and `PORT: "<spec.port>"` on configured-port services — and can even prevent a Blueprint re-sync from restoring a Blueprint-declared `PORT` after an outside `w4/m741` edit while the running release still serves that port.
    3. **Sibling predicate drift in `generatedPortEnv` ([lego/backend/internal/apps/blueprint_generate.go:776-795](../../../../lego/backend/internal/apps/blueprint_generate.go#L776-L795)):** `generatedPortEnv` also checks `a.Spec.UsesImagePorts()` and reads `a.ServingPort()` instead of the saved configured port, so a `PortModeImageConfiguredV1` private service with a non-default configured port emits no `PORT` (while a save-only port edit on a running service reads the stale running release via `ServingPort()` instead of the saved spec).
- **Fix:**
  - Remove `dropServedPortEnv` ([lego/backend/internal/apps/blueprint_generate.go:797-810](../../../../lego/backend/internal/apps/blueprint_generate.go#L797-L810)) and its call sites in [lego/backend/internal/apps/blueprint_state_plan.go:459](../../../../lego/backend/internal/apps/blueprint_state_plan.go#L459), [lego/backend/internal/apps/deploy.go:4520](../../../../lego/backend/internal/apps/deploy.go#L4520), and [lego/backend/internal/apps/blueprint_plan_property_test.go:321](../../../../lego/backend/internal/apps/blueprint_plan_property_test.go#L321). Because `generatedPortEnv` emits `{key: "PORT", sync: false}` (`w4/m741`), exported Blueprints still validate as `noop` against their source services, while every user-declared literal `PORT` in `render.yaml` (including `PORT: "10000"` on a `PortModeWebImageV1` web service and `PORT: "<spec.port>"` on a configured-port service) is planned as an `envVars` update when absent or changed, persisted into `spec.Env`, and restored by Blueprint syncs after outside edits.
  - Align `generatedPortEnv` ([lego/backend/internal/apps/blueprint_generate.go:776-795](../../../../lego/backend/internal/apps/blueprint_generate.go#L776-L795)):
    - When `a.Spec.HasImagePorts()`: emit `{key: "PORT", sync: false}` only when an explicit configured port mode is saved on a non-default port (`appv1alpha1.IsConfiguredPortMode(a.Spec.PortMode) && a.Spec.Port > 0 && a.Spec.Port != appv1alpha1.DefaultPort`), so both `PortModeWebImageConfiguredV1` and `PortModeImageConfiguredV1` export their configured port while unconfigured image-port services (`PortModeWebImageV1`, `PortModeImageV1`) emit nothing.
    - When `!a.Spec.HasImagePorts()`: read the saved port (`a.SavedPort()`, skipping `a.SavedPortDetected()` if only detected without an explicit saved/env port, or reading the saved spec port consistently with `GenerateBlueprint`'s other saved-spec fields) instead of `a.ServingPort()`, so save-only port edits are not hidden behind a running release snapshot.
  - Surface impact: removing `dropServedPortEnv` in `apps` fixes MCP (`validate_bex_yml`, `deploy`, `create_blueprint`, `plan_blueprint`, `approve_blueprint`, `sync_blueprint`), REST (`/v1/blueprints/validate`, `/v1/blueprints`), and GraphQL (`validateBlueprint`, `planBlueprint`, `deployStack`, Blueprint sync/approve) from one shared layer.
- **Blast radius:** `lego/backend/internal/apps/blueprint_generate.go`, `lego/backend/internal/apps/blueprint_state_plan.go`, `lego/backend/internal/apps/deploy.go`, `lego/backend/internal/apps/blueprint_plan_property_test.go`, and `lego/backend/internal/apps/blueprint_generate_test.go` / `lego/backend/internal/apps/blueprint_served_port_alias_test.go`. Existing `w4/m741` generated-Blueprint `noop` round-trip guarantees (`TestGenerateBlueprintExportsNonDefaultPort`, `TestBlueprintExportRoundTrip`) and `w8-routine/302` (`TestReSyncOfAServedPortWritesNoNamelessVariable`) remain intact.
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/apps/blueprint_generate_test.go` (or `blueprint_served_port_alias_test.go`) covering:
    1. Existing `PortModeWebImageV1` web service (`Spec.Image: "docker.io/traefik/whoami:v1.10"`, `Spec.PortMode: PortModeWebImageV1`, `Spec.Port: 0`, serving image port `80`): `ValidateBlueprint` with `envVars: [{key: PORT, value: "10000"}]` plans `operation: "update"` with `changedFields: ["envVars"]`, and `DeployStack` writes `PORT="10000"` into `Spec.Env` (a second identical apply then plans `noop` and preserves `PORT="10000"` without nameless vars).
    2. Existing configured-port service (`Spec.Port: 8080`, no `PORT` env var): `ValidateBlueprint` with `envVars: [{key: PORT, value: "8080"}]` plans `operation: "update"` (`envVars`) and `DeployStack` writes `PORT="8080"`.
    3. Generated Blueprint (`GenerateBlueprint`) for a non-default configured-port web service, a `PortModeImageConfiguredV1` private service, and a save-only port edit (`Spec.Port: 8080` while `ActiveReleaseConfig` still serves `10000`) exports `{key: "PORT", sync: false}` and re-plans as `noop` against its source; an unconfigured `PortModeWebImageV1` / `PortModeImageV1` service exports no `PORT`.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay `validate_bex_yml`, `POST /v1/blueprints/validate`, `Query.validateBlueprint`, and `deploy` with `PORT: "10000"` against a disposable `traefik/whoami:v1.10` web service and confirm all three validators report `operation: "update"` (`envVars`) and `deploy` persists `PORT="10000"`.
- **Unverified:** `PortModeImageConfiguredV1` private service export and `generate_blueprint` on a running-release save-only port edit were verified by code inspection (`blueprint_generate.go:776-795`, `image_network.go:235-324`); the primary `dropServedPortEnv` bug on `PortModeWebImageV1` (`PORT: "10000"` vs `PORT: "9090"`), live `deploy` + `list_env_vars`, and `PORT: "8080"` on a configured-port service were all reproduced live across MCP, REST, and GraphQL.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `dropServedPortEnv`, `generatedPortEnv`, `PortModeWebImageV1`, `PortModeImageConfiguredV1`, `ServingPort`, and `SavedPort` — zero duplicate items (`w4/done/411` introduced `dropServedPortEnv`, `w8-routine/done/302` fixed in-place slice aliasing on it, `w4/done/m741` switched `generatedPortEnv` to `sync: false`, and `w34-routine/383` is the unrelated reserved-port validation gap for `18012`/`18013`/`19099`). Not in `.pm/DO_NOT_DO.md`. Not deploy lag (zero diff in `lego/backend/internal/apps/{blueprint_generate,blueprint_state_plan,deploy}.go` and `lego/types/v1alpha1/image_network.go` between deployed pin `97dadfd94331` and `origin/main` `407d09e4d2`).
- **Estimate:** ~30m
