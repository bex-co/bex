# 282 — `apps.Service` `autoDeployTrigger: "checksPass"` skips `requireChecksPermitted` in `preflightServicePatch`, `Create(dryRun: true)`, and `validateBlueprintService`, committing partial multi-field `PATCH` writes before failing and returning false-positive `200`/`valid: true` previews

Why: The `AutoDeploy`/`AutoDeployChecksPass` preflight row (`lego/backend/internal/apps/settings.go:358-368`) never runs `requireChecksPermitted` and never updates `probe.Spec.AutoDeployTrigger`, `Create(dryRun: true)` (`lego/backend/internal/apps/service.go:2685-2703`) returns before `materializeNewAppLocked`'s `requireChecksPermitted` (`service.go:3360-3364`), and `validateBlueprintService` (`lego/backend/internal/apps/deploy.go:2152-2174`) omits `requireChecksPermitted` altogether — so a multi-field `update_service` / `PATCH /v1/services/{id}` persists `displayName`, `repo`, `rootDir`, and runtime changes before failing `400` on `checksPass`, while `update_service(dryRun: true)` (with stale `autoDeployTrigger: "commit"`), `POST /v1/services?dryRun=true`, and `validate_bex_yml` all falsely report success.

### `autoDeployTrigger: "checksPass"` bypasses preflight, dry-run, and Blueprint validation gates — leaking partial multi-field `PATCH` writes and returning false-positive dry-runs

- **Severity:** major
- **Versions:** deployed pin `48571bdd9c` (`2b53f15d5bfa`, active on production during run; zero diff in `lego/backend/internal/apps/{settings,service,deploy}.go` vs `origin/main` `38c81cf489`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `https://api.bex.co/mcp` and `https://api.bex.co/v1/services`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`, which has no GitHub App connection), run-minted all-permissions API key (revoked), disposable service `srv-dc64iaqjpkps739diht0` (deleted) and read-only dry-run on baseline service `srv-dbkq3hdhhjfs73eiahe0`
- **Repro:**
  ```sh
  # 1. Partial write on multi-field MCP update_service (disposable image service <srv-id>):
  #    Returns 400 / isError:true on checksPass, yet displayName, repo, rootDir, and runtime change ALL persist!
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    '{"serviceId":"<srv-id>","displayName":"QA Partial Leak","repo":"https://github.com/bex-co/bex","rootDir":"examples/hello-go","autoDeployTrigger":"checksPass"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call get_service '{"serviceId":"<srv-id>"}'

  # 2. False-positive dryRun + stale autoDeployTrigger preview on MCP update_service and REST PATCH:
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    '{"serviceId":"<git-srv-id>","autoDeployTrigger":"checksPass","dryRun":true}'
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH "/v1/services/<git-srv-id>?dryRun=true" \
    '{"autoDeployTrigger":"checksPass"}'

  # 3. False-positive dryRun on REST Create vs real Create 400 control:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST "/v1/services?dryRun=true" \
    '{"type":"web_service","name":"qa-checkspass-dryrun","ownerId":"tea-daif693dqjvc73e7as3g","repo":"https://github.com/bex-co/bex","branch":"main","rootDir":"examples/hello-go","autoDeployTrigger":"checksPass","serviceDetails":{"runtime":"docker","plan":"free","region":"oregon"}}'
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST "/v1/services" \
    '{"type":"web_service","name":"qa-checkspass-real","ownerId":"tea-daif693dqjvc73e7as3g","repo":"https://github.com/bex-co/bex","branch":"main","rootDir":"examples/hello-go","autoDeployTrigger":"checksPass","serviceDetails":{"runtime":"docker","plan":"free","region":"oregon"}}'

  # 4. False-positive Blueprint validation on MCP validate_bex_yml:
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","yaml":"services:\n  - type: web\n    name: qa-checkspass-bp\n    runtime: docker\n    repo: https://github.com/bex-co/bex\n    branch: main\n    rootDir: examples/hello-go\n    plan: free\n    autoDeployTrigger: checksPass\n"}'
  ```
- **Expected / actual:**
  - **Expected:**
    - Under `preflightServicePatch`'s documented RFC 5789 §2 contract (`lego/backend/internal/apps/settings.go:664-674`), a multi-field `PATCH` / `update_service` that fails `requireChecksPermitted` must fail in preflight before any field is written — leaving `displayName`, `repo`, `rootDir`, and `imagePath` untouched.
    - `update_service(..., dryRun: true)` and `PATCH /v1/services/{id}?dryRun=true` must return the same `400` refusal when `checksPass` is not permitted, and when it is permitted (or changing `checksPass` → `commit`), the dry-run preview must reflect the new `autoDeployTrigger` value.
    - `POST /v1/services?dryRun=true` (`planNewApp`'s contract at `service.go:2688-2691`: "every refusal the real create meets") must return the same `400` refusal as real `POST /v1/services`.
    - `validate_bex_yml` (and Blueprint preview/plan) must report the `checksPass` permission error (`valid: false`) instead of `valid: true` for a Blueprint that will fail on apply.
  - **Actual:**
    - Multi-field `MCP update_service` returned `isError: true` (`bad request: autoDeployTrigger "checksPass" needs the repository connected through the bex GitHub App with the Checks: read permission granted...`), yet immediate `get_service` showed `displayName: "QA Partial Leak"`, `repo: "https://github.com/bex-co/bex"`, `rootDir: "examples/hello-go"`, and the service switched from prebuilt image to `docker` runtime — all committed despite the `400`.
    - `MCP update_service(..., dryRun: true)` and `REST PATCH /v1/services/{id}?dryRun=true` both returned `200 OK` with `"autoDeploy": "yes", "autoDeployTrigger": "commit"` (neither failing nor reflecting `"checksPass"`).
    - `REST POST /v1/services?dryRun=true` with `autoDeployTrigger: "checksPass"` returned `200 OK`, whereas identical `POST /v1/services` without `dryRun` returned `400 bad_request`.
    - `MCP validate_bex_yml` with `autoDeployTrigger: checksPass` returned `200 OK`, `valid: true`, `plan.actions: [create]`.
- **Wire evidence:**
  - Partial write `POST /mcp` `update_service` (`srv-dc64iaqjpkps739diht0`, `rndr-id: 5e076bc2-4a80-ceae`) → `200`, `isError: true`: `"bad request: autoDeployTrigger \"checksPass\" needs the repository connected through the bex GitHub App with the Checks: read permission granted (and the Check suite event subscribed); grant it in the App's GitHub settings, or use \"commit\""`; immediate `get_service` readback confirmed `displayName: "QA Partial Leak"`, `repo: "https://github.com/bex-co/bex"`, `rootDir: "examples/hello-go"`, `runtime: "docker"` were persisted.
  - False-positive dry-run `POST /mcp` `update_service` (`srv-dbkq3hdhhjfs73eiahe0`, `dryRun: true`) and `PATCH /v1/services/srv-dc64iaqjpkps739diht0?dryRun=true` → `200 OK`, `"autoDeploy": "yes", "autoDeployTrigger": "commit"`.
  - False-positive create dry-run `POST /v1/services?dryRun=true` (`rndr-id: de02b7da-f065-556e`) → `200 OK`; control `POST /v1/services` (`rndr-id: 6323f211-d028-48ff`) → `400 bad_request`.
  - False-positive Blueprint validation `POST /mcp` `validate_bex_yml` (`rndr-id: 1d95c346-f89f-0c6e`) → `200 OK`, `valid: true`, `plan.actions: [create]`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `lego/backend/internal/apps/settings.go:358-368`: the `AutoDeploy`/`AutoDeployChecksPass` preflight row checks only `if *p.AutoDeploy && prebuiltImageSource(probe.Spec)` and mutates only `probe.Spec.AutoDeploy = *p.AutoDeploy`. It never computes `trigger` from `p.AutoDeployChecksPass`, never sets `probe.Spec.AutoDeployTrigger = trigger` (so dry-run previews return the stale trigger even for valid transitions), and never calls `s.requireChecksPermitted(ctx, probe)` (which `setAutoDeployFetched` enforces at `lego/backend/internal/apps/service.go:6126-6139`). When `ApplyServicePatch` executes, earlier rows (`DisplayName`, `Repo`/`Image`/`Branch`, `Plan`, `RootDir`, `BuildFilter`) publish before `setAutoDeployFetched` rejects `checksPass`, violating atomicity.
  - `lego/backend/internal/apps/service.go:2685-2703` & `2770-2838`: `planNewApp` omits `requireChecksPermitted`, which only runs later in `materializeNewAppLocked` (`lego/backend/internal/apps/service.go:3360-3364`), after `Create` has already returned early on `if req.DryRun`.
  - `lego/backend/internal/apps/deploy.go:2152-2174` (`validateBlueprintService`): omits `requireChecksPermitted` when a declared service enters `checksGated` (only `materializeNewAppLocked` at `service.go:3360` and `patchChangedStackService` at `deploy.go:4470-4474` enforce it at apply time).
- **Fix:**
  - In `lego/backend/internal/apps/settings.go:360-368`: mirror `setAutoDeployFetched` (`lego/backend/internal/apps/service.go:6131-6142`): compute `trigger` from `probe.Spec.AutoDeployTrigger` and `p.AutoDeployChecksPass`, call `s.requireChecksPermitted(ctx, probe)` when `*p.AutoDeploy && trigger == checksPassTrigger && (!checksGated(probe.Spec) || probe.Spec.Repo != existingRepo)` (note: also check whether switching `repo` on an already-`checksGated` service needs `requireChecksPermitted` in the source row), and set `probe.Spec.AutoDeploy = *p.AutoDeploy` and `probe.Spec.AutoDeployTrigger = trigger`. Memoize `ChecksPermitted` per `(workspace, repo)` in the request context (`core.WithRequestMemo`) so preflight + apply do not double-query GitHub.
  - In `lego/backend/internal/apps/service.go:2770-2838` (`planNewApp`): run `if checksGated(a.Spec) { if err := s.requireChecksPermitted(ctx, a); err != nil { return err } }` inside `planNewApp` (before `if req.DryRun` at line 2692) so `Create(dryRun: true)` and real `Create` agree.
  - In `lego/backend/internal/apps/deploy.go:2152-2174` (`validateBlueprintService`): when `checksGated(desired)` and either the service is new or `!checksGated(existing.Spec)` (or its `Repo` changed), run `s.requireChecksPermitted(ctx, candidate)` so `validate_bex_yml`, `preview_blueprint`, `create_blueprint`, and `plan_blueprint` report the refusal as a service-located manifest problem.
- **Blast radius:** `lego/backend/internal/apps/settings.go`, `service.go`, `deploy.go`, and unit tests. Eliminates partial writes on `PATCH`/`update_service` and aligns dry-run/validation with real execution; memoization avoids extra GitHub API calls on valid writes.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/apps/` asserting:
    1. Multi-field `ApplyServicePatch` changing `DisplayName` + `Repo` + `RootDir` + `AutoDeployTrigger: checksPass` against an unpermitted repo fails with `core.ErrBadRequest` and leaves **all** fields unchanged (zero partial writes).
    2. `ApplyServicePatch` with `dryRun: true` returns `core.ErrBadRequest` when `checksPass` is unpermitted, and returns `autoDeployTrigger: "checksPass"` (or `"commit"`) accurately in the preview when permitted.
    3. `Create` with `DryRun: true` and `autoDeployTrigger: "checksPass"` on an unpermitted repo returns `core.ErrBadRequest` (matching `DryRun: false`).
    4. `ValidateBlueprint` / `PreviewBlueprint` with `autoDeployTrigger: checksPass` on an unpermitted repo reports `valid: false` with a service-located error.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay all four repro commands on `bex-canary` and confirm zero partial writes and consistent `400`/`valid: false` refusals.
- **Unverified:** Did not test a valid GitHub App repository with `Checks: read` granted (since `bex-canary` has no GitHub App connection) to observe the stale-preview bug on permitted `checksPass` live, though `settings.go:366` directly proves `probe.Spec.AutoDeployTrigger` is never updated in preflight.
- **Dedupe / non-goals / deploy lag:** Checked `.pm/w34-routine/543`–`280` (including `w34-routine/055` on empty `autoDeployTrigger: ""` and `w31/086` on project/environment partial writes), `.pm/DO_NOT_DO.md`, and `docs/ADR018/`. Not a duplicate, not a non-goal, not deploy lag (`lego/backend/internal/apps/{settings,service,deploy}.go` have zero diff between deployed `2b53f15d5bfa` and `origin/main` `38c81cf489`).
- **Estimate:** ~35m
