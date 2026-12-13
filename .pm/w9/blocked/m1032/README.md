# w9 · m1032 — A cold miss streams to its clients while the cache fills, and the fill does not wait for the slowest client

**Worker:** worker9 **Goal:** a client of an uncached object gets its first byte as soon as the origin sends one, and the fill finishes at the origin's pace. **Status:** blocked (t001-t006 done, shipped in `be32ae2dfd`; t007's live check waits for production to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce the cold-fill wait and pin it with a failing test — **DONE** | 30m | — |
| [t002](done/t002.md) | The fill runs at origin speed, whatever the first client does — **DONE** | 60m | t001 |
| [t003](done/t003.md) | A client reads the object while it is still being filled — **DONE** | 90m | t002 |
| [t004](done/t004.md) | Failure modes: origin abort, purge and over-cap mid-fill — **DONE** | 60m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 20m | t005, t006 |

## Definition of done

- On a cold miss the first client's first byte arrives with the origin's first chunk, and a slow client does not lengthen the fill.
- A failed or purged fill stores nothing and ends each reader's response detectably.
- `make test` passes in `lego/operator`, and the production check in t007 is recorded.

## Source + Goal linkage

- **Source:** w9/m851's live check on production (2026-12-11): a cold fill gives no bytes until it ends, and a 34 s fill moved at the first client's download speed. Raised again in the end-of-run report of `/pmx them to w9` (2026-12-12).
- **Goal linkage:** ADR008 Render parity first: Render's CDN streams a cache miss to the client; a cache that holds a response back until it is stored is slower than no cache for a large object.
- **Expected outcome:** large cached downloads start at once on a miss.
- **Why now:** w9/m850 and m851 raised the object cap to 512 MiB, so the wait now grows with the object.
- **Render parity task omitted:** the change is the operator's edge-cache mechanism with no REST, GraphQL, MCP or dashboard surface.
