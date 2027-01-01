# w33 · m972 — A service stores only the build and start settings its runtime reads

**Worker:** worker33 **Goal:** a Docker, image or buildpack service never stores a native build command, a static site never stores Docker build settings, and MCP `create_web_service`/`create_cron_job` treat the other runtime's arguments as Render's tool does, so every read shows only the settings the service's runtime uses and every such service exports as a Blueprint. **Status:** done (t001–t003, t005–t007 shipped in `995d659f3e`; t004 replayed the definition of done on production pin `d78ccf58f0d6` on 2026-12-11)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Refuse a build command on a Dockerfile or buildpack service, at create and on every update — **DONE** | 35m | — |
| [t002](done/t002.md) | Refuse Docker build settings on a static site, whatever its build — **DONE** | 30m | — |
| [t003](done/t003.md) | MCP create tools read the other runtime's arguments as Render's tool does — **DONE** | 40m | t001 |
| [t004](done/t004.md) | Replay the definition of done on production — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Eight tasks, 205m (3h25m).

## Definition of done

1. A Dockerfile or buildpack service refuses a non-empty build command on REST `POST`/`PATCH /v1/services`, GraphQL `createService`/`setBuildCommand` and MCP `update_service`, with one sentence. No read (REST, GraphQL `service`, MCP `get_service`) shows a build command on such a service.
2. A static site refuses `dockerfilePath` and `dockerContext` on REST, GraphQL and MCP whether or not it has a build command, and every static site exports through MCP `generate_blueprint`, REST `POST /v1/blueprints/generate` and GraphQL `generateBlueprint`.
3. MCP `create_web_service` and `create_cron_job` with `runtime: docker` plus `buildCommand` and `startCommand` create a service that runs its Dockerfile's command and stores neither, as Render's tool does. With a native runtime, the Docker arguments are not stored. bex's own `runtime: image` extension keeps reading `startCommand` as the image's command.
4. The ADR018 "Runtime, build strategy + Root Directory" row records this, and records Render's REST answer to a mismatched `envSpecificDetails` as unmeasured.
5. Replayed on production in `bex-canary` with disposable fixtures, deleted afterwards. `go test ./...` in `lego/backend` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (build and start settings follow the runtime), item 1, 2026-12-10, filed by `/pmx them all to w33`. It absorbs [w34-routine/402](source-402.md) (create and update halves) and [w34-routine/386](source-386.md) (`/qa-find-bugs-mcp w31`, 2026-12-02).
- **Verified on `origin/main` `6c60587d96`** with throwaway tests in an isolated worktree, not committed:
  - `SetCommands(buildCommand)` on a `docker`/`dockerfile` service returns no error and stores `"echo dead"`. REST `PATCH {"serviceDetails":{"envSpecificDetails":{"buildCommand":…}}}` answers 200 and stores it.
  - `specFromCreate` stores a build command with `runtime: docker` and with `builder: buildpack`.
  - On a static site with no build (`runtime` and `builder` empty), `SetDockerContext("sub")` and `SetDockerfilePath("Dockerfile")` succeed and are stored. `checkDockerBuildSetting` (`lego/backend/internal/apps/settings_check.go:320-338`) checks only `runtime`/`builder`. `checkCommands` (`:437-450`) refuses a build command only on a prebuilt image.
  - `createWebServiceArgs{Runtime: "docker", BuildCommand: "npm ci", StartCommand: "npm start"}` creates a spec with `buildCommand "npm ci"`, and `startCommand "npm start"` as the Docker Command.
- **Render:**
  - The [deploys](https://render.com/docs/deploys) page says "You can't set a build command for services that use Docker", and Docker services start with the Dockerfile's `CMD` unless the **Docker Command** is set ([docker](https://render.com/docs/docker); both read 2026-12-10).
  - The [Blueprint spec](https://render.com/docs/blueprint-spec) lists `dockerCommand`, `dockerfilePath` and `dockerContext` as "specific to Docker-based services". Static sites set `buildCommand` and `staticPublishPath` and have no Docker fields.
  - The pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) makes `envSpecificDetailsPOST`/`PATCH` a `oneOf` of `dockerDetails*` (`dockerCommand`, `dockerContext`, `dockerfilePath`, `registryCredentialId`) and `nativeEnvironmentDetails*` (`buildCommand`, `startCommand`), and gives `staticSiteDetailsPATCH` no Docker fields.
  - Render's MCP server (`render-oss/render-mcp-server@11c519d`, `pkg/service/tools.go:318-402`, `validatedWebServiceRuntimeDetails`) reads only `dockerfilePath`, `dockerContext` and `dockerCommand` when `runtime` is `docker`, and only `buildCommand`/`startCommand` otherwise. The other runtime's arguments are never sent.
  - Render's CLI (`render-oss/cli` v2.43.0, `pkg/service/update.go:357-440`) builds `envSpecificDetails` from the service's runtime and refuses with "`--build-command and --start-command are only supported for native runtimes`" on a Docker service.
- **Decision state (the proposal's recommendation, under ADR008 Render parity first; not a user decision):**
  - MCP create ignores the other runtime's arguments, exactly as Render's tool does.
  - Every other write refuses, as Render's CLI and docs do.
  - Render's REST answer to a mismatched `envSpecificDetails` is unmeasured: no Render API key is available here. t005 records it as unmeasured under the same Render-access gate as [w33/023](../../blocked/023.md). If a capture shows Render's REST ignores these fields, REST should ignore them too.
- **Production (read-only, 2026-12-10):** none of production's 40 Apps stores a build command on a Docker, buildpack or image service, or Docker settings on a native service or static site. No data repair is needed.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); ADR006 keeps bex-api Render-compatible. AI-native: agents follow Render's tool description ("Required unless runtime is 'docker'") and pass both commands anyway.
- **Expected outcome:** no service stores a setting nothing runs, and Blueprint export stops failing with `503 BLUEPRINT_GENERATE_FAILED` "this is a bex bug" on static sites.
- **Why now:** cheap while production holds none of these values. [w33/027](../027.md) changes the same `checkCommands`, so this goes first. The [ADR018 row](../../../../docs/ADR018/services-lifecycle.md) "Runtime, build strategy + Root Directory" reads ✅ on all four surfaces while these writes succeed.
- **Render parity:** included, because create and update on REST, GraphQL and MCP change.
- **Coordination:** [w37/m971](../../../w37/done/m971/README.md) landed in `ba570958b9` while this was filed and changed the refusal order of `create_web_service`. t003 builds on it.
- **Left in w34-routine:** none of 402 or 386. 402's docker-to-native step is moot once t001 holds: no dead build command can be stored, and production holds none.

## Unblock record, 2026-12-11

- **Affected:** w33/m972/t004, then t008.
- **Source:** verified evidence. The newest pin on `origin/main` is `chore(deploy): pin platform images to d78ccf58f0d6` (`f9e7562b1b`), and `git merge-base --is-ancestor 995d659f3e d78ccf58f0d6` succeeds. Production's `bex-api` Deployment has rolled out, and both pods run that pin's operator digest `sha256:adc568b5a07e5077711978d2d9921fde3f173bbbb1562523b280f6265dac9769`.
- **Remaining gates:** none. The `pin must carry` gate has cleared.
- **Next:** t004 replays the definition of done in `bex-canary` as the QA user with disposable fixtures and deletes them. t008 closes the milestone if every surface answers as the definition of done says.

## Production replay, 2026-12-11

On 2026-12-11, production pin `d78ccf58f0d6` contained `995d659f3e`, and both `bex-api` pods ran its digest. The replay ran in `bex-canary` as the QA user, with a key minted for the run, on two Free fixtures created over REST: the Docker web service `qa-20261211-m972-docker` (`srv-dce1bc2buk7s73c6go7g`, disposable) from `render-examples/bun-docker`, and the static site `qa-20261211-m972-static` (`srv-dce1boabuk7s73c6gobg`, disposable) from `render-examples/express-hello-world`, publishing `.` with no build command. Every refusal below carries the same sentence on all three surfaces: "buildCommand only applies to a native runtime; a Dockerfile or buildpack build runs no build command", or "docker context / dockerfile path is not applicable to a static_site".

| DoD | Check | REST | GraphQL | MCP |
| --- | --- | --- | --- | --- |
| 1 | Create a Docker service with a build command | `POST /v1/services` (`runtime: docker`) → `400`, nothing created | `createService(dryRun: true)` with `runtime: docker`, `builder: dockerfile` and `builder: buildpack` → refused | (create drops it: row 3) |
| 1 | A build command on the Docker fixture | `PATCH` `envSpecificDetails.buildCommand` → `400` | `setBuildCommand` → refused | `update_service` → `isError` |
| 1 | Read the Docker fixture | `GET`: `envSpecificDetails` holds only `dockerCommand`, `dockerContext`, `dockerfilePath` | `service.buildCommand` `""` | `get_service`: as REST |
| 3 | Create with the other runtime's arguments (`dryRun: true`) | — | — | `create_web_service` and `create_cron_job` with `runtime: docker`, `buildCommand` and `startCommand` succeed: no build command, `dockerCommand` `""`, the Dockerfile's `CMD` runs. With `runtime: node` plus `dockerfilePath`, `dockerContext` and `dockerCommand`, only `buildCommand`/`startCommand` are kept. `runtime: image` keeps `startCommand` as the image's command (`dockerCommand`) |
| 2 | `dockerContext` and `dockerfilePath` on the static site, with no build command, then again after `PATCH buildCommand: yarn` | `PATCH` → `400` | `setDockerContext`, `setDockerfilePath` → refused | `update_service` → `isError` |
| 2 | Export the static site, before and after the build command | `POST /v1/blueprints/generate` → `200` | `generateBlueprint` → no errors | `generate_blueprint` → a `runtime: static` entry with `staticPublishPath: .` and no Docker field; the three manifests are byte-identical |

The Docker fixture exported too (`runtime: docker`, `dockerfilePath: ./Dockerfile`). The workspace listing held only the two fixtures afterwards, so neither the refused creates nor the dry runs wrote a service. Both fixtures were deleted (`204`, then `GET` `404`), the key was revoked and the session logged out. On `54d136b86f`, `make lint` reports 0 issues, and `go test ./...` in `lego/backend` passes except one unrelated `internal/sandbox` test, which passes on rerun (`TestTheHelpersRegistryEntryNamesTheCommandAndTheHelper`, a timing flake under full-suite load).
