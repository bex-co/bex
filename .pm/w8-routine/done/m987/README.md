# w8-routine · m987 — A sandbox's port 443 through the transparent broker passes a client that waits before it speaks, and holds Render's 4,096 concurrent connections

**Worker:** worker8 **Goal:** since w4/m1208 every group sandbox's TCP 443 goes through Cilium's Envoy and the broker's `:8087`, and two things that direct egress (and Render's "any destination using any protocol") allow now fail on production: a connection whose client sends nothing for 5 seconds is dead for good, and a sandbox holds at most 256 concurrent HTTPS connections, against Render's documented 4,096 under `allow-all` and 1,024 under `allow-list`. After this milestone a silent client and a server-first protocol on 443 work as on any other port, and a sandbox's port 443 holds Render's numbers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A 443 connection whose client is silent for more than 5 s still reaches its destination, so a server-first greeting arrives — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A sandbox's port 443 holds 4,096 concurrent connections under `allow-all` and 1,024 under `allow-list`, and the gateway is sized for it — **DONE** | 1h30m | — |
| [t003](done/t003.md) | Production replay — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, about 5h**. **DONE 2026-12-23**: the redirect switch shipped in `73081445c9`, after t002 and the rest of t001 in `24c56b4639`, and the production replay passed DoD lines 1–3.

## Definition of done

On production, in `bex-canary` as the QA user, in a new `allow-all` sandbox of the default group (no brokered credential), with `api.bex.co:8443` (the same Cloudflare edge, which leaves directly) as the control each time:

1. A Node `net.connect` to `ssh.github.com:443` that sends nothing gets `SSH-2.0-…` within 1 s, as on port 22. Today: no byte in 40 s.
2. A TCP connection to `example.com:443` and `github.com:443` that waits 6 s and 10 s before starting TLS completes its handshake and gets `HTTP/1.1 200`. Today: the handshake never completes (15 s timeout) at 5.5 s and later, and completes at 4.5 s.
3. 1,100 concurrent TLS connections to `api.bex.co:443` (one keep-alive `GET /healthz` each, opened 15 ms apart and held 8 s) all answer, with no `ECONNRESET`. Today: 256 of 300 and of 400 answer, every later one is reset after its TCP connect.
4. On kind (`scripts/verify-sandbox-transparent-broker.sh`), a sandbox's 4,096th concurrent 443 connection under `allow-all` and its 1,024th under `allow-list` are served, and new checks for lines 1 and 2 fail against today's listener.
5. ADR122 D6 item 8 ("Caps") and the `outbound-connections` row of `docs/render-artifacts/docs-pages.md` state the numbers bex now holds, and no longer say that Render names no per-sandbox limit or that bex caps none.

## Progress (2026-12-22, `/loopx w8-routine`)

- **Shipped in `24c56b4639`:** t002 whole ([done/t002.md](done/t002.md)) and t001 but its last step ([t001.md](done/t001.md), Progress). The silent-client stall is confirmed: Cilium appends `cilium.bpf_metadata` after the listener's `tls_inspector`, Envoy's timeout path skips the listener filters left, and `cilium.network` then holds the connection open with no policy state. `sandbox-https` now closes such a connection after Envoy's 15 s, and a new listener, `sandbox-tcp-443`, reads nothing first and leaves the decision to the broker, which hears whichever side speaks first. A sandbox's cap is Render's for its policy (4,096 or 1,024) on the one replica Envoy hashes it to, and the gateway is sized for two `allow-all` sandboxes at their bound per replica (8,192, 1536Mi).
- **kind.** The matrix passed on GitHub's arm runner with the `allow-all` redirect on `sandbox-tcp-443` (run `51008039140`): steps 5 and 6 cover DoD lines 1, 2 and 4. It was dispatched on a throwaway branch because this host cannot run the three-node matrix (`fs.inotify.max_user_instances` 128: kubeadm's containerd fails "failed to create fsnotify watcher: too many open files" on a second node), and on one node Cilium's TPROXY redirects reach neither Envoy nor its DNS proxy.
- **Left.** Production's `allow-all` redirect still names `sandbox-https`: Argo CD applies `deploy/gitops/base` from `main` at once while the gateway's image waits for the pin, and the broker before `24c56b4639` would pass a credentialed host's connection through uninjected. Once the pin carries `24c56b4639`, t001's last step points the redirect at `sandbox-tcp-443` (no pin needed after it), then t003 walks DoD lines 1–3 on production, then t004–t007. DoD line 5 holds already.

## Unblocked (2026-12-23, `/loopx w8-routine`)

- **Affected:** w8-routine/m987/t001's last step, then w8-routine/m987/t003–t007.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to c021b2d71208` (`f367d6a6a3`) carries `24c56b4639` (`git merge-base --is-ancestor 24c56b4639 c021b2d71208`), and the gateway runs the controller image that pin names (`lego/operator/config/ssh/deployment.yaml` `image: controller`, `deploy/gitops/base/bex.yaml`).
- **Next:** point `sandbox-credential-broker-redirect` at `sandbox-tcp-443`, drop the kind script's `sed`, pin the name in the gitops check, ship it; once Argo has applied it, t003 walks DoD lines 1–3 in `bex-canary`. No gate is left.

## Production replay (w8-routine/m987/t003, 2026-12-23 23:45–23:51 UTC, pin `c021b2d71208`)

The redirect moved to `sandbox-tcp-443` in `73081445c9` (pushed about 23:44 UTC), and Argo CD applied it from `main` by 23:47:34, the first probe that heard `ssh.github.com:443`'s banner (the same probe at 23:45:31 heard nothing in 40 s). Sandbox `sbx-dcm5q2ust30c739qnai0` (disposable, `qa-20261223-d879-sbx`) in `bex-canary`'s default group `sbg-dbpugr7bq3ic73c0acmg`, whose `bex sandbox-groups credentials list` is `[]`: `allow-all`, plan `1c-2g`, no proxy variable. It was created with the HEAD build of `bex` through `bex sandboxes create --name … --idle-timeout 900 --timeout 7200 --wait -o json` as the QA user by headless device login into an isolated config. Probes are a Node script (Node v24.22.2 in the default image) copied in by `bex sandboxes copy` and run by `bex sandboxes exec`. The sandbox was created at 23:45:15 and terminated at 23:50:48 by `bex sandboxes stop --confirm`, and REST `GET /v1/sandboxes/sbx-dcm5q2ust30c739qnai0` reads `terminated`. It lived 5 min 33 s, at most $0.011 at list price (1 vCPU and 2 GB for 333 s at `sandboxUsage` rates).

1. **Silent client (DoD line 1).** `net.connect('ssh.github.com', 443)`, sending nothing: `SSH-2.0-f2a366d0` arrived in 383, 341 and 336 ms (connect 56–88 ms) in three runs. The `ssh.github.com:22` control took 340 ms.
2. **Late TLS (DoD line 2).** TCP connect, wait, then `tls.connect({socket})` and `GET /`:

   | target | wait | handshake | answer |
   | --- | --- | --- | --- |
   | `example.com:443` | 6 s / 10 s | 24 / 58 ms, issuer `SSL Corporation` | `HTTP/1.1 200 OK` |
   | `github.com:443` | 6 s / 10 s | 20 / 22 ms, issuer `Sectigo Limited` | `HTTP/1.1 200 OK` |
   | `api.bex.co:443` | 7 s | 27 ms, `Google Trust Services` | `HTTP/1.1 200 OK` |
   | `api.bex.co:8443` (control) | 6 s / 10 s | 19 / 19 ms | `HTTP/1.1 521` |

   Each certificate is the destination's own, because the group brokers nothing.
3. **Concurrent connections (DoD line 3).** 1,100 TLS connections to `api.bex.co:443` opened 15 ms apart, one keep-alive `GET /healthz` each, all held 8 s past the last: 1,100 answered `200`, 0 reset, 0 closed before the end, in two runs (23:48:51 and 23:50:02). The `api.bex.co:8443` control: 1,100 answered (`521`), 0 reset.
4. **Left standing.** Address fallback is unchanged: `curl --connect-timeout 4 --resolve api.bex.co:443:192.0.2.1,104.21.29.76 https://api.bex.co/healthz` exits `35` at `ip=192.0.2.1` in 0.05 s, while `:8443` falls back and answers in 3.1 s. Filed with the idle cut as [w8-routine/487](../../487.md), the variant below (t004).

## Production evidence (routine `cli-qa` sweep `090e`, 2026-12-22 06:33–06:58 UTC, pin `882ad4b76eee`)

Sandbox `sbx-dcl1juve2svs73fm0mfg` (disposable, `qa-20261222-090e-sbx`, terminated 06:50:38 UTC) in `bex-canary`'s default group, which has no brokered credential: `allow-all`, plan `1c-2g`, created with the HEAD build of `bex` (`d486913edf`, Render CLI v2.44.0 pin) through `bex sandboxes create --name … --idle-timeout 900 --wait -o json`, probed with Node scripts copied in by `bex sandboxes copy` and run by `bex sandboxes exec`. The sandbox has no proxy variable and the eight CA variables (w4/859 is live).

- **Silent client.** Node, connect and wait:
  - `ssh.github.com:22`, sending nothing: `connected 62ms`, `first bytes 301ms: "SSH-2.0-f2a366d0\r\n"`.
  - `ssh.github.com:443`, sending nothing: `connected 22ms`, `timeout 40s, no bytes`. From this host, outside bex, the same port answers `SSH-2.0-f2a366d0` in 0.14 s.
  - `ssh.github.com:443`, sending `SSH-2.0-qaprobe\r\n` at connect: the banner and KEXINIT arrive in 345 ms. The same banner sent after 12 s of silence gets nothing, and the socket stays open until the client's 20 s limit.
  - TLS started on an open TCP socket after a wait (`tls.connect({socket})`, then `GET /`): `example.com:443` 1 s and 4 s → `200`; 6 s and 10 s → no handshake within 15 s. `github.com:443` 4.5 s → `200`; 5.5 s and 8 s → no handshake. `api.bex.co:443` 7 s → no handshake; `api.bex.co:8443` 7 s and 10 s → handshake and `HTTP/1.1 521`.
- **Concurrent connections.** N TLS connections opened 15 ms apart, one keep-alive `GET /healthz` each, held 8 s:

  | target | N | answered | reset |
  | --- | --- | --- | --- |
  | `api.bex.co:443` | 120 / 150 | 120 / 150 | 0 |
  | `api.bex.co:443` | 300 | 255 | 45 |
  | `api.bex.co:443` | 400 | 256 | 144 |
  | `github.com:443` | 260 | 256 | 4 |
  | `api.bex.co:8443` | 150 / 300 / 400 | all | 0 |

  Each reset is `ECONNRESET` after a successful TCP connect; the connections already open keep working.
- **Address fallback.** `curl --connect-timeout 4 --resolve api.bex.co:443:192.0.2.1,104.21.29.76 https://api.bex.co/healthz` exits `35` (`Recv failure: Connection reset by peer`, `ip=192.0.2.1`, 0.12 s): the TCP connect to the unreachable first address succeeds at Envoy in 2 ms, so curl never tries the second. The same on `:8443` falls back and answers in 3.1 s. Recorded here, not a task: it follows from intercepting every connection, and Render's behavior for an `allow-all` sandbox is unknown (see the variant below).
- **Idle.** A keep-alive connection idle both ways is closed by the broker at 300.3 s on `api.bex.co:443` (`IdleTimeout` 5 min, `sshgateway.Splice`), while `api.bex.co:8443` was still open at 340 s and answered a second request on the same socket. Recorded, not a task: Render documents no idle limit for outbound connections, and an `allow-all` sandbox's own NAT may have one; measure Render before filing it.
- **Not tested on purpose:** the gateway-wide cap. Every group sandbox of every workspace shares 1,024 transparent connections per replica (about 2,048 on the two replicas) and a pre-parse cap of 1,088 per node, so holding it would reset other workspaces' HTTPS.

## Root cause

- **Silent client** (cause of the stall unverified; no production cluster access from this host, `fetch-app-kubeconfig.sh` needs `HCLOUD_TOKEN`). The `sandbox-https` listener's `tls_inspector` waits `listener_filters_timeout: 5s` with `continue_on_listener_filters_timeout: true` (`deploy/gitops/base/sandbox-credential-broker.yaml:47-48`). Its comment (`:45-46`) says "A protocol whose server speaks first still passes, with no SNI, once the inspector gives up". Production shows the 5 s boundary exactly, and nothing passes after it in either direction. The broker's no-SNI path itself works when bytes come at once (`curl https://1.1.1.1/` → `301`; `broker.go:167` `noSNIHost`, `:285-289`), and `servePassthrough` (`broker.go:418`) dials before reading any client byte. So the stall is in Envoy's continue path, the `tcp_proxy` tunnel that follows it, or Cilium's redirect around it. `scripts/verify-sandbox-transparent-broker.sh` never sends a connection that is silent for 5 s.
- **Cap.** `DefaultTransparentMaxConnsPerPod = 128` and `DefaultTransparentMaxConns = 1024` (`lego/backend/internal/sshgateway/sandboxbroker/broker.go:49-50`), set again in `lego/operator/config/ssh/deployment.yaml:250-253`, on `replicas: 2` (`:10`). The limiter refuses the 129th of a Pod on a replica with `429 too many concurrent broker connections` (`broker.go:272-276`), which Envoy turns into a reset of the sandbox's connection. ADR122 D6 item 8 ("Caps", `docs/ADR122-sandbox-credential-brokering.md:137`) sized these against "render.com/docs/sandboxes-limits names no per-sandbox connection limit", but render.com/docs/outbound-connections (read at hash `cdad88933890` by w41/m4 on 2026-12-21, and again on 2026-12-22 with the same numbers) says "Render limits how many outbound connections each … sandbox can have open at once": 4,096 under `allow-all`, 1,024 "across all allowed hostnames" under `allow-list`, 0 under `deny-all`. The ledger row for that page (`docs/render-artifacts/docs-pages.md:142`) and w41/011 still read "bex caps none", which is true of services and of a sandbox's other ports, not of its 443.

## Variant, not a gate

Render's outbound-connections page collects a sandbox connection's destination hostname only "for outbound HTTPS connection attempts from" sandboxes with an allowlist policy or "in a group using brokered credentials", and its brokered-credentials FAQ lists a sandbox "running since before its group's very first brokered credential was created" as one that gets no injection. Both read as Render inspecting only those sandboxes' HTTPS, so an `allow-all` sandbox whose group has no credential leaves directly there. w4/m1208 chose to redirect every group sandbox so that a new credential reaches running sandboxes at once. Leaving uncredentialed `allow-all` sandboxes off the redirect would also remove the address-fallback and idle differences above. File it as its own item if t001 and t002 leave either difference standing. _Filed 2026-12-23 by t004 as [w8-routine/487](../../487.md): both differences stand with the redirect on `sandbox-tcp-443`._

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8-routine`), sweep `090e`, 2026-12-22, on production pin `882ad4b76eee`, which carries w4/m1208's transparent entry and w4/859's CA variables.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for sandboxes ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md)): Render's sandbox "allows outbound network traffic to any destination using any protocol" by default (render.com/docs/sandboxes-creating) and holds 4,096 connections.
- **Expected outcome:** a sandbox's HTTPS on 443 behaves as on any other port for a slow or server-first client, and a crawler, a load test or a wide `npm`/`pip` fan-out in a sandbox is not reset at its 257th connection.
- **Why now:** the redirect went live on 2026-12-22 for every group sandbox, credentials or not, so every sandbox meets both limits today; the 256-connection bound and the gateway's shared 2,048 also cap the platform as sandbox use grows. Render parity is included: sandbox egress is a tenant-facing surface.
