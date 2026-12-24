# w8-routine · m989 — An `allow-all` sandbox started while its group has no brokered credential reaches port 443 directly, as on Render

**Worker:** worker8 **Goal:** a group sandbox whose group had no brokered credential when its Pod started leaves the credential broker's redirect, so its TCP 443 leaves directly, as every other port does. A connect to an unreachable first address then fails and the client tries the next one. A connection idle for minutes stays open. A sandbox in a group with a credential is still injected as today, and a sandbox started before its group's first credential gets it after a suspend and resume, which is what Render's FAQ tells its users to do. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex stamps a group sandbox's Pod as direct when its group has no credential at create, at snapshot restore and at resume, and drops the stamp at a resume once the group has one — **DONE** | 1h30m | — |
| [t002](done/t002.md) | The redirect leaves a stamped sandbox out, and kind shows its 443 falls back and stays open while a credentialed group's sandbox is still injected — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | ADR122, ADR042, ADR022 and the docs ledger say which group sandboxes' 443 reaches the broker, and when a new credential reaches a running sandbox — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Production walk: fallback and idle on 443 in an uncredentialed group, injection in a credentialed one, and the first credential after a suspend and resume — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 5h15m**. **DONE 2026-12-24**: t001 to t003 shipped in `0876669d52`, and the production walk on pin `9041f9a5e17a` held DoD lines 1 to 4.

## Definition of done

On production, in `bex-canary` as the QA user, with `api.bex.co:8443` (the same Cloudflare edge, never redirected) as the control:

1. In a new `allow-all` sandbox of the default group, which has no credential: `curl --connect-timeout 4 --resolve api.bex.co:443:192.0.2.1,104.21.29.76 https://api.bex.co/healthz` tries the second address and answers, as the same command on `:8443` does. Today it exits `35` at `ip=192.0.2.1` in 0.05 s.
2. In the same sandbox, a keep-alive connection to `api.bex.co:443` that is idle both ways for 6 minutes answers a second request on the same socket. Today the broker closes it at 300.3 s.
3. In a disposable group with a `header` credential on `httpbin.org`, a sandbox created after the credential gets it into `curl --noproxy '*'` and Python's `http.client` over a certificate issued by `bex-sandbox-credential-broker-ca`, as w4/m1208/t006's walk read.
4. A sandbox created in a disposable group before the group's first credential reaches `httpbin.org` with its own certificate and no injected header. After a suspend and a resume, the same request gets the header.
5. `scripts/verify-sandbox-transparent-broker.sh` holds DoD lines 1, 2 and 3 on kind, and its new checks fail when the redirect's selector ignores the stamp.
6. ADR122 D6 item 8 and the ledger rows for `outbound-connections` and `sandboxes-brokered-credentials` say which group sandboxes reach the broker and when a new credential reaches a running sandbox.

## Findings from triage (2026-12-23, `3d86377d88`)

**The premise holds on `origin/main` and on production's pin `c021b2d71208`.**

- `sandbox-credential-broker-redirect` selects every `allow-all` Pod with `bex.co/sandbox-group` (`deploy/gitops/base/sandbox-credential-broker.yaml:150-160`). For TCP 443 its rule wins over `sandbox-egress-allow-all`'s port-less allow, so Envoy accepts the TCP connect before the broker dials. curl never sees the first address fail, so it never tries the second.
- The broker passes an uncredentialed group's connection through at once (`Broker.serveUnnamed`, `lego/backend/internal/sshgateway/sandboxbroker/broker.go:601`). That passthrough still closes once nothing has moved either way for `BEX_SANDBOX_BROKER_IDLE_TIMEOUT`, 5 minutes (`broker.go:59`, `lego/backend/cmd/ssh-gateway/main.go:1255`). w8-routine/444 kept that bound on purpose, so that a dead sandbox's tunnel still ends.
- Neither difference can be fixed inside the redirect. The interception completes the TCP handshake itself, and only leaving the connection alone restores both.

**Render (read 2026-12-23).**

- render.com/docs/outbound-connections, § Collected metadata: a destination hostname is "Collected for outbound HTTPS connection attempts from" "Sandboxes with an allowlist" and "Sandboxes in a sandbox group that uses brokered credentials".
- render.com/docs/sandboxes-brokered-credentials, FAQ "Why isn't my credential being injected into my sandbox's requests?": "The sandbox has been running since before its group's very first brokered credential was created. In this case, you can suspend and resume the sandbox so that it reloads its credential configuration."
- Render says nothing about the gateway's idle behavior, nor about what happens once every credential of a group has been deleted.

**Why the stamp marks "direct", not "brokered".**

- ADR042 § Why allow-all is a static policy (`docs/ADR042-sandbox-cluster-substrate.md:132`) keeps every world or CIDR rule out of what bex-api may write. So the redirect stays a GitOps object, and bex-api marks the Pods it should skip with a label stamped through OpenSandbox metadata, which callers cannot set (ADR042 D4).
- Argo CD applies `deploy/gitops/base` from `main` at once, while bex-api follows the pin. If the redirect required a positive label, it would drop every running sandbox of a credentialed group as soon as Argo applied it, before any Pod carried the label. That would need two ships with a pin gate between them, plus a relabel of running Pods. OpenSandbox's metadata PATCH cannot do that relabel: it patches only the BatchSandbox's `metadata.labels` (opensandbox-server 0.2.2, `services/k8s/kubernetes_service.py` `patch_sandbox_metadata`, `services/k8s/workload_provider.py` `patch_labels`), and bex-api has no `patch` on Pods (`deploy/gitops/base/bex-api-apps-rbac.yaml`).
- A label that excludes is safe at every step. No Pod carries it when the redirect learns to skip it, and a Pod gains it only when it starts. A wrong stamp costs a credentialed group's sandbox its injection. It never widens what the sandbox reaches: `allow-all` already allows every port directly, and `sandbox-egress-default-deny`'s floor holds without the broker (ADR042 § Sandbox network policies, "The floor holds under every policy").

**Choices the worker makes, and reports under `decisions:`.**

- **A sandbox started before its group's first credential gets it only after a suspend and resume, as on Render's FAQ.** Today bex applies a new credential to running sandboxes at once. ADR122 still says so at line 43, with a reason that is gone: a sandbox no longer carries a proxy variable. Keeping "at once" would mean relabelling running Pods, which nothing in bex can do today (above). The variant is a Pod relabel by a component that can patch Pods, such as the operator, whose ClusterRole already does. File it if t005 finds it wanted.
- **"Has a credential" means any credential of the group at the Pod's start, enabled or disabled.** A disabled credential that is enabled again then reaches the sandbox at once. The other reading is Render's "very first": a group that ever had a credential stays brokered after every credential is deleted. That reading needs a marker on `sandbox_groups`. The first reading needs none and matches the plain words "a sandbox group that uses brokered credentials".
- **The label's name and value**, for example `bex.co/sandbox-https: direct`. It goes in `lego/types/v1alpha1/labels.go`, beside `LabelSandboxGroup`, so the stamp, the gitops selector and the egress meter can never drift apart.

**Not tasked here.**

- An `allow-list` sandbox's 443 stays on `sandbox-https` whether or not its group has a credential, because Render collects every allowlist sandbox's hostname. Its idle cut and its accepted connect to an unreachable listed address stand. Render's behavior for them is unmeasured.
- A credentialed group's passthrough connections keep the 5-minute idle cut (w8-routine/444). Render's gateway behavior is unmeasured.

## Progress (2026-12-23, `0876669d52`)

- **Shipped.** t001 to t003 shipped in `0876669d52`:
  - bex-api stamps `bex.co/sandbox-https` on an `allow-all` group sandbox at create, restore and resume: `direct` while its group has no credential, `brokered` once it has one.
  - The redirect leaves `direct` out (`NotIn`).
  - The egress meter keeps a `direct` Pod out of the joint budget.
  - `bex-sandbox-pods` keeps the label valid and immutable.
  - ADR122 D6 item 8 (Which group sandboxes), ADR042, ADR022 and both ledger rows say so.
- **A resume needs a carried OpenSandbox server patch.** t001 step 1 found that a resumed Pod takes its labels from `spec.template` only, and the metadata PATCH never writes the template. `deploy/opensandbox/patches/server-resume-template-labels.py` carries the label into the template in the resume's own `spec.pause=false` patch ([t001](done/t001.md)). The deploy pins the server image together with bex-api, so DoD line 4 needs nothing more than the same pin.
- **Kind.** Step 9 of the kind matrix holds DoD lines 1 to 3 (the fallback, the idle connection, and no injection for a sandbox stamped `direct`). Run `51505354976` passed it, and run `51505359155`, which drops the selector's expression, failed exactly those three checks ([t002](done/t002.md)). DoD line 5 holds.
- **Next.** Once the newest `chore(deploy): pin platform images to <sha>` carries `0876669d52`, run t004's production walk, then t005 to t008.

## Unblocked (2026-12-24, `/loopx w8-routine`)

- **Affected:** w8-routine/m989/t004 to w8-routine/m989/t008.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to 9041f9a5e17a` (`6e416172ed`, 10:56 UTC) carries `0876669d52` (`git merge-base --is-ancestor 0876669d52 9041f9a5e17a`). The same pin moves the OpenSandbox server image (`deploy/opensandbox/kustomization.yaml`) that carries `server-resume-template-labels.py`.
- **Next:** t004 walks DoD lines 1 to 4 in `bex-canary` as the QA user, with disposable sandboxes and groups only, then t005 to t008. No gate is left.

## Production walk (w8-routine/m989/t004, 2026-12-24 12:32–12:47 UTC, pin `9041f9a5e17a`)

**DoD lines 1 to 4 hold.** The walk used the HEAD build of `bex` (`6088a42eea`) as the QA user, signed in by headless device login (`scripts/qa-login.sh`) into an isolated config. Sandboxes came from `bex sandboxes create --name … --idle-timeout 900 --timeout 7200 --wait -o json`, all `allow-all` on plan `1c-2g`. Probes were copied in with `bex sandboxes copy` and run with `bex sandboxes exec`, and `api.bex.co:8443` was the control. No sandbox had a proxy variable. Nothing read the Pods' labels: `scripts/ops/fetch-app-kubeconfig.sh` needs `HCLOUD_TOKEN`, which this host lacks, so the stamp shows only in behavior.

- **Fixtures, all `(disposable)`.**
  - `sbx-dcmh1nset43s73e6sffg` (disposable, `qa-20261224-m989-a`) was in `bex-canary`'s default group `sbg-dbpugr7bq3ic73c0acmg`, whose `bex sandbox-groups credentials list` read `[]`. It lived 12:32:31–12:46:21.
  - Group `sbg-dcmh2attgrmc73bn0edg` (disposable, `qa-20261224-m989-cred`) lived 12:33:47–12:47:17. Its credential `qa-m989-header` was a `header` credential, `X-Bex-Qa-M989`, on `httpbin.org` paths `/anything/h/**`, with a random value. Sandbox `sbx-dcmh2dcet43s73e6sg20` (disposable, `qa-20261224-m989-b`) was created after the credential and lived 12:33:57–12:46:22.
  - Group `sbg-dcmh2ettgrmc73bn0eh0` (disposable, `qa-20261224-m989-late`) lived 12:34:03–12:47:18. Sandbox `sbx-dcmh2r5tgrmc73bn0en0` (disposable, `qa-20261224-m989-c`) was created while the group's list was `[]` and lived 12:34:52–12:46:23. The credential `qa-m989-late-header`, shaped like the first, was added at 12:35:18.
- **DoD 1, the fallback.** `curl --connect-timeout 4 --resolve api.bex.co:443:192.0.2.1,104.21.29.76 https://api.bex.co/healthz` in sandbox a answered `200` from `104.21.29.76` in 3.11 s and 3.14 s (exit 0). The same command on `:8443` answered `521` from `104.21.29.76` in 3.12 s and 3.10 s. Before the change it exited `35` at `192.0.2.1` in 0.05 s.
- **DoD 2, the idle connection.** A Node script opened one keep-alive TLS connection to each port and sent `GET /healthz`. It then left each connection quiet both ways for 360 s and sent a second `GET` on the same socket (same local port). `:443` answered `200` and `:8443` answered `521`, both at 360.2 s, and neither connection closed before that. An earlier run at 12:33 also saw no close before 360 s on either port. Its parser missed `:443`'s second answer, whose body came in a chunk of its own, so that run is not counted. Before the change, the broker closed such a connection at 300.3 s. `api.bex.co` presented its own certificate (`Google Trust Services`). `httpbin.org/anything/h/c` from this sandbox presented httpbin's own (`Let's Encrypt`, `YE2`) and got no header.
- **DoD 3, a credentialed group's new sandbox.** In sandbox b, `curl --noproxy '*' -v 'https://httpbin.org/anything/h/x?x=1'` got the header. The echoed value's SHA-256 matched the secret's. The certificate read `subject: CN=httpbin.org` and `issuer: CN=bex-sandbox-credential-broker-ca`. Python 3.11's `http.client` got the header over the same issuer. Python came from `apt-get`, as in w4/m1208/t006, and the script deleted every proxy variable and asserted there were none left. `/anything/other` crossed the broker with no header. `example.com` kept its own issuer (`SSL Corporation`, `Cloudflare TLS Issuing ECC CA 3`).
- **DoD 4, the first credential after a suspend and a resume.** In sandbox c, `curl --noproxy '*'` to `httpbin.org/anything/h/c` got httpbin's own certificate (`Let's Encrypt`, `YE2`) and no header at 12:35:09. After the credential was added at 12:35:18, it still got both at 12:35:39 and 12:35:50. `bex sandboxes suspend --confirm </dev/null` ran at 12:36:06, and the list read `suspended` by 12:39:20. At 12:40:10, `bex sandboxes exec` woke the sandbox and ran the same request: the header (same hash) over `CN=bex-sandbox-credential-broker-ca`. It got the same again at 12:40:15. `/anything/other` crossed the broker with no header, and `example.com` kept its own issuer. The probe script copied in before the suspend was still in `/tmp`.
- **Cleanup.** `bex sandboxes stop --confirm` terminated the three sandboxes at 12:46:21–12:46:23, and REST `GET /v1/sandboxes/{id}` reads `terminated` for each. Both credentials were deleted, and each `GET` answers `404`. Both groups were deleted at 12:47:17 and 12:47:18, and each answers `404`. `bex-canary` lists only its Default group, whose credential list was never touched. The CLI was logged out, and the run's Kratos session was revoked and its jars deleted.
- **Cost.** The three sandboxes lived 2,266 s together (13 min 50 s, 12 min 25 s and 11 min 31 s, about 4 minutes of the last suspended). On `1c-2g` at bex's list price (`sandboxUsage`: $0.084 a vCPU-hour, $0.0133 a GB-hour), that is at most $0.070, even counting the suspended minutes as running. The suspended sandbox's snapshot for 4 minutes cost under $0.0001 at $0.056 a GB-month. Groups and credentials have no price. The walk stayed well within the $1 limit.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/487](../487.md) on 2026-12-23 by `/loopx w8-routine`. w8-routine/m987/t004 filed that note as the variant m987 set aside, after t003's production replay (pin `c021b2d71208`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for sandboxes ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md)), whose default policy "allows outbound network traffic to any destination using any protocol" (render.com/docs/sandboxes-creating), and [ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md) D6 item 8.
- **Expected outcome:** a sandbox in a group without credentials, which is every sandbox of a default group, meets the same 443 as on any other port. A client with several addresses, such as Happy Eyeballs, an SDK retry list or `--resolve`, falls back past a dead one. A database driver, an SSE stream or a long-poll over 443 that sits quiet for more than 5 minutes is not cut. The broker and the gateway also stop carrying traffic they never inject into.
- **Why now:** since 2026-12-22 every group sandbox's 443 goes through the broker. m987 closed the stall and the connection-cap differences, so these two are what remains of it. Render parity is included because sandbox egress is a tenant-facing surface, and the change alters when a new credential reaches a running sandbox.
