# w8-routine · m984 — A native build reaches its build command within seconds of its version lines, as on Render: the build nodes keep the platform's base and runtime images ready

**Worker:** worker8 **Goal:** a native build stops spending about a minute between `Checking out commit` and `==> Running build command`. Today BuildKit starts empty in every build pod and unpacks the 3.2 GB common base and the runtime before the command's step can run. Render's build hosts already hold their build image, and Render's log goes from the version lines to the build command in 0.03–4.4 s. **Status:** todo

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
2. A build whose node has no ready copy, or whose runtime version the copy does not hold, still builds and goes live. The copy only saves time ([ADR034 § 6](../../../docs/ADR034-scalable-build-pipeline.md#6-prefer-remote-tenant-scoped-cache-over-node-local-cache): "cache loss may make a build slower, never change its result"). A test covers this.
3. On production, in `bex-canary` with the bex CLI and the QA user, check a disposable free native Node service from `examples/hello-node` (`https://github.com/bex-co/bex` `main`, build `npm install`, start `node main.js`) on its first deploy, a cached deploy and a `--clear-cache` deploy. Check a disposable free native Python service from `render-examples/flask-hello-world` `master` on its first deploy. On each, `==> Running build command` follows the last version line within 10 s. The services are then deleted, and `GET /v1/services/<id>` answers `404`.
4. The ADRs say what the node keeps and why it does not break tenant isolation: ADR034 § 6 and a new ADR060 D3 amendment. [`docs/render-artifacts/live-deploy-following.md`](../../../docs/render-artifacts/live-deploy-following.md) § The clone lines records the new timing.

## Findings from triage (2026-12-21, `96819d121e`)

- **Production, from w8-routine/477's sweep** (pin `c7652b19a3c4`): no line between the last version line and `Running build command` for 63.4 s (Node, first), 52.3 s (Node, cached, `Downloaded 1.0GB in 11s. Extraction took 0s.`), 60.5 s (Node, `--clear-cache`) and 69.1 s (Python, first). The cached build pulls nothing from a registry for its layers, because they come from the restored layout. It still took 52 s against the first build's 63 s, so on the build nodes the minute is mostly unpacking, not pulling.
- **Sizes** (`docker manifest inspect -v`, amd64): the common base `ghcr.io/bex-co/bex-cnb-run@sha256:a29b7452…` has 20 layers, 799 MB compressed and 3.23 GB unpacked. Node 26's runtime comes from the official `node:26-bookworm` (7 layers, 415 MB), whose `/usr/local/` alone is copied (`COPY --link`, `nativebases.go:149`). `node:26-bookworm-slim` is 85 MB, and `python:3.14-bookworm` is 385 MB.
- **Local reproduction** (the pinned `moby/buildkit:v0.30.0`, `--cpus 2 --memory 8g`, an arm64 host with NVMe, `--opt platform=linux/amd64`). The Dockerfile has the native shape up to the build command: the base, `COPY --link --from=<node:26-bookworm> /usr/local/ /usr/local/`, then a step that changes every build.
  - **Cold** (first build): 53 s to that step. 34 s of it pulled the base from ghcr.io, and about 10 s unpacked it. The full `node:26-bookworm` was pulled and unpacked (11.9 s) only for its `/usr/local/`.
  - **Cached** (`--import-cache type=local` from the first build's `mode=max` export, the source changed): 14 s to that step, 10.1 s of it unpacking 21 layers. The linked runtime came back as its one 66 MB layer, so the full Node image was not needed.
  - The same cached solve takes about 52 s on a production build node, against 14 s here. Unpacking there is about 4× slower. t001 says why: the disk, the CPU, or the snapshotter BuildKit falls back to in that pod (`/var/lib/buildkit` has no volume of its own in `BuildJob`, `build.go`).
- **Why the narration-only fix in the note is not enough:** w8-routine/477's Fix (b) loads the base in the seed's position and prints Render's `Installing <Runtime> version <v>...` before the wait. The wait is still there. A cached build's `Downloaded …` line would come a minute after `Checking out commit`, and a first build's `Installing` line would be followed by a minute of silence. The note's own production check for (b) ("no stretch longer than 10 s … passes without a line") fails either way. So this milestone takes Fix (a).

## Source + Goal linkage

- **Source:** promoted from [w8-routine/477](../done/477.md) on 2026-12-21 by `/loopx w8-routine`. Found in routine `cli-qa` sweep 9456 on 2026-12-21, production pin `c7652b19a3c4`, in `bex-canary`. That note has the repro, the timestamped bex logs and 11 public Render logs. It is the rest of [w8-routine/429](../done/429.md), whose production check already noted the gap.
- **Root cause:** every native build runs BuildKit as one ephemeral daemon per build pod ([ADR060 D3](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3--per-app-remote-build-cache-in-zot-registry-backend-modemax), the XDG seed and export). Before the build command's `RUN`, it pulls or imports the digest-pinned common base and the runtime image, then unpacks them. bex bakes no runtime into the base (w32/098, [`native-version-narration.md` § Seen but not adopted](../../../docs/render-artifacts/native-version-narration.md#seen-but-not-adopted)). `nativeLogDisplay` (`build.go:274`) prints nothing from BuildKit until the step carrying the build command's mount starts (`build.go:318`). The XDG seed (`xdgcache.go:344-369`) puts the base load before the cache line only when a dependency archive came back.
- **Render:** Render's log reaches the build command 0.03–4.4 s after the version lines, on first and cached builds alike. The public logs are cited in w8-routine/477 § Expected, for example `zerot-atomic/TaskManagerDevOps#20` (0.03 s, no cache line) and `thedimlebowski/soakup#35` (1.08 s, cached, including `Installing Node.js version 22.22.3...`).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Deploy speed is part of the Render-class experience, and [ADR060](../../../docs/ADR060-build-worker-reliability-and-performance.md) owns build-worker performance.
- **Expected outcome:** every native deploy is about a minute faster. On every runtime, on first, cached and `--clear-cache` builds, the log no longer stops for a minute after the version lines.
- **Why now:** every native build on every service pays this minute. It is the biggest silent stretch left in the build log since w8-routine/429 moved the cache line, and w3-routine/232, the deploy page tail dropping during silences, gets worse the longer they last.
- **Render parity task included:** the build log is tenant-facing on REST `GET /v1/logs`, GraphQL, the MCP log tool, `bex logs` and the dashboard's deploy page.
- **Severity:** minor (latency and log narration, no functional effect).
- **Related, not duplicates:** [w8-routine/478](../478.md), the first build's slow upload, which comes after the build command. The `build-image-prewarm` DaemonSet (`deploy/gitops/base/build-image-prewarm.yaml`, w1/030 and w7/m83) already keeps the BuildKit image itself on every build node. It is the pattern for placement, its build-taint toleration and the `scripts/clusterapi-validate.sh` guard.
