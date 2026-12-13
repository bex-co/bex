# w33 · m973 — Switching a service or build source off Docker leaves no Docker settings behind, and MCP can switch a runtime

**Worker:** worker33 **Goal:** Render's documented runtime change works on every surface. A service or build source moved from `docker` to a native runtime keeps no `dockerfilePath` or `dockerContext`, a switch back starts from Render's defaults, a build source's switch is never refused over a context the caller did not resend, and MCP `update_service` can switch a runtime. **Status:** done (t001–t003, t005–t007 shipped in `d1012d94a2`; t004 replayed the definition of done on production pin `d78ccf58f0d6`, 2026-12-11)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A service switched from Docker to a native runtime drops its Docker settings — **DONE** | 35m | w33/m972/t001 |
| [t002](done/t002.md) | A build source switched off Docker drops its Docker settings instead of refusing — **DONE** | 25m | — |
| [t003](done/t003.md) | MCP `update_service` takes `runtime` — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Replay the definition of done on production — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Eight tasks, 190m (3h10m).

## Definition of done

1. After a `docker` → native switch on REST `PATCH`, GraphQL `setRuntime`, MCP `update_service` or the dashboard's Runtime section, no read returns `dockerfilePath` or `dockerContext`. A clear sent in the same `PATCH` is accepted, and a later switch back to `docker` reads Render's defaults (`./Dockerfile`, the root directory) unless the caller sends values.
2. A Docker build source with a `dockerContext` switches to a native runtime on REST, GraphQL and MCP without resending `dockerContext: ""`, and keeps no Docker settings.
3. MCP `update_service` accepts `runtime` with REST `PATCH`'s validation and undeployed-changes semantics, and `TestUpdateServiceMatchesRESTPatchFieldForField` covers it.
4. Replayed on production in `bex-canary` with disposable fixtures, deleted afterwards. `go test ./...` in `lego/backend` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (build and start settings follow the runtime), item 2, 2026-12-10, filed by `/pmx them all to w33`. It absorbs:
  - [w34-routine/401](source-401.md);
  - [w34-routine/289](source-289.md);
  - the `runtime` half of [w34-routine/287](../../../w34-routine/done/287.md) (`/qa-find-bugs-mcp w31`, 2026-11-29 to 2026-12-02).
- **Verified on `origin/main` `6c60587d96`** with throwaway tests in an isolated worktree, not committed:
  - REST `PATCH {"serviceDetails":{"runtime":"node",…}}` on a `docker` service answers 200 and keeps `dockerfilePath` and `dockerContext`. The same `PATCH` carrying `"dockerfilePath":""` answers `400 dockerfile path only applies to a Dockerfile-built service`.
  - `applyRuntimeChange` (`lego/backend/internal/apps/runtime_change.go:59-67`) clears native commands only on the way to `docker`.
  - A Docker build source with `dockerContext` refuses `UpdateBuildSource{runtime: "go"}` with `git.dockerContext is only valid for the docker runtime` (`build_sources.go:1080`). Since w36/m836 (`3d1b726143`), the switch succeeds when the caller also sends `dockerContext: ""`. So the bug is narrower than 289's title: the switch is refused only when the caller omits the clear.
  - MCP `update_service` with `runtime` answers `unexpected additional properties ["runtime"]`.
- **Render:**
  - "You can change a service's runtime after creation (except for static sites)" ([blueprint-spec](https://render.com/docs/blueprint-spec)). [native-runtimes](https://render.com/docs/native-runtimes), "Changing a service's runtime", gives the dashboard path (the dialog asks for "build and start commands (unless you're using Docker)"), the API path (`serviceDetails.runtime`) and the Blueprint path. All were read 2026-12-10, and the changelog entry is dated 2024-05-24 (`docs/render-artifacts/render-changelog.md`).
  - What happens to the old settings is not stated. Render's read model (`envSpecificDetails`, a `oneOf` of Docker and native details) cannot show Docker settings on a native service, and bex's own Blueprint sync already clears them (`TestBlueprintSyncOffADockerfileBuildClearsItsSettings`). The defaults on a switch back are Render's: `dockerfilePath` "Defaults to './Dockerfile'" (pinned OpenAPI `dockerDetailsPOST`), `dockerContext` defaults to the root directory (Blueprint spec).
  - Render's MCP server has no update tool (`update_web_service` answers "not supported"). ADR018's MCP column scores whether a capability can be reached over MCP, and bex's `update_service` is the bex tool that mirrors REST `PATCH`.
- **Decision state:** clearing the old runtime's settings on a switch is the proposal's recommendation under ADR008 Render parity first, following Render's read model and bex's own Blueprint sync. It is not a user decision, and no sign-off is open.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 row](../../../../docs/ADR018/services-lifecycle.md) "Runtime, build strategy + Root Directory".
- **Expected outcome:** a documented Render capability works on every surface without hidden settings that come back later.
- **Why now:** a build source's switch is refused today, and a service's switch keeps hidden Docker paths that return on a switch back. [w33/025](../../done/025.md) changes the same transition code, so it follows this milestone.
- **Render parity:** included, because runtime changes on REST, GraphQL, MCP and the dashboard change.
- **Left in w34-routine:** 287's `cacheProfile` half.

## Unblock record, 2026-12-11

- **Affected:** w33/m973/t004, then t008.
- **Source:** verified evidence. The newest pin on `origin/main` is `chore(deploy): pin platform images to d78ccf58f0d6` (`f9e7562b1b`), and `git merge-base --is-ancestor d1012d94a2 d78ccf58f0d6` succeeds. Production's `bex-api` Deployment has rolled out, and both pods run that pin's operator digest `sha256:adc568b5a07e5077711978d2d9921fde3f173bbbb1562523b280f6265dac9769`. The dashboard pod runs the pin's dashboard digest `sha256:93a317f766e0643606d000df6f0dd634dc9fb058714b8f00b35f5d3b6b119efb`.
- **Remaining gates:** none. The `pin must carry` gate has cleared.
- **Next:** t004 replays the definition of done in `bex-canary` as the QA user with disposable fixtures and deletes them. t008 closes the milestone if every surface answers as the definition of done says.

## Production replay, 2026-12-11

On 2026-12-11, production pin `d78ccf58f0d6` contained `d1012d94a2`. Both `bex-api` pods ran the pin's operator digest and the dashboard pod ran its dashboard digest. The replay ran in `bex-canary` as the QA user, with a key minted for the run, on six Free fixtures, all disposable. Three Docker web services were created over REST from `bex-co/bex` with `dockerfilePath: examples/hello-go/Dockerfile` and `dockerContext: examples/hello-go`: `qa-20261211-m973-rest` (`srv-dce1ge2buk7s73c6gou0`, disposable), `qa-20261211-m973-mcp` (`srv-dce1ge2buk7s73c6gp00`, disposable) and `qa-20261211-m973-gql` (`srv-dce1gfn5dvns739btsmg`, disposable, Docker Command `/app`). Three Docker build sources were created over MCP with the same path and context: `qa-20261211-m973-bds-rest` (`bds-dce1h1abuk7s73c6gp40`, disposable), `qa-20261211-m973-bds-gql` (`bds-dce1h5v5dvns739btssg`, disposable) and `qa-20261211-m973-bds-mcp` (`bds-dce1h2qbuk7s73c6gp60`, disposable).

| DoD | Check | REST | GraphQL | MCP |
| --- | --- | --- | --- | --- |
| 1 | Switch a Docker service to `node` with `npm ci` / `npm start` | `PATCH` → `200`, `envSpecificDetails` holds only `buildCommand`, `preDeployCommand`, `startCommand` | `setRuntime(runtime: "node")`, sent as the dashboard's `SetRuntime` document on the fixture with a Docker Command → `dockerfilePath ""`, `dockerContext ""`, builder `native` | `update_service` with `runtime`, `buildCommand`, `startCommand` → no Docker field |
| 1 | Read each switched service | `GET`: no `dockerfilePath` or `dockerContext` | `service`: both `""` | `get_service`: as REST |
| 1 | A clear in the same body | `PATCH ?dryRun=true` with `dockerfilePath: ""` and `dockerContext: ""` → `200` | — | — |
| 1 | A non-empty value beside `node` | `dockerfilePath` → `400 dockerfile path only applies to a Dockerfile-built service`; `dockerContext` → `400 docker context only applies to a Dockerfile-built service`. `GET` still reads the old Docker settings | — | `dockerfilePath` → `isError`, same sentence |
| 1 | Switch back to `docker` (`dryRun`) | `PATCH ?dryRun=true {"runtime":"docker"}` → `./Dockerfile`, `.` on the REST and GraphQL fixtures | — | `update_service` `dryRun` → `./Dockerfile`, `.` |
| 2 | Switch a Docker build source to `go` with `go build .` and no clear | `PATCH /v1/build-sources/{id}` → `200`, no Docker field | `updateBuildSource` → `dockerfilePath` and `dockerContext` `null` | `update_build_source` → no Docker field |
| 2 | A non-empty `dockerContext` beside `go` | `400 git.dockerContext is only valid for the docker runtime`, nothing written | same sentence, nothing written | `isError`, same sentence |
| 3 | `runtime` over MCP | — | — | `dryRun: true` previews the switch and writes nothing. `runtime` alone answers `native runtime node requires startCommand`, word for word REST's `400` |

Each switched source read the same on the other two surfaces. The MCP build source switched back to `docker` reads `dockerContext: .` and no `dockerfilePath`, Render's default Dockerfile. The production dashboard bundle's `SetRuntime` mutation selects `buildCommand`, `startCommand`, `dockerfilePath` and `dockerContext`. The Runtime section itself was not driven in a browser, because the Playwright MCP server did not start in this session. Every fixture was deleted (`204`, then `GET` `404`), and the workspace lists no build source and only the services it held before. The key was revoked and the session logged out.

One create of the GraphQL build source answered `CONFLICT: name "bds-dce1h1v5dvns739btsqg" is already in use`, naming an id it had just minted. `bex-api` logged the control-plane reconciler creating that App first. The retry succeeded, and the failed id answers `404`. That is a create race outside this milestone, filed as [w33/029](../../029.md).

On `5a55fc3762`, `go test ./...` in `lego/backend` passes and `make lint` reports 0 issues.
