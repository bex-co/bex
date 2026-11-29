# w4 · m717 — An image-backed service's image pull leaves from its published outbound IPs, as Render's does

**Worker:** worker4 **Goal:** an image-backed service whose private registry allowlists only the service's published `outboundIps` deploys end-to-end on bex — pre-create check, operator verification, kubelet pull, and periodic availability checks — without moving unrelated node traffic onto the egress gateway or weakening per-release registry credential isolation. **Status:** blocked (t001–t005 done; t006 waits for `w21/m616` on production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Choose the image-pull egress mechanism and amend ADR125 — **DONE** | 45m | — |
| [t002](done/t002.md) | Implement the egress-routed image-pull proxy with SSRF guards and GitOps manifests — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Route tenant-node containerd external pulls through the mechanism without risking node bootstrap or Zot — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Route operator registry reads and bex-api `isDeployableImage` through the proxy when configured — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Extend `scripts/verify-egress-gateway.sh` to prove private-registry pulls leave from the egress IP — **DONE** | 1h | t002, t003, t004 |
| [t006](t006.md) | Production: deploy an image-backed service from an IP-allowlisted private registry and update ADR018 (after `w21/m616`) | 45m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 35m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 6h50m**.

## Definition of done

- **Design recorded:** [ADR125](../../../../docs/ADR125-stable-tenant-egress.md) records the chosen mechanism for external image pulls and external registry reads (D5 and a new decision section), including how tenant-node bootstrap/CNI images avoid deadlock, how per-release credentials stay isolated ([ADR022](../../../../docs/ADR022-tenant-isolation.md) § Registry access control), and how SSRF/metadata/private-network destinations stay denied.
- **Kubelet pull from published IPs:** on the Cilium 1.19.5 kind matrix (`scripts/verify-egress-gateway.sh`) and on production (once `w21/m616` is live), a tenant pod's pull of an image from a private registry that admits only `$EGRESS_IP` / `outboundIps` and requires the release's own `imagePullSecret` succeeds, while a pull without that credential is refused.
- **Control-plane registry checks agree:** when configured, `bex-operator`'s pre-rollout image reads (`resolveImageNetwork`, `resolveExternalImage`) and periodic `app-image-check`, plus `bex-api`'s `isDeployableImage`, reach the same allowlisted private registry from the published outbound IP set while keeping internal `zot.bex-registry.svc` reads direct and preserving every SSRF and redirect guard.
- **No collateral node NAT or bootstrap regression:** unrelated tenant-node traffic and platform/control-plane nodes stay off the egress gateway; `zot.bex-registry.svc:5000` / `zot.local:5000` and the `bex_containerd_egress` `169.254.0.0/16` nftables deny remain intact; a fresh tenant node can still boot and pull CNI/system DaemonSet images without deadlocking on the proxy.
- **Production verified & ledgers updated:** once `w21/m616` is live on production, a disposable image-backed service in `bex-canary` deploys from an IP-allowlisted private registry admitting only its published `outboundIps`, and [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) (`Service outbound IPs` row) plus ADR125 record the gap closed.

## Source + Goal linkage

- **Source:** promoted from [w4/757](../../done/757.md) on 2026-11-29 by `/loopx w4`. That note was filed by [w4/741](../741.md) on 2026-11-27 while routing build pods through ADR125's egress gateway set.
- **Render (read 2026-11-27):** [dedicated-ips](https://render.com/docs/dedicated-ips), "Do services use dedicated IP sets while building?": "The exception is Docker image pulls, which use Render's shared outbound IP ranges", and "Workspaces without dedicated IPs use Render's default outbound IP ranges". Every bex workspace is such a workspace, so on Render its image pulls leave from the ranges its Outbound tab lists.
- **Evidence (`origin/main` `d172e16bae`):**
  - [ADR125](../../../../docs/ADR125-stable-tenant-egress.md) D5 routes pods carrying `app.bex.co/workspace` (serving pods, cron runs, pre-deploy Jobs, and `bex-build` build pods per `w4/741`) through `CiliumEgressGatewayPolicy`, and records kubelet image pulls as an open gap (`w4/757`).
  - On tenant nodes (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`, `bex-tenant-0` and `bex-tenant-build`), `containerd` 2.3.3 pulls external images on the host network (only `zot.bex-registry.svc:5000` and `zot.local:5000` have `hosts.toml` -> `http://127.0.0.1:30500`, and `20-bex-egress.conf` blocks `169.254.0.0/16`).
  - Two platform-pool callers also read external registries for image-backed services before/during/after deploy: `bex-operator`'s `resolveImageNetwork` / `resolveExternalImage` / `app-image-check` (`lego/operator/internal/httpclient/httpclient.go:50`, `Proxy: nil`) and `bex-api`'s `isDeployableImage` (`lego/backend/internal/registryread/check.go:180`, `GuardedTransport`). Neither runs with `app.bex.co/workspace`, so an IP-allowlisted private registry would refuse them before kubelet even pulls unless they also route through the egress set.
  - `w21/m616` is currently parked in [`.pm/w21/blocked/m616`](../../../w21/blocked/m616/README.md) waiting for the user's go-ahead on its t002 (two Hetzner Floating IPv4s and the Cilium egress gateway datapath). Tasks t001–t005 are implementable and verifiable on the local Cilium kind matrix ahead of that gate; t006 waits for `w21/m616` to be live on production.
- **Goal linkage:** Render parity ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)) and hosting reliability for private-registry image services.
- **Expected outcome:** a Render customer whose private container registry allowlists only the service's published `outboundIps` can validate, deploy, restart, and scale an image-backed service on bex without allowlisting ephemeral Hetzner node IPs.
- **Why now:** `w21/m616` and `w4/741` already built and matrix-tested the egress gateway path for runtime pods and build Jobs ahead of the production go-ahead; completing t001–t005 now keeps image pulls from being the sole remaining outbound-IP parity hole once `w21/m616` turns on.
- **Render parity task omitted:** this milestone adds no new REST, GraphQL, MCP, or dashboard fields, routes, or UI controls — `outboundIps` and `isDeployableImage` keep their existing wire contracts, and only the network egress path for external registry traffic changes. The parity ledger update is part of t006 (`docs/ADR018/services-lifecycle.md`).

## Notes for the worker

- **Build ahead of `w21/m616`, then park cleanly on t006.** `t001`–`t005` require no Hetzner spend and no production Cilium change: `scripts/verify-egress-gateway.sh` already spins up a 3-node Cilium 1.19.5 kind cluster with ADR125 D9's exact flags. Finish and verify `t001`–`t005` (with unit tests and validators green), then if `w21/m616` is still blocked on production, park `w4/m717` in `blocked/m717/` naming `w21/m616` as t006's gate.
- **Watch for the node-bootstrap deadlock.** A brand-new tenant node booted by the autoscaler must pull its CNI (`cilium`) and core DaemonSet images before pod networking or any ClusterIP/NodePort-backed pod is reachable. Verify how `containerd` 2.3.3 handles that (e.g., `NO_PROXY` for platform registries or a fallback / host-scoped mirror strategy) before committing to a mechanism in t001.
- **Preserve end-to-end credential isolation (ADR022).** A TLS-passthrough HTTP `CONNECT` proxy never terminates TLS, never sees a tenant's registry Basic/Bearer token, and never caches another tenant's private layers. If t001 evaluates a pull-through OCI mirror instead, prove explicitly that tenant A cannot read a layer cached by tenant B's credential.

## Parked (2026-11-29)

- **Shipped ahead of `w21/m616` (t001–t005):**
  - **t001:** Amended [ADR125](../../../../docs/ADR125-stable-tenant-egress.md) (D5, D12, Follow-ups, Tasks) selecting a dedicated TLS-passthrough HTTP `CONNECT` proxy (`bex-image-pull-proxy` in `bex-system`, `app.bex.co/component: image-pull-proxy`, NodePort `30501` / ClusterIP `3128`) selected by a second `CiliumEgressGatewayPolicy` entry, with non-blocking tenant-node `containerd` activation after `/readyz` and zero external `NO_PROXY` exemptions.
  - **t002:** Implemented shared proxy/SSRF helpers in `lego/types/netutil/proxy.go`, TLS-passthrough proxy `lego/operator/internal/imagepullproxy` + `lego/operator/cmd/image-pull-proxy` (wired into `lego/Dockerfile`), prod-only manifests in `lego/operator/config/image-pull-proxy/` (2 replicas, PDB, platform pool, non-root, read-only rootfs, drop `ALL`), `CiliumNetworkPolicy` `image-pull-proxy-ingress` / `image-pull-proxy-egress` in `deploy/gitops/base/tenant-node-egress.yaml` (stripped on local Calico), updated `deploy/gitops/base/network-policies.yaml` and `.pm/w21/blocked/m616/t003.md`, and guarded everything in `scripts/gitops-validate.sh`.
  - **t003:** Updated all four tenant `KubeadmConfigTemplate`s (`bex-tenant-0`, `bex-tenant-build`, `bex-tenant-xl`, `bex-tenant-xxl`) in `infra/clusterapi/overlays/hetzner-caph/cluster.yaml` (leaving platform/control-plane/sandbox untouched) with `bex-image-proxy-activate.service` (`Type=simple`, started with `--no-block`) writing `/run/systemd/system/containerd.service.d/30-bex-image-proxy.conf` once `127.0.0.1:30501/readyz` returns `200`, keeping `20-bex-egress.conf` (`169.254.0.0/16` nft deny) and Zot `hosts.toml` intact, guarded in `scripts/clusterapi-validate.sh` + negative tests in `scripts/clusterapi-validate.test.sh`.
  - **t004:** Wired fail-closed `BEX_IMAGE_REGISTRY_PROXY_URL` into `bex-operator` (`AppReconciler.ExternalRegistryHTTPClient`, keeping internal Zot reads direct) and `bex-api` (`registryread.NewGuardedTransport`, preserving `ErrBlockedAddress` and credential-stripping redirects), set in `lego/operator/config/prod/kustomization.yaml` only (unset in local/dev), and documented in `.env.example`, `lego/operator/AGENTS.md`, and `lego/backend/AGENTS.md`.
  - **t005:** Extended `scripts/fixtures/egress-matrix/main.go` and `scripts/verify-egress-gateway.sh` and ran the full 3-node Cilium 1.19.5 kind matrix end-to-end (`egress gateway matrix: ok`): positive private-registry pull from `$EGRESS_IP`, missing/wrong `imagePullSecret` refused (ADR022), `bex-api` metadata probe succeeds via proxy (`$EGRESS_IP`) and fails direct (`$TENANT_IP`), proxy scaled to 0 breaks valid-secret pull (no bypass), and unrelated platform pod keeps `$TENANT_IP`. Recorded in ADR125 § D10.
- **Blocked on `t006`:** awaits [`w21/m616`](../../../w21/blocked/m616/README.md) live on production (which waits for the user's go-ahead on its t002 for two Hetzner Floating IPv4s and Cilium's egress gateway datapath, `/unblock w21`) plus tenant nodes rolled onto t003's template. Once live, a worker runs t006's live private-registry deploy in `bex-canary`, updates ADR018, and closes with t007–t009.
