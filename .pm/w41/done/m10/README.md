# w41 · m10 — A group sandbox's brokered 443 and its other ports share one outbound connection budget, as on Render

**Worker:** worker41 **Goal:** a `/v1/sandboxes` sandbox in a group with brokered credentials holds at most Render's number of open outbound connections across every port. Under `allow-all` that is 4,096, its TCP 443 through the credential broker included, so no mix of 443 and other ports holds 8,192. The next connection on any port fails while the open ones keep working. A burst may pass the number by the lag ADR022 records, as Render's "some attempts might time out" allows in the other direction, and the private network stays uncounted. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The mechanism on kind: the node counts a group sandbox's brokered and tracked connections as one, and refuses both — **DONE** | 1h15m | — |
| [t002](done/t002.md) | The egress meter refuses a group sandbox's next connection on every port once its two counts reach its cap — **DONE** | 2h | t001 |
| [t003](done/t003.md) | The kind matrix holds a group sandbox's 443 and its other ports to one 4,096 — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | ADR022, ADR122, ADR104, ADR018 and the docs ledger drop the 8,192 — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Production walk in `bex-canary` — **DONE** | 45m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 7h15m**.

## Definition of done

- **Kind.** A group `allow-all` sandbox holds 2,048 brokered 443 connections and then opens 2,048 on another port. Its next connection on either fails (refused or timed out), while the 4,096 keep exchanging data, and closing 10 of either lets 10 open again. In the other order, 2,048 on another port and then 443, it fails at the same total. A burst may pass 4,096 by at most the lag t001 measures and ADR022 records, and the matrix prints how many passed. With the joint count off, the same sandbox opens 4,096 on the other port beside its 2,048 brokered, so the check fails without the mechanism.
- **Unchanged.** A sandbox outside a group, a service instance and an agent session keep w41/m8's caps and counts. An `allow-list` group sandbox keeps the broker's 1,024. A group sandbox at its cap still reaches cluster DNS and the private network.
- **Live.** On production, in `bex-canary`, a group `allow-all` sandbox fails at the same total (t008).
- **Docs.** ADR022 § Outbound connection caps, ADR122 D6 item 8 (Caps), ADR104 D7 (Outbound connections) and the ADR018 § Services & lifecycle: Outbound connection limits row drop the 8,192 remainder and record the lag. The `outbound-connections` row in `docs/render-artifacts/docs-pages.md` stops naming it.
- **Suites.** `make test` and `make lint` (from `lego/operator/`), `bash scripts/gitops-validate.sh` and `bash scripts/docs-links-validate.sh` pass. `egress-meter-live.yml` and `sandbox-transparent-broker.yml` pass on the change.

## Source + Goal linkage

- **Source:** [w41/018](../../done/018.md), filed by [w41/m8/t003](../../blocked/m8/done/t003.md) on 2026-12-22 and promoted by `/loopx w41` on 2026-12-23 at `origin/main` `a55a8a10e6`.
  - **Render** (render.com/docs/outbound-connections, hash `cdad88933890`, read 2026-12-21): "Render limits how many outbound connections each … sandbox can have open at once": 4,096 under `allow-all` and 1,024 "across all allowed hostnames" under `allow-list`. A sandbox group's egress gateway carries every connection, so one count covers them all. "If a sandbox initiates a burst of new outbound connections, some attempts might time out even before the sandbox reaches its concurrent connection limit."
  - **bex at `a55a8a10e6`:**
    - The egress meter's `inet bex_egress_conn_cap` table (`lego/operator/internal/egressmeter/conncap_linux.go`) counts each new flow conntrack tracks from a sandbox's address in `forward` and `output` (`ct count over 4096`, the kernel's `nf_conncount`).
    - `sandbox-credential-broker-redirect` (`deploy/gitops/base/sandbox-credential-broker.yaml`) sends a group `allow-all` sandbox's TCP 443 to cilium-envoy's `sandbox-https` listener. That listener tunnels it to `bex-ssh-gateway:8087` from the node's `cilium_host` address (`cec.cilium.io/use-original-source-address: "false"`: from the Pod's own address, the gateway's SYN-ACK would reach the Pod, which resets it). Cilium marks traffic to its proxy `NOTRACK` (`CILIUM_PRE_raw`, mark `0x200/0xf00`), so conntrack holds neither leg. w41/m8/t001 held 60 brokered connections under a host cap of 50.
    - The broker's `TransparentPodCaps` (`lego/backend/internal/sshgateway/sandboxbroker/broker.go`, `serveTransparent`) holds that leg to 4,096. Envoy hashes a sandbox's connections to one gateway replica (`hash_policy: source_ip`), so the count is the sandbox's own.
    - The two caps therefore add up to 8,192 ([ADR022 § Outbound connection caps](../../../../docs/ADR022-tenant-isolation.md#outbound-connection-caps-w41m8), Remainders). An `allow-list` group sandbox reaches the internet only through the broker, so its 1,024 is already one budget.
  - **Where the joint count fits.** The note offers two options:
    - **A, on the node.** The egress meter runs host-network with `NET_ADMIN` on the sandbox node and already maps each local Pod address to its sandbox. It reads cilium-envoy's accepted sockets whose peer is the sandbox (`sock_diag`) and the sandbox's tracked connections (ctnetlink). When their sum reaches the cap, it puts the sandbox in a set that refuses its new connections on every port, its 443 in `prerouting` before Cilium's TPROXY hands it to Envoy.
    - **B, in the broker.** The broker learns the node's count and lowers its cap by it. The node must still learn the broker's count to refuse the other ports, so B needs both directions and a new authenticated channel between every node and the gateway.
    - A needs neither, so this milestone plans A. t001 either confirms A's premises on kind, or records which one fails and re-plans for B with `/pm add-task` before t002.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). A sandbox workload tuned on Render, such as a crawler that stays under 4,096, fails at the same point on bex. One that runs away cannot hold twice Render's number, or twice its share of the sandbox node's conntrack table and the gateway's memory, which ADR122 D6 item 8 sizes for two `allow-all` sandboxes at their 4,096 on one replica.
- **Expected outcome:** the ADR018 row's caps divergence names only [w41/019](../../done/019.md), and no ADR gives a sandbox 8,192.
- **Why now:** w41/m8 shipped both caps in `1f23d30d2c`. The joint count builds on its table and the meter's Pod attribution while they are fresh, and w41/m8/t010's production walk waits on a pin that can carry this change too.
- **Render parity task included (t005):** the budget is tenant-facing behavior of every group sandbox. It adds no REST, GraphQL, MCP or dashboard field, because Render's has none.
- **Out of scope:** the node-wide 1,024 of Cilium's Envoy that `allow-list` sandboxes outside a group share ([w41/019](../../done/019.md)), a sandbox's port `465` (w41/m8/t005) and w41/m8's own production walk (w41/m8/t010).

## Unblock (2026-12-24): production carries `a5c351f3dc`

- **Affected:** w41/m10/t008, then w41/m10/t009.
- **Source:** verified evidence, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `4ba1b7dc61` (pin `4bfa55e7c815`), and `git merge-base --is-ancestor a5c351f3dc 4bfa55e7c815` holds. On production every `bex-egress-meter` pod (10 of 10) runs the pinned `bex-operator@sha256:b1f9907e3429…`, and the sandbox node's meter reports `bex_egress_connection_cap_healthy` 1 with the joint series (`bex_egress_connection_cap_pods{cap="joint"}`, `bex_egress_connection_cap_joint_members`). The pin also carries [w41/019](../../done/019.md)'s `2fd39f672b`, so each node's Envoy allows 16,384 connections per cluster and is not the first bound.
- **Chosen behavior and scope:** none changes.
- **Remaining gate:** none. t008 walks the joint budget in `bex-canary`, and t009 closes the milestone if every definition-of-done item holds.
- **Next:** walk t008, then t009.
- **Outcome (2026-12-24):** t008 walked it on pin `4bfa55e7c815` ([its record](done/t008.md)). A group `allow-all` sandbox held 2,048 brokered and 2,048 other connections in both orders and was refused the next on either while the 4,096 answered and cluster DNS did. A burst passed by at most 36, and `reject` loads in `prerouting` on 6.8. t009 closed the milestone ([its record](done/t009.md)).
