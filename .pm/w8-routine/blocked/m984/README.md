# w8-routine · m984 — A native build reaches its build command within seconds of its version lines, as on Render: the build nodes keep the platform's base and runtime images ready

**Worker:** worker8 **Goal:** a native build stops spending about a minute between `Checking out commit` and `==> Running build command`. Today BuildKit starts empty in every build pod and unpacks the 3.2 GB common base and the runtime before the command's step can run. Render's build hosts already hold their build image, and Render's log goes from the version lines to the build command in 0.03–4.4 s. **Status:** blocked (t001's report shipped in `97416a37b6`, and its local measurements are below; its production half and t002 need production cluster access from this host)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Where the minute goes: pulling, importing and unpacking the common base and the runtime, measured on a build-shaped pod and reported by every production build | 1h30m | — |
| [t002](t002.md) | Choose how a build starts with the platform images ready, and amend ADR034 § 6 and ADR060 D3 for it | 1h | t001 |
| [t003](t003.md) | Build nodes keep the platform images ready, and the buildkit phase starts from them, falling back to today's pull | 3h | t002 |
| [t004](t004.md) | Build test: the phases in pod order against a fake BuildKit, held to the new budget | 1h | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout: production walk with the bex CLI | 45m | t007 |

Total: **8 tasks, about 8h50m**.

## Definition of done

1. A build test (t004) runs the clone, cache-restore, resolve and buildkit phases' scripts in pod order against a fake BuildKit that takes 30 s to load platform images the node does not hold ready. On a first build, a cached build with no dependency archive and a `--clear-cache` build, with the node's ready copy present, `==> Running build command` follows the last version line within t002's budget, which is at most 10 s. The test fails with the fix reverted.
2. A build whose node has no ready copy, or whose runtime version the copy does not hold, still builds and goes live. The copy only saves time ([ADR034 § 6](../../../../docs/ADR034-scalable-build-pipeline.md#6-prefer-remote-tenant-scoped-cache-over-node-local-cache): "cache loss may make a build slower, never change its result"). A test covers this.
3. On production, in `bex-canary` with the bex CLI and the QA user, check a disposable free native Node service from `examples/hello-node` (`https://github.com/bex-co/bex` `main`, build `npm install`, start `node main.js`) on its first deploy, a cached deploy and a `--clear-cache` deploy. Check a disposable free native Python service from `render-examples/flask-hello-world` `master` on its first deploy. On each, `==> Running build command` follows the last version line within 10 s. The services are then deleted, and `GET /v1/services/<id>` answers `404`.
4. The ADRs say what the node keeps and why it does not break tenant isolation: ADR034 § 6 and a new ADR060 D3 amendment. [`docs/render-artifacts/live-deploy-following.md`](../../../../docs/render-artifacts/live-deploy-following.md) § The clone lines records the new timing.

## Findings from triage (2026-12-21, `96819d121e`)

- **Production, from w8-routine/477's sweep** (pin `c7652b19a3c4`): no line between the last version line and `Running build command` for 63.4 s (Node, first), 52.3 s (Node, cached, `Downloaded 1.0GB in 11s. Extraction took 0s.`), 60.5 s (Node, `--clear-cache`) and 69.1 s (Python, first). The cached build pulls nothing from a registry for its layers, because they come from the restored layout. It still took 52 s against the first build's 63 s, so on the build nodes the minute is mostly unpacking, not pulling.
- **Sizes** (`docker manifest inspect -v`, amd64): the common base `ghcr.io/bex-co/bex-cnb-run@sha256:a29b7452…` has 20 layers, 799 MB compressed and 3.23 GB unpacked. Node 26's runtime comes from the official `node:26-bookworm` (7 layers, 415 MB), whose `/usr/local/` alone is copied (`COPY --link`, `nativebases.go:149`). `node:26-bookworm-slim` is 85 MB, and `python:3.14-bookworm` is 385 MB.
- **Local reproduction** (the pinned `moby/buildkit:v0.30.0`, `--cpus 2 --memory 8g`, an arm64 host with NVMe, `--opt platform=linux/amd64`). The Dockerfile has the native shape up to the build command: the base, `COPY --link --from=<node:26-bookworm> /usr/local/ /usr/local/`, then a step that changes every build.
  - **Cold** (first build): 53 s to that step. 34 s of it pulled the base from ghcr.io, and about 10 s unpacked it. The full `node:26-bookworm` was pulled and unpacked (11.9 s) only for its `/usr/local/`.
  - **Cached** (`--import-cache type=local` from the first build's `mode=max` export, the source changed): 14 s to that step, 10.1 s of it unpacking 21 layers. The linked runtime came back as its one 66 MB layer, so the full Node image was not needed.
  - The same cached solve takes about 52 s on a production build node, against 14 s here. Unpacking there is about 4× slower. t001 says why: the disk, the CPU, or the snapshotter BuildKit falls back to in that pod (`/var/lib/buildkit` has no volume of its own in `BuildJob`, `build.go`).
- **Why the narration-only fix in the note is not enough:** w8-routine/477's Fix (b) loads the base in the seed's position and prints Render's `Installing <Runtime> version <v>...` before the wait. The wait is still there. A cached build's `Downloaded …` line would come a minute after `Checking out commit`, and a first build's `Installing` line would be followed by a minute of silence. The note's own production check for (b) ("no stretch longer than 10 s … passes without a line") fails either way. So this milestone takes Fix (a).

## t001 so far (2026-12-21)

**The report** (t001 step 2, shipped in `97416a37b6`). Every native build's buildkit phase that succeeds now ends its termination message, after the export's lines, with `prepare <part> <seconds>` lines and a `snapshotter <name>` line. The build log shows none of it (`nativeLogDisplay` and the wrapper's `snapshotterReport`; `TestNativeBuildReportsWhatCameBeforeItsCommand`). The parts are `build.PrepareParts`:

- `total`: from the phase's start to the command's step.
- `silent`: from the version lines to it, or from the phase's start when the resolve phase printed them.
- From the image's solve: `pull` (the layers' downloads, side by side, so they can add up to more than `total`), `unpack` (their unpacking) and `steps` (the steps' own seconds, besides the downloads and unpacking each carried).

The operator logs them as `build prepare seconds`, with the Job's name and the snapshotter (`kubectl -n bex-system logs deploy/bex-controller-manager | grep 'build prepare seconds'`), and observes `bex_build_prepare_seconds{part,snapshotter}` (ADR060 D5).

**Measured here** with the pinned `moby/buildkit:v0.30.0` run as the phase runs it (`buildctl-daemonless.sh`, `--oci-worker-gc=false`, `--cpus 2 --memory 8g`), on the Dockerfiles the resolver writes for `examples/hello-node` (Node 26.13.1, `npm install`) and `render-examples/flask-hello-world` (Python 3.14.10, `pip install -r requirements.txt`), with `--opt platform=linux/amd64` on this arm64 host. The seconds run from the daemon's start to the command's step, and the parts are the report's, read off the same transcripts. For the Node first build the phase's own script also ran end to end in the image: it printed the same parts within 1 s, `snapshotter overlayfs`, and the log it showed before.

| build | snapshotter | to the command | pull | unpack | steps |
| --- | --- | --- | --- | --- | --- |
| Node, first | overlayfs | 41.8 | 49.3 | 12.9 | 5.3 |
| Node, cached (source changed) | overlayfs | 19.7 | 2.4 | 10.9 | 0.1 |
| Node, cached, BuildKit's state on the container's own root | native | 128.9 | 3.2 | 107.9 | 12.1 |
| Python, first | overlayfs | 221.3 | 77.1 | 21.5 | 184.8 |
| Python, cached (source changed) | overlayfs | 23.0 | 2.7 | 12.7 | 0.2 |

A `--clear-cache` build has the first build's shape here (a fresh daemon, nothing imported), so it was not run on its own.

1. **The snapshotter decides the cached build.** With BuildKit's state on a volume (Docker mounts the image's `VOLUME /var/lib/buildkit`), it picks `overlayfs`. With its state on the container's own overlay root, it falls back to `native`, which copies each parent snapshot into the next, and the same cached solve took 128.9 s instead of 19.7 s. Production's cached Node build took 52.3 s with nothing pulled from a registry. `BuildJob` mounts nothing at `/var/lib/buildkit`, so the build pod's state is wherever containerd 2.3.3 puts the image's volume for a `hostUsers: false` pod. The report's `snapshotter` says which. If it reads `native`, an `emptyDir` at `/var/lib/buildkit` is t002's cheapest candidate, though alone it does not reach 10 s (19.7 s here).
2. **The images are not the whole stretch of a first build.** A first or `--clear-cache` build also runs the toolchain's own steps before the command. For Python these are the Poetry venv with `pip install poetry==2.1.3`, the project's `.venv` and `bex-native-python-tools` (109 s, 38 s and 30 s here, under QEMU). For Node they are `ldconfig`, the version check, and the yarn, pnpm and ffmpeg links. It also pulls whole images for one directory each: `node:26-bookworm` for `/usr/local/`, `node:24-bookworm` for `/opt/yarn-v1.22.22`, and `mwader/static-ffmpeg` for two binaries. A ready copy of the base and runtime images alone leaves those steps to run. So t002's candidate 1 should keep the solved toolchain prefix ready for each default runtime: the generated Dockerfile up to `COPY . .`, which `BEX_DEPS_KEY` already hashes. Those steps then come back as cache hits on snapshots already unpacked.
3. **A cached build unpacks everything under one step.** With the layer cache imported, every step before `COPY . .` is `CACHED`, and the first step that needs the root (`WORKDIR`) unpacks the restored layers one after another: about 40 layers and 16 s here, 10.9 s of it unpacking.

**Not measured here: a build-shaped pod** (`hostUsers: false`, the phase's capabilities, BuildKit's state wherever containerd puts it). This host cannot run the mock cluster: `fs.inotify.max_user_instances` is 128, and `scripts/mock-cluster.sh` needs 512 for its eight containers (as for w8-routine/m161). It has no production kubeconfig either: `bash scripts/ops/fetch-app-kubeconfig.sh` stops on `HCLOUD_TOKEN is required` (w8-routine/m781's gate). The runs above used privileged Docker, because with the phase's capabilities alone the Dockerfile frontend's container exited 1 (not investigated). The amd64 RUN steps ran under BuildKit's bundled QEMU, so the Python first build's `steps` are not production's seconds. The downloads and the unpacking are native code, so those parts are.

## Parked (2026-12-21)

t001 is half done. The report shipped (its second criterion), and the local half of its table is above (its first). Its production half needs the report on production and someone to read it. t002's prototypes need a build-shaped pod, which for this workstream only production's build nodes give now.

- **Gate:** pin must carry `97416a37b6`, then production cluster access from this host (the user, as for w8-routine/m781; `/unblock w8-routine`).
- **Next, with access:** run w8-routine/477's Repro in `bex-canary` (disposable free Node and Python services: a first, a cached and a `--clear-cache` deploy) and read `build prepare seconds` for each. Fill in the table's production half and the build pod's snapshotter. Then pick t002's mechanism from findings 1–3, and prototype it on a build node.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/477](../../done/477.md) on 2026-12-21 by `/loopx w8-routine`. Found in routine `cli-qa` sweep 9456 on 2026-12-21, production pin `c7652b19a3c4`, in `bex-canary`. That note has the repro, the timestamped bex logs and 11 public Render logs. It is the rest of [w8-routine/429](../../done/429.md), whose production check already noted the gap.
- **Root cause:** every native build runs BuildKit as one ephemeral daemon per build pod ([ADR060 D3](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d3--per-app-remote-build-cache-in-zot-registry-backend-modemax), the XDG seed and export). Before the build command's `RUN`, it pulls or imports the digest-pinned common base and the runtime image, then unpacks them. bex bakes no runtime into the base (w32/098, [`native-version-narration.md` § Seen but not adopted](../../../../docs/render-artifacts/native-version-narration.md#seen-but-not-adopted)). `nativeLogDisplay` (`build.go:274`) prints nothing from BuildKit until the step carrying the build command's mount starts (`build.go:318`). The XDG seed (`xdgcache.go:344-369`) puts the base load before the cache line only when a dependency archive came back.
- **Render:** Render's log reaches the build command 0.03–4.4 s after the version lines, on first and cached builds alike. The public logs are cited in w8-routine/477 § Expected, for example `zerot-atomic/TaskManagerDevOps#20` (0.03 s, no cache line) and `thedimlebowski/soakup#35` (1.08 s, cached, including `Installing Node.js version 22.22.3...`).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Deploy speed is part of the Render-class experience, and [ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) owns build-worker performance.
- **Expected outcome:** every native deploy is about a minute faster. On every runtime, on first, cached and `--clear-cache` builds, the log no longer stops for a minute after the version lines.
- **Why now:** every native build on every service pays this minute. It is the biggest silent stretch left in the build log since w8-routine/429 moved the cache line, and w3-routine/232, the deploy page tail dropping during silences, gets worse the longer they last.
- **Render parity task included:** the build log is tenant-facing on REST `GET /v1/logs`, GraphQL, the MCP log tool, `bex logs` and the dashboard's deploy page.
- **Severity:** minor (latency and log narration, no functional effect).
- **Related, not duplicates:** [w8-routine/478](../../done/478.md), the first build's slow upload, which comes after the build command. The `build-image-prewarm` DaemonSet (`deploy/gitops/base/build-image-prewarm.yaml`, w1/030 and w7/m83) already keeps the BuildKit image itself on every build node. It is the pattern for placement, its build-taint toleration and the `scripts/clusterapi-validate.sh` guard.
