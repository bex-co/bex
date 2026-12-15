# w22 · m1175 — A web deploy goes live within seconds of its app listening: a 1 s startup check for every web service, and port detection at Ready

**Worker:** worker22 **Goal:** a web deploy goes live within a few seconds of its app answering, as disk services already do, without the 10 s startup check period or the fixed 20 s wait before an image's port is detected. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Every service with a startup check gets a 1 s period and the same total deadline, adopted at its next deploy as m547 did | 1h | — |
| [t002](t002.md) | Port detection runs at Ready when the HTTP port found is the lowest open listener, and keeps the 20 s grace otherwise | 2h | — |
| [t003](t003.md) | Production: app start → live over 14 days, by configured and detected port | 1h | t001, t002 |
| [t004](t004.md) | Render parity | 30m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h35m**.

## Definition of done

1. Tests: every web service's startup probe has a 1 s period and the same total deadline as today; port detection adopts a single-port image's listener at its first scan; a multi-port image whose lowest listener is not HTTP still waits the grace and picks its HTTP port ([w8-routine/m141](../../w8-routine/done/m141/README.md)).
2. On production, over 14 days after the pin: app start → live has a p50 of at most 3 s for configured-port web deploys (before: 8.5 s).
3. Over the same 14 days: a p50 of at most 5 s for image deploys whose lowest listener is the HTTP port (before: 22 to 27 s), and no deploy goes live on the wrong port.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 4. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 30 days to 2026-12-15):**
  - App start → live: p50 8.5 s for deploys with a configured port (35), and 22 to 27 s by week for image deploys whose port is detected (23).
  - [w6/m547](../../w6/done/m547/README.md) measured the 10 s startup check period costing 7 to 9 s per deploy, and gave the 1 s period to disk services only.
  - Port detection for image services waits a fixed 20 s after the container starts (`portDetectGrace` in `port_detect.go`).
- **Goal linkage:** pillar 1, [ADR008](../../../docs/ADR008-vision.md). How fast a deploy goes live is core Render-alternative behavior.
- **Expected outcome:** web deploys go live 5 to 20 s sooner.
- **Why now:** m547 proved the 1 s period on disk services, so extending it is small, and image deploys wait the longest.
- **Render parity included:** when a deploy goes live, and what its log says on the way, change.
