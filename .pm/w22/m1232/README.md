# w22 · m1232 — The control plane runs on cx33 and the sandbox node on cx53, moved off cpx only once Hetzner creates them

**Worker:** worker22 **Goal:** the two fixed cpx pools return to the cheaper cx line the moment Hetzner can create it, and a stock-out on the way never costs a node, a session's quorum or the control plane **Status:** todo

## Tasks (in order)

| id   | title                                                                 | est    | depends_on |
| ---- | --------------------------------------------------------------------- | ------ | ---------- |
| t001 | Move `bex-sandbox` from cpx42 to cx53, behind a create probe          | 1h30m  | —          |
| t002 | Move the control plane from cpx32 back to cx33, behind a create probe | 1h30m  | —          |
| t003 | Record the moves and the move-back rule in ADR053 and ADR105          | 45m    | t001, t002 |
| t004 | Simplify                                                              | 20m    | t003       |
| t005 | Test coverage                                                         | 30m    | t004       |
| t006 | Closeout                                                              | 15m    | t005       |

## Definition of done

1. Hetzner lists the three control-plane servers as cx33 and the one `bex-sandbox` server as cx53. No cpx32 or cpx42 server is left except in `bex-tenant-0-overflow`.
2. Every node is Ready, etcd reports three healthy members, and a gVisor sandbox session runs on the new sandbox node (a pod under `runtimeClassName: gvisor` reports the gVisor kernel).
3. `scripts/clusterapi-validate.sh` expects cx33 for the control plane and cx53 for the sandbox pool, and fails on the old types.
4. ADR053 and ADR105 say where each pool runs, and ADR053 § Fallback says how a pool moves back to cx: probe with a real create, then repoint, retry on a date gate while Hetzner refuses.
5. The project's server bill drops by about $143 a month: 3 × cpx32 $125.97 → 3 × cx33 $29.97, and cpx42 $81.99 → cx53 $34.99 (fsn1 net, USD, the account's currency).

If Hetzner refuses one of the two types for seven days of daily probes, that half is not done: it parks on the user with the probe history, and the other half still ships.

## Source + Goal linkage

- **Source:** the user, 2026-12-28: "放上看板做：控制面换 cx33，sandbox 换 cx53，但是要考虑到这些机器可能不存在", after the orchestrator's mapping that morning. The user's rule of 2026-12-27 applies: "cx 有货的时候把非 cx 的机器换成 cx" ([ADR053](../../../docs/ADR053-node-instance-types.md)).
- **Goal linkage:** cost per customer on the cluster bex runs itself; [ADR053](../../../docs/ADR053-node-instance-types.md) makes cx the default and cpx a fallback.
- **Expected outcome:** about $143 a month less for the same capacity, with the control plane on the same 4 vCPU / 8 GB and the sandbox node on more memory (32 GB) and the same 320 GB disk.
- **Why now:**
  - The control plane has run on its cpx32 fallback since 2026-12-11 (w5/m988), although fsn1 has created cx33 since 2026-12-14. ADR053 § Fallback says its move back is due and that no board item owns it.
  - The sandbox node has run on cpx42 since 2026-11-12 (w6/m354, the user's choice while cx was out of stock).
  - fsn1 created two cx53 on 2026-12-20 and eight cx43 on 2026-12-27.
- **Why cx53 and not cx43 for the sandbox node:** on 2026-12-28 at about 02:30Z its root filesystem held 224 GiB of 300, 152 GiB of it images. A cx43 has a 160 GB disk, so ADR105's and `sandbox-pool.yaml`'s "returns to cx43" no longer fits. A cx53 has the same 320 GB disk.
- **Why the control plane fits cx33 and not cx23:** each member's root filesystem held 40–43 GiB of 150 and its memory working set 3.4–3.9 GiB, against a cx23's 40 GB disk and 4 GB of memory. ADR053 decision 7 keeps it off cx23.
- **Render parity omitted:** pure infrastructure, with no REST, GraphQL, MCP or dashboard surface.
