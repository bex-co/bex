# w33 · m571 — A native build's image export takes less than half its 7 minutes

**Worker:** worker33 **Goal:** the time between a native build command's last line and `==> Build successful 🎉` on a 1.4 GB Node image falls from 7m09s–7m42s to under 3m30s. Each build records which part of its export the time went to, so the cut is chosen from measurements, and pulls and cache hits get no worse. **Status:** blocked (pin must carry `08e0363fc9`, then t006; t001 done in `9fe2896295`, t002–t005 in `08e0363fc9`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Each native build records how long its image archive, layer-cache export and XDG/dependency archive take — **DONE** | 1h | — |
| [t002](done/t002.md) | Measure the split on a 1 GB+ Node image and choose the cut from the numbers — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Ship the chosen cut — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](t006.md) | Closeout (live check on production) | 40m | t004, t005 |

## Definition of done

On production, once the pin carries this milestone's commits, for a rebuild of `eden-dash-v3` (`srv-d9ndt8hmcglc739fkp50`, the first-party `bex` workspace), or a disposable `bex-canary` Node fixture with a runtime image of 1 GB or more:

1. From the build command's last line (`Done in …`) to `==> Build successful 🎉` takes under 3m30s. Today it is 7m54s (22:43:56 → 22:51:50 on 2026-11-22).
2. The release image pulls no slower than today: the `Pulling` → `Pulled` events of the release pod take 45 s or less (40 s on 2026-11-22).
3. The build after it still reuses what the cache holds: `cache-restore` reports a hit, and the dependency directories and `$XDG_CACHE_HOME` arrive.
4. The phase split that t001 records is in the milestone README, before and after.
5. `make test` (from `lego/operator/`) passes.

## Measurements

- **How to read the split (t001, 2026-11-22).** Once a pin carries t001, every native build whose buildkit phase succeeds leaves `export <part> <seconds>` lines in that phase's termination message: `image` (the OCI archive, BuildKit's count for the step), `layers` (the layers' compression, within `image`), `cache` (the layer cache's export), `xdg` (the `$XDG_CACHE_HOME` and dependency archive's solve) and `total` (from `==> Uploading build...` to the phase's end, all of them included). Three ways to read them, all read-only:
  - the operator's log line `build export seconds`, with `app`, `job` and `imageSeconds` … `totalSeconds` (`kubectl -n bex-system logs deploy/bex-controller-manager | grep 'build export seconds'`);
  - the build pod while its Job lives (one hour): `kubectl -n bex-build get pod -l job-name=<job> -o jsonpath='{.items[*].status.initContainerStatuses[?(@.name=="buildkit")].state.terminated.message}'`;
  - the operator's metrics, `bex_build_export_seconds{part}`.
- **Before (t002, production, 2026-11-23 to 2026-12-06).** 316 native builds logged the split. The median spent 34.5 s after its command and the 90th percentile 82 s. The large builds, in seconds, with `layers` counted within `image`:

  | Build | image | layers | cache | xdg | total |
  | --- | --- | --- | --- | --- | --- |
  | `block-eden-mono` gen-131 (first-party `bex`, Node with Yarn 1, 1.43 GB image), 2026-11-23 22:01 | 101.6 | 93.5 | 9.0 | 96 | 207 |
  | `block-eden-mono` gen-132, 2026-11-27 03:34 | 104.4 | 97.7 | 5.2 | 102 | 211 |
  | `ccg-demo-backend` (`bex-canary`, Python with torch), 2026-11-29 | 235.4 | 209.1 | 20.8 | 172 | 428 |
  | `ccg-demo-seed` (`bex-canary`, the same stack), 2026-11-29 | 265.8 | 233.1 | 25.0 | 166 | 458 |

  On gen-132, `Done in 118.03s.` came at 03:30:24.859 and `==> Build successful 🎉` at 03:34:43.634: 4m19s, with `Uploaded in 160.8s. Compression took 97.7s`. `eden-dash-v3` has been deleted since 2026-11-22 and never built with t001's split. The image's layer gzip and the `$XDG_CACHE_HOME` archive are each about half of the stretch. The layer cache is 2–6%, so cutting its `mode=max` (candidate (b)) was rejected.

- **Prototype (t002, local, 2026-12-06).** The pinned `moby/buildkit:v0.30.0` ran the buildkit phase's own script in a 2-CPU, 8 GB container on an arm64 host. The fixture was a Node service on Yarn 1 (1.5 GB `node_modules`, a 5.1 GB Yarn cache, a 0.87 GB image), with its tarballs served locally so the network did not count. Seconds:

  | Variant | image | layers | cache | xdg | total | archive |
  | --- | --- | --- | --- | --- | --- | --- |
  | Before: gzip layers, `gzip -1` archive | 25.5 | 22.2 | 2.8 | 99 | 127 | 2.80 GB |
  | zstd layers, `pigz -1` on every online CPU | 12.8 | 9.8 | 2.8 | 88 | 104 | 2.80 GB |
  | **Chosen: zstd layers, `pigz -p 2 -1`** | 12.8 | 10.0 | 2.3 | 84 | 99 | 2.80 GB |
  | zstd layers, `zstd -T2 -1` archive (follow-up [w33/017](../../017.md)) | 10.1 | 7.4 | 2.4 | 42 | 53 | 2.74 GB |
  | zstd layers, uncompressed archive | 9.3 | 6.5 | 2.7 | 63 | 75 | 5.26 GB |

  The archive solve's own steps for the first and the chosen variant: the save step took 84.2 s and 66.2 s, the copy into the export stage 4.7 s and 6.1 s, and the local export 8.5 s and 9.2 s. A cold `docker pull` of the image (containerd snapshotter, local registry) took 12.4 s and 12.5 s for gzip, and 7.3 s and 7.8 s for zstd; the image went from 867 MB to 809 MB, with the base's 402 MB still gzip. A second build of a changed source restored the chosen variant's caches. Eight steps before the source copy were `CACHED` from the imported layer cache, the archive came back with `==> Downloaded 3.6GB in 9s. Extraction took 43s.`, and `yarn install` took 10 s instead of 54 s.

- **Expected on production.** Scaling `block-eden-mono`'s split by the prototype's ratios gives about 50 s for the image and about 87 s for the archive. That would put the stretch to `==> Build successful 🎉` near 3m10s, against 4m19s. t006 measures it.
- **After (t006):** not yet measured.

## Unblock (2026-11-23)

**Source: verified evidence (loopx w33), no user decision involved. Affects t002.** The release gate cleared: the newest `chore(deploy): pin platform images to <sha>` commit on `origin/main` is `87ea4b0ee5` (`… to ac882b5f557f`, 2026-11-23 11:00 UTC), `git merge-base --is-ancestor 9fe2896295 ac882b5f557f` exits 0, and production's `bex-controller-manager` runs its pinned digest (`sha256:f5d75a7c48d1f58cc2e0d9328a006fd6b315481615b1fa0be35d72978c55a403`) and is already emitting `build export seconds` logs. Next: run t002 (measure the split on a 1 GB+ native Node build, prototype the leading cut, record both splits in this README and the choice in ADR060), then t003–t006.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w33` (the fixes found watching deploy `dep-dc1mrpt3vdpc73b0i0l0` of `eden-dash-v3` with the bex CLI, 2026-11-22), item 3; filed by `/pmx the fix to w33`. Re-checked against `origin/main` `e201eb552d`.
- **Evidence (production, read-only, 2026-11-22):**
  - The buildkit init container ran 22:34:49 → 22:51:04. The build command's output ended at 22:43:56, so 7m08s went to BuildKit's work after the command.
  - The push of the finished archive took 45 s and the release pod's pull 40 s. The runtime image is 1428 MB as the kubelet reports it.
  - The 2026-11-14 build of the same service spent 7m42s in the same stretch.
- **Where the time can go:** the OCI archive with gzip layers (`--output type=oci,dest=/output/image.tar`, `lego/operator/internal/build/build.go:1335`). The layer cache (`--export-cache type=local,…,mode=max,image-manifest=true,compression=zstd`, `:1353-1356`), whose `mode=max` exports the build command's layer, which a source change always invalidates because the step follows `COPY . .`. The XDG and dependency archive solve (`xdgcache.go:261-305`). Which one dominates is unmeasured: the build log and the container log both hide BuildKit's transcript (`nativeLogDisplay`, `build.go:202`).
- **Decision state:** changing the image's layer compression or the cache's `mode` revisits choices w7/m86 and ADR060 D3/D4 recorded. Whichever cut t002 picks is this proposal's recommendation, based on measurement and ADR008 (deploy speed is part of the product Render sets the bar for). It is not a user decision, and t002 records it as such in ADR060.
- **Goal linkage:** ADR008 (a Render-class deploy experience); ADR060 (in-cluster builds).
- **Expected outcome:** large native builds deploy about 4 minutes sooner, and the build pod frees its node-exclusive build slot sooner.
- **Why now:** this is the largest single part of a native Node deploy after the build command itself: 36% of this deploy. Every rebuild pays it, whatever the source change.
- **Render parity:** omitted. This is operator-internal mechanism with no REST, GraphQL, MCP or UI change, and the log lines stay as they are (w33/m570 owns them).
