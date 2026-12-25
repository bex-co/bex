# w27 · m1140 — The finished data migrations are deleted from bex-api and the operator

**Worker:** worker27 **Goal:** code that converted old data and has nothing left to convert is gone, bex-api starts with fewer outside dependencies, and the next one-time migration names the board item that removes it. **Status:** blocked (t001–t006 done; t007 waits for a deploy that rolls `53700fc778` onto production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prove on production that each migration has nothing left to do — **DONE** | 1h | — |
| [t002](done/t002.md) | Delete the finished startup passes from bex-api — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Delete the operator's dual-read, tombstones and registry-migrate — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | A one-time migration is registered with the note that deletes it — **DONE** | 40m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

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
4. **Open: production (t007).**
5. **Holds.** An entry whose item is closed or missing fails `pm-board-validate.py`, and a pass outside the list fails `TestEveryStartupPassIsListed` ([t004](done/t004.md)).

## What is left (t007)

The code is on `main` since `53700fc778`, and the pin in git carries it since 2026-12-25 14:19 UTC (`8bd4b04b0a`, images of `e62bf451d981`), but that pin's `deploy` job failed. First check that `bex-api` and `bex-controller-manager` in `bex-system` run the image `sha256:ee58f35d…` or a later pin's. While they run `sha256:1ae91faf…`, nothing below can be judged. Then:

- Compare the Apps by type and phase with the last baseline before the roll, 2026-12-25 14:21 UTC: web services 23 Running, 8 Hibernated, 3 Failed; private services 5 Running; Apps with no type 3 Running. A difference counts only when it is not a customer's own suspend, deploy or delete.
- No Pod waits in `ImagePullBackOff` or `ErrImagePull` with an image of bex's registry. The Pods on the broken node below fail on public registries, and did so before the roll.
- Both bex-api replicas start without `retrying next start` in their log.

Then close the milestone.

## The gate, checked 2026-12-25 14:20 to 14:30 UTC and again at 19:01 UTC (read only)

The pin is in git, but production has not rolled, so t007 was not judged.

- **Argo is stuck on an older sync.** The `bex-operator` operation started at 08:43 UTC for `9872556811` and still waits for `DaemonSet/bex-egress-meter` and 2 more. The `bex-platform-prod` operation started at 08:45 UTC and waits for `DaemonSet/build-image-prewarm` and 1 more. While an operation runs, Argo starts no newer one for that Application. Their last finished syncs were at 07:57 and 07:55 UTC. Other Applications still sync.
- **Those Pods cannot start on one node.** `bex-tenant-0-gk6gs-2rmhl` is `Ready`, but its containerd cannot reach the image pull proxy ([w41/030](../../../w41/done/030.md)). Its Machine is healthy to every MachineHealthCheck and nobody has cordoned it, so nothing replaces it by itself.
- **It is not this milestone's doing.** The node joined at 08:12 UTC and the images with `53700fc778` have never run on production. No App's Pod was failing.
- **Since the 06:15 UTC baseline** (web services 22 Running, private services 4 Running, the rest as above) customers created one web service and one private service, both Running.
- **What is needed:** whoever works w41/030, or a person with production access, cordons and replaces that node. Argo should then finish the old operation and sync the pin. The 14:19 UTC pin's `deploy` job stays failed even then, so the item comes back with the next pin that rolls: `pin must carry` counts no other (w8-routine/518).
- **At 19:01 UTC nothing had changed.** Both operations still run, and bex-api, the activator and the controller-manager are all on `1ae91faf…` and Ready. The node is Ready, uncordoned and still pulls nothing; it holds only DaemonSet Pods and one `tenant-headroom` placeholder. w41/030 is open.
- **Filed:** [w27/013](../../done/013.md), so that one such node no longer holds these images back.
