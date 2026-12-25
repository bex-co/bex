# w27 · m1140 — The finished data migrations are deleted from bex-api and the operator

**Worker:** worker27 **Goal:** code that converted old data and has nothing left to convert is gone, bex-api starts with fewer outside dependencies, and the next one-time migration names the board item that removes it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prove on production that each migration has nothing left to do — **DONE** | 1h | — |
| [t002](done/t002.md) | Delete the finished startup passes from bex-api — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Delete the operator's dual-read, tombstones and registry-migrate — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | A one-time migration is registered with the note that deletes it — **DONE** | 40m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~5h10m**.

## Definition of done

1. Every pass t001 cleared is gone with the code only it used, and every pass kept has its reason recorded.
2. bex-api no longer lists every App or every Hydra client at startup for a migration.
3. `registry-migrate`, dual-read and tombstones are gone from the operator, and labeled and unlabeled Apps keep the same registry and static identities (tests).
4. After the production deploy, every service that was Running still is, and no Pod fails to pull its image.
5. A new one-time pass without an open board item that deletes it fails a check.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 4.
- **Evidence:** production reads of 2026-12-23 and 2026-12-24 found nothing left for these passes to change (t001 repeats them one by one). The files counted so far are about 1,700 lines with their tests.
- **Goal linkage:** platform reliability ([ADR008](../../../../docs/ADR008-vision.md)). One of these passes stops bex-api from starting when it fails.
- **Expected outcome:** a restart depends on fewer systems, and a reader no longer has to work out whether an old path is live.
- **Why now:** the passes have no removal date and more are added beside them.
- **Risk:** restoring a backup older than a pass's last change would bring back data nothing converts any more. t001 checks the retention first.
- **The proposal's recommendation, not a user decision:** someone who self-hosts bex and upgrades from a release older than these passes must first run a commit that still has them. bex has no upgrade page, so t002 names the last such commit in `docs/runbooks/control-plane-restore.md` instead of keeping the code.
- **Render parity omitted:** no REST, GraphQL, MCP or page behavior changes.

## Definition of done, checked (2026-12-25, `53700fc778`)

1. **Holds.** Eight of the ten passes are gone; the billing trust count and the placement repair stay, with their reasons in [t001](done/t001.md) and in the code.
2. **Holds.** On one stack the build before lists every Hydra client before it serves and the build after never does; the call that listed every App for the deploy-hook index is gone ([t002](done/t002.md)).
3. **Holds.** The names are gone and the identity tests pin both kinds of App ([t003](done/t003.md)).
4. **Holds.** Checked on production after the roll: [below](#production-checked-2026-12-25-2107-to-2117-utc-read-only).
5. **Holds.** An entry whose item is closed or missing fails `pm-board-validate.py`, and a pass outside the list fails `TestEveryStartupPassIsListed` ([t004](done/t004.md)).

## Production, checked 2026-12-25 21:07 to 21:17 UTC (read only)

**The gate cleared.** `git merge-base --is-ancestor 53700fc778 bcce2314e232` exits 0, and the `deploy` job of pin `bcce2314e232` (run 51842543815) succeeded at 20:44 UTC. `bex-operator`, `bex-platform-prod` and every other Argo Application are Synced and Healthy.

**What runs.** Both `bex-api` Pods, `bex-controller-manager` and the activator run `sha256:c52a65dd…`, that pin's image, with 0 restarts. `bex-static-server` runs `sha256:ee58f35d…`, the image of `e62bf451d981`, which carries the commit too. The commit first ran on production at 20:21 UTC, when Argo synced that earlier pin.

**1 and 2, on production.** Each of the 8 bex-api Pods started from 07:56 to 20:19 UTC logged `region and data center backfill`, `agent model key flag backfill` and `skill version content backfill`. None of the 10 started since 20:21 UTC logs any of them. The two that run now listen 1 to 3 seconds after their first line, and log the billing trust count they keep (`counted 0 paid invoices across 17 workspaces`). No Pod logged `retrying next start` or a panic. What the logs cannot show, that Hydra's clients are not listed, was measured on a stack in [t002](done/t002.md).

**3.** The five tests that pin the identities pass on `main` (`internal/identity`, `internal/registry`, `internal/controller`), and the names are in no code but a test's list of deleted calls and two comments of applied SQL migrations. All 53 Apps have a workspace label and none a tombstone.

**4. Every service that was Running still is.**

| Type | Phase | 14:21 UTC, before the roll | 21:12 UTC | The difference |
| --- | --- | --- | --- | --- |
| web service | Running | 23 | 27 | 1 created at 17:45, 3 at 21:06 |
| web service | Hibernated | 8 | 8 | none |
| web service | Failed | 3 | 4 | 1 customer service created at 17:52, on the broken node (below) |
| private service | Running | 5 | 5 | none |
| no type | Running | 3 | 3 | none |
| static site | Running | 0 | 6 | 5 created at 17:35, 1 at 21:06 |

- Of the 31 Apps that were Running at 14:21 UTC, 30 have been Ready without a break since before then. The other is a service in one of bex's own workspaces, whose process misses its health check for seconds at a time. It did so before the roll as well: available 78% to 100% of each hour in the day before it, 97% in the hour after, with no restart since 19:32 UTC.
- **One service failed on an image pull, before the roll and not from this change.** Both of its deploys (17:52 and 18:04 UTC, under the old operator image) put their Pod on `bex-tenant-0-gk6gs-2rmhl`, the node of [w41/030](../../../w41/done/030.md), and timed out after 15 minutes. The registry has the image and answered the operator's reads of it with 200. The node is gone, but bex has not started the timed-out deploy again (0 replicas at 21:15 UTC), so the service stays Failed until somebody deploys it.
- The three web services created at 21:06 UTC were built, pushed and pulled under the new operator, from workspace-scoped repositories, and run.
- No container in the cluster has waited in `ErrImagePull` or `ImagePullBackOff` in any minute since 20:22 UTC (`kube_pod_container_status_waiting_reason`, init containers too). Before 20:20 UTC there were about 12, on that node.

**5.** `TestEveryStartupPassIsListed` and its two companions pass, `pm-board-validate.py` exits 0, and its test for a one-time pass without an open item passes in `references.yml` on `4299a1d205`.

## History: the gate, checked 2026-12-25 14:20 to 14:30 UTC and again at 19:01 UTC (read only)

The pin is in git, but production has not rolled, so t007 was not judged.

- **Argo is stuck on an older sync.** The `bex-operator` operation started at 08:43 UTC for `9872556811` and still waits for `DaemonSet/bex-egress-meter` and 2 more. The `bex-platform-prod` operation started at 08:45 UTC and waits for `DaemonSet/build-image-prewarm` and 1 more. While an operation runs, Argo starts no newer one for that Application. Their last finished syncs were at 07:57 and 07:55 UTC. Other Applications still sync.
- **Those Pods cannot start on one node.** `bex-tenant-0-gk6gs-2rmhl` is `Ready`, but its containerd cannot reach the image pull proxy ([w41/030](../../../w41/done/030.md)). Its Machine is healthy to every MachineHealthCheck and nobody has cordoned it, so nothing replaces it by itself.
- **It is not this milestone's doing.** The node joined at 08:12 UTC and the images with `53700fc778` have never run on production. No App's Pod was failing.
- **Since the 06:15 UTC baseline** (web services 22 Running, private services 4 Running, the rest as above) customers created one web service and one private service, both Running.
- **What is needed:** whoever works w41/030, or a person with production access, cordons and replaces that node. Argo should then finish the old operation and sync the pin. The 14:19 UTC pin's `deploy` job stays failed even then, so the item comes back with the next pin that rolls: `pin must carry` counts no other (w8-routine/518).
- **At 19:01 UTC nothing had changed.** Both operations still run, and bex-api, the activator and the controller-manager are all on `1ae91faf…` and Ready. The node is Ready, uncordoned and still pulls nothing; it holds only DaemonSet Pods and one `tenant-headroom` placeholder. w41/030 is open.
- **Filed:** [w27/013](../../done/013.md), so that one such node no longer holds these images back.
