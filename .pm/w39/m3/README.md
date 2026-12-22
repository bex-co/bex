# w39 · m3 — A failed session check or stalled API shows a retry page, not the login page or a blank tab

**Worker:** worker39 **Goal:** a Kratos or bex-api fault reads as a fault, quickly, and never as a sign-out or a hung page. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The session check answers unknown for a fault, asks nothing without a cookie, and has a deadline | 45m | — |
| [t002](t002.md) | Guarded pages show a retry page on unknown, and public pages still render | 45m | t001 |
| [t003](t003.md) | Consent, device and account-security handlers refuse on unknown and say why | 35m | t001 |
| [t004](t004.md) | Server-side bex-api reads share one deadline and never retry a timeout | 40m | — |
| [t005](t005.md) | Render parity | 20m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 25m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

## Definition of done

- Tests cover a Kratos 5xx, network failure and stall, then recovery: a guarded page shows the retry page, and Retry returns to the same URL.
- A real 401 still goes to login and a pending second factor to its challenge.
- `GET /` without a cookie answers in under 5 s with Kratos stalled, and every public page renders.
- Consent and device never grant on unknown.
- A stalled bex-api yields a document within the chosen deadline, recorded with the measurement behind it.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 3), filed by `/pmx them all to w39`. An adversarial verifier re-checked it at `origin/main` `12ae5d8f19` (2026-12-22) and reshaped it; the probe results below are theirs unless a line says inferred.
- **Goal linkage:** `docs/ADR008-vision.md`: an available platform, with Kratos and Hydra used as configured.
- **Expected outcome:** During an auth or API fault, signed-in users see a retry page within seconds and stay signed in.
- **Why now:** On 2026-12-15 Kratos answered 500 and sessions read as 401 for about 18 minutes (w1/m700). It is rare, but it hits every signed-in user at once.
- **Render parity:** Included, limited to the error page; Render's own behaviour here was not read. **Main risks:** a caller reading unknown as signed in, and a liveness failure during a Kratos fault.
