# w22 · m1227 — bex-api refuses to start without its control-plane database, and `api mcp-stdio` is gone

**Worker:** worker22 **Goal:** one bex-api, the one production runs, so no request is ever served with authorization off because a variable is missing. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Delete `api mcp-stdio`, and refuse the argument | 40m | — |
| [t002](t002.md) | Give the three scripts that start bex-api without a database one of their own | 1h10m | t001 |
| [t003](t003.md) | Refuse to start without `BEX_CP_DB_URI` | 40m | t001, t002 |
| [t004](t004.md) | Delete the restart path only this mode reached | 20m | t003 |
| [t005](t005.md) | Correct the documents that call the database optional | 25m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 10m | t006 |
| [t008](t008.md) | Test coverage | 20m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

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

## Not in this milestone

- The 503 and 404 guards. Remove them when a package is edited for another reason.
- The log reads without Loki (`internal/logs`), which the code also calls "store-less".

## Assumption to confirm

Nobody outside this repository launches `api mcp-stdio`. It needs a kubeconfig with write access to the cluster, and the 2026-12-26 reading found no user but `logs-verify.sh`. If the user wants to keep it, it must get an identity and open the database, which is a larger change than this milestone.

## Source + Goal linkage

- **Source:** `/pm-brainstorm deletion and cleanup, simplification opportunities` 2026-12-26, item 2, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request.
- **Goal linkage:** Postgres is the source of truth ([ADR003](../../../docs/ADR003-control-plane.md)) and tenants stay isolated ([ADR012](../../../docs/ADR012-auth.md)).
- **Expected outcome:** a deployment that loses the variable fails its rollout and leaves the old pods serving, where today the new pods would start and serve without rows, audit or, with OpenFGA also missing, authorization.
- **Why now:** every feature since w1/m9 has had to answer "and without a database?", and three scripts test a server that production does not run. The self-host release train ([ADR058](../../../docs/ADR058-release-engineering.md)) has not launched, so nobody has to migrate.
- **Render parity:** included, for the MCP transport that goes away.
