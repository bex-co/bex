# w22 · m1175 — A web deploy goes live within seconds of its app listening: a 1 s startup check for every web service, and port detection at Ready

**Worker:** worker22 **Goal:** a web deploy goes live within a few seconds of its app answering, as disk services already do, without the 10 s startup check period or the fixed 20 s wait before an image's port is detected. **Status:** blocked (t001, t002, t005, t006 done in `fe9168f6a6`; t003 waits for production's pin to carry it, then times two fixture deploys and 14 days of deploys)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Every service with a startup check gets a 1 s period and the same total deadline, adopted at its next deploy as m547 did — **DONE** | 1h | — |
| [t002](done/t002.md) | Port detection runs at Ready when the HTTP port found is the lowest open listener, and keeps the 20 s grace otherwise — **DONE** | 2h | — |
| [t003](t003.md) | Production: app start → live over 14 days, by configured and detected port | 1h | t001, t002 |
| [t004](t004.md) | Render parity | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h35m**.

## Definition of done

1. Tests: every web service's startup probe has a 1 s period and the same total deadline as today; port detection adopts a single-port image's listener at its first scan; a multi-port image whose lowest listener is not HTTP still waits the grace and picks its HTTP port ([w8-routine/m141](../../../w8-routine/done/m141/README.md)).
2. On production, over 14 days after the pin: app start → live has a p50 of at most 3 s for configured-port web deploys (before: 8.5 s).
3. Over the same 14 days: a p50 of at most 5 s for image deploys whose lowest listener is the HTTP port (before: 22 to 27 s), and no deploy goes live on the wrong port.

## Progress (2026-12-15)

- **t001, t002, t005, t006 done.**
  - **Startup check (t001).** Every service with a startup check runs it every second with the 15-minute budget (`startupPeriodSeconds`, 1 s × 900), as disk services have since [w6/m547](../../../w6/done/m547/README.md). A stored 10 s template keeps it until the service's next deploy, restart or settings change, so the operator upgrade rolls no service. Readiness (5 s × 3) and liveness (10 s × 6) are unchanged.
  - **Port at Ready (t002).** A rolling web image candidate inside the 20 s grace is looked at once, when it is Ready. Its port is chosen then when its node's listener reader names the lowest port it listens on (Render's reserved ports aside) and that port is the one the scan after the grace would choose: the lowest declared port answering HTTP, else the lowest listener that does. Every other candidate keeps the grace and the scans: RabbitMQ's epmd-first start, a lower listener that has not answered yet, an image whose lowest listener is HTTP but which declares a higher one that is too, and a node with no reader, which is not swept for it. `Recreate` keeps w6/162's choice at Ready. The log's `Detected HTTP on port N; serving it` line is unchanged.
  - **Records.** ADR004 (the startup probe, the disk section), ADR089 § HTTP-aware public-port selection and ADR018's open-ports row.
  - **t005, t006.** `/simplify` shared the detected-port line between both choice paths, generalized the test listeners and dropped a hollow check. Each test was checked by breaking its behavior, eight breaks in all (t006).
- **Expected on production.** A configured-port web deploy's startup check passes within about 1 s of its server listening, where it waited up to 10 s. An image deploy whose lowest listener answers HTTP has its port chosen within about a second of Ready, where it waited for the grace (20 s from the container's start).
- **Side effect to check in t004.** A stall diagnosis waits for one probe period plus its timeout (`probeHadTimeToFail`). For a web service whose server is not yet listening, the deploy log's first `==> No open ports detected, continuing to scan...` line can now come about 6 s after start instead of 15 s, as it already did for disk services.
- **For t003.** Before figures: 30 days to 2026-12-15, `deploys.app_started_at` → `finished_at` for live deploys. Every deploy writes a new template, so each one after the operator upgrade carries the 1 s check; running instances keep 10 s until then. The production operator needs its node listener readers Ready for the port to be chosen at Ready.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 4. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 30 days to 2026-12-15):**
  - App start → live: p50 8.5 s for deploys with a configured port (35), and 22 to 27 s by week for image deploys whose port is detected (23).
  - [w6/m547](../../../w6/done/m547/README.md) measured the 10 s startup check period costing 7 to 9 s per deploy, and gave the 1 s period to disk services only.
  - Port detection for image services waits a fixed 20 s after the container starts (`portDetectGrace` in `port_detect.go`).
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md). How fast a deploy goes live is core Render-alternative behavior.
- **Expected outcome:** web deploys go live 5 to 20 s sooner.
- **Why now:** m547 proved the 1 s period on disk services, so extending it is small, and image deploys wait the longest.
- **Render parity included:** when a deploy goes live, and what its log says on the way, change.
