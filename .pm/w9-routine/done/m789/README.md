# w9-routine · m789 — A service with no instance able to serve answers Render's 502 tagged `no-deploy`

**Worker:** worker9 **Goal:** when the activator answers for a service with no instance able to serve — a failed or canceled first release, an awake service failing its health check during the readiness hold, or a first deploy still in progress — it returns Render's `502` tagged `X-Render-Routing: no-deploy` instead of `503` tagged `no-server`, unblocking the activator half of `w8-routine/282` without waiting on a local cluster. **Status:** done (all 9 tasks complete; verified on production pin `03b4d9db9a16`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Collect Render's `no-deploy` evidence (status, headers, and live body capture if a host in that state is reachable) — **DONE** | 30m | — |
| [t002](done/t002.md) | Activator: return `502` with `X-Render-Routing: no-deploy` for failed/canceled first releases and non-waking readiness holds; add tests — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Activator: align first-deploy-in-progress response with Render's `502` + `no-deploy` (parity-sufficient default) — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Amend ADR007 routing-tag table and ADR018; narrow `w8-routine/blocked/282.md` to the Traefik no-endpoint half — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Production verification on `bex-canary` (failed first deploy + awake health-check failure), then delete fixtures — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t005, t008 |

## Parked (2026-12-05, `/loopx w9-routine`)

Implementation, Render evidence artifact (`docs/render-artifacts/no-deploy-response.md`), ADR007/ADR018/ADR029 amendments, parity audit, dead-helper cleanup (`firstDeploy*`, `notserving.Write`, `notserving.negotiate`), and the 60-case `TestNoDeployResponseMatrix` regression suite shipped in `aa7c34f36d` (`t001`–`t004` and `t006`–`t008` done; full operator `make test` and `make lint` green), and `.pm/w8-routine/blocked/282.md` is narrowed to the Traefik no-endpoint half. `t005` verifies a disposable failed-first-deploy service and an awake readiness-hold health-check failure in `bex-canary` once production's pin carries `aa7c34f36d`, then `t009` closes the milestone.

## Unblocked (2026-12-06, `/loopx w9-routine`)

- **Affected:** `w9-routine/m789` (`t005`, `t009`).
- **Source:** verified evidence (auto-cleared pin gate).
- **Finding:** production pin `03b4d9db9a16` (`e95d07769d`, `chore(deploy): pin platform images to 03b4d9db9a16`) carries `aa7c34f36d` (`git merge-base --is-ancestor aa7c34f36d 03b4d9db9a16` succeeds). Live pods in `bex-system` (`bex-controller-manager`, both `bex-activator` pods, both `bex-static-server` pods, and both `bex-api` pods) all run the pinned `ghcr.io/bex-co/bex-operator@sha256:ffd484410538…` image (started 2026-12-06T00:24–00:25Z). No user decision was needed.
- **Next:** execute `t005` (live production verification in `bex-canary` for failed first deploy and awake readiness hold) and `t009` (closeout).

## Closed (2026-12-06, `/loopx w9-routine`, production pin `03b4d9db9a16`)

`t005` passed on production pin `03b4d9db9a16` (`e95d07769d`, running `bex-operator@sha256:ffd484410538…`): in `bex-canary`, a disposable failing-first-deploy web service (`loopx-w9-m789-fail`, `srv-dcabjrfi7qhs73e4ttv0`) answered all 12 `GET`/`HEAD`/`POST` × `Accept` combinations while building (`build_in_progress`, `App.status.phase=Building`) and again after failing (`build_failed`, `App.status.phase=Failed`, `activeRevision=""`) with `502`, `x-render-routing: no-deploy`, `cache-control: no-store`, `content-type: text/plain; charset=utf-8`, `x-content-type-options: nosniff`, `content-length: 12`, no `Retry-After`, `Bad Gateway\n` on `GET`/`POST`, and `0` bytes on `HEAD`; a disposable controllable health-check web service (`loopx-w9-m789-hc`, `srv-dcabk5j8jh7s7381nd60`) served `200`, then failed `/health` (`POST /health 500`), dropped to `readyReplicas=0`, moved its Ingress backend to the activator alias while `App.status.phase=Running` / `activeRevision=rev-1` (no `wake-started`), and answered all 12 matrix combinations with the same `502` + `x-render-routing: no-deploy` and no `Retry-After`. Sibling states remained unchanged: suspending `loopx-w9-m789-hc` answered `503` + `x-render-routing: suspend-by-user` (256-byte HTML, no `Retry-After`, no `Cache-Control`), and waking the existing hibernated Free service `qa-20261123-w8-412-node` (`srv-dc1taj7qbg1c739j1eeg`) with `Accept: text/html` answered `503` + `x-render-routing: hibernate-pending-wake` + `retry-after: 5`. Both disposable services were deleted (`204` → `GET` `404`), and the QA session was revoked. `t009` closed the milestone.

## Definition of done

On production, both a service whose first deploy failed (or was canceled) and an awake service routed through the activator whose only instance is failing its health check (readiness hold, not in a cold-start wake) answer `502` with `X-Render-Routing: no-deploy`, and a service whose first deploy is still in progress answers the same `502` + `no-deploy` (unless the user signs off keeping the `w4/m235` `503` page). Cold-start wakes (`503` + `hibernate-pending-wake`), suspended hosts (`503` + `suspend*`), and maintenance mode (`503`) keep their status codes and headers unchanged. ADR007 and ADR018 match the shipped behavior, and `.pm/w8-routine/blocked/282.md` is narrowed to the Traefik no-endpoint half so there is no duplicate ownership.

## Open decisions (recorded as recommendations, not user decisions)

- **First deploy in progress (`t003`):** Render's troubleshooting guide lists "Your service has never had a successful deploy" under `502 Bad Gateway` and does not separate an in-progress first deploy from a failed one. Following ADR008 Render parity first and `AGENTS.md` ("Never park parity work on an optional decision: ship the parity-sufficient choice and file variants as follow-ups"), `t003` implements `502` + `X-Render-Routing: no-deploy`. **Still open:** if the user prefers to keep `w4/m235`'s branded `503` polling page while a first deploy is building, that is a divergence requiring explicit user sign-off in `docs/ADR018/`.
- **Narrowing `w8-routine/blocked/282.md` (`t004`):** splits out cases 2 and 3 and fix 2 (purely activator changes that do not need a local cluster) from `w8-routine/282`, leaving `w8-routine/282` parked solely on the Traefik no-endpoint half (fix 1) behind its cluster gate.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (one aspect of Render parity: edge responses for non-serving services, 2026-12-04, verified against `origin/main@6784a93064` on 2026-12-05), item 2; split from [w8-routine/282](../../../w8-routine/done/282.md). Compare `lego/operator/cmd/activator/main.go:211-297`, `docs/ADR007-restart-suspend-and-resume.md:74-106`, and [Render Troubleshooting your deploy](https://render.com/docs/troubleshooting-deploys).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** services with no live instance to serve stop masquerading as `503` + `no-server` (or retryable wake `503`) at the activator and instead emit Render's `502` + `X-Render-Routing: no-deploy`, matching what Render documents and what external monitoring/routing clients expect.
- **Why now:** the activator half of `w8-routine/282` requires no local cluster and was only parked because it was bundled with Traefik no-endpoint routing (fix 1) and an unresolved first-deploy-in-progress choice, violating `AGENTS.md`'s rule against parking parity work on optional decisions; `w8-routine/282` also assumed `no-server` instead of Render's `no-deploy`.
- **Render parity closing task:** included, because tenant-visible edge responses change across multiple failure/lifecycle states; REST, GraphQL, MCP, and dashboard surfaces must be checked for any stale wording or assumptions about first-deploy/unready 503 responses.
