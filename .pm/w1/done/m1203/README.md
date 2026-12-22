# w1 · m1203 — A service's port is set only through `PORT` on REST, GraphQL and MCP too, as on Render

**Worker:** worker1 **Goal:** no API surface takes an explicit port, every refusal says to set `PORT`, and a service that already has a configured port keeps serving on it. **Status:** done (2026-12-22)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Drill: a configured port keeps serving with no write, and `PORT` overrides it, for a native, a Docker private and a web image service — **DONE** | 45m | — |
| [t002](done/t002.md) | REST, GraphQL and MCP refuse an explicit port with one named 400 — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Blueprint export of a configured-port service names `PORT`, and a reserved port can still be corrected — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Tool descriptions, the CLI's skills pack, three scripts and four records say `PORT` — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Production check in `bex-canary` — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t004 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t005, t007, t008 |

Total: **9 tasks, about 5h45m**.

## Approach

- **No data moves.** `App.spec.port` and `spec.portMode` stay as stored, and the operator keeps honoring them. Only new writes are refused. So no workspace's service needs a hand write, and none of this depends on moving a port into a `PORT` variable. If t001 shows a case where that is not enough, stop and park the milestone with that case as the gate.
- **What stays accepted on an update**, as the retired spin-down window does (w1/m1124, `checkIdleTTL`): the port the service already has, which changes nothing today (`portUnchanged`), so a client that sends back what it read keeps working; and `0`, which clears a configured port and is the way back to Render's behavior.
- **What is refused:** any other port on an update, and any port on a create.
- **Reads do not change:** `port`, `openPorts`, `internalAddress`, `configuredPort` and `portConfigured`.
- **Ship order matters.** After the refusal is on production nobody can create a configured-port service there, so t005's fixtures are created before t002's code is pushed.

## Definition of done

1. REST create and PATCH (`port` and `serviceDetails.port`), GraphQL `createService(port:)` and `setPort`, and MCP `create_web_service.port` and `update_service.port` refuse an explicit port with the same 400, dry runs included, and the message says to set the `PORT` environment variable.
2. A native, a Docker private and a web image service with a configured port each keep serving on it through a restart, a new deploy and an unrelated settings change (t001's drill).
3. On production, in `bex-canary`, services configured with a port before the change still serve on it after the pin, and the three surfaces refuse a new one.
4. ADR018's Configured service port restrictions section and Open ports row record the fields as retired, with no unsigned divergence left.

## Source + Goal linkage

- **Source:** promoted from inbox note [w1/291](../291.md), filed from [w1/m1128](../m1128/README.md) t005 (Render parity).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's API and `render.yaml` have no port field; a service sets `PORT` ([render.com/docs/web-services](https://render.com/docs/web-services)).
- **Expected outcome:** one way to set a port on every surface, and one unsigned divergence fewer in ADR018.
- **Why now:** the dashboard stopped sending a port in w1/m1128, so the API fields are the last writers. Each new configured-port service is one more to keep compatible.
- **Render parity included:** three API surfaces change what they accept.

## Unblocked 2026-12-22 (`/pm unblock`, verified evidence)

- **Affects:** t005, then t009. **Source:** the gate `pin must carry 1bbafa8467` cleared by itself; no decision was needed.
- **Evidence:** pin `d5815b32e711` descends from `1bbafa8467` (`git merge-base --is-ancestor`), and production rolled to it at 2026-12-22T15:41Z ([w1/m1201](../m1201/README.md) t007).
- **Next:** walk t005 on its two Free fixtures, delete them, then close with t009.

## Closed 2026-12-22

Each definition-of-done line holds: 1 by `TestConfiguredPortContractAcrossSurfaces` and t005's calls on production; 2 by [t001](done/t001.md)'s drill; 3 by [t005](done/t005.md), for the native and web image kinds (the private kind stands on t001, as t005 planned); 4 by [ADR018 § Configured service port restrictions](../../../../docs/ADR018/services-lifecycle.md#configured-service-port-restrictions) and its Open ports row.
