# w6 · m1005 — Log streams to Datadog and Loggly go over HTTPS as JSON, as Render's do

**Worker:** worker6 **Goal:** a log stream whose endpoint is a Datadog or Loggly HTTPS intake sends JSON payloads in that provider's schema, as [render.com/docs/log-streams](https://render.com/docs/log-streams) describes. Every other endpoint stays syslog over TLS. **Status:** done 2026-12-12 (the live Datadog check was skipped for want of a key, filed as [w6/272](../../blocked/272.md))

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record how Render recognizes an HTTPS provider and the fields it sends to each](done/t001.md) — **DONE** | 45m | w6/m1002/t002 |
| t002 | [Datadog's HTTPS log intake, with the token as its API key](done/t002.md) — **DONE** | 1h15m | t001, w6/m1002/t003 |
| t003 | [Loggly's HTTPS bulk intake](done/t003.md) — **DONE** | 45m | t001, w6/m1002/t003 |
| t004 | [Check both encodings against recording receivers, and against a live Datadog account if one is provided](done/t004.md) — **DONE** | 45m | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- A log stream whose endpoint is a Datadog logs intake (any Datadog site) posts the workspace's lines as Datadog's JSON with the token as `DD-API-KEY`, carrying service, host or instance, status (level) and message, as t001 records Render doing.
- A Loggly endpoint posts Loggly's JSON through its bulk intake with the token where Loggly expects it.
- An endpoint matching neither stays syslog over TLS, as Render says.
- Both encodings pass against recording receivers in bex's tests. If the user provides a Datadog trial key, a production stream shows up in Datadog's Log Explorer. Otherwise t004 records that the live check was skipped and files it as a note (skipped; w6/272).
- The m1002 dialer, buffer and drop counters apply unchanged.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 4, verified and filed by the user.
  - **Render ([log-streams](https://render.com/docs/log-streams)):**
    - Render "streams encrypted logs over HTTPS as JSON payloads" to Datadog and Loggly;
    - endpoints that are not a supported HTTPS provider are treated as syslog;
    - "Datadog's TCP forwarding is deprecated", so Datadog users need the HTTPS endpoint.
  - **bex:** [m1002](../../blocked/m1002/README.md) sends syslog only.
- **User decision:** see [m1002](../../blocked/m1002/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a team on Datadog, the provider listed first on both of Render's stream pages, receives bex's logs the way Render documents, with no syslog relay of its own.
- **Why now:** it is the one documented gap m1002 leaves, and it reuses m1002's forwarder whole.
- **Render parity task included (t005):** the change is customer-facing in the logs a customer receives.
