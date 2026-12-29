# w33 · m984 — A native build reaches its build command within seconds of its checkout, as on Render: the build nodes keep the platform's base and runtime images ready

**Worker:** worker33 **Goal:** a native build stops spending most of a minute between `Checking out commit` and `==> Running build command`. BuildKit starts empty in every build pod and unpacks the 3.2 GB common base and the runtime before the command's step can run. Nine public Render logs show 0.7 to 16.7 s for the same stretch. **Status:** done (2026-12-29)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Where the minute goes: pulling, importing and unpacking the common base and the runtime, measured on a build-shaped pod and reported by every production build — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Go or no-go: BuildKit starts from unpacked snapshots on a read-only volume in a build-shaped pod; then amend ADR034 § 6 and ADR060 D3 — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Build nodes keep the platform images ready, and the buildkit phase starts from them, falling back to today's pull — **DONE** | 3h | t002 |
| [t004](done/t004.md) | Build test: the phases in pod order against a fake BuildKit, held to the new budget — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t009](done/t009.md) | Builds go to the build nodes, and a native build copies its source once (both found by t008's first walk) — **DONE** | 3h | t007 |
| [t008](done/t008.md) | Closeout: production walk with the bex CLI — **DONE** | 45m | t007, t009 |

Total: **9 tasks, about 12h20m**. Estimates are not measured.

## Definition of done

The stretch is measured from `Checking out commit` to `==> Running build command`. From the last version line, as this milestone first had it, 70 of 97 cached builds with an archive already met 10 s, because their wait had only moved above those lines.

1. t002 records a go or a no-go on the mechanism, with measurements. On a no-go, t003 to t008 are not started and the milestone ends as t002 says.
2. A build test (t004) runs the clone, cache-restore, resolve and buildkit phases' scripts in pod order against a fake BuildKit that takes 30 s to load platform images the node does not hold ready. With the ready copy present, each build shape meets t002's budget for it. The test fails with the fix reverted.
3. A build whose node has no ready copy, or whose runtime version the copy does not hold, still builds and goes live. The copy only saves time ([ADR034 § 6](../../../../docs/ADR034-scalable-build-pipeline.md#6-prefer-remote-tenant-scoped-cache-over-node-local-cache): "cache loss may make a build slower, never change its result"). A test covers this.
4. On production, in `bex-canary` with the bex CLI and the QA user, a disposable free native Node service from `examples/hello-node` (`https://github.com/bex-co/bex` `main`, build `npm install`, start `node main.js`) on its first, a cached and a `--clear-cache` deploy, and a disposable free native Python service from `render-examples/flask-hello-world` `master` on its first deploy, each meet t002's budget for their shape, which is at most 20 s. The services are then deleted, and `GET /v1/services/<id>` answers `404`.
5. The ADRs say what the node keeps and why it does not break tenant isolation: ADR034 § 6 and an ADR060 D3 amendment, with ADR060's rejected `hostPath` cache kept rejected for tenant data. [`docs/render-artifacts/live-deploy-following.md`](../../../../docs/render-artifacts/live-deploy-following.md) § The clone lines records the new timing.

## Unblock record 2 (2026-12-29)

Recorded by `/loopx w33` from verified evidence; no user decision was taken. It affects t008 alone.

- **The gate cleared.** Production's pin `d5e57e0cee5b` (`20f7753815`, 06:43Z) carries `5472cb4996` and `29cd95f6c6` (`git merge-base --is-ancestor`), and the running controller has that pin's operator image. It carries [w33/m1200](../../blocked/m1200/README.md)'s `dafa907a9f` as well.
- **Every build node holds the copy the operator gives builds.** Read at 07:13Z, before anything was created: `native-ready` is 3 of 3 ready on its current template, and each of the three build nodes lists `bex-cnb-run@sha256:7e9f59ee…`, the digest that DaemonSet names. Each copy's marker names the BuildKit image the operator builds with, and each holds the same list of toolchains (`bex-toolchains`). The nodes carry t009's labels: all three `build`, `bex-tenant-lg`'s alone `build-large`.
- **Next:** t008's walk, then the closeout.

## Second production walk (2026-12-29): every budget met

With the bex CLI built from `main` and the QA user in `bex-canary`, pin `d5e57e0cee5b`, 07:14Z to 07:27Z. **Definition of done, point 4, holds.** One build at a time, each deploy `live`:

| build | deploy | checkout to command | budget | buildkit phase to the command | its steps |
| --- | --- | --- | --- | --- | --- |
| Node, first | `dep-dcplrgbl746c738q3vs0` | **19.2 s** | 20 s, met | 9.9 s | 5.0 s |
| Node, first, a second service | `dep-dcpm10jl746c738q4100` | **16.3 s** | 20 s, met | 9.6 s | 4.9 s |
| Node, cached, source changed | `dep-dcplsc3l746c738q4010` | **16.2 s** | 20 s, met | 9.6 s | 4.6 s |
| Node, cached, source changed, again | `dep-dcplvi3l746c738q40m0` | **18.2 s** | 20 s, met | 9.7 s | 5.0 s |
| Node, `--clear-cache` | `dep-dcplt64i8drs73an90q0` | **17.5 s** | 20 s, met | 9.5 s | 4.7 s |
| Node, `--clear-cache` again | `dep-dcpm07ci8drs73an91jg` | **18.1 s** | 20 s, met | 9.4 s | 4.7 s |
| Python, first | `dep-dcplu0ki8drs73an911g` | **8.8 s** | 15 s, met | 2.3 s | 0 s |
| Python, cached, same source | `dep-dcpluh4i8drs73an9150` | **11.4 s** | 20 s, met | 3.9 s | 0 s |
| Python, `--clear-cache` | `dep-dcplv1ci8drs73an91ag` | **11.2 s** | 15 s, met | 2.3 s | 0.1 s |

- **Node's margin is thin.** The six builds took 16.2 to 19.2 s, so the slowest had 0.8 s to spare. The buildkit phase was steady (9.4 to 9.9 s). The rest, 6 to 9 s from the checkout to that phase, is the end of the clone, the short phases between and their container starts, and it is where the runs differ.
- **All nine ran on a build node,** the one of `bex-tenant-lg`, and started within seconds: no pod waited for the kubelet to pull the copy. No build ran on a `bex-tenant-burst` node, so this walk says nothing about their speed.
- **All nine used the copy.** The operator logged `"ready": true` with 0 s of pulling and 0 s of unpacking for each.
- **The source was packed.** Node's buildkit phase reached the command in half the first walk's 19.5 to 21.0 s, and its steps took 4.6 to 5.0 s against 6.0 to 7.1 s.
- **The cached builds measure two changes together,** t009 here and w33/m1200's (no layer cache when the copy holds the toolchain). Neither ran alone on production. The first and `--clear-cache` builds download no cache, so they measure t009 without it.
- **Fixtures,** all free, so $0 at list price: `qa-m984-node-0714` (`srv-dcplrgbl746c738q3vrg`, (disposable), 14 minutes), `qa-m984-py-0719` (`srv-dcplu0ki8drs73an9110`, (disposable), 8 minutes) and `qa-m984-node-0725` (`srv-dcpm10jl746c738q40vg`, (disposable), 2 minutes). All three were deleted and answer `404`. The control `hello-go` answers `200`.

**For w33/m1200/t008,** which has a walk of its own. These are its step 3's figures for the three cached builds above:

| cached build | the log's cache line | cache-restore | BuildKit, then the push (seconds after the pod's creation) |
| --- | --- | --- | --- |
| Node | `Downloaded 4.3KB in 1s. Extraction took 0s.` | 1 s | 27 to 49, then 49 to 54 |
| Node, again | `Downloaded 4.3KB in 1s. Extraction took 0s.` | 1 s | 29 to 51, then 52 to 57 |
| Python | `Downloaded 8.0MB in 1s. Extraction took 2s.` | 1 s | 11 to 24, then 25 to 28 |

The first walk's cached builds downloaded 1.0 to 1.1 GB in 7 to 8 s. This walk did not deploy a runtime the copy does not hold (its step 4).

## Unblock record (2026-12-28)

Recorded by `/loopx w33` from verified evidence; no user decision was taken. It affects t008 alone.

- **The gate cleared.** Production's pin `84d77a001cb5` (`c1b6ae666d`, 23:33Z) carries `aa65cc690e` (`git merge-base --is-ancestor aa65cc690e 84d77a001cb5`), and the running controller has that pin's operator image.
- **Every build node holds the copy the operator gives builds.** Read at 23:58Z: `native-ready` is 3 of 3 ready on its current template. The three build nodes list `bex-cnb-run@sha256:8df0eef0…`, the digest that DaemonSet names and the operator reads, and each copy's marker names the BuildKit image the operator builds with. The live `bex-build-job-shape` policy allows the volume.
- **Next:** t008's walk, then the closeout.

## First production walk (2026-12-29)

With the bex CLI built from `main` and the QA user in `bex-canary`, pin `84d77a001cb5`, 2026-12-28 23:58Z to 2026-12-29 00:14Z. **Definition of done, point 4, does not hold: Node missed its budget on every shape.**

| build | deploy | checkout to command | budget | buildkit phase to the command | its steps |
| --- | --- | --- | --- | --- | --- |
| Node, first | `dep-dcpfffimshms73cui85g` | **27.9 s** | 20 s, missed | 21.0 s | 7.1 s |
| Node, cached, source changed | `dep-dcpfhqtp5p5c73c8ge9g` | **34.7 s** | 20 s, missed | 20.3 s | 7.0 s |
| Node, `--clear-cache` | `dep-dcpfj1dp5p5c73c8gfng` | **29.4 s** | 20 s, missed | 20.0 s | 6.0 s |
| Node, `--clear-cache` again | `dep-dcpfknlp5p5c73c8gggg` | **27.8 s** | 20 s, missed | 19.5 s | 6.5 s |
| Python, first | `dep-dcpfjtdp5p5c73c8gg6g` | 10.5 s | 15 s, met | 2.4 s | 0 s |
| Python, cached, same source | `dep-dcpflhamshms73cuiaig` | 17.6 s | 20 s, met | 4.0 s | 0 s |
| Python, `--clear-cache` | `dep-dcpfm22mshms73cuiam0` | 12.7 s | 15 s, met | 2.5 s | 0 s |

- **Every build used the copy; none fell back.** The operator logged `"ready": true` with 0 s of pulling and 0 s of unpacking for all seven.
- **None ran on a build node.** All seven pods ran on one `bex-tenant-0` node, with the three build nodes empty. That node did not hold the copy, so the first pod waited 1m30s for the kubelet to pull it, before its clone. The later six found it there. The stretch above does not include that wait, but the customer's deploy did.
- **Why Node missed: its source.** `examples/hello-node` builds from the whole bex checkout. In the second `--clear-cache` build's pod, BuildKit used its full 2 CPUs for about 12 s with almost no disk wait while it received the 39,000 files one by one, and then took 6 to 7 s to copy them into the layer. Python's phase, with a few files, took 2.4 s.
- **A cached build** also waited 7 to 8 s for a download of 1.0 to 1.1 GB, most of it layers that the copy holds.
- **Fixtures,** both free, so $0 at list price: `qa-m984-node-2358` (`srv-dcpfffimshms73cui850`, (disposable), 15 minutes) and `qa-m984-py-0003` (`srv-dcpfjtdp5p5c73c8gg60`, (disposable), 6 minutes). Both were deleted and answer `404`. The control `hello-go` answers `200`.
- **What came of it:** [t009](done/t009.md) fixes the placement and copies the source once. The cached download is [w33/m1200](../../blocked/m1200/README.md).

## On production so far (2026-12-28)

- **The copy is on the build nodes.** `native-ready-image.yml` made it from the push (14 minutes, all seven toolchains checked) and wrote its digest in `2d87b73d1c`. The `native-ready` DaemonSet has been Ready on `bex-tenant-lg` and both `bex-tenant-burst` nodes since 16:29Z. The first pull took 1m36s to 1m40s and 8 GB of each node.
- **No machine was replaced** by the build pools' new node label: the same three Machines, with their old creation dates.
- **Builds use it since pin `84d77a001cb5`** (2026-12-28 23:33Z), as the walk above shows.
- **Definition of done:** points 1, 2, 3 and 5 hold. Point 4 holds since the second walk (2026-12-29).

## t002: a go (2026-12-28)

**The answer.** BuildKit v0.30.0 starts from snapshots already unpacked on a read-only image volume, in a pod with a user namespace, and keeps the `overlayfs` snapshotter. Every step before the source copy comes back `CACHED`, with 0 s of pulling and 0 s of unpacking.

**Where it was measured.** The operator's own `BuildJob`, all its phases (clone from GitHub, the S3 cache phases against MinIO, the resolver, BuildKit, the push to Zot), in two disposable clusters on this host:

- A one-node kind cluster (kernel 7.0, containerd 2.3.1). It starts here with `fs.inotify.max_user_instances` at 128. A user-namespace pod needs one fully visible sysfs in the node: `mount -t sysfs sysfs <dir>`.
- **A KVM virtual machine with production's versions:** Ubuntu 24.04 with kernel `6.8.0-155-generic`, containerd 2.3.3, runc 1.5.1, Kubernetes 1.35.12. The numbers below are from it.

The host is arm64 and the images are amd64, so `RUN` steps ran under QEMU. That inflates the Python baseline (its toolchain steps took 189 s, against 31 to 34 s on production), and nothing in a build that starts from the copy, which runs none of them. Nothing ran on production.

| build | `Checking out commit` to `Running build command`, before | with the copy | buildkit phase to the command, before | with the copy |
| --- | --- | --- | --- | --- |
| Node, first | 57.5 s | 13.5 s | 52.9 s | 9.1 s |
| Node, cached, source changed | 37.0 s | 14.7 s | 31.0 s | 9.3 s |
| Node, `--clear-cache` | 56.0 s | 13.8 s | 51.5 s | 9.3 s |
| Python, first | 239.8 s (QEMU) | 6.7 s | 232.4 s (QEMU) | 2.3 s |
| Python, cached, source changed | 51.7 s | 10.0 s | 43.5 s | 4.5 s |
| Python, `--clear-cache` | not run, a first build's shape | 10.9 s (slow cores, below) | not run | 3.3 s (slow cores) |

- **On slower cores.** With every phase's CPU limit at 0.6 of its own, close to production's cores (t001 found them about 1.6 times slower): Node 19.5 s (`--clear-cache`) and 18.1 s (cached), Python 10.9 s and 14.3 s.
- **What is left of the Node build** is its source: `examples/hello-node` builds from the whole bex checkout, 345 MB in 39,029 files, which BuildKit reads (3 to 6 s) and copies (3 to 5 s). Python's repository is a few files.
- **Same result.** A build command that listed the image's whole file tree and hashed every file gave the same paths, types, modes, owners and sizes with and without the copy (57,570 files for Node, 64,018 for Python). The contents differ only where each run writes its own times: Python's `.pyc` files and `/var/cache/ldconfig/aux-cache`. The one other difference, setgid directories, came from the scratch volume the prototype made the copy in, and the publisher now refuses such a volume.
- **The pod's disk.** BuildKit's state took 6.2 GB for a first Node build, 5.6 GB cached, 6.9 GB for Python and 5.0 GB cached. With the copy: 1.1 GB for Node, 40 to 53 MB for Python.
- **A node without the copy yet.** The pod waits while the kubelet pulls and unpacks it: 14.8 s for a 2.1 GB image, from a registry on the same machine.
- **A cache saved without the copy** holds the same steps with a later date, and BuildKit takes the newest result for a step. A Node build that restored one took 19.2 s, unpacking for 2.5 s, and would have gone on doing so. So the copy's steps are dated a hundred years ahead.

**What made it work,** none of it documented by BuildKit:

1. The writable state gets copies of BuildKit's databases (a few MB) and one symlink for each snapshot and each blob into the read-only volume. That took 0.01 s.
2. containerd mounts an image volume as an overlay, which would act on the whiteouts inside the snapshots and hide them. They are stored as the `user.overlay.whiteout` files and `user.overlay.opaque=x` directories that Linux 6.7 and later passes through to a nested overlay.
3. The state must hold no mutable record. BuildKit reuses the last `local` source's snapshot and writes to it, and the first try failed on that with `read-only file system`.

**Budgets,** from `Checking out commit` to `Running build command` on production:

| build | budget |
| --- | --- |
| Node, first, cached and `--clear-cache` | 20 s each |
| Python, first and `--clear-cache` | 15 s each |
| Python, cached | 20 s |

The Node budget is tight, because of the 345 MB source. If t008 misses it, the source's two copies are the next thing to cut.

**The copy's contents and size.** One image of seven toolchains: Node's default, its previous default, `>=20`, 24 and 22, Python's default and a static site's. 471 of the 480 Node.js and Python version lines that production's builds printed in the week to 2026-12-28 are on one of them. It is 2.48 GB compressed and 5.38 GB unpacked, so about 7.9 GB of a build node's disk, more than the 5 to 6 GB estimated here before.

## Re-homed to w33 and reshaped (2026-12-28)

Moved from w8-routine/blocked, whose checkout has no production access; this one has it. The basis is `/pm-brainstorm simplification and quality, performance improvement` 2026-12-28, item 1, as corrected by an independent verifier. No user decision was taken on the mechanism.

**What production says** (326 `build prepare seconds` lines over 7 days, all overlayfs). The histogram's p95s (105 s and 96 s) are its 60 to 120 s bucket, not the builds:

| part | p50 | p95 | mean |
| --- | --- | --- | --- |
| total | 47.6 s | 75.1 s | 48.7 s |
| unpack | 33.7 s | 67.0 s | 32.9 s |
| pull | 12.4 s | 30.8 s | 14.5 s |
| steps | 6.7 s | 29.0 s | 8.3 s |

`unpack` is summed over chains that run side by side and exceeds `total` in 93 builds, so it is not a share of the wait.

**What the customer waits** (291 builds with log lines):

| build | builds | version lines to command, p50 | checkout to command, p50 |
| --- | --- | --- | --- |
| no cache | 156 | 54.3 s | 62.9 s |
| cached, no archive | 38 | 33.8 s | 47.6 s |
| cached, with an archive | 97 | 8.3 s | 50.7 s |

**The six builds of the 2026-12-22 walk,** t001's production half, in seconds:

| build | total | pull | unpack | steps |
| --- | --- | --- | --- | --- |
| Node, first | 65.4 | 27.0 | 43.1 | 20.5 |
| Node, cached | 60.9 | 6.0 | 23.8 | 16.2 |
| Node, `--clear-cache` | 70.9 | 26.9 | 52.5 | 19.9 |
| Python, first | 66.3 | 15.6 | 60.7 | 31.3 |
| Python, cached | 38.1 | 1.5 | 5.1 | 0 |
| Python, `--clear-cache` | 81.1 | 29.2 | 63.0 | 33.9 |

**What had been missed**

- **The mechanism is unproven.** BuildKit v0.30.0 skips unpacking a layer whose snapshot exists, but documents no read-only extra store. If overlayfs is refused there, it falls back to `native`, which took 128.9 s against 19.7 s in t001.
- **Production's admission policy refuses it today.** `bex-build` Jobs may mount only `emptyDir`, Secret and projected volumes (`deploy/gitops/base/operator-workload-admission.yaml`).
- **Disk.** The burst nodes (80 GB) peaked at 75.6% used, and image cleanup starts at 70%. The copy adds an estimated 5 to 6 GB.
- **[w37/m1151](../../../w37/blocked/m1151/README.md)** moves the same native pins and qualifies a new common image. The copy follows the pins, so t003 starts after its t006, or is written so that a moved pin needs no second change.

**Who benefits, said plainly:** 316 of the 326 builds look like bex's own; ten came from one other workspace. The case is Render parity and a new customer's first deploy, not current load. The most a build can save is about 43 s at p50.

## Findings from triage (2026-12-21, `96819d121e`)

- **Production, from w8-routine/477's sweep** (pin `c7652b19a3c4`): no line between the last version line and `Running build command` for 63.4 s (Node, first), 52.3 s (Node, cached, `Downloaded 1.0GB in 11s. Extraction took 0s.`), 60.5 s (Node, `--clear-cache`) and 69.1 s (Python, first). The cached build pulls nothing from a registry for its layers, because they come from the restored layout. It still took 52 s against the first build's 63 s, so on the build nodes the minute is mostly unpacking, not pulling.
- **Sizes** (`docker manifest inspect -v`, amd64): the common base `ghcr.io/bex-co/bex-cnb-run@sha256:a29b7452…` has 20 layers, 799 MB compressed and 3.23 GB unpacked. Node 26's runtime comes from the official `node:26-bookworm` (7 layers, 415 MB), whose `/usr/local/` alone is copied (`COPY --link`, `nativebases.go:173`). `node:26-bookworm-slim` is 85 MB, and `python:3.14-bookworm` is 385 MB.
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

- **Gate:** pin must carry `97416a37b6`, then production cluster access from this host (the user, as for w8-routine/m781; `/unblock w8-routine`). The pin half cleared on 2026-12-22 (below).
- **Next, with access:** run w8-routine/477's Repro in `bex-canary` (disposable free Node and Python services: a first, a cached and a `--clear-cache` deploy) and read `build prepare seconds` for each. Fill in the table's production half and the build pod's snapshotter. Then pick t002's mechanism from findings 1–3, and prototype it on a build node.

## Unblock check and production walk (2026-12-22)

Recorded by `/loopx w8-routine` from verified evidence; no user decision was taken.

- **The pin gate cleared.** Production's pin `882ad4b76eee` (`3e3347e944`, 2026-12-22 04:52Z) carries `97416a37b6` (`git merge-base --is-ancestor 97416a37b6 882ad4b76eee`). Every native build on production now reports `build prepare seconds` and `bex_build_prepare_seconds{part,snapshotter}`.
- **Cluster access is still missing.** This checkout's `.env` has no `HCLOUD_TOKEN`, and `bash scripts/ops/fetch-app-kubeconfig.sh` still stops on `HCLOUD_TOKEN is required`. A `bex` key is now installed at `~/.ssh/bex`, with a control-plane pin in `~/.ssh/bex_known_hosts`, dated 2026-12-21 21:23Z. It is untested, because no control-plane address can be found without the token. So the report itself, the operator's log line and the metric, is still unread.
- **The walk read what the build log and the build command can show** (bex CLI v0.9.0, the QA user, `bex-canary`, pin `882ad4b76eee`, 05:15–05:39Z). The fixtures were `qa-m984-node-0522` (`srv-dcl0f27e2svs73fm0f00`, (disposable), `examples/hello-node` at `main`, 24 minutes) and `qa-m984-py-0526` (`srv-dcl0k8fe2svs73fm0fkg`, (disposable), `render-examples/flask-hello-world` `master`, 13 minutes). Both were free, so $0 at list price. Both were deleted and answer `404`, and the control `hello-go` answers `200`. Each build command was the repro's with a probe after it, so the stretch before it is the repro's.

| build | deploy | last version line → `Running build command` |
| --- | --- | --- |
| Node, first | `dep-dcl0f27e2svs73fm0f0g` | 65.6 s |
| Node, cached | `dep-dcl0hka7i63s73c2ecj0` | 60.7 s, after `Downloaded 1.0GB in 7s. Extraction took 0s.` |
| Node, `--clear-cache` | `dep-dcl0isve2svs73fm0ff0` | 72.1 s |
| Python, first | `dep-dcl0k8fe2svs73fm0fl0` | 67.3 s |
| Python, cached | `dep-dcl0mlve2svs73fm0ftg` | 11.1 s, after `Downloaded 1.0GB in 7s. Extraction took 27s.` (52.7 s from `Checking out commit`) |
| Python, `--clear-cache` | `dep-dcl0o27e2svs73fm0g20` | 81.5 s |

1. **The build pod's BuildKit runs the overlayfs snapshotter.** The build command's own step showed this on all six builds. Its root is an `overlay` mount with `userxattr`, and its lower layers sit under `/var/lib/buildkit/runc-overlayfs/snapshots/`: 27 of them on the Node first build and 36 on the cached one. So the `native` fallback from t001's local half (128.9 s against 19.7 s) is not production's cost. An `emptyDir` at `/var/lib/buildkit` is no longer t002's first candidate. The filesystem under the snapshots was 75 GB and 73% full at the time.
2. **The build pod unpacks at about 130 MB/s per core.** The Python builds' probe made a 963 MB tar of 11,237 files from the image (315 MB gzipped). In the same step it decompressed that at 153 MB/s, and decompressed and extracted it onto the snapshot at 132 MB/s. The `sync` after it took 0.2 s, and the two runs agree within 5%. The pod showed `nproc` 4 and an AMD EPYC-Rome CPU. The same commands in `python:3.14-bookworm` on this host (`--cpus 2`, arm64) ran at 237 and 206 MB/s. So the disk adds little to unpacking on the node, which is about 1.6× slower per core than this host. That alone does not turn this host's 19.7 s cached Node build into production's 60.7 s. At 132 MB/s, the 3.23 GB base alone is about 25 s of a first build's stretch.
3. **The Node fixture builds from the whole bex checkout** (`/opt/render/project/src/examples/hello-node`: about 300 MB in 36,765 tracked files at `a384fc4474`), so its stretch also holds that source's copy. The Python fixture's repository is a few files, and its first build's stretch is as long (67.3 s against 65.6 s), so the source copy is not the main cost.

What these do not settle is the report's pull, unpack and steps for each build, and so how much of the cached Node build's 60.7 s is unpacking. These six builds' `build prepare seconds` lines name their Jobs in the operator's log until it restarts (`kubectl -n bex-system logs deploy/bex-controller-manager | grep 'build prepare seconds'`), and the histogram keeps their parts with every other native build's.

- **Parked again.** The gate left is production cluster access from this host (the user, as for w8-routine/m781; `/unblock w8-routine`). That means a `HCLOUD_TOKEN` the Hetzner API accepts in this checkout's `.env`, and a check that the installed `~/.ssh/bex` reaches a control-plane node.
- **Next, with access:** read `build prepare seconds` for a fresh run of the repro (or for the six above, if the operator has not restarted since). Add each build's split to the production half of t001's table. Then pick t002's mechanism from these findings and t001's, and prototype it on a build node.

## Source + Goal linkage

- **Re-homed by:** `/pmx them all to w33` 2026-12-28; the history above it is w8-routine's.
- **Source:** promoted from [w8-routine/477](../../../w8-routine/done/477.md) on 2026-12-21 by `/loopx w8-routine`. Found in routine `cli-qa` sweep 9456 on 2026-12-21, production pin `c7652b19a3c4`, in `bex-canary`. That note has the repro, the timestamped bex logs and 11 public Render logs. It is the rest of [w8-routine/429](../../../w8-routine/done/429.md), whose production check already noted the gap.
- **Root cause:** every native build runs BuildKit as one ephemeral daemon per build pod ([ADR060 D3](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d3--per-app-remote-build-cache-in-zot-registry-backend-modemax), the XDG seed and export). Before the build command's `RUN`, it pulls or imports the digest-pinned common base and the runtime image, then unpacks them. bex bakes no runtime into the base (w32/098, [`native-version-narration.md` § Seen but not adopted](../../../../docs/render-artifacts/native-version-narration.md#seen-but-not-adopted)). `nativeLogDisplay` (`build.go:274`) prints nothing from BuildKit until the step carrying the build command's mount starts (`build.go:318`). The XDG seed (`xdgcache.go:344-369`) puts the base load before the cache line only when a dependency archive came back.
- **Render:** Render's log reaches the build command 0.03–4.4 s after the version lines, on first and cached builds alike. The public logs are cited in w8-routine/477 § Expected, for example `zerot-atomic/TaskManagerDevOps#20` (0.03 s, no cache line) and `thedimlebowski/soakup#35` (1.08 s, cached, including `Installing Node.js version 22.22.3...`).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Deploy speed is part of the Render-class experience, and [ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) owns build-worker performance.
- **Expected outcome:** a typical native build reaches its command 30 to 40 s sooner (estimate), on first, cached and `--clear-cache` builds.
- **Why now:** every native build pays it, it is the biggest silent stretch left in the build log, and the access that parked it is here.
- **Render parity task included:** the build log is tenant-facing on REST `GET /v1/logs`, GraphQL, the MCP log tool, `bex logs` and the dashboard's deploy page.
- **Severity:** minor (latency and log narration, no functional effect).
- **Related, not duplicates:** [w8-routine/478](../../../w8-routine/done/478.md), the first build's slow upload, which comes after the build command. The `build-image-prewarm` DaemonSet (`deploy/gitops/base/build-image-prewarm.yaml`, w1/030 and w7/m83) already keeps the BuildKit image itself on every build node. It is the pattern for placement, its build-taint toleration and the `scripts/clusterapi-validate.sh` guard.
