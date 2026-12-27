# w22 · m1227 — bex-api refuses to start without its control-plane database, and `api mcp-stdio` is gone

**Worker:** worker22 **Goal:** one bex-api, the one production runs, so no request is ever served with authorization off because a variable is missing. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Delete `api mcp-stdio`, and refuse the argument — **DONE** | 40m | — |
| [t002](done/t002.md) | Give the three scripts that start bex-api without a database one of their own — **DONE** | 1h10m | t001 |
| [t003](done/t003.md) | Refuse to start without `BEX_CP_DB_URI` — **DONE** | 40m | t001, t002 |
| [t004](done/t004.md) | Delete the restart path only this mode reached — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Correct the documents that call the database optional — **DONE** | 25m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 10m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 20m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

Total: **9 tasks, ~4h20m**.

## Definition of done

1. Without `BEX_CP_DB_URI` the process exits non-zero and names the variable before it opens a listener.
2. `api mcp-stdio`, `BEX_MCP_STDIO=1` and any unknown argument exit non-zero with a sentence that says what to do.
3. `apps.Restart` has one path. `requireDomainTraffic` is still there, with a test for an App with no row while the store is on.
4. The backend suite passes. `logs-verify.sh`, `secrets-verify.sh` and `auth-obs-e2e.sh` start bex-api with a database, and each passes or names the item that owns its open cluster run.
5. On a production pin that carries this, both bex-api pods are Ready with 0 restarts.

## What verification found (2026-12-26, at `d6f5f347ab`)

- Every production Deployment that needs the variable has it, and `scripts/dev-env.sh` sets it. Only `mcp-stdio` and three scripts run without it. No document promises self-hosting without a database.
- The proposal first asked to delete about 270 nil-store checks. That was cut. By rule about 150 of 290 could go, but they are three-line guards that answer 503 or 404 and hold no second behavior, and 1,653 tests in 549 files build a service without a store. They would need a fake of a 31-method interface.
- `requireDomainTraffic` was on the list to delete. It protects a live case: see t004.

## Triage (2026-12-26, at `fff9265e03`)

The premise holds, so this is work, but it was parked before any code: the dispatch found 15 GiB free on worker22's host, and a Go change cannot pass the pre-push gate there.

- The stdio mode is still there: `MCPStdio` at `cmd/api/config.go:70, 477`, read again at 491, 548, 576, 634, and at `main.go:396, 501, 729, 1035`; `RunStdioToolset` and `RunStdio` at `internal/api/server.go:3302, 3321`.
- The trap holds: `main.go:288` matches only `migrate-container-policy` before serving, and `runCommand` (`main.go:815`) the rest, so an unknown argument serves.
- `config.go:670` refuses a missing `BEX_OPENFGA_URL` only when `cpOn`. `startOpsRoleServer` is at `main.go:1965`, called at 506.
- `apps.Restart` keeps its second path at `internal/apps/service.go:5644`; `actioncaps.go:167`, `events/service.go:457` and `webhooks/service.go:225` as t004 says. `requireDomainTraffic` is at `domains.go:425`, `managedDomainClaims` at 1035.
- No workflow, nothing in `infra/`, `dashboard/` or `lego/cli` names `mcp-stdio` or `BEX_MCP_STDIO`. Outside the backend only `scripts/logs-verify.sh:205, 382`, `lego/README.md:32` and the five ADRs t005 lists do.
- Line numbers in the tasks moved a little: `main.go:720, 1026` are 729, 1035; `server.go:3280` is 3302; `service.go:5650` is 5644; `auth-obs-e2e.sh:349` is 352; `dev-env.sh:842` is 852.

### Plan on resume

1. Check `df -h /System/Volumes/Data` shows more than 20 GiB free. If not, park again with the same gate.
2. Work t001 to t005 in order. Test with `go test` on `./cmd/api/`, `./internal/api/`, `./internal/apps/`, `./internal/events/` and `./internal/webhooks/`. t002's script runs need the mock cluster (`scripts/mock-cluster.sh`) and the Postgres `scripts/backend-test-deps.sh` starts, which also use this disk. t004 step 2 reads production through `scripts/ops/fetch-app-kubeconfig.sh`.
3. t006 runs Render's local MCP server against this workstream's `dev-N` stack. t007 and t008 as written.
4. Ship the code with its board moves through the gate. Then park again for w22/m1227/t009 with ``pin must carry `<sha>` `` naming the pushed commit, as its own `docs(pm)` ship.

## Unblocked (2026-12-27)

- **Affected:** w22/m1227/t001 to w22/m1227/t009.
- **Source:** verified finding. `df -h /System/Volumes/Data` on worker22's host shows 87 GiB free, over the 20 GiB the pre-push gate wants; the user freed the space themselves.
- **Behavior and scope:** unchanged. The plan on resume and the 2026-12-26 triage stand; their line numbers are re-checked against current main as each task starts.
- **Remaining gates:** none before the code ships. w22/m1227/t009 then waits for a production pin that carries it.
- **Next:** work w22/m1227/t001 to w22/m1227/t008 in order, ship, then park for w22/m1227/t009 with ``pin must carry `<sha>` ``.

## Decision record (2026-12-27): the code shipped

- **Affected:** w22/m1227/t001 to w22/m1227/t008 (done), w22/m1227/t009 (gated).
- **What was done.** Shipped in `84d53cc139`: bex-api refuses to start without `BEX_CP_DB_URI` and serves no stdio MCP; `apps.Restart` has one path; the three scripts start a database of their own (`auth-obs-e2e.sh` passes on the mock cluster; `logs-verify.sh`'s run is [w22/146](../../blocked/146.md), `secrets-verify.sh`'s [w36/023](../../../w36/blocked/023.md)); Render's own stdio MCP server ran against bex, recorded in ADR025 and ADR018. `main`'s gocyclo exception is gone (41).
- **Remaining gate:** production's pin must carry `84d53cc139`. `/loopx` resumes this milestone when the pin carries it, with nobody touching the board.
- **Next:** w22/m1227/t009. On that pin, check that both bex-api pods are Ready with 0 restarts (Definition of done 5), then close the milestone.

## Decision record (2026-12-27): production's pin carries the code, the milestone closes

- **Affected:** w22/m1227/t009.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images` on `origin/main`, `d5d63b6d1e`, pins `0b50592a0e70`, and `git merge-base --is-ancestor 84d53cc139 0b50592a0e70` succeeds. Production's `bex-api` runs that pin's digest (`sha256:0c7574f7…`, `deploy/gitops/base/bex.yaml`), on pods started at 19:11:50Z and 19:12:00Z.
- **What was done.** The milestone moves from `blocked/` straight to `done/`, because the check ran in the same sitting. w22/m1227/t009 found definition-of-done point 5 holds: at 19:47Z both pods were Ready with 0 restarts, and neither had logged a panic or an error-level line. Points 1 to 4 were re-checked on `origin/main` (`ae1154ecef`). The evidence is in [t009](done/t009.md).
- **Remaining gate:** none.

## Not in this milestone

- The 503 and 404 guards. Remove them when a package is edited for another reason.
- The log reads without Loki (`internal/logs`), which the code also calls "store-less".

## Assumption to confirm

Nobody outside this repository launches `api mcp-stdio`. It needs a kubeconfig with write access to the cluster, and the 2026-12-26 reading found no user but `logs-verify.sh`. If the user wants to keep it, it must get an identity and open the database, which is a larger change than this milestone.

## Source + Goal linkage

- **Source:** `/pm-brainstorm deletion and cleanup, simplification opportunities` 2026-12-26, item 2, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request.
- **Goal linkage:** Postgres is the source of truth ([ADR003](../../../../docs/ADR003-control-plane.md)) and tenants stay isolated ([ADR012](../../../../docs/ADR012-auth.md)).
- **Expected outcome:** a deployment that loses the variable fails its rollout and leaves the old pods serving, where today the new pods would start and serve without rows, audit or, with OpenFGA also missing, authorization.
- **Why now:** every feature since w1/m9 has had to answer "and without a database?", and three scripts test a server that production does not run. The self-host release train ([ADR058](../../../../docs/ADR058-release-engineering.md)) has not launched, so nobody has to migrate.
- **Render parity:** included, for the MCP transport that goes away.
