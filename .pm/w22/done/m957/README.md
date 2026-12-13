# w22 · m957 — A bex sandbox serves port 44772 like any other port, as on Render: sandbox Pods stop running OpenSandbox's execd, and the reservation goes

**Worker:** worker22 **Goal:** every port from 1 to 65535 of a Render sandbox on bex is the user's: a server the user runs on 44772 binds it, `ports expose` takes it, and its public URL serves it, as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prove nothing bex runs reaches execd: an inventory of every caller, and a dev-N run with execd killed — **DONE** | 45m | — |
| [t002](done/t002.md) | Sandbox Pods stop running execd: bex's execd image installs a command runner that listens on nothing, pinned in `sandbox-cluster.toml` — **DONE** | 1h | t001 |
| [t003](done/t003.md) | bex-api and the edge stop refusing 44772, except for a Pod that still runs execd — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Cilium: the execd ingress and the server's 44772 egress go, the edge reaches every TCP port of a new Pod; validators, the dev-env policy and the isolation matrix follow — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Walk it with the unmodified Render CLI on dev-N and on production; ADR104, ADR042, ADR018 and the checklist follow — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~6h**.

## Definition of done

1. A sandbox created after this milestone runs no process listening on 44772 (or on any port the user did not start), and every exec, file copy, suspend, resume, snapshot and agent-session flow works as before (t001's matrix, re-run on the new image).
2. `sandboxes ports expose <sandbox> 44772` with the unmodified Render CLI v2.43.0 answers 200 with the URL, a create with `exposedPorts` naming 44772 succeeds, and REST, GraphQL and MCP agree; `go test ./...` in `lego/backend` passes.
3. A server the user runs on 44772 in a new sandbox is served at `https://<sandboxId>--44772.<domain>` on dev-N and on production (the latter once the production pin carries this milestone and w22/m939's commits).
4. A Pod created before t002 that still runs execd never has execd served: its 44772 URL answers as a port nothing of the user's listens on, and the isolation matrix proves the edge cannot reach that execd.
5. ADR018's ports row loses its "Differs: 44772" sentence and its ◐ for this reason, ADR104 § Reserved ports names no reserved port for `/v1/sandboxes` Pods, and ADR042's flow table drops the execd row.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/062](../../done/062.md) (found by w22/m939 t007, 2026-12-10): on dev-10 the unmodified Render CLI v2.43.0's `sandboxes ports expose <sandbox> 44772` printed `Error: received response code 400: port 44772 is reserved for the sandbox's command runner: expose another port`. The note offered moving execd off the user's ports or the user's sign-off on the reservation. No sign-off exists, and none is needed to reach Render's behavior, so this milestone takes the parity option ([AGENTS.md](../../../../AGENTS.md) Rules: a divergence stands only with the user's sign-off, and parity work is never parked on an optional decision).
- **Findings at promotion (2026-12-10):**
  - The refusal lives in three places: `validatePort` (`lego/backend/internal/sandbox/exposed_ports.go`), `resolvePort` (`internal/sandbox/ports.go`) and the edge (`internal/sandboxports/proxy.go`), all keyed on `sandboxhost.ExecdPort`.
  - bex-api calls only the OpenSandbox server's lifecycle routes (`internal/sandbox/client.go`: create, get, list, pause, resume, metadata, renew, delete, snapshots). Commands and file copies run through `bex-ssh-gateway` and `pods/exec` (`exec.go`'s `GatewayURL` and `FileGatewayURL`), not through execd.
  - The OpenSandbox server 0.2.2's Kubernetes provider makes no HTTP call to execd. Its only path there is its `/sandboxes/{id}/proxy/{port}` route (`opensandbox_server/api/proxy.py`), which bex-api never calls.
  - execd v1.0.16 listens on TCP only: `--port`, default 44772, with no Unix-socket option (`components/execd/pkg/flag/parser.go`). Moving it to another port would only reserve that port instead, so the parity fix is to stop starting it.
  - OpenSandbox's `bootstrap.sh` (v1.0.16) starts it as `$EXECD &`, with `EXECD=/opt/opensandbox/execd` set by the server, before it runs the user's command. The `execd-installer` init container copies `./execd` out of `execd_image`, and bex builds that image itself (`deploy/opensandbox/execd.Dockerfile`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR104 § Ports and public URLs (Reserved ports); ADR018's ports row ([render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md)).
- **Expected outcome:** code written against Render's docs that serves on 44772 runs on bex unchanged, and one less daemon runs in every sandbox, with one less inbound flow into it.
- **Why now:** w22/m939 made the ports API live; 44772 is its one recorded drift, and ADR018's row stays ◐ until it goes. The production walk (t005) waits for the production pin to carry w22/m939 (`5cce7315d4`) as well as this milestone.
- **Render parity task:** included (t006). The REST, GraphQL and MCP answers for 44772 change, and the URL behavior changes at the edge. The dashboard is `—` on both sides, because Render's dashboard has no sandbox port operation (w22/m939).

## Parked 2026-12-10 (`/loopx w22`)

- **Done:** t001. Nothing bex runs reaches execd, and dev-10 ran every flow with execd killed and with execd never started ([t001](done/t001.md), [ADR104 § Ports and public URLs](../../../../docs/ADR104-sandbox-render-parity.md#ports-and-public-urls-w22m937)). t002 keeps its plan; its Context records the no-op image t001 tried.
- **Gate:** t003 changes `lego/backend`, so its ship runs `/land`'s real-DB backend suite, which needs at least 6 GiB free on the shared colima Docker VM's `/var/lib/docker`. It had 3.0 GiB when this run started and 1,606 MiB when it ended (this run's sandboxes and snapshots took part of it). The user frees other worktrees' images or volumes, or grows the VM disk; no worker frees another worktree's. t002 and t004 wait with t003: t004's policy for old Pods selects them by the label or annotation t003 chooses, and t002's pin ships with t004's matrix change (t002's Context).
- **Next:** t002 to t004 in order, with t002's dev check on rebuilt dev-N OpenSandbox images, then t005's walk.

## Unblocked 2026-12-13 (`/loopx w22`)

- **Affected:** t002 to t009. **Source:** verified evidence. The gate cleared by itself: `colima ssh -- df -m /var/lib/docker` showed 30,093 MiB free on 2026-12-13, above the 6,144 MiB `scripts/backend-test-deps.sh` requires for `/land`'s real-DB backend suite.
- **Correction found on resuming:** a resume does not take the newly pinned execd image. OpenSandbox's controller (`e95681e7`, `continueResume` in `kubernetes/internal/controller/batchsandbox_pause_resume.go`) recreates a resumed Pod from the BatchSandbox's stored template and swaps only the containers' images for the snapshot's, so the `execd-installer` init container, and execd with it, stay what the sandbox was created with for its whole life. t001's resumed Pods ran without execd because their sandboxes were created after the image swap. So t003 tells the two kinds of Pod apart by a label the BatchSandbox template stamps, which shipping with the pin makes true of exactly the Pods that run no execd, resumed ones included; t004's policy selects the same label.
- **Next:** t002 to t004 in order (t002's pin and the template's label ship together once `sandbox-execd-image.yml` has published the image), then t005's walks.

## Parked 2026-12-13 (`/loopx w22`)

- **Done:** t002 and t003 shipped, with t004's policy, validator, dev-env and matrix changes. `bf46d25b0a`: bex-api, the edge, REST, GraphQL, MCP and the CLI contract take 44772; only a Pod labelled `bex.co/execd: none` is served there and admitted by Cilium; `sandbox-execd-ingress` and the lifecycle server's 44772 egress are gone; the execd image's execd exits at once. `f6e67a478c`: that image is pinned (`sandbox-execd-image.yml` run 49124159864, `execd-check.sh` passed on amd64 and arm64), and both BatchSandbox templates stamp the label. On dev-10 a Pod shaped like OpenSandbox's listened on nothing with the new image and a user's server bound 44772, where the old image's execd held it ([t002](done/t002.md)).
- **Gate:** the edge and bex-api run the new code once production's pin carries it, and the rest is production-only: the isolation matrix needs Cilium and Hubble (dev-N runs Calico), dev-10 deploys no sandbox-ports edge, and dev-10's agent leg needs about 20 GB of the shared colima VM.
- **Next:** once the pin carries `f6e67a478c`: dispatch `isolation-matrix.yml` and read the 44772 legs (t004 step 4); then t005 as the QA user in a disposable `bex-canary` sandbox with the unmodified Render CLI v2.43.0 (a new sandbox's Pod carries `bex.co/execd: none` and listens on nothing; `create --expose-ports 44772`, a server on 44772 served at its URL over HTTP and WebSocket, hide and expose again; t001's flow list re-run); then t006 to t009.

## Unblocked 2026-12-13, second time (`/loopx w22`)

- **Affected:** t004 (step 4) to t009. **Source:** verified evidence. The gate cleared by itself: production's pin `80b8034341` (`19c25c3dff0f`) carries `f6e67a478c` and w22/m939's `5cce7315d4` (`git merge-base --is-ancestor` holds for both). On production `opensandbox-server` mounts `opensandbox-config-md8c82gfd8`, whose `execd_image` is `sandbox-execd-bf46d25b…@sha256:4cb13110…` and whose BatchSandbox template stamps `bex.co/execd: none`; bex-api and `bex-sandbox-ports` run the pinned `bex-operator@sha256:c0224ae3…`; `sandbox-ports-execd-free-ingress` is applied.
- **Next:** `isolation-matrix.yml` run 49142313056 (dispatched with the agent and retention legs, so an agent session's setup, held turn, Stop turn and next message run on the new pin), then t005's walk as the QA user in a disposable `bex-canary` sandbox, then t006 to t009.


## Closeout 2026-12-13 (`/loopx w22`)

- **Verdict: done.** Production's pin `19c25c3dff0f` serves 44772 like any other port in every sandbox created since it, walked with the unmodified Render CLI v2.43.0.
- **DoD 1:** a new sandbox's Pod, a resumed one and a restored one carried `bex.co/execd: none`, listened on nothing and ran no execd, and t001's flows passed on it ([t005](done/t005.md)); an agent session's setup, held turn, Stop turn and next message passed in isolation-matrix run 49143927871 ([t004](done/t004.md)).
- **DoD 2:** `ports expose … 44772` printed the URL, `create --expose-ports 44772` succeeded, and REST, GraphQL and MCP agreed live ([t006](done/t006.md)); `go test ./...` in `lego/backend` passed in the ship's real-DB gate.
- **DoD 3:** a user's server on 44772 was served at `https://<sandboxId>--44772.onbex.co` over HTTPS and WebSocket on production. Not on dev-N: dev-10 deploys no sandbox-ports edge, and building its agent leg takes about 20 GB of the shared colima VM, so dev-10's evidence stays t001's and t002's (a user's server bound 44772 and answered through a port-forward).
- **DoD 4:** the resolve verb answers `noListener` for 44772 of an unlabelled Pod, and the edge answers 502 without dialing (unit tests, and t008's resume case); the matrix's edge identity was denied 44772 of an unlabelled stand-in. No older Pod could be made live: the label is immutable on a Pod, and the three left on production were suspended.
- **DoD 5:** ADR018's ports row is ✅, ADR104 § Reserved ports names none, and ADR042's flow table has no execd row.
- **Found on the way:** the matrix's owner check broke with w9/m1015 (fixed in `70a41c9ab6`), its cleanup can no longer delete its workspaces since w33/m975 ([w22/089](../../blocked/089.md)), and bex refuses env names Render does not reserve ([w22/090](../../done/090.md), promoted to [w22/m1088](../../blocked/m1088/README.md)).
