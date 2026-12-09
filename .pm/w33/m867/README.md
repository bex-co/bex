# w33 · m867 — Compress native build caches with zstd

**Worker:** worker33 **Goal:** shorten cache export and warm restores for native builds **Status:** todo (t001 and t004 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Write zstd native cache archives and restore both formats](done/t001.md) — **DONE** | 45m | — |
| t002 | [Publish, qualify and pin the common native image with zstd](t002.md) | 45m | t001 |
| t003 | [Replay production cold and warm native Node builds](t003.md) | 45m | t002 |
| t004 | [Simplify archive save and restore](done/t004.md) — **DONE** | 15m | t001 |
| t005 | [Verify archive round-trip coverage](t005.md) | 15m | t001 |
| t006 | [Close the milestone](t006.md) | 5m | t003, t004, t005 |

## Definition of done

On production, a multi-GB native Node Yarn cache exports in about half the comparable pigz time, then restores on the next build and produces a warm yarn install. The operator suite passes with save and seed round trips for zstd and gzip.

## Source + Goal linkage

- **Source:** [w33/017](../done/017.md), from w33/m571 t002.
- **Goal linkage:** Reduce native build feedback time while preserving cache hits across operator and common-image rollouts.
- **Expected outcome:** Faster archive export and extraction, with gzip cache compatibility.
- **Why now:** The archive dominates large builds after the layer compression improvement. This changes the build mechanism and touches no REST, GraphQL, MCP or dashboard contract, so the milestone omits a Render parity task.
