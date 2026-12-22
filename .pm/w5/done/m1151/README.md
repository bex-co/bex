# w5 · m1151 — Reclaim Hetzner Primary IP quota by disabling unneeded worker IPv6 Primary IPs and adding a substrate headroom check

**Worker:** worker5 **Goal:** Lift the production Hetzner project off its 38/40 Primary IP ceiling (which blocks CAPI surges and Cluster Autoscaler scale-ups with `403 Primary IP limit exceeded`) by disabling unneeded IPv6 Primary IPs on new worker `HCloudMachineTemplate`s, guarding them in `clusterapi-validate.sh`, adding a Primary IP headroom check to substrate verification, and proving the reduction live on a canary pool. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Audit worker IPv6 dependencies, add `publicNetwork: { enableIPv4: true, enableIPv6: false }` to new/rollable worker `HCloudMachineTemplate`s in `cluster.yaml`, and enforce in `scripts/clusterapi-validate.sh` — **DONE** | 45m | — |
| [t002](done/t002.md) | Add Hetzner Primary IP quota headroom check (`used/limit` vs surge margin) to `scripts/verify-substrate.sh` (or `cluster-diagnose.sh`) with unit tests — **DONE** | 45m | — |
| [t003](done/t003.md) | Canary-roll `bex-tenant-burst` onto its IPv4-only `HCloudMachineTemplate` in production and verify freed Primary IPs, node join/egress, and `verify-substrate.sh` pass — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 25m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

## Definition of done

- Worker IPv6 dependencies (Cilium, `log-forwarder-egress`, CAPI join, outbound egress, and `gitops-validate.sh`) are audited and documented; new worker `HCloudMachineTemplate`s in `infra/clusterapi/overlays/hetzner-caph/cluster.yaml` explicitly set `publicNetwork: { enableIPv4: true, enableIPv6: false }` (verified against CAPH v1.1.7 CRD schema), and `scripts/clusterapi-validate.sh` guards future worker templates against regressing to dual Primary IP allocation.
- `scripts/verify-substrate.sh` (or the substrate diagnostic check with fixture tests) reports Hetzner Primary IP `used/limit` headroom when `HCLOUD_TOKEN` is available and warns/fails cleanly when below surge margin.
- At least the canary worker pool (`bex-tenant-burst`) has rolled onto its IPv4-only `HCloudMachineTemplate` in production with verified Ready nodes, working builds/egress, `verify-substrate.sh` passing, and measurably fewer Primary IPs in Hetzner (≥2 IPv6 Primary IPs freed, with remaining pools either rolled or documented to pick up IPv4-only on their next roll).
- `bash scripts/clusterapi-validate.sh`, `shellcheck`, and new/updated script tests pass.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` (item 3) from the 2026-12-14 `/loopx w5` run (`w5/m988` steps 252–265), verified at `origin/main@a84b68dd0a` (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml:1961-2230`, `.pm/w5/blocked/m988/t007.md`).
- **Goal linkage:** Reliable, self-healing production substrate (`docs/ADR002-architecture.md`, `docs/ADR053-node-instance-types.md`); removes the 38/40 Primary IP ceiling that blocks CAPI surges, node-fence replacements, and Cluster Autoscaler scale-ups.
- **Expected outcome:** Each new worker node allocates 1 Primary IP instead of 2, restoring ample Primary IP surge headroom across the Hetzner project without manual `bex-tenant-burst` scale-downs during rolls.
- **Why now:** During `w5/m988`, the cluster hit `403 resource_limit_exceeded: Primary IP limit exceeded` at 38/40 Primary IPs, forcing manual `bex-tenant-burst` `2 → 1` scale-downs to roll `bex-sandbox` and leaving the upcoming `bex-tenant-lg` roll exposed to the same manual workaround.
- **Render parity task omitted:** Pure Hetzner Cluster API infrastructure and substrate verification tooling with no REST, GraphQL, MCP, or Dashboard customer-facing surface.

## Gate (2026-12-21)

- **Done in `308c2b1ae3`:** t001 (audit, the `-ipv4` sibling of every live worker pool's template, the `clusterapi-validate.sh` guard), t002 (`scripts/ops/primary-ip-headroom.sh`, check 11 of `scripts/verify-substrate.sh`), t004 and t005.
- **Gate:** production access with the credentials issued after the 2026-12-18 rebuild, as for w5/m988. This checkout's `.env` `HCLOUD_TOKEN` gets 401 from the Hetzner API, so `bash scripts/ops/fetch-app-kubeconfig.sh` fails, and t003 reads and rolls the live project. Nothing here worked around the 401.
- **Next:** t003's steps, in order. The rebuild recreated all 19 servers dual-stack, so the first headroom read replaces the 2026-12-14 figure of 38 of 40. Then t006 closes.

## Unblock 2026-12-21

- **Affected:** `w5/m1151` (t003).
- **Source:** verified evidence, recorded through `/pm` when the user asked for a board triage before `/loopx w5`.
- **Finding:** Production access works again on 2026-12-21. The user installed the post-rebuild SSH client key and a host-key pin. `.env` names them (`BEX_SSH_PRIVATE_KEY_FILE`, `BEX_SSH_KNOWN_HOSTS_FILE`) beside a working `HCLOUD_TOKEN`. `bash scripts/ops/fetch-app-kubeconfig.sh` succeeds, with the control-plane host key pinned and failing closed, and the cluster reports 20 Nodes, all `Ready` on `v1.35.12`.
- **Next:** t003. A read-only Hetzner API count on 2026-12-21 found 44 Primary IPs in use (22 IPv4, 22 IPv6, none unassigned) on 20 servers. That is above the 40 `scripts/ops/primary-ip-headroom.sh` assumes, so the project's real limit was raised and is unknown. Establish it first, from the Hetzner Console's project limits or a refused create's error, never by probing until a create fails in production. Then set `BEX_HCLOUD_PRIMARY_IP_LIMIT` where the check runs and roll `bex-tenant-burst` onto `bex-tenant-burst-k135-cx33-build-ipv4` as t003 says. Then t006.

## Gate (2026-12-22)

- **Done:** w5/m1151/t003's roll. `bex-tenant-burst` runs 2/2 Ready on v1.35.12 on `bex-tenant-burst-k135-cx33-build-ipv4` (bd437245f1, app-cluster run 50942047753), its servers hold no IPv6, a build's images and network paths work on both nodes, and the project went from 44 Primary IPs (22 IPv4, 22 IPv6) to 42 (22, 20). `scripts/verify-substrate.sh` checks 1–10 pass. The roll scaled the pool down by one first, so no create could meet the unknown limit. [w5/m1151/t003](done/t003.md) has the record.
- **Also shipped:** `scripts/ops/primary-ip-headroom.sh` names the Primary IPs the two load balancers hold (four, `assignee_type: load_balancer`), and the overlay README's § Primary IPs corrects w5/m1151/t001's claim that the edge load balancer holds none and says how to roll a pool while the limit is unknown.
- **Gate (the Hetzner account owner):** the project's Primary IP limit, and the used count beside it, from the Hetzner Console's project Limits page. The Cloud API has no endpoint for limits, and its `403 resource_limit_exceeded` names the limit without its value, so no worker can read it. The used count tells whether the load balancers' four count: 42 if they do, 38 if not. The project has already held 21 dual-stack servers at once (2026-12-20), so the limit is above the 40 the check assumes.
- **Next, with the number:** set it as the default in `scripts/ops/primary-ip-headroom.sh`, run `bash scripts/verify-substrate.sh` until check 11 reads PASS or WARN, mark w5/m1151/t003 done, then w5/m1151/t006.

## Decision 2026-12-22 — the limit's default is the highest count the project is known to have accepted

- **Affected:** `w5/m1151/t003` (the default in `scripts/ops/primary-ip-headroom.sh`), then `w5/m1151/t006`.
- **Source:** the user's standing instruction that agents take the open decisions on bex and continue. On 2026-12-22 the user asked why the Hetzner step was needed, and was told this path needs nothing from them. It is not recorded as the user's own choice.
- **Decision:** do not wait for the Hetzner Console. The default is the highest Primary IP total the project is known to have held at once, counted the way the check counts (load balancers included): 44 on 2026-12-21. That is a proven lower bound of the real limit, so the check can only warn early, never call the project safe when it is not. At today's 42 it leaves 2 free, so check 11 reads WARN, not FAIL. Comment the default as a lower bound with its date and source. If someone later reads the real limit from the console, or a create is refused with `resource_limit_exceeded` at a known count, that number replaces it.
- **Why:** the console figure only sharpens a warning threshold. Without a usable default, check 11 fails on every run and teaches people to ignore `verify-substrate.sh`.
- **Next:** set the default and its comment, run `bash scripts/verify-substrate.sh` until check 11 reads PASS or WARN, mark w5/m1151/t003 done, then w5/m1151/t006.

## Closed 2026-12-22

- **Done:** w5/m1151/t003. `scripts/ops/primary-ip-headroom.sh` defaults the limit to 44, the proven lower bound the Decision names, with its date and source in the comment, and its tests cover 42 of 44 as WARN. `scripts/verify-substrate.sh` against production passes all 11 checks, with check 11 reading `WARN: primary-ips: 42/44 used (22 IPv4, 20 IPv6; 4 on load balancers, 0 held by nothing), 2 free`. No pool was rolled or scaled for it. w5/m1151/t006 verified the definition of done and closed the milestone ([w5/m1151/t006](done/t006.md)).
- **Still open, not a gate:** the project's real Primary IP limit. When someone reads it on the Hetzner Console's project Limits page, or a create is refused at a known count, that number replaces 44.
