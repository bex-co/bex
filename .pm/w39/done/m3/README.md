# w39 · m3 — A failed session check or stalled API shows a retry page, not the login page or a blank tab

**Worker:** worker39 **Goal:** a Kratos or bex-api fault reads as a fault, quickly, and never as a sign-out or a hung page. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The session check answers unknown for a fault, asks nothing without a cookie, and has a deadline — **DONE** | 45m | — |
| [t002](done/t002.md) | Guarded pages show a retry page on unknown, and public pages still render — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Consent, device and account-security handlers refuse on unknown and say why — **DONE** | 35m | t001 |
| [t004](done/t004.md) | Server-side bex-api reads share one deadline and never retry a timeout — **DONE** | 40m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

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

## Results (2026-12-22)

- **Session check.** `fetchSession` answers `"unknown"` for anything but a 401 or a 403 with `session_aal2_required`, and never memoizes it. It is a bare string, so no caller compiles without handling it. The deadline is 2.5 s on the server and 10 s in the browser, where the person's own network may be the slow part (the task said 2 to 3 s, for the pods' liveness). A server request with no `ory_kratos_session` cookie asks nothing.
- **Pages.** `requireAuth` throws an `UnavailableError`, which `ErrorPage` draws with status 503 and a Try again at the same URL. A bex-api deadline that a loader cannot do without draws the same page.
- **Consent.** The headless accept used to grant with no sign-in stamp when whoami failed (w7/m465). It now grants nothing on unknown, as this definition of done asks; a request with no cookie is accepted as before. ADR012 §7, §8c and §9b say so.
- **bex-api deadline: 8 s per document.** Production's histograms over five days: 8 of 32,761 GraphQL requests took over 5 s and 2 over 10 s. `Usage`, the slowest loader read, always answered within 5 s there, and in 5.8 s at worst from outside the cluster (12 reads, QA workspaces).
- **Against the production build**, with local stand-ins for Kratos and bex-api:
  - Kratos stalled: `GET /` with no cookie, redirect followed as the probe does, answered in 2.2 s on a fresh server and 0.03 s after (the 2.2 s is the sign-in page's own provider read). `/auth/login`, `/invite`, `/deploy`, `/legal/agent-models` and `/auth/error` answered in 2.5 s, as for anyone signed out; a guarded page answered 503 in 2.6 s.
  - bex-api stalled: the document answered in 8.1 s after one attempt.
  - In headless Chrome a 503 page kept its path, query and hash through a failed retry and a good one.
- **Render parity.** No REST, GraphQL or MCP contract changed. The page uses the words of Render's notice for an unavailable read; the comparison and what was not observed are on [ADR018's Login row](../../../../docs/ADR018/identity-workspaces-account.md).
- **Definition of done, by test**, each failing with its fix reverted:
  - fault then recovery, 401, second factor, public pages: `routes/__tests__/session-outage.test.tsx`, `server-fn/__tests__/session.test.ts`;
  - no Kratos call without a cookie, and the server deadline: `session.test.ts`;
  - consent, device, sessions and connected agents: their `server-fn/__tests__` files;
  - the bex-api deadline, one attempt, one batch: `apollo/__tests__/factory-server-batching.test.ts`, `retry-link.test.ts`;
  - status 503: `lib/__tests__/document-status.test.ts`.
