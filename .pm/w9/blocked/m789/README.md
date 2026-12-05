# w9 · m789 — A service with no instance able to serve answers Render's 502 tagged `no-deploy`

**Worker:** worker9 **Goal:** when the activator answers for a service with no instance able to serve — a failed or canceled first release, an awake service failing its health check during the readiness hold, or a first deploy still in progress — it returns Render's `502` tagged `X-Render-Routing: no-deploy` instead of `503` tagged `no-server`, unblocking the activator half of `w8/282` without waiting on a local cluster. **Status:** blocked (t001–t004 and t006–t008 done, shipped in `aa7c34f36d`; t005 and t009 wait for production to run it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Collect Render's `no-deploy` evidence (status, headers, and live body capture if a host in that state is reachable) — **DONE** | 30m | — |
| [t002](done/t002.md) | Activator: return `502` with `X-Render-Routing: no-deploy` for failed/canceled first releases and non-waking readiness holds; add tests — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Activator: align first-deploy-in-progress response with Render's `502` + `no-deploy` (parity-sufficient default) — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Amend ADR007 routing-tag table and ADR018; narrow `w8/blocked/282.md` to the Traefik no-endpoint half — **DONE** | 30m | t003 |
| [t005](t005.md) | Production verification on `bex-canary` (failed first deploy + awake health-check failure), then delete fixtures | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t005, t008 |

## Parked (2026-12-05, `/loopx w9`)

Implementation, Render evidence artifact (`docs/render-artifacts/no-deploy-response.md`), ADR007/ADR018/ADR029 amendments, parity audit, dead-helper cleanup (`firstDeploy*`, `notserving.Write`, `notserving.negotiate`), and the 60-case `TestNoDeployResponseMatrix` regression suite shipped in `aa7c34f36d` (`t001`–`t004` and `t006`–`t008` done; full operator `make test` and `make lint` green), and `.pm/w8/blocked/282.md` is narrowed to the Traefik no-endpoint half. `t005` verifies a disposable failed-first-deploy service and an awake readiness-hold health-check failure in `bex-canary` once production's pin carries `aa7c34f36d`, then `t009` closes the milestone.

## Definition of done

On production, both a service whose first deploy failed (or was canceled) and an awake service routed through the activator whose only instance is failing its health check (readiness hold, not in a cold-start wake) answer `502` with `X-Render-Routing: no-deploy`, and a service whose first deploy is still in progress answers the same `502` + `no-deploy` (unless the user signs off keeping the `w4/m235` `503` page). Cold-start wakes (`503` + `hibernate-pending-wake`), suspended hosts (`503` + `suspend*`), and maintenance mode (`503`) keep their status codes and headers unchanged. ADR007 and ADR018 match the shipped behavior, and `.pm/w8/blocked/282.md` is narrowed to the Traefik no-endpoint half so there is no duplicate ownership.

## Open decisions (recorded as recommendations, not user decisions)

- **First deploy in progress (`t003`):** Render's troubleshooting guide lists "Your service has never had a successful deploy" under `502 Bad Gateway` and does not separate an in-progress first deploy from a failed one. Following ADR008 Render parity first and `AGENTS.md` ("Never park parity work on an optional decision: ship the parity-sufficient choice and file variants as follow-ups"), `t003` implements `502` + `X-Render-Routing: no-deploy`. **Still open:** if the user prefers to keep `w4/m235`'s branded `503` polling page while a first deploy is building, that is a divergence requiring explicit user sign-off in `docs/ADR018/`.
- **Narrowing `w8/blocked/282.md` (`t004`):** splits out cases 2 and 3 and fix 2 (purely activator changes that do not need a local cluster) from `w8/282`, leaving `w8/282` parked solely on the Traefik no-endpoint half (fix 1) behind its cluster gate.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (one aspect of Render parity: edge responses for non-serving services, 2026-12-04, verified against `origin/main@6784a93064` on 2026-12-05), item 2; split from [w8/282](../../../w8/blocked/282.md). Compare `lego/operator/cmd/activator/main.go:211-297`, `docs/ADR007-restart-suspend-and-resume.md:74-106`, and [Render Troubleshooting your deploy](https://render.com/docs/troubleshooting-deploys).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** services with no live instance to serve stop masquerading as `503` + `no-server` (or retryable wake `503`) at the activator and instead emit Render's `502` + `X-Render-Routing: no-deploy`, matching what Render documents and what external monitoring/routing clients expect.
- **Why now:** the activator half of `w8/282` requires no local cluster and was only parked because it was bundled with Traefik no-endpoint routing (fix 1) and an unresolved first-deploy-in-progress choice, violating `AGENTS.md`'s rule against parking parity work on optional decisions; `w8/282` also assumed `no-server` instead of Render's `no-deploy`.
- **Render parity closing task:** included, because tenant-visible edge responses change across multiple failure/lifecycle states; REST, GraphQL, MCP, and dashboard surfaces must be checked for any stale wording or assumptions about first-deploy/unready 503 responses.
