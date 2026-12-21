# w9 · m1192 — Replacing a control-plane Machine leaves every worker node Ready and every service serving

**Worker:** worker9 **Goal:** a control-plane roll no longer cuts the worker kubelets off the API. No worker node goes `Unknown`, no endpoints are dropped, and no service or datastore records a failure fact or sends a "Service unavailable" email. An instance whose node went briefly `Unknown` and came back without its pod ever restarting is no longer reported as lost hardware. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Timeline and proof: which API server the worker kubelets were on, and why](t001.md) | 1h | — |
| t002 | [Reproduce on the CAPD mock: a control-plane roll under a request loop, with lease and fact assertions](t002.md) | 1h | t001 |
| t003 | [Keep the kubelets off an API server that is about to lose its etcd member](t003.md) | 1h30m | t001, t002 |
| t004 | [An instance that kept running on a node that came back is not `server_hardware_failure`](t004.md) | 1h | t001 |
| t005 | [Production: the next control-plane roll leaves every worker Ready](t005.md) | 45m | t003, t004 |
| t006 | [Render parity](t006.md) | 20m | t005 |
| t007 | [Simplify](t007.md) | 15m | t006 |
| t008 | [Test coverage](t008.md) | 45m | t006 |
| t009 | [Closeout](t009.md) | 10m | t008 |

Total: **9 tasks, about 6h45m**.

## Definition of done

- On the CAPD mock, a control-plane roll under a request loop (1 s interval) shows no worker node-lease gap over 20 s, no node `Unknown`, no `node.kubernetes.io/unreachable` taint, no MachineHealthCheck remediation, no failure fact and no failed request (t002's drill, run again with t003).
- On production, the next control-plane roll (or one deliberate Machine replacement) shows every worker's `kube_lease_renew_time` advancing throughout, no `server_*`, `postgres_unavailable` or `key_value_unhealthy` fact, no alert email, and no Traefik 503 burst.
- A node that goes `Unknown` and returns `Ready` with the same pod, never restarted and never replaced, records no `server_hardware_failure` for that instance. A node that is deleted, or whose pods are replaced, still does (store tests).
- The surfaces that show service events read the same (t006).

## Source + Goal linkage

- **Source:** item 4 of `/pm-brainstorm for w9 from the email alerts` (2026-12-14), from the "Service unavailable" emails of 2026-12-11. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170` and production (kube-state-metrics lease samples, event facts, alert emails, Traefik logs), and filed by the user's `/pm them to w9`.
- **Re-verified 2026-12-20** by an independent read-only check against `origin/main@9cbe163ecf`: nothing shipped or started elsewhere, and the premise holds. `infra/clusterapi/overlays/hetzner-caph/cluster.yaml:2301-2302` leaves the kube-api load balancer on CAPH's round-robin TCP defaults, the kubelets reach it through `kubelet.conf` (`:156`), `default-unreachable-toleration-seconds` is still `"45"` (`:1635-1636`) and no `node-monitor-grace-period` is set (`:1667`). `event_facts.go:1093-1098` still maps `NodeLost` to `server_hardware_failure`, and w6/m1094 has not lowered the grace period. What changed: the 2026-12-18 incident rebuild (`24bac13c94`) replaced the whole production cluster, so the Machines and the load balancer named below are gone, and the 12-11 Prometheus samples age out under `retention: 10d`. t001 therefore proves the mechanism with t002's mock drill and the facts kept in the restored database, not with live load-balancer or API-server state. No control-plane roll has run since 12-11 (KCP `rolloutAfter` is still 2026-11-02). Production reads (t001's history, t005) need the post-rebuild Hetzner token: `scripts/ops/fetch-app-kubeconfig.sh` exits 56 because `HCLOUD_TOKEN` answers 401.
- **What happened on 2026-12-11** (the control-plane roll of [w5/m988](../../w5/blocked/m988/README.md) t006, to v1.35.12; new Machines from 08:54:34Z):
  1. At about 08:59:30, the roll removed `jmj64`'s etcd member. `jmj64` was the etcd leader and also held the kube-controller-manager and scheduler leases. Its API server's identity lease stopped renewing at 08:59:30.
  2. All 14 worker kubelets stopped renewing their node leases at 08:59:34–39. In-cluster clients, which go through the ClusterIP, and the control-plane kubelets kept renewing.
  3. kube-controller-manager's leadership moved to `w4p4m`. After the 50 s `node-monitor-grace-period`, the node lifecycle controller marked at least 10 of the 14 nodes `Unknown`, tainted them unreachable and marked their pods not ready. Endpoints were dropped, and Traefik answered 503 in about 1 ms (no endpoints, not a slow upstream).
  4. The kubelets reconnected at about 09:01:00 and readiness came back.
  5. `245dc`'s API server stopping at 09:03:35 did the same to 3 nodes: leases stopped at 09:03:37–41 and failures followed at 09:04:30, exactly the 50 s grace. `796s2`'s replacement caused nothing.
- **Working explanation (t001 proves or replaces it):** the worker kubelets reach the API through the kube-api load balancer (round robin, TCP health check). They stayed on an API server that had lost its etcd member but still accepted connections. Why every worker sat on `jmj64` is unproven.
- **Impact:**
  - 36 `server_hardware_failure` facts on 23 single-instance services in 6 workspaces: 23 at 09:00:47–58Z, then 13 at 09:04:30–37Z on tenant-0 nodes `lqd5f`, `phvvn` and `xlwgw`. Each recovered in 12–31 s.
  - 16 datastore facts: 10 `postgres_unavailable` and 6 `key_value_unhealthy`.
  - 92 alert emails.
  - 200 Traefik 503s in 08:45–09:15, against 4–15 in the same window on 12-08 to 12-13.
  - No container restarted, and the tenant kubelets kept answering metrics scrapes: the servers were fine.
- **It recurs:** the 2026-11-26 control-plane roll left 5 worker nodes `Unknown` and recorded 6 `server_hardware_failure` facts. m988's record calls the 12-11 hop clean ([done/t006.md](../../w5/blocked/m988/done/t006.md)), so no board item owned this.
- **Near misses:**
  - The API server sets `default-unreachable-toleration-seconds: 45`. Nodes stayed `Unknown` for about 35 s at most; past 45 s every pod on them would have been evicted.
  - [w10/m779](../../w10/blocked/m779/README.md)'s 2-minute MachineHealthChecks escaped remediating them only because of `maxUnhealthy: 2`.
- **Event classification:** `failureFactType` (`lego/backend/internal/store/event_facts.go`) returns `server_hardware_failure` when `obs.NodeLost` ([w5/m142](../../w5/done/m142/README.md)). By the code the nodes really were declared unreachable; by Render's meaning, no hardware failed. Keying the type on "the Machine was deleted" would turn these into `server_failed`, which blames the tenant's app.
- **Related work, settled together:**
  - [w6/m1094](../../w6/blocked/m1094/README.md) t002 weighs a *lower* `node-monitor-grace-period` for a faster HA Postgres failover. That would turn this blip into a longer outage. t003 must not lower it, and m1094's choice should use t001's measurement.
  - [w1/144](../../w1/blocked/144.md)'s kernel roll is no longer pending: every node was rebooted in place onto `6.8.0-149` by 2026-11-16, the control plane one node at a time after moving the etcd leader off the node first, which is prior art for t003. The next control-plane roll has no date (t005).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). For services that can run with zero downtime, Render's platform maintenance is "completely transparent" ([platform-maintenance](https://render.com/docs/platform-maintenance)). bex neither schedules nor announces its maintenance (the user's signed-off divergence, [ADR018 § Maintenance runs](../../../docs/ADR018/platform-events-integrations.md)), so a roll customers can see has no notice behind it at all.
- **Expected outcome:** control-plane rolls (Kubernetes upgrades, kernel rolls, Machine replacements) cost tenants nothing and send no email, and a 45 s toleration no longer stands between a roll and mass eviction.
- **Why now:** every control-plane roll does this (11-26, 12-11), every Kubernetes upgrade or Machine replacement rolls the control plane, and m1094's grace-period choice could make it worse.
- **Render parity is included:** t004 changes what the event feed records, and so REST, GraphQL, MCP, outbound webhooks, the dashboard's Events and the alert emails. This milestone adds no maintenance event or notice (`.pm/DO_NOT_DO.md`, maintenance runs).
