# w9-routine · m850 — A web service's edge cache outlives any one tier pod: restarts, evictions and drains keep its keys HIT, as Render's CDN does

**Worker:** worker9 **Goal:** a web service's edge cache is no longer tied to any one of its two tier pods: a proxy restart in place, a deleted or evicted tier pod, and a drained node keep every warmed key answering `CF-Cache-Status: HIT` without a request to the app, and a purge or successful deploy issued while a tier pod is down is still honored when it returns. **Status:** done (t001–t005, t007, t008 in `f1493c14f6`; t006's production check passed on pin `9ec74c2746af` on 2026-12-08)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Amend ADR004 § Edge caching: the no-stale-entry invariant and the mechanism (emptyDir + handoff, not per-replica volumes) — **DONE** | 45m | — |
| [t002](done/t002.md) | A proxy restarted in place reloads its store, keeping only entries the current purge, revision and profile allow — **DONE** | 1h 30m | t001 |
| [t003](done/t003.md) | Hand every tier pod the current purge stamp, and give the tier a PodDisruptionBudget — **DONE** | 1h | t001 |
| [t004](done/t004.md) | A leaving replica hands its keys to the survivor, and an owner's miss reads a peer's copy before the app — **DONE** | 2h | t002 |
| [t005](done/t005.md) | Local drill: kill the proxy, delete a tier pod, drain its node; warmed keys stay HIT — **DONE** | 1h | t003, t004 |
| [t006](done/t006.md) | Production check on `bex-canary` and close ADR018 Edge caching difference (3) — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t008 |

## Definition of done

- On production, in `bex-canary`, a disposable paid web service with `origin-controlled-all` caching and N warmed keys keeps every key answering `CF-Cache-Status: HIT`, with zero new requests in the app's access log, after each of: (a) the proxy process in one tier pod is killed and restarts in place, (b) one tier pod is deleted, (c) the node under one tier pod is drained.
- A manual purge, and a successful deploy, issued while a tier pod is down or restarting, are honored when it returns: no entry filled before the purge or deploy is ever served again (`MISS` once, then `HIT`).
- The tier carries a PodDisruptionBudget (`maxUnavailable: 1`), so a drain never takes both replicas at once.
- `docs/ADR018/services-lifecycle.md`'s Edge caching row no longer lists difference (3), and `docs/ADR004-app-deployment.md` § Edge caching no longer says "A restarted proxy starts empty".

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-07; aspect: web-service edge caching), item 1, filed by `/pmx them to w9-routine`, read against `origin/main@bef57ed39c`.
  - [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md), Edge caching row: "(3) A tier pod that is restarted, evicted, OOM-killed or drained comes back empty, so the keys it owned miss and fill again; Render's CDN is not tied to a pod. (1) is `w4/742`; no item schedules (2) or (3)." It was the only parity difference in the whole ledger with no owner.
  - `lego/operator/internal/edgecache/edgecache.go:561` (`emptyDir`): "A process that restarts cannot know which purges it missed while it was down, so it starts empty". `New` calls it on every start (`edgecache.go:505`).
  - `lego/operator/internal/controller/edge_cache.go`: two replicas (`:83`), stores on an `emptyDir` (`:325`), preferred (not required) anti-affinity, and no PodDisruptionBudget. `annotateEdgeCacheTierPods` withholds the purge stamp from a pod created after the purge (`:439`). The operator has no `policy/poddisruptionbudgets` RBAC today.
  - Render: its edge cache is "powered by the same global CDN as Render static sites" ([web-service-caching](https://render.com/docs/web-service-caching), read 2026-12-07), and only a successful deploy, a manual purge and TTL expiry empty it.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): every customer-facing behavior matches render.com, and a divergence stands only with the user's sign-off in ADR018. Difference (3) has none.
- **Expected outcome:** node maintenance, a MachineHealthCheck replacement, an eviction or a proxy crash no longer empties part of a service's cache. The app sees no burst of refills for keys the cache already held.
- **Why now:** it is the only unscheduled parity difference in the ledger. On 2026-11-19, 0 of 27 production Apps had caching on (ADR004 § Edge caching, Resources and cost), so the storage mechanism can change before any customer's cache depends on it.
- **Decision state:** the mechanism (keep the per-replica `emptyDir`, reload on restart, hand keys off between peers) is the `/pm-brainstorm` **recommendation**, not a user decision. It rests on ADR008 and on Hetzner's limit of 16 volumes per server ([ADR082](../../../../docs/ADR082-persistent-disks.md), already consumed by Postgres, Key Value and service disks), which a per-replica volume would spend at two per caching service. t001 records persistent volumes as the alternative. Closing difference (3) is the parity default, so no sign-off is pending.
- **Render parity task:** omitted. The milestone changes the tier's internal storage and peering only. No REST, GraphQL, MCP or dashboard field, verb or copy changes, and t006 carries the ADR018 row update.

## Triage (2026-12-07)

**Work.** The premise held on `origin/main` `b037d3cf04`. `New` emptied the store on every start (`edgecache.go:505`, `emptyDir` at `:564`). `annotateEdgeCacheTierPods` withheld `cache-purged-at` from a pod created after the purge (`edge_cache.go:439`). The tier had no PodDisruptionBudget, and the operator role had no `policy/poddisruptionbudgets` rule. No `DO_NOT_DO.md` entry touches it, and closing ADR018 difference (3) is the parity default, so nothing gates t001–t005. t006 needs a production pin that carries the commits.

## Implementation (t001–t004, 2026-12-07)

ADR004 § Edge caching, "The cache outlives a tier pod (w9-routine/m850)", records the design. Three choices differ from the task text:

- **The refresh-lag rule (t001 step 2).** t001 recommended serving reloaded entries only through conditional revalidation until the proxy read a control file written after it started, and dropping entries with no validator. That would send the app a conditional request for every reloaded key and refill every page without an `ETag` or `Last-Modified`, against this milestone's "zero new requests" after an in-place restart. Instead every entry carries the stamps it was filled under (purge stamp, revision, profile). The first control read, made before the proxy listens, keeps only the reloaded entries of its stamps. A later read that shows a new stamp purges, as it always did. The file never moves backwards, so a restarted proxy serves a pre-purge page only within the same kubelet lag after the purge as a proxy that never stopped, and never once it has read the purge (`TestAReloadReadingALaggingControlFilePurgesWhenTheFileCatchesUp`).
- **Equality, not "older than" (t004 step 4).** A transferred or reloaded entry is kept only when its stamps equal the receiver's. A copy from a peer that has not yet read a purge the receiver has is refused, and so is one the receiver has not caught up with yet; both refill.
- **Read-through only while keys move.** An owner's miss peeks its peers for an hour after its peer set last changed, not always. Keys move only when membership changes, and an unconditional peek would add an in-cluster round trip to every uncached (`BYPASS`/`DYNAMIC`) request on `origin-controlled-all` for good (`TestAnOwnerAsksItsPeersOnlyWhileItsKeysAreMoving`).

A handed-over page is taken from a current peer or from one that left within a minute, since the leaving replica pushes after its peers dropped it. It goes in only where it fits without evicting the receiver's own pages. An entry whose key or header is not UTF-8 has no record, because JSON would alter the bytes: it neither reloads nor transfers, and refills.

Tests: `persist_test.go` covers the reload, the lagging file, a purge, deploy or switch missed while down, torn and orphan files, duplicate records, expiry, the first-read gate, metadata cleanup and the non-UTF-8 header. `transfer_test.go` covers handoff, joining warm, refusal across a purge, who may peek or push, the leave grace, the handoff budget, short or oversized transfers, the read-through window and capacity. `edge_cache_test.go` covers the budget (unit and envtest), its retirement, and the stamp on a pod born after the purge (unit and envtest). Mutation spot-checks were run on the stamp check in the reload, the push and the read-through, on who may push or peek, on the body-size check, the admit bound, the window, the post-purge stamp and the budget's retirement: each mutant fails a test.

## Local drill (t005, 2026-12-07)

The drill ran on the local CAPD cluster with the operator built from this tree (`bash scripts/mock-cluster.sh operator`). The cluster first needed `bash scripts/mock-cluster.sh`'s own repair: a Docker restart had renumbered its containers and left its nodes NotReady since 2026-12-06. Once the management cluster came back, CAPI replaced the platform worker, and the Zot, MinIO and Loki volumes pinned to the old worker were released so the bring-up could provision them again. The app was `w9m850` (disposable) in `default`: a starter web service with `origin-controlled-all`, running a small Python server that logs every request and answers `max-age=3600` with a body naming its version and fill time. A client pod in `default` read 20 keys through Traefik over HTTPS. The tier's two pods, with the `bex-edge-cache-w9m850` budget (`maxUnavailable: 1`), ran on the tenant and the platform worker. The warm-up read every key `MISS` once, then `HIT`: 20 app requests, split 11/9 between the two stores. The drill app and client were deleted afterwards, and the tier, its Service and its budget went with them.

| step | what happened | reads after | new app requests |
| --- | --- | --- | --- |
| `kill -9` of one proxy (11 keys), restarted in place in 2 s | `reloaded 11 entries, dropped 0` | 20 `HIT`, same bodies | **0** |
| `kubectl delete pod` of the other (9 keys) | `handed off 9 entries to peers, 0 not taken` within a second of SIGTERM; the replacement then read its 8 keys from the survivor | 20 `HIT`, same bodies | **0** |
| `kubectl drain --pod-selector` of the replacement's node | evicting the other replica mid-drain was refused: `Cannot evict pod as it would violate the pod's disruption budget`; 240 reads during the drain were all `HIT`, none failed | 20 `HIT`, same bodies | **0** |
| manual purge (`cache-purged-at`) while one proxy sat in crash backoff for 25 s | on its return: `reloaded 0 entries, dropped 20`; the other replica purged | 20 `MISS`, then 20 `HIT`; no pre-purge body | 20 (one per key) |
| successful deploy (env `V=2`) while one tier pod was being replaced | `cache-revision` moved to `rev-2` once the rollout had no old instance; both pods `purged (app.bex.co/cache-revision=rev-2)` | 20 `MISS` with the `v2` body, then 20 `HIT`; no pre-deploy body | 20 (one per key) |

To reproduce: warm N keys with `curl -sk --resolve <host>:443:<traefik ClusterIP> https://<host>/k<i>.css`, reading `CF-Cache-Status`. Kill the proxy through `crictl inspect`'s pid on the node. Delete a pod, or drain its node with `--pod-selector=app.bex.co/edge-cache=<app>`. Purge by annotating the App with `app.bex.co/cache-purged-at`. Count the app's `GET` log lines before and after each step.

## Simplify and test coverage (t007, t008, 2026-12-07)

Both ran before t006, which waits for production. `/simplify` over the diff made the reload's cleanup a single pass over the directory, stopped the 2-second control poll taking the cache lock when nothing changed, gave the read-through one fallback path, and folded `acceptedHop` into `fromPeer`. The reload and the transfers share one encoder (`encodeRecord`) and one decoder (`decodeRecord`). The coverage audit added `TestAHandedOverPageNeverEvictsTheReceiversOwn` after the admit-bound mutant survived. The mutation spot-checks are listed under Implementation. `make test` and `make lint` pass in `lego/operator/`. If t006 changes code, run both again.

## Unblock (2026-12-08)

- **Affected:** w9-routine/m850 t006, t009. **Source:** verified evidence, no user decision.
- **Finding:** production's newest pin, `chore(deploy): pin platform images to 9ec74c2746af` (`4d19ff048d`), carries `f1493c14f6`: `git merge-base --is-ancestor f1493c14f6 9ec74c2746af` exits 0. The gate `pin must carry f1493c14f6` holds.
- **Next:** t006 runs the production check in `bex-canary` as the QA user with `loopx-w9-m850-web` (disposable), rewrites ADR018's Edge caching row without difference (3), and deletes the service; t009 closes the milestone once the definition of done holds on production.

## Production check (t006, 2026-12-08): PASS

- **Pin.** `chore(deploy): pin platform images to 9ec74c2746af` (`4d19ff048d`) carries `f1493c14f6`. Every `bex-system` Deployment ran `bex-operator@sha256:491ddc993c32…`, the digest that pin names, and the tier pods ran the same image.
- **Fixture.** As the QA user (`bash scripts/qa-login.sh`, REST with the session cookie), `loopx-w9-m850-web` (disposable, `srv-dcbu6ufr1omc73b6mh50`) in `bex-canary`: a starter web service on `docker.io/traefik/whoami:v1.10.1` with the Docker Command `/whoami -verbose`, so the app logs every request, then `PATCH serviceDetails.cache.profile = origin-controlled-all` (200). The tier `bex-edge-cache-<app>` had two Ready pods on two `tenant-0` nodes, and its budget read `maxUnavailable: 1`, `unhealthyPodEvictionPolicy: AlwaysAllow`, 1 disruption allowed with 2/2 healthy.
- **Warm-up.** 20 keys `/m850-kNN.css` read `MISS` once, then `HIT`: 20 app requests, 12 filled by one replica and 8 by the other. "Same body" below means byte-identical to the warm-up's body; every refill carries a new one, since whoami echoes per-request headers. Loki's Traefik access log showed every request of the run that left the client reaching the tier (101 of 101 by then).

| step | what production did | reads after | new app requests |
| --- | --- | --- | --- |
| (a) the proxy of the 12-key replica killed in place: `kill -QUIT 1` from an ephemeral container (`kubectl debug --target=edge-cache`, UID 65532), since the image has no shell and a namespace's init ignores `SIGKILL` from inside it | exit 2, restarted in the same pod (restart count 1) within a second: `reloaded 12 entries, dropped 0` | 20 `HIT`, same bodies | **0** |
| (b) the 8-key replica deleted (`kubectl delete pod`) | the replacement started empty (`reloaded 0 entries`), so the leaver's 8 keys were served from the copies it handed the survivor (its log line was not captured; the next three rows capture it) | 20 `HIT`, same bodies | **0** |
| (b) again, the replacement deleted with its log streamed | `handed off 0 entries to peers, 9 not taken`: the survivor already held all 9 (a receiver refuses a key it holds) | 20 `HIT`, same bodies | **0** |
| eviction API on both replicas, back to back | the first `201`; the second `429 Cannot evict pod as it would violate the pod's disruption budget`; the evicted one `handed off 10 entries to peers, 0 not taken` | 20 `HIT`, same bodies | **0** |
| manual purge (`POST …/cache/purge`, 202) 2 s after one replica was deleted | the leaver handed off 11 entries before the purge; the survivor and the replacement both logged `purged (app.bex.co/cache-purged-at=…)` | 20 `MISS` with new bodies, then 20 `HIT` | 20 (one per key) |
| manual purge while one proxy sat in `CrashLoopBackOff` (killed twice; the second restart waited 10 s) | before the purge it had `reloaded 7 entries, dropped 0`; on its return after the purge, `reloaded 0 entries, dropped 7` | 20 `MISS` with new bodies, then 20 `HIT` | 20 (one per key) |
| successful deploy (`POST …/deploys`, live in 15 s) 1 s after one replica was deleted | the leaver `handed off 13 entries to peers, 3 not taken`; once the old instance left, both pods logged `purged (app.bex.co/cache-revision=rev-3)` | 20 `MISS` with the new instance's bodies, then 20 `HIT` | 20, all on the new instance |

- **Drain.** Draining a production node was out of bounds (t006 Context). The budget refused the second eviction above, which is what holds a drain to one replica, and the local drill (t005) drained a tier pod's node with every key `HIT` and no new app request.
- **Client stalls, not the tier.** Three reads stalled or returned nothing from the client side (k17 and k18 after the first purge, k01 after the evictions), while `kubectl` to the API server also timed out once. Loki's Traefik log has no entry for any of them, and holds 299 requests for the keys over the run, every one answered `200`, the slowest in 21 ms. Each of those keys read `MISS` once on its next arrival, then `HIT`, so the per-key counts above hold.
- **Observed, not a definition-of-done item.** A new tier's replicas first resolved their headless Service to `no such host` for about 20 s, alternating with good answers, as w3-routine/m489 observed (the peer set is kept on a failed lookup, `RunPeers`). A just-started replica lists only its Ready peers until its own endpoint is Ready.
- **Cleanup.** `DELETE /v1/services/srv-dcbu6ufr1omc73b6mh50` answered 204, then `GET` 404, and no pod, Deployment, Service, Ingress, budget or App of the fixture was left in the namespace within a minute. The QA session was logged out (`--logout` ok, then 401), and the jar, the state file and the fetched kubeconfig were deleted.
- **Docs.** ADR018's Edge caching row lists differences (1) and (2) only, with a dated w9-routine/m850 entry carrying this evidence; ADR004 § Edge caching, "The cache outlives a tier pod", records the production check. No code changed in t006, so t007 and t008 stand.
