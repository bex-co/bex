# w33 · m973 — Switching a service or build source off Docker leaves no Docker settings behind, and MCP can switch a runtime

**Worker:** worker33 **Goal:** Render's documented runtime change works on every surface. A service or build source moved from `docker` to a native runtime keeps no `dockerfilePath` or `dockerContext`, a switch back starts from Render's defaults, a build source's switch is never refused over a context the caller did not resend, and MCP `update_service` can switch a runtime. **Status:** blocked (t001–t003, t005–t007 done in `d1012d94a2`; t004 replays the definition of done on production once its pin carries that commit)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A service switched from Docker to a native runtime drops its Docker settings — **DONE** | 35m | w33/m972/t001 |
| [t002](done/t002.md) | A build source switched off Docker drops its Docker settings instead of refusing — **DONE** | 25m | — |
| [t003](done/t003.md) | MCP `update_service` takes `runtime` — **DONE** | 30m | t001 |
| [t004](t004.md) | Replay the definition of done on production | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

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
  - the `runtime` half of [w34-routine/287](../../../w34-routine/287.md) (`/qa-find-bugs-mcp w31`, 2026-11-29 to 2026-12-02).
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
