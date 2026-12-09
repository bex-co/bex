# w33 · m867 — Compress native build caches with zstd

**Worker:** worker33 **Goal:** shorten cache export and warm restores for native builds **Status:** blocked (t001–t005 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Write zstd native cache archives and restore both formats](done/t001.md) — **DONE** | 45m | — |
| t002 | [Publish, qualify and pin the common native image with zstd](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Replay production cold and warm native Node builds](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Simplify archive save and restore](done/t004.md) — **DONE** | 15m | t001 |
| t005 | [Verify archive round-trip coverage](done/t005.md) — **DONE** | 15m | t001 |
| t006 | [Close the milestone](t006.md) | 5m | t003, t004, t005 |

## Definition of done

On production, a multi-GB native Node Yarn cache exports in about half the comparable pigz time, then restores on the next build and produces a warm yarn install. The operator suite passes with save and seed round trips for zstd and gzip.

## Source + Goal linkage

- **Source:** [w33/017](../../done/017.md), from w33/m571 t002.
- **Goal linkage:** Reduce native build feedback time while preserving cache hits across operator and common-image rollouts.
- **Expected outcome:** Faster archive export and extraction, with gzip cache compatibility.
- **Why now:** The archive dominates large builds after the layer compression improvement. This changes the build mechanism and touches no REST, GraphQL, MCP or dashboard contract, so the milestone omits a Render parity task.

## Unblock (2026-12-09)

[Families run 48263353845](https://github.com/bex-co/bex/actions/runs/48263353845) qualified the published AMD64 digest `sha256:a29b74521a0733573ed70b5f8995f46dc9b1fe830ebb8f38f6477bd89de0371d` and passed the ARM64 local-only smoke. The milestone pins the qualified image. The next task is the production replay after the operator rollout carries the pin.

## Production gate

The production pin must carry `a5958c9be5`. After the operator rollout, resume the suspended first-party fixture from [t003](done/t003.md) — **DONE**, replay the cold and warm builds, and delete it. The prior QA session and key were revoked during this wait.

**Unblocked 2026-12-09.** Production pin `4d0e491208` carries `64966eb927d6` and includes the zstd common-image adoption `a5958c9be5`. Verify the running operator digest `sha256:c45e1e170f5de5a4141c23bc19f87c5b578cea4cf39fa767aa5b7f005b34dbbd` before replaying.

## Remaining gate

[t003](done/t003.md) verified the deployed zstd archive and warm restore. Export took 46 s cold and 47 s warm, down from 62 s and 68 s with pigz. Closeout needs the product owner's acceptance of the measured result or a new optimization of the complete archive solve that meets the original roughly 50% target. The level-switch experiment saved at most 0.61 s in the local compression pipeline and increased the archive size, so the qualified base keeps level 1.
