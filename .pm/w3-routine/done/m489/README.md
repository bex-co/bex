# w3-routine · m489 — A service's edge cache outlives its instances: restarts, scaling and crashes keep it, and every instance shares it, as Render's CDN does

**Worker:** worker3 **Goal:** each caching web service's edge cache lives in a per-service tier outside its instances, so it empties only on a successful deploy or a manual purge, as on Render; a Restart, a scale change, an instance crash or a node drain keeps it, all instances share one fill per key, and turning caching on rolls no instance. **Status:** done (t001–t006 and t008–t010 shipped in `a6b1658fb`; t007's production check held on pin `dff52c596d13` for every case but a deploy after a Restart, fixed in `395ba2eb3` and re-checked on pin `1c63b6fe0a34` on 2026-11-19; t011 closed it out)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR004 amendment: a per-service cache tier outside the instances — **DONE** | 1.5h | — |
| [t002](done/t002.md) | Operator: a cache Deployment and Service per caching App; the Ingress moves to it only once it is Ready — **DONE** | 2h | t001 |
| [t003](done/t003.md) | The edge cache stores on a bounded disk with a larger object cap — **DONE** | 1.5h | t001 |
| [t004](done/t004.md) | A successful deploy or a manual purge advances the tier's purge generation; a failed deploy does not — **DONE** | 1h | t002, w3-routine/m486/t003 |
| [t005](done/t005.md) | Existing sidecar services move to the tier without dropping a request; the sidecar leaves at their next deploy — **DONE** | 1h | t002, t004 |
| [t006](done/t006.md) | Fail-open drill: a killed cache pod costs no 5xx — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Ship and verify on production — **DONE** | 45m | t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

## Definition of done

- ADR004 § Edge caching records the tier (t001), and ADR018's Edge caching row no longer lists a per-instance cache.
- On production (t007): after a Restart and after a scale-out, a previously cached path still reads `CF-Cache-Status: HIT`; with two instances a new key reaches the app once; a successful deploy and a manual purge each turn the path to MISS once, and a failed deploy does not.
- Turning caching on rolls no app instance (envtest + production).
- The local fail-open drill (t006) shows zero 5xx while the tier pod is deleted.
- The operator upgrade rolls no existing tenant template (envtest, `w6/m484`'s guard).

## Source + Goal linkage

- **Source:** `/pm-brainstorm` for w3-routine 2026-11-18 (topic: one aspect of Render parity, web-service edge caching), item 5; filed by `/pmx them to w3-routine` 2026-11-18. Evidence on `origin/main` `4e3c87031`: `docs/ADR004-app-deployment.md` § Edge caching ("The cache is per instance and in memory, bounded at 48 MiB"; 6 MiB per object in `lego/operator/cmd/edge-cache/main.go`). A Restart (`spec.restartedAt`), a scale-out, a scale-in, an OOM or eviction, a node drain and turning caching on (sidecar injection) each empty or cold-start the cache, and N instances fill each key N times. ADR018's Edge caching row calls this a "divergence in mechanism, not behavior", which these effects contradict.
- **Goal linkage:** ADR008 § Render parity first. [render.com/docs/web-service-caching](https://render.com/docs/web-service-caching): "Edge caching is powered by the same global CDN as Render static sites"; Render purges "each time you successfully deploy", and "failed deploys do not trigger a purge". `w6/m484` adopted "the cache empties only on a successful deploy or a manual purge, as on Render"; that rule can only fully hold once the cache is outside the instances.
- **Recommendation, not a user decision:** selecting this item schedules it. The per-service tier (option A) is the brainstorm's recommendation under ADR008 Render parity first, which does not park parity work on an optional decision, so the tasks implement it. The alternative, keeping the per-pod sidecar and recording its effects in ADR018 as a divergence (option B), would need the user's sign-off and remains the user's call; t001 records the per-service cost so that choice can be revisited with numbers.
- **Expected outcome:** edge-cached services keep their cache through restarts, scaling and instance loss, fill each key once across instances, cache larger objects, and no longer roll when caching is turned on.
- **Why now:** `w6/m484` just made "only a successful deploy or a purge empties it" the rule; this is what makes it true beyond operator releases. Sequenced after `w3-routine/m486` (its runtime purge generation, t004 depends on `w3-routine/m486/t003`) and `w6/m484` (its template guard).
- **Render parity included:** the dashboard's edge-caching copy and the ADR018 Edge caching row change with the mechanism.

## Triage (2026-11-19)

**Work.** The premise held on `origin/main` `2a8e1f119`. ADR004 § Edge caching still read "The cache is per instance and in memory, bounded at 48 MiB". `edge_cache.go` projected a per-pod sidecar that the Service targeted, and `cmd/edge-cache` capped objects at `maxBytes / 8` (6 MiB). Nothing gates the per-service tier under ADR008 § Render parity first, so the tasks implement option A, and option B stays the user's call (ADR004 records its cost). `w6/m484` has not landed, so its fleet guard is not on main. This milestone keeps its rule itself: an operator release changes neither the tier's template nor a stored sidecar template (`TestTheTierKeepsItsImageUntilASuccessfulDeploy`, `TestAnUpgradeKeepsAStoredEdgeCacheSidecarUntilTheTemplateChanges`). That also resolves m484 t001/t002's premise for caching services; its fleet-wide guard (t003) is still its own.

**Found on the way, shipped first and alone:** the `bex-operator-pod-labels` admission policy let the operator change no pod annotation. So w3-routine/m486's purge and profile patches (`c6bab1b92`, not yet deployed) would have been refused on production, ending each such service's pass before any deploy step. The fix, `6d428736b`, admits exactly the edge-cache control annotations on a pod running the proxy and has an envtest against the real policy.

## Fail-open drill (t006, 2026-11-19)

The drill ran on the local CAPD cluster with the operator built from this tree. A paid `traefik/whoami` web service ran with two instances and `origin-controlled-all`. Requests went in-cluster through Traefik over HTTPS, a fresh connection each, about 7.5 a second, across 20 keys, for 60 s. One tier pod was deleted a third of the way in.

| deletion | answers | non-2xx | by `CF-Cache-Status` |
| --- | --- | --- | --- |
| `kubectl delete pod` (graceful, as an eviction or node drain does) | 450 | **0** | 406 HIT, 44 MISS |
| `--grace-period=0 --force` | 451 | 2 with no answer at all (curl timeout or reset), no 5xx | 442 HIT, 7 MISS |

The forced kill is the hard-crash case: Traefik still had the dead pod's address for the requests in flight to it, as it does for an app pod killed the same way. On the same cluster, a scale-out from 2 to 3 instances and deleting an app instance both kept a cached path at `HIT`. A new key read `MISS` once, then `HIT` on five fresh connections spread across both tier replicas. A manual purge turned the path to `MISS` once within about 2 s. A successful deploy (an environment change) turned it to `MISS` once, right after the rollout completed, and the tier pods were not restarted. A deploy stuck on a missing image kept it at `HIT`. A Restart through bex-api runs as a new release of the serving one, which a direct CR edit cannot reproduce, so that case is covered by `TestTheCacheEmptiesOnlyOnASuccessfulDeploy`, and t007 checks it on production.

## Render parity (t008, 2026-11-19)

Render's reference is [render.com/docs/web-service-caching](https://render.com/docs/web-service-caching), fetched 2026-11-19.

| surface or behavior | bex (this milestone) | Render | result |
| --- | --- | --- | --- |
| REST `serviceDetails.cache.profile`, GraphQL `cacheProfile`/`setCacheProfile` | unchanged: three profiles, refused on free plans and non-web types, a save opens no deploy | same | matches |
| REST `POST /v1/services/{id}/cache/purge` (202), GraphQL `purgeServiceCache`, dashboard **Purge cache** | unchanged contract; empties every tier replica at run time, restarts nothing | "purges all of your web service's associated edge cache entries" | matches |
| MCP | no cache tool | Render's MCP has none | matches |
| Dashboard note | "The cache is purged on every successful deploy." (all eight locales) | "Each time you successfully deploy a new version … Render purges" | matches (was "every deploy") |
| Successful deploy | empties the cache once the rollout has no old instance left | purges | matches |
| Failed deploy | keeps it | "Failed deploys do not trigger a purge" | matches |
| Restart, scaling, instance loss, operator release | keep it | not documented; the CDN lives outside the instances | unverified, consistent with the CDN |
| Instances behind the cache | one fill per key for the whole service | one CDN | matches |
| `CF-Cache-Status` | HIT, MISS, EXPIRED, BYPASS, DYNAMIC | same five | matches |
| Capacity | 2 GiB per service, 128 MiB per object | not documented (Cloudflare's default object cap is 512 MB) | recorded in ADR018 |
| Geography | in-cluster tier per service | global CDN | recorded in ADR018 |
| Private network | not cached | the CDN fronts only the public URL | matches by construction |

## Unblock (2026-11-19)

- **Affected:** t007, then t011.
- **Source:** verified evidence. The newest production pin on `origin/main`, `a91e9aeb3` (`chore(deploy): pin platform images to dff52c596d13`), carries `a6b1658fb`: `git merge-base --is-ancestor a6b1658fb dff52c596d13` succeeds.
- **Remaining gates:** none. t007's steps are unchanged: a paid `bex-canary` web service with `origin-controlled-all` as the QA user, its route on `bex-edge-cache-<app>:80` with both tier pods Ready, then the Restart, scale-out, deploy, purge and failed-deploy checks.

## Production check (t007, 2026-11-19)

Production ran pin `a91e9aeb3` (`dff52c596d13`): every `bex-system` Deployment on `bex-operator@sha256:9850d357…`, the digest that pin names. The fixture was `qa-20261119-m489-cache` (`srv-dbvg0km014qc73acuc40`) in `bex-canary`, a starter web service on `docker.io/traefik/whoami:v1.10.1` with the Docker Command `/whoami -verbose`, so the app logs every request that reaches it. It was created with caching off, as the QA user over REST (`bash scripts/qa-login.sh`).

| check | what production did | result |
| --- | --- | --- |
| Turning caching on (`PATCH serviceDetails.cache.profile = origin-controlled-all`, 200) | `bex-edge-cache-<app>` had 2/2 pods Ready on two nodes within 8 s, and the Ingress moved to `bex-edge-cache-<app>:80`. The app pod kept its UID (`b3d4d24e…`), with one ReplicaSet | holds: no instance rolled |
| Restart (`POST …/restart`, 200) | a new instance, the old one gone; `/m489-a.css` read `HIT` with `Age: 122`, no request reached the new instance, and the tier revision stayed `rev-1` | holds |
| Scale from 1 to 2 (`POST …/scale`, 202) | `/m489-a.css` read `HIT` with `Age: 156` | holds |
| A new key with two instances | `/m489-b.css`: one `MISS`, then nine `HIT` on fresh connections, and `HIT` read directly from each tier replica (port-forward). The app logged one request across both instances. Sixteen concurrent requests for `/m489-c.css` reached the app once | holds |
| A successful deploy (`POST …/deploys`) | `MISS` once the rollout's old instances had left (both tier pods: `purged (app.bex.co/cache-revision=rev-5)`), then `HIT` | holds, but it also emptied the cache at its start (below) |
| A manual purge (`POST …/cache/purge`, 202) | `MISS` within a second, then `HIT` | holds |
| A failed deploy (a missing image tag: `image_pull_failed`, `update_failed` in 6 s) | `HIT` throughout; the tier revision stayed `rev-5` | holds |
| A failed deploy after a Restart | `MISS`: both tier pods logged `purged (app.bex.co/cache-revision=rev-7)`, the Restart's release, in the second the deploy was requested | **fails** |

**The defect.** The tier converges at the top of a pass (`updateAppPodsInPlace`), before the pass adopts a newly stamped release. In the first pass after a deploy request, `status.releaseGeneration` still named the Restart's release, which was the active one, while `spec.releaseConfig` already belonged to the request: none for a plain deploy, an image reference for an image deploy. So `restartRelease` read false, and `edgeCacheRevision` recorded the Restart's release as a successful deploy and emptied the cache. Every deploy after a Restart emptied it twice, once at its start and once at its end, and a failed one emptied it once, against Render's "failed deploys do not trigger a purge". The fix keeps the revision while a stamped release is unadopted (`releaseUnadopted`), with two cases in `TestTheCacheEmptiesOnlyOnASuccessfulDeploy` that fail without it. ADR004 § Edge caching records it.

**Observed, not a definition-of-done item.** A new tier's replicas resolved their peers only 30 s after they started. Their first lookup ran before the headless Service had a Ready endpoint, and the empty answer was cached (`no such host` at 13:58:43, peers at 13:59:13). Meanwhile the route had moved to the tier, so the first key, `/m489-a.css`, was filled once per replica. From then on, every key filled once.

**Cleanup.** The fixture was deleted by id (`DELETE` answered 204, then `GET` 404, and its App, tier, Services and Ingress were gone). The QA session was logged out, after which its cookie answered 401, and the session files and the fetched kubeconfig were deleted.

## Gate (2026-11-19, after t007's first run)

The fix for a deploy after a Restart shipped in `395ba2eb3`, and production has to run it before t007 can re-check that case. The gate clears by itself once the newest `chore(deploy): pin platform images to <sha>` commit carries it (`git merge-base --is-ancestor 395ba2eb3 <sha>`). Then, as the QA user in `bex-canary`, create a fresh `origin-controlled-all` fixture as in the production check above. Warm a path and Restart. A deploy of a missing image tag then keeps the path at `HIT`, with no new `purged` line in either tier pod. Restart again and deploy successfully: the path reads `MISS` exactly once, after the rollout, with one `purged (app.bex.co/cache-revision=…)` line per tier pod. Delete the fixture by id, then run t011.

## Unblock (2026-11-19, second)

- **Affected:** t007's deploy-after-a-Restart re-check, then t011.
- **Source:** verified evidence. The newest production pin on `origin/main`, `d38508f70` (`chore(deploy): pin platform images to 1c63b6fe0a34`, 19:49Z), carries `395ba2eb3`: `git merge-base --is-ancestor 395ba2eb3 1c63b6fe0a34` succeeds. The earlier pin `c81d2d447bd8` (`aefb144dc`, 18:04Z) already did.
- **Remaining gates:** none. t007's remaining steps are those in § Gate (2026-11-19, after t007's first run) above.

## Production re-check (t007, 2026-11-19, after the fix)

Production ran pin `d38508f70` (`1c63b6fe0a34`), which carries `395ba2eb3`: every `bex-system` Deployment ran `bex-operator@sha256:092e0a87…`, the digest that pin names. The fixture was `qa-20261119-m489-recheck` (`srv-dbvl9710rfcc73dnr3v0`) in `bex-canary`, built as in the first run: a starter web service on `docker.io/traefik/whoami:v1.10.1` with `/whoami -verbose`, created as the QA user over REST, then `PATCH serviceDetails.cache.profile = origin-controlled-all` (200). The tier had 2/2 pods Ready, the Ingress named `bex-edge-cache-<app>:80`, and the app pod did not roll. `/m489-a.css` read `MISS` once, then `HIT`. One tier pod had logged `purged (app.bex.co/cache-revision=rev-1)` at start-up, the other none.

| check | what production did | result |
| --- | --- | --- |
| Restart (`POST …/restart`, 200) | a new instance; `HIT` with `Age: 116`; the tier stayed `rev-1` with no new `purged` line | holds |
| A failed deploy after that Restart (`POST …/deploys` with `imageUrl` `whoami:v0.0.0-m489-missing`: `update_failed` in 2 s) | `HIT` on every poll through the deploy and for 90 s after (`Age` 134 to 229); the tier stayed `rev-1` with no new `purged` line in either pod; the Restart's instance kept serving | holds (failed on `dff52c596d13`) |
| A second Restart | a new instance; `HIT` with `Age: 325`, still `rev-1` | holds |
| A successful deploy after it (`POST …/deploys`, live in 14 s) | `HIT` on every poll while the new instance started (`Age` up to 353), then exactly one `MISS` at 20:06:04, as the deploy went live and the old instance left rotation, then `HIT` again. Each tier pod logged one `purged (app.bex.co/cache-revision=rev-6)` at 20:06:02, rev-6 being the deploy's release. After the old instance was gone, the path still read `HIT` (`Age: 93`) from that one fill, and the new instance had logged one request for it | holds (emptied the cache twice on `dff52c596d13`) |

**Cleanup.** The fixture was deleted by id (`DELETE` 204, then `GET` 404, and no App, tier, Service, Ingress or pod of it was left). The QA session was logged out, after which its cookie answered 401, and the session files and the fetched kubeconfig were deleted.

## Closeout (t011, 2026-11-19)

Every definition-of-done item holds:

- ADR004 § Edge caching records the per-service tier, and ADR018's Edge caching row names the tier. It mentions the per-instance sidecar only as what the tier replaced.
- On production, a Restart and a scale-out kept a cached path at `HIT`, two instances filled a new key once, a successful deploy and a manual purge each read `MISS` once, and a failed deploy kept `HIT` (first run). The deploy-after-a-Restart case now holds too (re-check above).
- Turning caching on rolled no instance on production (both runs) and in envtest (`TestTurningCachingOnRollsNoInstance`).
- The local fail-open drill (t006) had zero 5xx on a graceful tier-pod deletion, and no 5xx on a forced kill.
- An operator upgrade changes neither the tier's template nor a stored sidecar template (`TestTheTierKeepsItsImageUntilASuccessfulDeploy`, `TestAnUpgradeKeepsAStoredEdgeCacheSidecarUntilTheTemplateChanges`).
