# 289 — `apps.Service.UpdateBuildSource` (`buildSettings.apply`) traps Docker build sources with `dockerContext` on the Docker runtime across MCP, REST, and GraphQL

Why: In `lego/backend/internal/apps/build_sources.go:848-861`, `buildSettings.apply` updates `a.Spec.Runtime` and `a.Spec.Builder` when switching a build source from `docker` to a native runtime (`go`, `node`, `python`, `rust`, `ruby`, `elixir`) without clearing the previously stored `a.Spec.DockerContext`, then immediately enforces `if a.Spec.DockerContext != "" && a.Spec.Runtime != "docker"` (`:858-860`) — so any Docker build source created with `dockerContext` is permanently rejected with `400 bad request: git.dockerContext is only valid for the docker runtime` on every runtime switch across MCP `update_build_source`, REST `PATCH /v1/build-sources/{id}`, and GraphQL `updateBuildSource`.

### Switching a Docker build source with `dockerContext` to a native runtime (`go`, `node`, etc.) fails with `400 bad request: git.dockerContext is only valid for the docker runtime` across MCP and REST (even when omitting or clearing `dockerContext`)

- **Severity:** major
- **Versions:** deployed pin `48571bdd9c` (`2b53f15d5bfa`, active on production during run; only unrelated commit `ce19d95d41` touched `build_sources.go` through `origin/main` `1be1414916`, leaving `buildSettings.apply` `:814-862` unchanged); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`https://api.bex.co/mcp`) and REST `/v1/build-sources/{id}`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run), disposable build source `bds-dc67140leehs73a0k1ug` (`qa-20261129-126c70-bds`, deleted and confirmed `404`).
- **Repro:**
  ```sh
  # 1. Create a Docker build source with dockerContext set:
  python3 scripts/qa-mcp.py --key-file <key.json> call create_build_source \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-bds-ctx","git":{"repoUrl":"https://github.com/bex-co/bex","branch":"main","runtime":"docker","rootDir":"examples/hello-go","dockerContext":"examples/hello-go","dockerfilePath":"Dockerfile"}}'

  # 2. Switch runtime from docker to go (omitting dockerContext, as Render clients do):
  python3 scripts/qa-mcp.py --key-file <key.json> call update_build_source \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","buildSourceId":"<bds-id>","git":{"runtime":"go","buildCommand":"go build ."}}'

  # 3. Retry with explicit dockerContext: "" on MCP and REST:
  python3 scripts/qa-mcp.py --key-file <key.json> call update_build_source \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","buildSourceId":"<bds-id>","git":{"runtime":"go","buildCommand":"go build .","dockerContext":""}}'
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH "/v1/build-sources/<bds-id>" \
    '{"git":{"runtime":"go","buildCommand":"go build .","dockerContext":""}}'
  ```
- **Expected / actual:**
  - **Expected:** Matching `apps.Service.SetRuntime` / `applyRuntimeChange` (`lego/backend/internal/apps/runtime_change.go:49-58`, which allows services with `dockerContext` to switch away from `docker` without rejecting on stale Docker fields) and Render's `PATCH /v1/build-sources/{id}`, switching a Docker build source to a native runtime (`git: {runtime: "go", buildCommand: "go build ."}`) must succeed and only refuse an *explicitly supplied non-empty* `git.dockerContext` on a non-docker runtime (clearing or ignoring stale `a.Spec.DockerContext` / `DockerfilePath` when leaving `docker`, and clearing `BuildCommand` when moving native → `docker`).
  - **Actual:** All three calls failed with `400 bad request: git.dockerContext is only valid for the docker runtime`. Because `buildSettings.apply` tests the post-merge `a.Spec.DockerContext != ""` without clearing the old Docker context on a runtime change, the build source is trapped on `docker` even for callers that omit `dockerContext` (and even if `w34-routine/072` enables explicit `""` clears, normal callers switching `runtime` without resending `dockerContext: ""` will still be rejected).
- **Wire evidence:**
  - Created `bds-dc67140leehs73a0k1ug` (`POST /mcp` `create_build_source`, `rndr-id: dbf1f4fd-2a55-ed85`) → `200`, `git.runtime: "docker"`, `git.dockerContext: "examples/hello-go"`.
  - Bug (MCP omit `dockerContext`): `POST /mcp` `update_build_source` (`{"git":{"runtime":"go","buildCommand":"go build ."}}`, `rndr-id: 9528287b-e9c6-b08e`) → `200`, `isError: true`: `"bad request: git.dockerContext is only valid for the docker runtime"`.
  - Bug (MCP empty `dockerContext: ""`): `POST /mcp` `update_build_source` (`rndr-id: e048a7ba-cb12-936e`) → `200`, `isError: true`: `"bad request: git.dockerContext is only valid for the docker runtime"`.
  - Bug (REST control): `PATCH /v1/build-sources/bds-dc67140leehs73a0k1ug` (`rndr-id: 1aea889b-1cff-0713`) → `400`: `{"error":"bad request: git.dockerContext is only valid for the docker runtime","id":"bad_request",...}`.
  - Deleted `bds-dc67140leehs73a0k1ug` (`rndr-id: c474b130-9ad6-855a`) and confirmed `GET /v1/build-sources/bds-dc67140leehs73a0k1ug` → `404` (`rndr-id: e5296706-a2f7-53f6`).
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `lego/backend/internal/apps/build_sources.go:848-861` (`buildSettings.apply`):
    1. When `b.runtime != nil` changes `a.Spec.Runtime` away from `"docker"` (and no explicit non-empty `b.dockerContext` was requested in the same patch), `a.Spec.DockerContext` is never cleared (and when switching native → `docker`, `a.Spec.BuildCommand` is left intact, unlike `applyRuntimeChange` at `runtime_change.go:52-53`).
    2. Line `:858-860` then checks `if a.Spec.DockerContext != "" && a.Spec.Runtime != "docker"` unconditionally on the resulting spec, rejecting the transition because of the *prior* Docker runtime's stored `DockerContext`.
    3. Switching `docker → image → go` hits the same failure because `settleSourceSwitch` preserves `a.Spec.DockerContext` across the `image` detour while `buildSettings.apply` rejects it on the return to `go`.
- **Fix:**
  - In `buildSettings.apply` (`lego/backend/internal/apps/build_sources.go:814-862`):
    - Reject non-empty `b.dockerContext` when the target runtime is not `"docker"` (`if b.dockerContext != nil && strings.TrimSpace(*b.dockerContext) != "" && a.Spec.Runtime != "docker"`).
    - When `b.runtime != nil` switches away from `"docker"` to a native runtime (and `b.dockerContext` is nil/empty), clear `a.Spec.DockerContext = ""` (and `a.Spec.DockerfilePath = ""` if not supplied, matching how `buildSourceViewBase` / `generateBuildSourceEntry` expect clean native specs); symmetrically, when switching from a native runtime to `"docker"`, clear stale `a.Spec.BuildCommand = ""` if not supplied (matching `applyRuntimeChange` at `runtime_change.go:52-53`).
    - Reject non-empty `b.dockerfilePath` when switching to a non-docker runtime, and reject non-empty `b.buildCommand` when switching to `"docker"` (matching `CreateBuildSource`).
  - Surface impact: fixes MCP `update_build_source`, REST `PATCH /v1/build-sources/{id}`, and GraphQL `updateBuildSource` in one shared function.
- **Blast radius:** `lego/backend/internal/apps/build_sources.go` and `lego/backend/internal/apps/build_sources_test.go`. Orthogonal to `w34-routine/072` (pointer fields for explicit `""` clears on same-runtime edits).
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/apps/build_sources_test.go` asserting:
    1. A Docker build source created with `dockerContext` and `dockerfilePath` switches cleanly to `runtime: "go"` (with `buildCommand`) via `UpdateBuildSource` without requiring `dockerContext: ""`, clearing stale `DockerContext` / `DockerfilePath`.
    2. Passing a *non-empty* `git.dockerContext` alongside `runtime: "go"` (or on an already-native build source) still fails `400 bad request: git.dockerContext is only valid for the docker runtime`.
    3. Switching a Docker build source with `dockerContext` → `image` → `go` succeeds cleanly without tripping on stale `DockerContext`.
  - `cd lego/backend && go test ./internal/apps/... -run 'TestBuildSource'` passes.
  - Post-deploy live check: replay the repro on `bex-canary` and verify `update_build_source` transitions `docker` → `go` with `git.runtime == "go"` and empty `dockerContext`.
- **Unverified:** GraphQL `updateBuildSource` and the `docker → image → go` round-trip were verified by code inspection (`build_sources_graphql.go:254` delegates directly to `s.UpdateBuildSource`; `settleSourceSwitch` preserves `DockerContext`), alongside live MCP and REST reproductions.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `buildSettings`, `dockerContext`, `UpdateBuildSource`, and `buildSourcePatch` — `w34-routine/072` covers `opt("")` dropping explicit empty-string clears (`rootDir: ""`, `dockerfilePath: ""`, `dockerContext: ""`), `w34-routine/018` covers `image.ownerId`, and `w34-routine/237` covers `git.region`; zero items cover `buildSettings.apply` trapping Docker build sources with `dockerContext` on runtime switches even when `dockerContext` is omitted. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (`buildSettings.apply` at `:814-862` is unchanged between deployed pin `2b53f15d5bfa` and `origin/main` `1be1414916`).
- **Estimate:** ~25m

## Scope note (2026-12-08)

Commit `3d1b726143` ([`w36/m836`](../../../w36/done/m836/README.md)) switched `BuildSourceGitPatch` to pointer fields (`lego/backend/internal/apps/build_sources.go:1060-1062,1137-1138`), allowing explicit `dockerContext: ""` to clear `a.Spec.DockerContext` (Repro step 3). Remaining open here: `buildSettings.apply` (`build_sources.go:1070-1083`) still does not automatically clear stale `DockerContext` / `DockerfilePath` when `b.runtime != nil` switches `docker` -> native without resending `dockerContext: ""`.
