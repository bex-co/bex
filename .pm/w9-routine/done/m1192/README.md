# w9-routine · m1192 — Replacing a control-plane Machine leaves every worker node Ready and every service serving

**Worker:** worker9 **Goal:** a control-plane roll no longer cuts the worker kubelets off the API. No worker node goes `Unknown`, no endpoints are dropped, and no service or datastore records a failure fact or sends a "Service unavailable" email. An instance whose node went briefly `Unknown` and came back without its pod ever restarting is no longer reported as lost hardware. **Status:** done (2026-12-22)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Timeline and proof: which API server the worker kubelets were on, and why](done/t001.md) — **DONE** | 1h | — |
| t002 | [Reproduce on the CAPD mock: a control-plane roll under a request loop, with lease and fact assertions](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Keep the kubelets off an API server that is about to lose its etcd member](done/t003.md) — **DONE** | 1h30m | t001, t002 |
| t004 | [An instance that kept running on a node that came back is not `server_hardware_failure`](done/t004.md) — **DONE** | 1h | t001 |
| t005 | [Production: the next control-plane roll leaves every worker Ready](done/t005.md) — **DONE** | 45m | t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 15m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t008 |

Total: **9 tasks, about 6h45m**.

## Definition of done

- On the CAPD mock, a control-plane roll under a request loop (1 s interval) shows no worker node-lease gap over 20 s, no node `Unknown`, no `node.kubernetes.io/unreachable` taint, no MachineHealthCheck remediation, no failure fact and no failed request (t002's drill, run again with t003).
- On production, the next control-plane roll (or one deliberate Machine replacement) shows every worker's `kube_lease_renew_time` advancing throughout, no `server_*`, `postgres_unavailable` or `key_value_unhealthy` fact, no alert email, and no Traefik 503 burst.
- A node that goes `Unknown` and returns `Ready` with the same pod, never restarted and never replaced, records no `server_hardware_failure` for that instance. A node that is deleted, or whose pods are replaced, still does (store tests).
- The surfaces that show service events read the same (t006).

## Drill and fix (t002, t003; 2026-12-21, CAPD mock, Kubernetes v1.36.1, CAPI v1.14.5)

`scripts/control-plane-roll-drill.sh` rolls a disposable three-node control plane (`cp-roll-drill`, never the shared mock) under a 1 s request loop, with the kube-api load balancer checked over TCP as Hetzner's is, and holds each leaving node's API server up for 90 s without its etcd, the window production had (t002 explains why the mock needs that). Records are kept outside the repository (`~/.cache/bex/control-plane-roll-drill/`).

| run | longest worker lease gap | workers `Unknown` / tainted unreachable | web endpoints lost | requests failed | roll |
| --- | --- | --- | --- | --- | --- |
| before: KCP's order, as production has it (`run-20261221T074734Z`) | 147 s and 113 s | both: `wgp28` 22 s, `pvvq5` twice (18 samples); both tainted | 1 sample | 8 of 727 | 639 s |
| after: drain-guard's API-server hand-off (`run-20261221T080130Z-handoff`) | 13 s and 13 s | none | none | 0 of 1,065 | 1,009 s |

With the hand-off, drain-guard asked each leaving node to stop its API server once its drain was done and released the hook 15 s, 15 s and 27 s later, when that API server had left the `kubernetes` Service and the settle had passed; only then did the drill stop the node's etcd and hold KCP for its 90 s. Each worker's kubelet moved to another API server as the leaving one closed its connections, and no lease was seen older than 13 s (renewals come every 10 s, samples every 3 s). The second roll took longer because a new control-plane node took about 6 minutes to join, not because of the hand-off. Neither run replaced a worker Machine. The datastores and the failure facts are not on the drill cluster: t004's store tests cover the facts, and t005 checks both on production.

## Production roll (t005, 2026-12-22)

No roll was due, so one control-plane Machine, `bex-control-plane-cf2c8`, was deleted at 05:06:43Z and KCP replaced it with `bex-control-plane-m27bk`. It was chosen because worker kubelets were on it (19 connections from the kube-api load balancer) while it was not the etcd leader and ran neither CoreDNS replica nor a CAPI controller. Every worker's lease, node, Machine, health check and the `kubernetes` Service were sampled every 3 s from 05:04:47Z to 05:23Z (361 samples).

| time (Z) | what happened |
| --- | --- |
| 05:06:43 | Machine deleted; node cordoned and drained |
| 05:07:03 | drain-guard asked the node to stop its API server |
| 05:07:07 | its address was out of the `kubernetes` Service |
| 05:07:18 | drain-guard released the hook: `the API server has stopped and its clients have moved` (once) |
| 05:08:08 | old Machine gone, replacement created |
| 05:10:16 | three Ready control-plane Machines, etcd healthy; the new one has the hook, and later the agent |

| check, 05:05–05:23Z | roll | same window the day before |
| --- | --- | --- |
| longest gap between two lease renewals, any worker | 10 s | not sampled |
| workers `Unknown` or tainted unreachable; worker Machines replaced | none | — |
| `server_*`, `postgres_unavailable`, `key_value_unhealthy` facts | 0 | 0 |
| alert emails | 0 | 0 |
| Traefik 503s (tenant and platform hosts, Loki) | 7, never more than 1 a minute | 2 |

The 503s are background, not a burst: the ten 18-minute windows before the roll had 2 to 15 each, and the 4 minutes of the roll had 2. The only node that went `Unknown` was the leaving one, after its server was shut down (05:07:56Z). Not exercised: replacing the etcd leader, or all three Machines in one roll, as on 2026-12-11; the mock drill rolled all three.

## Source + Goal linkage

- **Source:** item 4 of `/pm-brainstorm for w9-routine from the email alerts` (2026-12-14), from the "Service unavailable" emails of 2026-12-11. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170` and production (kube-state-metrics lease samples, event facts, alert emails, Traefik logs), and filed by the user's `/pm them to w9-routine`.
- **Re-verified 2026-12-20** by an independent read-only check against `origin/main@9cbe163ecf`: nothing shipped or started elsewhere, and the premise holds. `infra/clusterapi/overlays/hetzner-caph/cluster.yaml:2301-2302` leaves the kube-api load balancer on CAPH's round-robin TCP defaults, the kubelets reach it through `kubelet.conf` (`:156`), `default-unreachable-toleration-seconds` is still `"45"` (`:1635-1636`) and no `node-monitor-grace-period` is set (`:1667`). `event_facts.go:1093-1098` still maps `NodeLost` to `server_hardware_failure`, and w6/m1094 has not lowered the grace period. What changed: the 2026-12-18 incident rebuild (`24bac13c94`) replaced the whole production cluster, so the Machines and the load balancer named below are gone, and the 12-11 Prometheus samples age out under `retention: 10d`. t001 therefore proves the mechanism with t002's mock drill and the facts kept in the restored database, not with live load-balancer or API-server state. No control-plane roll has run since 12-11 (KCP `rolloutAfter` is still 2026-11-02). Production reads (t001's history, t005) need the post-rebuild Hetzner token: `scripts/ops/fetch-app-kubeconfig.sh` exits 56 because `HCLOUD_TOKEN` answers 401.
- **What happened on 2026-12-11** (the control-plane roll of [w5/m988](../../../w5/done/m988/README.md) t006, to v1.35.12; new Machines from 08:54:34Z):
  1. At about 08:59:30, the roll removed `jmj64`'s etcd member. `jmj64` was the etcd leader and also held the kube-controller-manager and scheduler leases. Its API server's identity lease stopped renewing at 08:59:30.
  2. All 14 worker kubelets stopped renewing their node leases at 08:59:34–39. In-cluster clients, which go through the ClusterIP, and the control-plane kubelets kept renewing.
  3. kube-controller-manager's leadership moved to `w4p4m`. After the 50 s `node-monitor-grace-period`, the node lifecycle controller marked at least 10 of the 14 nodes `Unknown`, tainted them unreachable and marked their pods not ready. Endpoints were dropped, and Traefik answered 503 in about 1 ms (no endpoints, not a slow upstream).
  4. The kubelets reconnected at about 09:01:00 and readiness came back.
  5. `245dc`'s API server stopping at 09:03:35 did the same to 3 nodes: leases stopped at 09:03:37–41 and failures followed at 09:04:30, exactly the 50 s grace. `796s2`'s replacement caused nothing.
- **Mechanism (t001, 2026-12-20; the working explanation, now proven on the mock and in CAPI's code):**
  1. _Each worker kubelet keeps one long-lived connection to one API server._ Its kubeconfig names the kube-api load balancer (`cluster.yaml:156`), which spreads new TCP connections round robin and checks its targets over TCP only (`:2301-2302`, CAPH's defaults). Nothing moves a connection once open: no `--goaway-chance`. Kubelets that joined, or last reconnected, while one API server was up stay on it, so whole groups of workers share one (on the mock both workers joined while only the first control-plane node existed, and sat on it until the first roll moved them).
  2. _KCP removes a leaving Machine's etcd member while that node's API server still runs._ In CAPI v1.13 (`controlplane/kubeadm/internal/controllers/controller.go`, `reconcilePreTerminateHook`), KCP removes the member in its pre-terminate hook, after the drain, and only then lets the infrastructure provider delete the server. The API server is a static pod: the drain leaves it up.
  3. _That API server keeps its connections and answers nothing._ kubeadm points it at its local etcd only. On the mock, from the second the node's etcd stopped, its `/readyz` and `/livez` hung or failed, while the process kept running and accepting TCP connections, which is all the load balancer checks; its kubelets' lease renewals hung on their open connections. It ran so for 108 s, until the kubelet's liveness probe restarted it and its connections broke. kubeadm's probe allows 8 failures 10 s apart, so this alone gives about the 90 s the worker leases stopped for on 2026-12-11, whenever the server itself was deleted. In-cluster clients reach the API through the `kubernetes` Service, whose endpoints drop a server that stops renewing its endpoint lease, and the control-plane kubelets use their own local API server (KCP's own comment on `ControlPlaneKubeletLocalMode`), so neither was hurt: as on 2026-12-11.
  4. _Past the 50 s node-monitor grace period the node lifecycle controller marks those workers Unknown_, taints them unreachable and marks their pods not ready, which drops their endpoints. They come back once that API server is restarted or deleted.
  - Reproduced on the CAPD mock (t002's drill, baseline below): every worker connected to a leaving API server lost its lease for 113–147 s and went Unknown and tainted; none connected elsewhere did.
  - **Not proven, and why:** which API server each production kubelet was connected to on 2026-12-11, and the exact time `jmj64` was deleted, need its API-server and load-balancer state. The 2026-12-18 rebuild replaced the cluster and the load balancer, and Prometheus keeps 10 days, so the 12-11 samples and anything from the 11-26 roll are gone. The facts both rolls recorded survive in the restored database, and t001 read them on 2026-12-22: the 11-26 roll follows the same pattern ([t001](done/t001.md)).
- **Impact:**
  - 36 `server_hardware_failure` facts on 23 single-instance services in 6 workspaces: 23 at 09:00:47–58Z, then 13 at 09:04:30–37Z on tenant-0 nodes `lqd5f`, `phvvn` and `xlwgw`. Each recovered in 12–31 s.
  - 16 datastore facts: 10 `postgres_unavailable` and 6 `key_value_unhealthy`.
  - 92 alert emails.
  - 200 Traefik 503s in 08:45–09:15, against 4–15 in the same window on 12-08 to 12-13.
  - No container restarted, and the tenant kubelets kept answering metrics scrapes: the servers were fine.
- **It recurs:** the 2026-11-26 control-plane roll left 5 worker nodes `Unknown` and recorded 6 `server_hardware_failure` facts. m988's record calls the 12-11 hop clean ([done/t006.md](../../../w5/done/m988/done/t006.md)), so no board item owned this.
- **Near misses:**
  - The API server sets `default-unreachable-toleration-seconds: 45`. Nodes stayed `Unknown` for about 35 s at most; past 45 s every pod on them would have been evicted.
  - [w10/m779](../../../w10/blocked/m779/README.md)'s 2-minute MachineHealthChecks escaped remediating them only because of `maxUnhealthy: 2`.
- **Event classification:** `failureFactType` (`lego/backend/internal/store/event_facts.go`) returns `server_hardware_failure` when `obs.NodeLost` ([w5/m142](../../../w5/done/m142/README.md)). By the code the nodes really were declared unreachable; by Render's meaning, no hardware failed. Keying the type on "the Machine was deleted" would turn these into `server_failed`, which blames the tenant's app.
- **Related work, settled together:**
  - [w6/m1094](../../../w6/blocked/m1094/README.md) t002 weighs a *lower* `node-monitor-grace-period` for a faster HA Postgres failover. That would turn this blip into a longer outage. t003 must not lower it, and m1094's choice should use t001's measurement.
  - [w1/144](../../../w1/blocked/144.md)'s kernel roll is no longer pending: every node was rebooted in place onto `6.8.0-149` by 2026-11-16, the control plane one node at a time after moving the etcd leader off the node first, which is prior art for t003. The next control-plane roll has no date (t005).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). For services that can run with zero downtime, Render's platform maintenance is "completely transparent" ([platform-maintenance](https://render.com/docs/platform-maintenance)). bex neither schedules nor announces its maintenance (the user's signed-off divergence, [ADR018 § Maintenance runs](../../../../docs/ADR018/platform-events-integrations.md)), so a roll customers can see has no notice behind it at all.
- **Expected outcome:** control-plane rolls (Kubernetes upgrades, kernel rolls, Machine replacements) cost tenants nothing and send no email, and a 45 s toleration no longer stands between a roll and mass eviction.
- **Why now:** every control-plane roll does this (11-26, 12-11), every Kubernetes upgrade or Machine replacement rolls the control plane, and m1094's grace-period choice could make it worse.
- **Render parity is included:** t004 changes what the event feed records, and so REST, GraphQL, MCP, outbound webhooks, the dashboard's Events and the alert emails. This milestone adds no maintenance event or notice (`.pm/DO_NOT_DO.md`, maintenance runs).
- **2026-12-21 (`/loopx w9-routine`): parked on production.** t002–t004 and t006–t008 shipped in `a6f822a1c0`: drain-guard's API-server hand-off and its node agent, bex-api's hold of an unreachable node, the drill, and the checks that keep the toleration and the grace period in place. The hand-off is not on in production yet. Argo applies a manifest at the push but moves the image only at the next pin, so the running drain-guard would refuse `--control-plane-selector` and the running image has no `/apiserver-handoff` (`manifest-flag-guard`). Next, once production's pin carries `a6f822a1c0`: add `--control-plane-selector=cluster.x-k8s.io/control-plane` to `lego/operator/config/drain-guard/deployment.yaml` and `../apiserver-handoff` to `lego/operator/config/prod/kustomization.yaml`, ship it, and park on a pin carrying that commit. The rest needs production access too: `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 because `.env`'s `HCLOUD_TOKEN` gets 401 (the same gate as w9-routine/m1170 and w10/m1179). Then t001 reads both rolls' facts from the restored database, t005 replaces one control-plane Machine (or watches the next roll) and checks every worker's `kube_lease_renew_time`, the facts, the alert emails and Traefik's 503s against the day before, and t009 closes. [w6/m1094](../../../w6/blocked/m1094/README.md) has the measured gap.
- **2026-12-21 (`/pm unblock`, then parked again): the hand-off is on in Git.** Verified: production's pin `96819d121ef8` carries `a6f822a1c0` (`git merge-base --is-ancestor`), and at that revision `drain-guard` defines `--control-plane-selector` and `lego/Dockerfile` ships `/apiserver-handoff`. That cleared the first gate, so `f4309f1164` added `--control-plane-selector=cluster.x-k8s.io/control-plane` to drain-guard and `../apiserver-handoff` to `config/prod`; `scripts/gitops-validate.sh` now fails when one ships without the other. It changes no KCP field, so it starts no roll. Not observed on production: whether Argo applied it, the DaemonSet's pods and the hooks on the Machines, because `scripts/ops/fetch-app-kubeconfig.sh` still exits 56 (`HCLOUD_TOKEN` answers 401). **Left:** a pin carrying `f4309f1164`, and that token from the user; then t005's checks and roll, t001's database read and t009.
- **2026-12-22 (`/pm unblock`, `/loopx w9-routine`): both gates cleared, by verified evidence.** Production's pin `882ad4b76eee` carries `f4309f1164` (`git merge-base --is-ancestor`), and `scripts/ops/fetch-app-kubeconfig.sh` works again, so the Hetzner API accepts `HCLOUD_TOKEN`. Live before any roll: all three control-plane Machines carry the `bex-apiserver-handoff` pre-terminate hook, `kube-system/bex-apiserver-handoff` is Ready on all three control-plane nodes, and drain-guard runs with `--control-plane-selector`. No board item or manifest dates a control-plane roll in the week after the pin, so t005's own rule applies: replace one control-plane Machine deliberately. Left: t005, t001's database read, t009.
- **2026-12-22 (`/loopx w9-routine`): closed.** t005's roll met the definition of done on production (section above), t001 read both rolls' facts from the restored database, and t009 closed the milestone.
