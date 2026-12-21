# w4 · m1208 — A brokered credential reaches a matching request on port 443 whatever the client does with proxy variables, as Render's egress gateway does

**Worker:** worker4 **Goal:** inside a sandbox whose group has a credential, `curl --noproxy '*' https://<matching host>/<path>` reaches the destination with the credential injected. Render's egress gateway "automatically injects the credential into any matching request", and bex's broker reaches only clients that honor `HTTPS_PROXY`. ADR122's open divergence 1 closes, and the `sandboxes-brokered-credentials` ledger row reads `matched`. **Status:** blocked (t001–t005 done; t006's production walk waits for the pin that carries `e4528cb5eb`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prove on kind, with production's Cilium, that a policy `listener` hands a sandbox's TCP 443 to the broker, and pick the shape — **DONE** | 1h30m | — |
| [t002](done/t002.md) | The broker takes a transparently redirected connection: identity, the SNI as its host, and no SNI — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Cluster and policies: Envoy config on, the broker listener, and the 443 redirect for every group sandbox — **DONE** | 1h15m | t001, t002 |
| [t004](done/t004.md) | A kind check in CI that fails without the redirect — **DONE** | 1h | t003 |
| [t005](done/t005.md) | The sandbox's proxy variables, the ADRs, the ledger row and the bex-sandboxes skill — **DONE** | 45m | t003 |
| [t006](t006.md) | Live: on production a proxy-ignoring client gets the credential | 45m | t004, t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007, t008 |
| [t010](t010.md) | Closeout | 10m | t009 |

Total: **10 tasks, ~7h30m**.

## Definition of done

1. On production, once its pin carries t002–t005 and its Cilium runs with Envoy config on, in `bex-canary` with a temporary API key (revoked afterwards): in a disposable sandbox group with a `header` credential and a `query` credential on `httpbin.org`, a sandbox's `curl --noproxy '*' 'https://httpbin.org/anything?x=1'` shows both injected, and so does a Python `http.client` request, which reads no proxy variables. `curl --noproxy '*' -v https://example.com` shows example.com's own certificate chain: a host without a credential passes through untouched. A sandbox whose `allow-list` names only `httpbin.org` gets the credential and still cannot reach `example.com`; a `deny-all` sandbox still reaches nothing. Every fixture is deleted and checked gone.
2. `scripts/verify-sandbox-transparent-broker.sh` (kind, production's Cilium flags) passes in CI, and fails when the 443 `listener` rule is removed. That is the test that fails without the interception.
3. The broker's unit tests cover the transparent entry: the identity it binds, the SNI as the host, a connection with no SNI under `allow-all` and under `allow-list`, and the connection caps.
4. These no longer say that injection needs `HTTPS_PROXY`: ADR122 (D6 and divergence 1, closed), ADR042's and ADR043's sandbox egress text, ADR018's "Render sandbox groups and snapshots" row in `docs/ADR018/render-operation-omissions.md`, the `sandboxes-brokered-credentials` row of `docs/render-artifacts/docs-pages.md` (now `matched`), and the bex-sandboxes skill (`lego/cli/internal/skills/packgen/sandboxes.go`, pack regenerated).

## What triage found (2026-12-20, `/loopx w4`, at `a3b1a0ec9c`)

- **The premise holds.**
  - `lego/backend/internal/sandbox/broker_wiring.go:297` sets `HTTPS_PROXY`/`https_proxy`.
  - The broker answers CONNECT only (`lego/backend/internal/sshgateway/sandboxbroker/broker.go:142-146`). It binds a connection to a sandbox by the direct source Pod IP (`:148-169`).
  - Nothing steers a proxy-ignoring client's 443 through the broker. `sandbox-egress-allow-all` (`deploy/gitops/base/tenant-node-egress.yaml:324`) admits the public internet on every port, and `sandbox-credential-broker-egress` (`:376`) only adds DNS and TCP 8086 to the gateway. ADR122 D6 item 5 ("Cilium egress rules route outbound 443 through the broker") describes a rule that does not exist, and t005 corrects it.
- **The gVisor pool can intercept transparently, outside the guest.**
  - A redirect inside the guest is ruled out: gVisor's netstack has no iptables NAT redirect, which is why ADR042 (§ the OpenSandbox egress sidecar, line 57) left the sidecar out.
  - Cilium already intercepts this pool's 443 outside the guest. Production's Cilium (`.github/workflows/app-cluster.yml:360-372`, chart 1.20.5 in `deploy/helm-artifacts.lock:10`) runs `l7Proxy=true` with `bpf.hostLegacyRouting=true`. Every `allow-list` sandbox's TCP 443 already goes to Cilium's Envoy for the exact-SNI check: `serverNames` in `lego/backend/internal/sessionegress/policy.go:637-650`, which `scripts/gitops-validate.sh:2515` ties to `l7Proxy=true`, and ADR042's network table.
  - gVisor's netstack sends its frames out through the Pod's veth, where Cilium's datapath redirects them. So the same redirect can take a sandbox's 443 to the broker.
  - ADR122's "closing it … would require transparent TPROXY/eBPF interception on the gVisor node pool" is therefore buildable. Under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), bex builds it instead of asking for a sign-off of the divergence.
- **The proposed shape, which t001 proves or replaces.**
  - A `toPorts[].listener` rule on world TCP 443, for sandboxes that carry `bex.co/sandbox-group`, hands each connection to a `CiliumClusterwideEnvoyConfig` listener in `cilium-envoy`.
  - The listener's `tls_inspector` reads the SNI. Its `tcp_proxy` `tunneling_config` sends `CONNECT %REQUESTED_SERVER_NAME%:443` to `bex-ssh-gateway:8086`.
  - The broker then handles the connection as it handles a proxy client today: networkPolicy, SSRF floor, earliest-created match, MITM with the Sandbox Broker CA for a host with a credential, raw passthrough otherwise.
  - This needs Cilium's `envoyConfig.enabled=true`, which production does not set.
- **Open questions for t001.**
  - Does `cilium-envoy`'s upstream connection keep the sandbox Pod's source address, which the broker uses as its identity, or does Envoy have to add a header that the broker trusts only from Envoy?
  - How does the listener rule merge with `allow-all`'s port-less CIDR rule and with `allow-list`'s `serverNames` on the same port?
  - What happens to a connection with no SNI?
- **The fallback if the listener cannot do it.** A node-local transparent proxy (a DaemonSet on the sandbox pool) takes the connection with `TPROXY` on host netfilter, where `bpf.hostLegacyRouting=true` keeps Pod egress (the egress meter relies on that). It then forwards to the broker with a PROXY v2 header carrying the Pod address (`lego/types/proxyproto`). The broker trusts that header only from the DaemonSet's identity.
- **Scope, as on Render.** Only port 443 matches, as Render's page says. Render asks a sandbox that was running before its group's first credential to suspend and resume, while bex applies a credential to running sandboxes at once (the ledger row). Redirecting every group sandbox's 443 keeps bex's behavior, and leaves out any per-group switch that a credential would have to flip.
- **Load.** Every group sandbox's 443 traffic would then cross the broker. Today it carries only proxy clients, which most tools are (`curl`, `pip`, `npm`, `git`), under caps of 256 connections and 32 per Pod (`broker.go:45-46`) on two gateway replicas (`lego/operator/config/ssh/deployment.yaml:10`). t002 sizes the caps for passthrough, which is a plain copy.

## What t001 found (2026-12-21, kind, Cilium 1.20.5 with production's flags plus `envoyConfig.enabled=true`)

The cluster: three kind nodes with kube-proxy on, as on production (`kube-proxy-replacement=false`), and Cilium installed with `app-cluster.yml`'s flags (cluster-pool IPAM, WireGuard with node encryption, `bpf.hostLegacyRouting=true`, `l7Proxy=true`) plus `envoyConfig.enabled=true`. The control-plane node played the internet on `8.8.8.8` and `8.8.4.4` with an HTTPS echo, and CoreDNS answered two test names with them. A stand-in broker logged each CONNECT. Both are modes of `scripts/fixtures/sandbox-broker-matrix/main.go` (`https-echo`, `connect-log`). The policies were production's own from `deploy/gitops/base/tenant-node-egress.yaml`, and the shape below is `deploy/gitops/base/sandbox-credential-broker.yaml`.

- **The listener takes the connection.** A `toPorts[].listener` rule on world TCP 443 hands an `allow-all` group sandbox's `curl --noproxy '*'` to the `CiliumClusterwideEnvoyConfig` listener. The policy verdict is `action redirect`, so for TCP 443 the rule wins over `sandbox-egress-allow-all`'s port-less CIDR allow. TCP 8443 still leaves directly. The listener's `tcp_proxy` `tunneling_config` sends `CONNECT credentialed.example.com:443` with `%DOWNSTREAM_REMOTE_ADDRESS%` (the Pod's address and port) and `%DOWNSTREAM_LOCAL_ADDRESS%` (`8.8.8.8:443`) as headers. Python's `http.client` goes the same way.
- **Identity.** With Cilium's default for an Envoy config (original source address), the upstream SYN leaves as the Pod's address and port, and the gateway's SYN-ACK is handed to the sandbox's endpoint, which resets it: no proxy conntrack entry claims a reply from a destination that is not the original one (`cilium-dbg monitor`: `-> endpoint … SYN, ACK`, then `RST`). With `cec.cilium.io/use-original-source-address: "false"`, the upstream leaves from the sandbox node's Cilium internal address (`cilium_host`, the CiliumNode's `CiliumInternalIP`). That holds with the broker on another node and on the same node. Cilium still marks the connection with the sandbox's security identity: the gateway's ingress verdict names the sandbox's identity, so `sandbox-credential-broker-gateway-ingress` decides it as for a direct client, and its `host`/`remote-node` deny does not fire. The Pod's address therefore arrives only in the header, and t002's trust rule is that the TCP peer must be the internal address of the node running the Pod the header names.
- **A port of its own.** On `:8087`, the connection is dropped at the gateway's ingress until that policy admits 8087 for the same sandbox selector. It is never checked against the sandbox's own egress policy, so no sandbox policy needs to admit 8087, and a sandbox that dials 8087 itself is refused by its egress policy.
- **No SNI.** `curl --noproxy '*' -k https://8.8.8.8/` arrives as `CONNECT -:443` (Envoy writes an empty operator as `-`), with the original destination in the header.
- **`allow-list` merges.** The per-sandbox policy's 443 rule takes `listener` beside `serverNames`: Cilium's validation allows it, the parser becomes `crd`, and Cilium still checks the SNI on the custom listener. A listed name reaches the broker. A learned address with no SNI or with another name is reset before the broker. An address no listed name resolved to is dropped, so `toFQDNs` stays the L3 bound. With `listener` alone the SNI check is gone (every name reaches the broker), so the shape keeps both.
- **Nothing else changes.** The broker's own connection out is not redirected (it is not a sandbox), so nothing loops. A `deny-all` sandbox still resolves and reaches nothing, and an `allow-all` sandbox without `bex.co/sandbox-group` still leaves directly.
- **gVisor** did not run in kind. The redirect happens at the Pod's veth, outside the guest, so t006 on production's gVisor pool is the gVisor proof.

Reproduce: create the cluster and Cilium as `scripts/verify-egress-gateway.sh` does (kube-proxy on, the flags above), run `sandbox-broker-fixture https-echo` with host networking on the control-plane node holding `8.8.8.8/32`, and run `sandbox-broker-fixture connect-log :8087` as a Pod labelled `app.kubernetes.io/name: bex-ssh-gateway` under the `bex-ssh-gateway` ServiceAccount in `bex-system`, behind a Service exposing 8087. Then apply the four sandbox policies from `tenant-node-egress.yaml` and `sandbox-credential-broker.yaml`, label client Pods as sandboxes (`app.bex.co/regime: sandbox`, `bex.co/egress`, `bex.co/sandbox-group`, `bex.co/sandbox-id`), and `curl --noproxy '*'` from them. t004 turns this into `scripts/verify-sandbox-transparent-broker.sh`.

**The real broker on the same cluster (2026-12-21, after t002).** `lego/backend/cmd/sandbox-broker-matrix` runs the broker's two entries with the same Pod resolver, node lists and lookup client as bex-ssh-gateway. A stand-in serves the lookup (`sandbox-broker-fixture lookup`), since ssh-gateway itself needs the control-plane database. With the repository's `sandbox-credential-broker.yaml` and `sandbox-credential-broker-gateway-ingress` applied, from an `allow-all` group sandbox in `tea-matrix-sandbox`:

- `curl --noproxy '*'` and Python's `http.client` both reached the echo with the `header` credential injected.
- The uncredentialed host showed the echo's own issuer.
- `-k https://8.8.8.8/` passed through.
- The sandbox's own connection to `:8087` timed out at its egress policy.
- The proxy entry still injected.
- The metric read `entry="transparent"` twice injected and twice passthrough, and `entry="proxy"` once injected.

The peer was the worker's `CiliumInternalIP`, placed through the API server's CiliumNode list. **For t004 and t006:** a request receives one credential, the earliest-created that matches (ADR122 D5), so a `header` and a `query` credential on one host both show only on requests that each matches alone (give them different `paths`, for example `/anything/h/**` and `/anything/q/**`). The definition of done's "shows both injected" means one request each.

## Rollout order (t002–t003)

The broker's `:8087`, the gateway's port and policies, `list` on CiliumNodes and `envoyConfig.enabled` in `app-cluster.yml` change nothing a sandbox sees, and they ship first. `deploy/gitops/base/sandbox-credential-broker.yaml` (the Envoy config and the `allow-all` redirect) stays out of `kustomization.yaml` until production runs that broker and its Cilium reads Envoy configs. Listing it sooner would send every group sandbox's HTTPS to a listener or a port that does not exist yet. The `allow-list` listener in `sessionegress` and the `bex-api-sandbox-egress` grammar for it ship with that listing: bex-api's image is pinned after Argo applies the Envoy config, so the order holds.

_Listed 2026-12-21,_ once `app-cluster.yml`'s roll check passed on production for `437e60a32c` (the operator and every agent rolled, `enable-envoy-config: true`, both Envoy config CRDs present; § The Cilium roll below). The proxy variables stay until t006's walk (t005, ADR122 D6 item 8 Proxy variables).

## Source + Goal linkage

- **Source:** promoted from [w4/852](../../done/852.md) on 2026-12-20 by `/loopx w4`. The note was filed by the Render ledger owner check (`scripts/render-ledger-owners.py`) on 2026-12-14: ADR122's open divergence 1 had no live owner.
- **Goal linkage:** Render parity ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for sandbox credential brokering ([ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md)). render.com/docs/sandboxes-brokered-credentials, read 2026-12-14: "The sandbox group has its own _egress gateway_ that automatically injects the credential into any matching request, then forwards the request to its destination."
- **Expected outcome:** these clients get the credential that a Render sandbox's client gets: a Go binary built with a custom transport, a Python `http.client` call, Node's `https` module without `NODE_USE_ENV_PROXY`, a JVM, or a client that clears its environment. No caller has to set anything.
- **Why now:** the divergence was the last thing keeping the ledger row `partial`, and its earlier owners are all done. The production cluster already runs the Cilium L7 proxy that this builds on.
- **Render parity task included:** the change reaches every sandbox's outbound HTTPS and the sandbox's environment variables, and the skill tells agents how credentials reach their requests.

## Parked 2026-12-21

`c1a744c0a6` shipped t001–t002 and the inert half of t003. The redirect waits for production to run it: pin must carry `c1a744c0a6`. That push also changed `app-cluster.yml`, which re-runs the Cilium install with `envoyConfig.enabled=true`. This session had no production access (no `HCLOUD_TOKEN` for `scripts/ops/fetch-app-kubeconfig.sh`, and `gh` was signed out), so the roll was not watched. The next worker confirms it first: `kubectl -n kube-system get cm cilium-config -o jsonpath='{.data.enable-envoy-config}'` reads `true`, `kubectl get crd ciliumclusterwideenvoyconfigs.cilium.io` exists, and `kubectl -n kube-system rollout status ds/cilium ds/cilium-envoy` succeeds. It then lists the redirect (t003 § Progress, what is left).

## Unblocked 2026-12-21 (`/loopx w4`, verified evidence)

- **Affected:** t003–t006. **Source:** verified evidence, no user decision.
- **The pin gate holds.** Production's pin `0d34442c686a` (`c7f5635c2a chore(deploy): pin platform images to 0d34442c686a`) carries `c1a744c0a6`: `git merge-base --is-ancestor c1a744c0a6 0d34442c686a` succeeds.
- **What the Cilium roll's own run shows.** `app-cluster.yml` run 50711399305, for `c1a744c0a6` (2026-12-21 02:02Z, success): `helm upgrade` of `cilium` 1.20.5 with `--set envoyConfig.enabled=true` returned at 02:03:38Z (release revision 3), and all 19 nodes were Ready at 02:04Z. The workflow never waited for the DaemonSets, so that run shows neither `ds/cilium` and `ds/cilium-envoy` rolled nor `enable-envoy-config`. Deploys since then succeeded (the 07:09Z pin and later).
- **No local production access.** `scripts/ops/fetch-app-kubeconfig.sh` cannot run here: the `HCLOUD_TOKEN` in this machine's clones (one token, the same in each) gets `401` from the Hetzner API, the token w9/162 also waits on, and the cached kubeconfig's load balancer address times out.
- **Next.** t003 adds a `wait for the Cilium roll` step to `app-cluster.yml` (rollout status of `ds/cilium`, `ds/cilium-envoy` and `deploy/cilium-operator`, `enable-envoy-config` must read `true`, both Envoy config CRDs present), pinned by `gitops-validate.sh`. The push re-runs the workflow, and its public log is the confirmation. Only then is `sandbox-credential-broker.yaml` listed, with t003's `allow-list` half; t004 and t005 follow, and t006's production walk waits for the pin that carries them.

## The Cilium roll that `c1a744c0a6` did not do (2026-12-21)

- **What production showed.** `app-cluster.yml` run 50755900157, the roll check's first run (`5a43d15918`): `cilium`, `cilium-envoy` and `cilium-operator` were rolled out (19 of 19 agents and Envoys Ready and up to date), and `cilium-config` read `enable-envoy-config: true`, but neither `ciliumclusterwideenvoyconfigs.cilium.io` nor `ciliumenvoyconfigs.cilium.io` existed, so the step failed.
- **Why.** The pinned chart (Cilium 1.20.5, `helm template` with `app-cluster.yml`'s flags) renders the same `cilium` DaemonSet and `cilium-operator` Deployment with `envoyConfig.enabled` off and on: only `cilium-config` and two RBAC objects change, because `rollOutCiliumPods` and `operator.rollOutPods` default to false. So `c1a744c0a6`'s upgrade restarted nothing. The operator, which registers the Envoy config CRDs when it starts with Envoy configs on, never restarted, and every agent still runs the config it started with. "Up to date" only said the templates had not changed.
- **The hazard, reproduced on kind (2026-12-21).** Cilium 1.20.5 installed without Envoy configs, then upgraded with `envoyConfig.enabled=true` as `c1a744c0a6` did: `cilium-config` read `true`, no Envoy config CRD existed, and the agents kept their start time. An agent deleted then, as a new node, a reboot or a crash starts one, was still not Ready 150 s later, logging `Still waiting for Cilium Operator to register CRDs` for `ciliumclusterwideenvoyconfigs.cilium.io` and `ciliumenvoyconfigs.cilium.io`. So from `c1a744c0a6`'s run (02:03Z) until the fix's run, any agent production starts on a new or restarted node waits for those CRDs and its node takes no Pod networking. Upgrading the same cluster with the two flags below rolled the operator, which registered both CRDs, and then both agents, which came up Ready.
- **The fix.** `app-cluster.yml` installs with `--set rollOutCiliumPods=true --set operator.rollOutPods=true`: `cilium-config`'s checksum goes on both templates, so this upgrade rolls the operator and every agent once, and any later flag that changes only the ConfigMap rolls them too. The roll check, now 45 minutes a resource, watches it and requires both CRDs; `gitops-validate.sh` pins the two flags. `sandbox-credential-broker.yaml` is listed only after that check passes.

## Parked again 2026-12-21

- **The roll, confirmed.** `app-cluster.yml` run 50758448215 (`437e60a32c`) rolled `cilium-operator` and all 19 `cilium` agents on production with `rollOutCiliumPods` and `operator.rollOutPods` (Helm revision 5, 08:36:21Z; the operator by 08:36:36Z, the agents by 08:38:39Z), and `cilium-envoy`, whose template did not change, stayed Ready on all 19 nodes. Its roll check read `enable-envoy-config: true` and found both Envoy config CRDs, and every node was Ready after it. Only then was `e4528cb5eb` pushed: the listing, the `allow-list` listener, the guards (t003), the kind check and its workflow (t004) and the documents and skill (t005).
- **Left: t006, then t007–t010.** The walk needs production to run `e4528cb5eb`: Argo applies the Envoy config and the redirect from `main`, and bex-api's image with the `allow-list` listener comes with the pin. Gate: pin must carry `e4528cb5eb`. Then walk t006 in `bex-canary` with the QA user (`bash scripts/qa-login.sh`, a temporary API key, the $1 fixture limit), drop the four proxy variables (t006 step 6) and close with t007–t010. The broker's `transparent` metric (t006 step 4) needs cluster access, and this machine's `HCLOUD_TOKEN` gets `401`; the walk's own results (a proxy-ignoring client injected, the Broker CA as issuer) already show the transparent entry.
