# w33 · m867 — Compress native build caches with zstd

**Worker:** worker33 **Goal:** shorten cache export and warm restores for native builds **Status:** done (2026-12-30, on the user's acceptance)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Write zstd native cache archives and restore both formats](done/t001.md) — **DONE** | 45m | — |
| t002 | [Publish, qualify and pin the common native image with zstd](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Replay production cold and warm native Node builds](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Simplify archive save and restore](done/t004.md) — **DONE** | 15m | t001 |
| t005 | [Verify archive round-trip coverage](done/t005.md) — **DONE** | 15m | t001 |
| t006 | [Close the milestone](done/t006.md) — **DONE** | 5m | t003, t004, t005 |

## Definition of done

On production, a multi-GB native Node Yarn cache exports in 46 to 47 s where pigz took 62 to 68 s (the target was about half; the user accepted 26 to 31% on 2026-12-30), then restores on the next build and produces a warm yarn install. The operator suite passes with save and seed round trips for zstd and gzip.

## Source + Goal linkage

- **Source:** [w33/017](../017.md), from w33/m571 t002.
- **Goal linkage:** Reduce native build feedback time while preserving cache hits across operator and common-image rollouts.
- **Expected outcome:** Faster archive export and extraction, with gzip cache compatibility.
- **Why now:** The archive dominates large builds after the layer compression improvement. This changes the build mechanism and touches no REST, GraphQL, MCP or dashboard contract, so the milestone omits a Render parity task.

## Unblock (2026-12-09)

[Families run 48263353845](https://github.com/bex-co/bex/actions/runs/48263353845) qualified the published AMD64 digest `sha256:a29b74521a0733573ed70b5f8995f46dc9b1fe830ebb8f38f6477bd89de0371d` and passed the ARM64 local-only smoke. The milestone pinned the qualified image in `a5958c9be5`.

## Production gate

Production pin `4d0e491208` carried `64966eb927d6` and included the zstd adoption. The replay verified the running operator digest `sha256:c45e1e170f5de5a4141c23bc19f87c5b578cea4cf39fa767aa5b7f005b34dbbd` before resuming the fixture. The cold and warm builds and cleanup are recorded in [t003](done/t003.md).

## Remaining gate

[t003](done/t003.md) verified the deployed zstd archive and warm restore. Export took 46 s cold and 47 s warm, down from 62 s and 68 s with pigz. Closeout needs the product owner's acceptance of the measured result or a new optimization of the complete archive solve that meets the original roughly 50% target. The level-switch experiment saved at most 0.61 s in the local compression pipeline and increased the archive size, so the qualified base keeps level 1.

## Archive phase measurements (2026-12-09)

The operator reports `xdgPackSeconds`, the compression pipeline’s `xdgCompressSeconds`, `xdgCopySeconds`, and `xdgExportSeconds` alongside the full archive solve. A local BuildKit replay with a 2.38 GB Yarn cache put the pigz and zstd packing steps at 14.3 s and 3.7 s. The snapshot copy took 0.2 s and client export 0.7 s for both. A separate 791 MB file-transfer check measured 0.84 s with the local exporter and 0.86 s with the tar exporter, with identical output bytes. Larger tar blocks and fewer zstd workers were slower in the two-core pipeline test. The next production replay can now locate the missing time before changing the archive transport.

## 解阻记录 2026-12-30（用户决定，`/unblock w33` D2）

- **决定：** 接受实测的 26% 到 31% 提速并关闭，不再追求“约减半”。
- **理由：** 剩下的时间不在压缩上，换压缩级别最多再省 0.61 秒。只有缓存达几个 GB 的 Node 项目受影响，它们每次构建仍要等约 46 秒打包。
- **对标依据：** 不适用，Render 没有公布这一步的耗时。
- **其余完成条件** 在 [t003](done/t003.md) 和 [t005](done/t005.md) 已满足：下一次构建能还原缓存，两种格式的测试都通过。
