# w7 · m1026 — The shared mock cluster comes back by itself after a Docker restart that moves its containers' addresses

**Worker:** worker7 **Goal:** after any Docker Desktop restart, one unattended `bash scripts/mock-cluster.sh` returns the management cluster and the CAPD workload cluster `bex` to Ready with kubeconfigs that answer, whatever order Docker started the containers in, so every `dev-N` and every item parked on "a cluster" can run again. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Diagnose today's drift against `recover_after_docker_restart`](done/t001.md) — **DONE** | 30m | — |
| t002 | [Put the load balancer and control plane back on their recorded addresses, whatever order Docker starts them in](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [A hermetic `mock-cluster.test.sh` case for a reshuffled restart](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Live: one bring-up recovers the cluster and dev-7 is green](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Re-gate the items parked on this host's inotify limits](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, ~4h45m**.

## Definition of done

1. With the clusters' containers on `kind` addresses other than the ones they were created with (today's drift: the load balancer on `.4` while every in-cluster kubeconfig names `.3`), one `bash scripts/mock-cluster.sh` with no flags returns both clusters to Ready without `reprovision`: `kubectl --kubeconfig infra/local/bex.kubeconfig get nodes` answers and lists every node Ready, and the management cluster's Machines read Ready=True.
2. A healthy cluster's bring-up still changes nothing.
3. A case in `scripts/mock-cluster.test.sh` with a fake `docker` that reshuffles addresses fails on the pre-t002 script and passes after it.
4. `bash scripts/dev-env.sh 7 status` passes on the recovered cluster.
5. No board item's BLOCKED summary still waits on this host's inotify limits: each is resumed or re-gated on what really remains.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` "one aspect of render parity for w7" (2026-12-10), rechecked on `main` at `f299f25fa3` on 2026-12-11. On this host on 2026-12-11, about 34 hours after a Docker restart, `bex-lb` is on `192.168.158.4` (6443 published on `0.0.0.0:32768`), the control plane on `.6` and a worker on `.3`, while `infra/local/bex.kubeconfig` names `127.0.0.1:33037` (refused) and, as read on 2026-12-10, the in-node kubeconfigs and the workers' `kubelet.conf` name `https://192.168.158.3:6443`; the workers logged "node not registered yet" and the management cluster's Machines read Ready=Unknown. [w7/m905](../../blocked/m905/README.md) records the same symptom ("worker kubelets still target a stale endpoint"). `recover_after_docker_restart` (w2/m295, `scripts/mock-cluster.sh`, the "Docker restart recovery" section) puts addresses back only by restarting the containers in creation order, and gives up when Docker hands out a different address anyway.
- **The inotify gate has cleared:** the Docker VM reads `fs.inotify.max_user_instances` and `max_user_watches` = 1048576 on 2026-12-10 and 2026-12-11 (`docker run --rm alpine cat /proc/sys/fs/inotify/max_user_instances /proc/sys/fs/inotify/max_user_watches`). The items parked on it now wait on this cluster.
- **Goal linkage:** ADR008 § Render parity first. The local cluster is where parity fixes that change every service's route or pod are exercised before production: w7/m1028, w7/m905–m908 and the w8-routine items t005 lists.
- **Expected outcome:** the shared cluster is back; dev-7 and the parked items can run; the next Docker restart needs no manual repair.
- **Why now:** the cluster is down today, w7's own queue (m905–m908) waits on it, and w7/m1028 needs it.
- **Render parity omitted:** local developer tooling and board hygiene; no REST, GraphQL, MCP or UI change.



## Findings (2026-12-11 Pacific)

Work. The original bring-up diagnosed both address mismatches on 192.168.158.0/24. The tenant, platform worker, load balancer, management and control plane had .2, .3, .4, .5 and .6 respectively. The host used 127.0.0.1:33037 while Docker published 32768. The ordered restart got the load balancer and control plane back to .3 and .4 but failed pausing the cluster while the admission webhook started. Both workers then pointed at themselves and the newly minted apiserver certificate omitted .3.

The repaired run started from that failed recovery with the load balancer stopped. No reprovision or manual reshuffle. Docker releases the workers’ dynamic addresses on stop and only reserves explicit addresses at start, so the two pinned endpoints start before management and workers. The webhook recovered on retry. The bootstrap configuration restored the .3 certificate SAN, and both workers returned to the CAPI endpoint. Three of three workload nodes Ready, three of three management Machines Ready=True. The host port was 32805. The publishing helper was also run directly during the wait for Cluster Available. That separate condition reports a missing generated DockerMachineTemplate, with all Machines available.

The dev-7 up and status commands passed with the port forwards kept alive in screen. Both inotify values read 1048576. Seven items resumed in w5 and w8-routine. The dev-7 Service fixture for w8-routine/264 restarted in 60 seconds with a TERM handler. No BLOCKED line waits on inotify. Both board and docs validators passed.

Coverage in scripts/mock-cluster.test.sh includes a reverse allocator, foreign holder, slow admission webhook, wrong certificate SAN, worker pointing at itself, healthy no-op, bounded readiness and atomic port publication. The allocator case failed against the original script. Removing each of the SAN, worker and webhook repairs independently failed its check. Live healthy recovery preserved all five container start times. The existing nsenter assertion now pipes the command array into the slice so yq 4.47.1 reads the arguments instead of the container map.

Timing. The first repair reached Ready, then completed in 12m02 including the ten-minute best-effort topology wait. Editing the running script caused a stray shell error after the wait. The final script checks Ready Machines first, retaining the provisioning wait for new clusters. A healthy repeat hit a transient API EOF at Traefik. The unchanged retry finished in 79s, all end checks passed, no container restart. The missing generated template remains a separate topology issue.
