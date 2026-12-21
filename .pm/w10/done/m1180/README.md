# w10 · m1180 — A label meant to reach running pods in place, such as a region stamp or an environment move, never rolls a service

**Worker:** worker10 **Goal:** the operator's two stored-template holds work together, so a label bex applies in place never releases the deferred template values and never restarts a running service; tests cover the combined case for every workload kind and every bex-api backfill that writes to Apps. **Status:** done (code shipped in `9f1dc8d0b2`; production walk on pin `96819d121ef8`, 2026-12-21)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Audit every in-place label hold and the labels each must ignore — **DONE** | 30m | — |
| [t002](done/t002.md) | `keepStoredTemplate` compares while ignoring the in-place labels, so a label change releases no deferred value — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Upgrade tests cover the combined case for every workload kind, and every App-writing backfill has a reconcile test — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Production: an environment move of a disposable stale-template canary keeps its pod-template-hash — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, ~4h25m**.

## Definition of done

1. A stored template that lags deferred values, plus a region stamp or an environment move, keeps every deferred value and rolls no pod, for every workload kind (tests that fail when t002 is reverted).
2. On production, an environment move of a disposable stale-template service keeps its pod-template-hash and the running pod gains the label.
3. The comment at `deployment_projection.go:387-390` matches the behavior; `make test` in `lego/operator` and `go test ./...` in `lego/backend` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14), item 4; the verifier corrected the mechanism (a bex-api backfill, not the operator image) and widened the scope to environment moves.
- **Verified on production:** on 2026-12-12 bex-api's region backfill (`6cb8def5b3`, w10/m1020) stamped 33 Apps at 03:46:40–41Z and 27 of 43 tenant Deployments rolled at 03:46:41–03:47:19Z; the three Apps already in `virginia` did not. Nine `server_failed` facts (27 emails); downtime 6 s to 15m02s (metrics-prometheus). On 2026-12-05 19:46 an environment-id label rolled two services, one down 66 s.
- **Goal linkage:** [ADR082](../../../../docs/ADR082-persistent-disks.md) accepts Render's restart of a disk service on its own deploy, not on bex's; ADR018 § Maintenance runs records that bex announces none of its platform work, so an unintended restart reaches the customer unannounced.
- **Expected outcome:** bex's metadata changes stop restarting customer services; fewer "Service unavailable" emails that bex caused.
- **Why now:** the same bug class fired twice in eight days; the next environment move or label backfill repeats it.
- **Render parity task:** omitted. No REST, GraphQL, MCP or dashboard surface changes.

## Decisions

- **2026-12-21 — unblocked (verified evidence, `/loopx` worker).** Affects w10/m1180/t004 and t007. The gate `pin must carry 9f1dc8d0b2` holds: `git merge-base --is-ancestor 9f1dc8d0b2 96819d121ef8` succeeds, the newest pin on `origin/main` is `6397ec5ead` (`chore(deploy): pin platform images to 96819d121ef8`), and production's `bex-controller-manager` runs that pin's operator digest `sha256:86240ad8…` (1/1 ready). No gate remains. Next: t004 walks the environment move on a disposable stale-template Free web service in `bex-canary` and records its pod-template-hash before and after with the pin; then t007 closes the milestone.
