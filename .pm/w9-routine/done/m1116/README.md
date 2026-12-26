# w9-routine · m1116 — Docker and Docker Compose run in a sandbox and an agent session, as on Render and Devin

**Worker:** worker9 **Goal:** in every workspace, a sandbox created with no options and an agent session's sandbox can start `dockerd`, `docker build` an image and `docker compose up` an app with its database, as Render's Firecracker sandboxes and Devin's machine can. The platform floor (nodes, the Kubernetes API, metadata, private ranges, other tenants) and every `networkPolicy` hold against the nested Docker. **Status:** done (2026-12-25: every new sandbox runs Docker, a build and Compose, and the backend's database tests run in an agent session)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The OpenSandbox server can give the sandbox container Docker's capabilities and a `/var/lib/docker` volume, off by default](done/t001.md) — **DONE** | 2h | — |
| t002 | [A Docker-capable sandbox regime: only a pod on the approved class may add `SYS_ADMIN` and `NET_ADMIN`; every other sandbox pod keeps today's floor](done/t002.md) — **DONE** | 3h | — |
| t003 | [Build the gVisor route and prove it on a real bex sandbox node with `sandbox-docker-spike.sh --isolation`](done/t003.md) — **DONE** | 2h30m | t001, t002 |
| t004 | [Every sandbox runs on the Docker-capable class, and the default image and the agent template run Docker with no extra flags](done/t004.md) — **DONE** | 2h | t003 |
| t005 | [Production: Compose in a default sandbox and the backend's test dependencies in an agent session, the floor probed again](done/t005.md) — **DONE** | 1h30m | t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 15m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 30m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t008 |

## Definition of done

- In `bex-canary`, the unmodified Render CLI creates a sandbox with no `--plan` or other option, and in it `dockerd` starts, `docker run hello-world` pulls from Docker Hub, `docker build` builds, and a two-service `docker compose up` (an app and Postgres) answers by service name and on its published port.
- An agent session on the bex repository runs `bash scripts/backend-test-deps.sh up` and a `BEX_TEST_DB_URI` test passes inside its sandbox.
- `scripts/sandbox-docker-spike.sh --isolation --observer …` passes on the production node the sandboxes run on, with a second node in the path: the platform floor, raw-packet and spoofing probes, and the allow-list's FQDN and SNI checks.
- A sandbox pod that is not on the approved class, or asks for any other capability, `privileged`, or a `hostPath`, is still refused by admission.
- [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) row "Docker and Docker Compose inside a sandbox" reads ✅, and [ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#d6--isolation-runtime-and-docker-in-a-sandbox) records the route, the measurements, and what a customer still notices (bridge networking slower than host networking; registry hostnames an allow-list must name).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-14; aspect: Render Sandboxes), item 5. Verified against `origin/main@bce6d926d5` and filed by `/pmx 3,5 to w9-routine`.
  - **Render** (read 2026-12-14):
    - render.com/blog/introducing-render-sandboxes: "Inside a sandbox, agents can use Docker and Docker Compose to start a copy of your app and its database side by side, then test their changes before you deploy."
    - render.com/sandboxes: "Each Render sandbox runs in its own Firecracker microVM, so agents can use Docker". Its FAQ "Can I run Docker Compose inside a sandbox?" answers "Yes. Run your app, database, and other dependencies together for testing. The containers share the sandbox's resources and lifetime."
    - Render documents no opt-in for it.
  - **Devin** (read 2026-12-14): docs.devin.ai/use-cases/tutorials/containerization. "Devin moves on to install Docker on its local machine and then create our initial Dockerfile, docker-compose.yml, and .dockerignore so that it can begin testing the container setup."
  - **bex:**
    - ADR018 row 63 is ⚠️ awaiting sign-off. `dockerd` does not start under the pool's plain runsc (`can't initialize iptables table 'nat'`).
    - PSS `baseline` on every `<ws>-sandbox` namespace refuses `SYS_ADMIN` and `NET_ADMIN`.
    - `bex-sandbox-pods` admits only `runtimeClassName: gvisor`.
  - **[ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#d6--isolation-runtime-and-docker-in-a-sandbox)** (w22/m312, 2026-11-10 and 2026-11-16) measured Docker 27–29, `docker build` and Compose working on a throwaway node:
    - It ran under runsc `--net-raw` (plus `--allow-packet-socket-write` for Docker 28).
    - The platform floor and the allow-list held against raw packets, spoofing and the nested Docker's DNS.
    - Production's runsc pin is too old for Docker 29.
  - **Production usage** (2026-12-14): 975 agent-session sandboxes in 30 days.
    - The repo's backend tests start their dependencies with `docker run` (`scripts/backend-test-deps.sh`).
    - So a routine session on this repository skips every `BEX_TEST_DB_URI` test today.
- **Goal linkage:**
  - Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for Render Sandboxes.
  - Devin parity for agent sessions ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)).
- **Expected outcome:** customers' agents run their whole stack in a sandbox, as Render's launch post shows. bex's own routine sessions run the backend's database tests instead of skipping them.
- **Why now:** Render and Devin both lead with it, and bex refuses it outright.
  - [w6/m331](../../../w6/blocked/m331/README.md) has put a Kata node (`bm-bex-3121194`) in the cluster behind a trial taint. Its README names Docker as waiting on the same node-pool choice.
  - Row 63 has read "Nothing is built or filed until the user chooses" since 2026-11-16. That parks parity work on a decision, which [AGENTS.md](../../../../AGENTS.md) forbids.
- **Decision state, recorded honestly:**
  - **Filing schedules the work; it signs nothing off.** `/pmx` filed this; the user did not sign off ADR104 D6's choice.
  - **Recommendation:** ADR104 D6 recommends building it (option 1), and ADR008 makes the parity choice the default, so the tasks implement it rather than sign row 63 as a divergence.
  - **Still open for the user:**
    1. w6/m331's MTU fix and whether its trial continues to t007 or ends at t009's no-go (t003 follows whichever it is).
    2. Under the gVisor route, a roll of the production sandbox pool for a new runsc handler. Pair it with [w9-routine/m349](../../done/m349/README.md) t006's roll, which the user also holds.
    3. The cost of a node, if the route needs one.
    4. ADR042 D5 once refused to relax the sandbox namespace's Pod Security. t002's design must win that argument in the ADR and in review, not by default.
- **Render parity task included:** the change is customer-visible in every sandbox. REST, GraphQL and MCP payloads do not change, but the behavior behind `create-sandbox` and `exec` does. t006 also checks Devin's behavior for agent sessions.

## Parked 2026-12-14

- **Affected:** w9-routine/m1116 t003 to t009.
- **Done (off in production):**
  - t001: the OpenSandbox server's `[kubernetes.sandbox_docker]` adds Docker's capabilities and a `/var/lib/docker` emptyDir to the sandbox container.
  - t002: a sandbox namespace may enforce Pod Security `privileged` under the `bex-sandbox-pods` baseline floor, which admits `SYS_ADMIN` and `NET_ADMIN` only on the Docker RuntimeClass. bex-api's `BEX_SANDBOX_POD_SECURITY` picks the level.
  - Both are recorded in [ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#d6-building-option-1-the-servers-sandbox-container-and-the-admission-regime-w9-routinem1116-2026-12-14).
- **Gate (t003, the user's, through w6/m331).** t003 picks the route from [w6/m331](../../../w6/blocked/m331/README.md) t009's go or no-go, and m331 is parked on two of the user's decisions:
  1. How packets over 1,400 bytes from Cloud nodes to the AX42-1's vSwitch are handled.
  2. Whether the measured 1.97× replay continues the Kata trial to t007 or ends it at t009's no-go.
- **Why no other task can go first.** Each of t004 to t009 depends on t003, so nothing else in this milestone can start before that gate clears.
- **Still the user's once the route is known:** a production sandbox-pool change for a new runsc handler (gVisor route, paired with [w9-routine/m349](../../done/m349/README.md) t006), or the AX42-1's cost (Kata route). Filing this milestone signed off neither.
- **Next, once m331 records its verdict:** read ADR105's t009 record, write the route into ADR104 D6, and rename `dockerRuntimeClass` in `deploy/gitops/base/sandbox-pod-admission.yaml` if the class is Kata's `sandbox`. Then run `scripts/sandbox-docker-spike.sh --isolation --observer …` on the route's production node with a second node in the path (t003 step 3).

## Decision 2026-12-23 (`/unblock w9-routine`)

- **Affected:** t003 to t009.
- **User decision:** take the gVisor route now, without waiting for w6/m331's Kata trial. This also signs off [ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#d6--isolation-runtime-and-docker-in-a-sandbox) option (1) in its cheaper variant: the Docker class shares today's sandbox pool.
- **Authorized:** one replacement of the production sandbox node, new node first. The old node drains only after every isolation check has passed on the new one. The user accepts that sandboxes still running on the old node then end.
- **Not authorized:** a node that stays and adds a monthly cost, or anything about the AX42-1.
- **What a customer gets:** `dockerd`, `docker build` and Compose work with no option, as Render ([sandboxes](https://render.com/sandboxes)) and Devin offer. A download from a container on the default bridge network is clearly slower than on the host network (24 to 31 s against 0 to 1 s in the spike). Say so in the docs.
- **Why not wait:** read on production 2026-12-23, `bm-bex-3121194` is not a node and no bare-metal host exists; the 2026-12-18 rebuild did not bring it back. So the Kata route has no node to run on. Its future is [w6/m331](../../../w6/blocked/m331/README.md)'s own decision (`/unblock w6`), and a later move to Kata can replace the class without a customer noticing.
- **If an isolation check fails** on the bex node, turn nothing on, put the pool back and park with the failing check. That is a new decision for the user.

## Roll plan 2026-12-24 (w9-routine/m1116/t003 steps 4 to 6, written before the roll)

- **State before.** One sandbox node, `bex-sandbox-2rntg-bpsxw` (cpx42, `release-20260622.0-bex.4`); MachineDeployment `bex-capi/bex-sandbox` at 1 replica on `bex-sandbox-k135-cpx42`. Nothing but DaemonSets and sandboxes runs on it. The live `KubeadmConfigTemplate` equals the one in git before `0eb769d076`.
- **Only two live objects change:** the pool's `KubeadmConfigTemplate`, and `replicas` on its MachineDeployment. Cluster API compares the template's name, not its content, so applying it does not roll the old node.
- **Forward:**
  1. Apply the committed template with one more taint, `bex.co/proving=true:NoSchedule`, which no tenant sandbox tolerates. Scale `bex-sandbox` to 2.
  2. When the new Machine has its own `KubeadmConfig`, apply the old template again. If the old node dies during the checks, its replacement is then today's node, not an unproven one.
  3. On the new node: the binaries' digests, both runtime handlers, and that the `gvisor` class still gets no raw socket. Then `scripts/sandbox-docker-spike.sh` for Docker 27, 28 and 29 with `--isolation`, under the allow-all and the allow-list posture, with the peer on the old sandbox node.
  4. Only when every check passes: apply the committed template, remove the proving taint, and wait for the pool's DaemonSets on the new node (shared filesystems, the agent image, the egress meter).
  5. Cordon the old node. At a quiet hour count its running sandboxes, annotate its Machine `cluster.x-k8s.io/delete-machine=yes`, and scale back to 1.
- **Rollback before step 5** (the old node still serves every sandbox): annotate the **new** Machine `cluster.x-k8s.io/delete-machine=yes`, scale to 1, apply the old template, and uncordon the old node if it was cordoned.
- **Rollback after step 5** (the old node is gone): `git show 0eb769d076^:infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml`, apply its `KubeadmConfigTemplate`, scale to 2, wait for the node and its DaemonSets, then cordon, annotate and remove the new one. Revert `0eb769d076` in git, so that the drift check stays clean.
- **If Hetzner refuses the server** (a limit or no stock): scale to 1, apply the old template, and park with that as the gate.
- **Cost:** one extra cpx42 (€0.1314 an hour) while both nodes exist.

## Parked 2026-12-25

- **Live in every workspace:** a new sandbox runs Docker, a build and Compose, and every isolation check passes on the production node ([ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#turned-on-2026-12-25-w9-routinem1116t004)). The pool has one cpx42 node, as before.
- **Not live yet:** the default image with the `dockerd` wrapper, and the agent image with Docker in it. Both come with the next bex-api and agent-image pin.
- **Gate:** ``pin must carry `527a9b2a11` ``. Nobody has to do anything; the scheduled deploy writes the pin.
- **Next step:** [t005](done/t005.md)'s "Left" list, about 30 minutes: the default image's three steps in a sandbox with no options, then an agent session on the bex repository that runs `bash scripts/backend-test-deps.sh up` and one `BEX_TEST_DB_URI` test. Then ADR018's Docker row to ✅, [t006](done/t006.md)'s last line, and [t009](done/t009.md).
- **Rollback, if Docker has to go off:** ADR104 D6, "To turn it off".

## Unblocked and closed 2026-12-25

- **Gate cleared:** the pin `46118435a76a` carries `527a9b2a11`, and bex-api, the default sandbox image and the agent image were the ones it brings.
- **Definition of done,** item by item:
  1. The default sandbox: [t005](done/t005.md), steps 1 and 2.
  2. The agent session: `up` and a `BEX_TEST_DB_URI` test passed, after `f98a930cbe` gave the test Postgres an amd64 image.
  3. The isolation checks with a second node in the path: [t003](done/t003.md).
  4. The admission refusals: [t004](done/t004.md).
  5. ADR018's Docker row reads ✅, and ADR104 D6 has the route, the measurements and what a customer still notices.
- **Follow-ups:** [w9-routine/168](../168.md), [w9-routine/169](../../blocked/169.md) and [w9-routine/170](../../blocked/170.md) from the switch; [w9-routine/173](../../blocked/173.md), [w9-routine/174](../../blocked/174.md), [w9-routine/175](../../175.md) and [w9-routine/176](../../176.md) from the walk.
