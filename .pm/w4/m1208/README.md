# w4 · m1208 — A brokered credential reaches a matching request on port 443 whatever the client does with proxy variables, as Render's egress gateway does

**Worker:** worker4 **Goal:** inside a sandbox whose group has a credential, `curl --noproxy '*' https://<matching host>/<path>` reaches the destination with the credential injected. Render's egress gateway "automatically injects the credential into any matching request", and bex's broker reaches only clients that honor `HTTPS_PROXY`. ADR122's open divergence 1 closes, and the `sandboxes-brokered-credentials` ledger row reads `matched`. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Prove on kind, with production's Cilium, that a policy `listener` hands a sandbox's TCP 443 to the broker, and pick the shape | 1h30m | — |
| [t002](t002.md) | The broker takes a transparently redirected connection: identity, the SNI as its host, and no SNI | 1h | t001 |
| [t003](t003.md) | Cluster and policies: Envoy config on, the broker listener, and the 443 redirect for every group sandbox | 1h15m | t001, t002 |
| [t004](t004.md) | A kind check in CI that fails without the redirect | 1h | t003 |
| [t005](t005.md) | The sandbox's proxy variables, the ADRs, the ledger row and the bex-sandboxes skill | 45m | t003 |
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
  - ADR122's "closing it … would require transparent TPROXY/eBPF interception on the gVisor node pool" is therefore buildable. Under [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first), bex builds it instead of asking for a sign-off of the divergence.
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

## Source + Goal linkage

- **Source:** promoted from [w4/852](../done/852.md) on 2026-12-20 by `/loopx w4`. The note was filed by the Render ledger owner check (`scripts/render-ledger-owners.py`) on 2026-12-14: ADR122's open divergence 1 had no live owner.
- **Goal linkage:** Render parity ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)) for sandbox credential brokering ([ADR122](../../../docs/ADR122-sandbox-credential-brokering.md)). render.com/docs/sandboxes-brokered-credentials, read 2026-12-14: "The sandbox group has its own _egress gateway_ that automatically injects the credential into any matching request, then forwards the request to its destination."
- **Expected outcome:** these clients get the credential that a Render sandbox's client gets: a Go binary built with a custom transport, a Python `http.client` call, Node's `https` module without `NODE_USE_ENV_PROXY`, a JVM, or a client that clears its environment. No caller has to set anything.
- **Why now:** the divergence was the last thing keeping the ledger row `partial`, and its earlier owners are all done. The production cluster already runs the Cilium L7 proxy that this builds on.
- **Render parity task included:** the change reaches every sandbox's outbound HTTPS and the sandbox's environment variables, and the skill tells agents how credentials reach their requests.
