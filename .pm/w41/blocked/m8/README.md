# w41 · m8 — Outbound connections per instance and per sandbox are capped as on Render, and a sandbox's port 465 is settled

**Worker:** worker41 **Goal:** a service instance holds at most 800 concurrent outbound connections to the internet on Free and 3,000 on a paid plan, and a `/v1/sandboxes` sandbox 4,096 under `allow-all` and 1,024 under `allow-list`, as render.com/docs/outbound-connections caps them. The next attempt fails while the open ones keep working, and connections over the private network are not counted. The user's answer on a sandbox's port `465` is recorded, so the ADR018 row carries no unsigned divergence about caps or ports. **Status:** blocked (t001 to t004 and t006 to t009 done in `1f23d30d2c`, t010 walked on production pin `c021b2d71208`; t005 waits for the user)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The mechanism: a per-Pod bound on new outbound connections in the node's netfilter, proven on kind — **DONE** | 1h | — |
| [t002](done/t002.md) | A service instance holds 800 concurrent outbound connections on Free and 3,000 on a paid plan — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A sandbox holds 4,096 under `allow-all` and 1,024 under `allow-list`, its brokered 443 included — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The kind matrix proves every cap and the private-network exemption — **DONE** | 1h15m | t002, t003 |
| [t005](t005.md) | The user settles a sandbox's port `465`, and the row records the answer — **BLOCKED** | 15m | — |
| [t006](done/t006.md) | ADR022, ADR104, ADR122, ADR018 and the docs ledger state the caps — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Production walk in `bex-canary` — **DONE** | 45m | t008, t009 |
| [t011](t011.md) | Closeout | 10m | t005, t010 |

Total: **11 tasks, about 7h40m**.

## Definition of done

- **Instances.** A web service, private service, background worker, cron run or pre-deploy Job on a paid plan opens 3,000 concurrent TCP connections to one internet destination and its 3,001st fails (refused or timed out), while the 3,000 keep exchanging data. A Free web service's 801st fails the same way. Closing connections frees room for new ones.
- **Sandboxes.** A `/v1/sandboxes` sandbox under `allow-all` opens 4,096 and its 4,097th fails; under `allow-list` its 1,025th fails, across all its allowed hostnames; under `deny-all` it still opens none. A group sandbox's TCP 443 through the credential broker counts toward the same budget, so no port mix gives a sandbox more than Render's number. _Amended 2026-12-22 (t001, t003, measured on kind): the node cannot count a brokered connection as the sandbox's (Cilium marks traffic to its proxy `NOTRACK`, and Envoy reaches the gateway from `cilium_host`), and the broker holds that leg to the same per-sandbox number. That is an `allow-list` group sandbox's whole budget. One budget for an `allow-all` group sandbox's 443 and its other ports is [w41/018](../../done/018.md), and the node-wide 1,024 of Cilium's Envoy that `allow-list` sandboxes outside a group share is [w41/019](../../done/019.md)._
- **Uncounted.** Connections to the pod and Service ranges, RFC 1918 and the nodes' addresses (a same-workspace private service, cluster DNS) are not counted: an instance holding its cap still reaches its private services. An agent session's sandbox, a build and platform pods are not capped.
- **Proof.** `scripts/verify-egress-meter.sh` (or a sibling matrix the same workflow runs) shows each line above on kind under production's Cilium flags, and it fails when the bound is removed. w41 has no `dev-N` stack, so kind is the dev proof.
- **Live.** On production, in `bex-canary`, a paid and a Free web service and an `allow-all` and an `allow-list` sandbox each fail at Render's next connection (t010).
- **Port 465.** The ADR018 § Services & lifecycle: Outbound connection limits row records the user's answer on a sandbox's `465` (t005), and neither of the row's two `**Unsigned divergence:**` paragraphs on caps and ports remains. The third, on collected metadata, belongs to [w41/012](../012.md). _Amended 2026-12-22: the caps paragraph is replaced. The two remainders it names instead belong to [w41/018](../../done/018.md) and [w41/019](../../done/019.md)._
- **Suites.** `make test` and `make lint` (from `lego/operator/`), `bash scripts/gitops-validate.sh`, `bash scripts/docs-links-validate.sh`, and `go test ./internal/sshgateway/sandboxbroker/...` in `lego/backend` if t003 touches the broker.

## Source + Goal linkage

- **Source:** [w41/011](../../done/011.md), filed by [w41/m4/t004](../../done/m4/done/t004.md) on 2026-12-21 and promoted by `/loopx w41` on 2026-12-22 at `origin/main` `f94f2c753d`.
  - **Render** (render.com/docs/outbound-connections, hash `cdad88933890`; render.com/docs/sandboxes-limits, hash `d3350e35e045`):
    - Services on the default outbound IP ranges: "Max concurrent connections per instance" 800 on Free, 3,000 on paid plans. Dedicated IPs ("at least 60,000") are declined (`DO_NOT_DO.md`, Enterprise/managed-infra surfaces).
    - "Each outbound connection counts once toward the limit, regardless of how many requests use that connection." "After closing, a connection might continue to count toward this limit for a few minutes." At the limit, "attempts to open new connections might fail or time out while existing connections continue to work."
    - Sandboxes: 4,096 under `allow-all`, 1,024 "across all allowed hostnames" under `allow-list`, 0 under `deny-all`. "If a sandbox initiates a burst of new outbound connections, some attempts might time out even before the sandbox reaches its concurrent connection limit."
    - "Connections between services on your private network do not count toward outbound connection limits."
    - Blocked ports: `25` on "All services and sandboxes"; `465` and `587` on Free web services.
  - **bex at `f94f2c753d`:**
    - Nothing bounds an instance's or a sandbox's outbound connections but node and gateway capacity: not the tenant egress policies (`deploy/gitops/base/tenant-node-egress.yaml`), not the sandbox allow-list (`lego/backend/internal/sessionegress/sandbox.go`), not the egress meter, which only counts bytes (`lego/operator/internal/egressmeter/meter.go`).
    - The one exception is a group sandbox's TCP 443, which the credential broker's transparent entry holds to 4,096 or 1,024 per sandbox since `24c56b4639` ([w8-routine/m987](../../../w8-routine/done/m987/README.md), [ADR122 D6 item 8](../../../../docs/ADR122-sandbox-credential-brokering.md#d6--pod-bound-outbound-https-broker-data-plane-w2m534m535), Caps). Every other port, and every service, is uncapped.
    - Ports: `deny-free-plan-smtp-egress` denies Free pods `25`, `465` and `587`, and Hetzner blocks `25` and `465` for every pod. A sandbox therefore matches Render on `25` and `587` and cannot use `465`. The user's 2026-10-20 decision not to request Hetzner's unblock ([w8-routine/149](../../../w8-routine/done/149.md), [ADR022 § Free-plan SMTP egress](../../../../docs/ADR022-tenant-isolation.md#free-plan-smtp-egress-w8-routinem127)) names paid services, not sandboxes.
  - **Where a bound fits.** Production runs Cilium with `bpf.hostLegacyRouting=true` (`.github/workflows/app-cluster.yml`, `install Cilium (CNI)`), so pod egress crosses the node's netfilter, and the egress meter (`lego/operator/config/egress-meter/daemonset.yaml`) already hooks it there for every local tenant and sandbox Pod, gVisor sandboxes included, keyed by Pod IP, before source NAT and under the egress gateway too ([ADR125 D10](../../../../docs/ADR125-stable-tenant-egress.md#d10--the-egress-meter-and-the-smtp-deny)). The meter runs host-network with `NET_ADMIN` on every tenant, serving and sandbox node and already resolves each local Pod's IP to its workload (`egressAppID`, `desiredPodResources`). A per-source `ct count` bound in a bex-owned nftables table there is not a new datapath. t001 confirms that, or parks the milestone with the choice and its cost.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). An app tuned on Render (a connection pool sized under 3,000, a crawler that stays under 4,096) fails on bex the same way, and one that runs away fails at the same point instead of exhausting a node's conntrack table for its neighbours.
- **Expected outcome:** the ADR018 row's caps cells read ✅ for services and sandboxes, and its port cell names the user's answer.
- **Why now:** Render published the page on 2026-12-21. w8-routine/m987 already holds a group sandbox's 443 to Render's numbers, so every other port and every service is the remaining gap, and the broker's cap needs a single per-sandbox budget to stay Render's number.
- **Design (the item's open choices, decided for parity; each one the user will meet goes in the worker's `decisions:`):**
  - **What counts.** A new flow from a capped Pod to an address outside the excluded ranges, counted by the kernel's conntrack (`nf_conncount`) while it is open. A TCP connection in `TIME_WAIT` or `CLOSE` stops counting at once; Render's "might continue to count … for a few minutes" allows that. t001 decides whether UDP flows count too (Render's NAT counts both) and records the choice.
  - **At the limit.** A refused TCP connection gets a reset, so the client fails at once ("might fail or time out"). Open connections are never touched.
  - **Which Pods.** Exactly those the egress meter attributes: App Pods (web, private, worker, cron runs, pre-deploy Jobs through `app.bex.co/egress-app-id`) and `/v1/sandboxes` sandboxes. Agent sessions follow Devin, which documents no cap ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)), and builds and platform Pods have no Render counterpart.
  - **Which cap.** `app.bex.co/free-plan=true`, which the operator sets on every Free Pod and drops on a paid plan, gives 800, and any other App Pod 3,000. A sandbox's `bex.co/egress` gives 4,096 (`allow-all`) or 1,024 (`allow-list`). A Pod with neither label keeps the paid number.
  - **Excluded.** The meter's own exclusions (`BEX_EGRESS_EXCLUDED_CIDRS` plus its built-in RFC 1918, ULA, link-local, loopback, multicast and node addresses), so "private network" means the same thing for billing and for the cap.
- **Render parity task included (t007):** the caps are tenant-facing behavior for every service type and sandbox posture. They add no REST, GraphQL, MCP or dashboard field, because Render's have none.

## Unblock (2026-12-23): production carries `1f23d30d2c`

- **Affected:** w41/m8/t010 (the production walk). w41/m8/t005 and w41/m8/t011 are unchanged.
- **Source:** verified evidence, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `f367d6a6a3` (pin `c021b2d71208`, 21:44Z), and `git merge-base --is-ancestor 1f23d30d2c c021b2d71208` holds. At 23:40Z the `bex-egress-meter` DaemonSet in `bex-system` ran that pin's `ghcr.io/bex-co/bex-operator@sha256:29f7b302c745…` on all 11 tenant and sandbox nodes, each with `bex_egress_connection_cap_healthy` 1.
- **Chosen behavior and scope:** none changes; t010's steps stand as written, read with the definition of done's 2026-12-22 amendment: a group sandbox's brokered 443 is the broker's leg, and one budget for it and the other ports is [w41/m10](../../done/m10/README.md)'s.
- **Remaining gate:** t005's, the user's answer on a sandbox's TCP `465` (`/unblock w41`). The milestone stays in `blocked/` on it alone once t010's walk is recorded.
- **Next:** walk t010 in `bex-canary` on pin `c021b2d71208` and record it in t010.
- **Outcome (2026-12-24):** t010 passed on pin `c021b2d71208` ([its record](done/t010.md)). A Starter and a Free web service and an `allow-all` sandbox were each refused their next connection at once, at 3,000, 800 and 4,096. An `allow-list` sandbox was reset at 1,025 by the credential broker. The open connections all answered again, and the Starter service reached a private service at its cap. No burst passed a cap on production's 6.8 kernel, 256 or about 1,000 at a time. Every fixture is deleted. The milestone stays parked on t005's gate alone.
