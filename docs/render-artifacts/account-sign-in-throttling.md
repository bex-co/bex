# Sign-in throttling — Render's dashboard bundle, 2026-12-13

## Sources

Read without signing in, on 2026-12-13, from Render's public dashboard bundle (`https://dashboard.render.com/` → `assets/index-CyDLP_q0.js` and the 504 chunks it reaches, crawled with `scripts/lib/render_dashboard_ops.py crawl`), for w7/m1091. The hashes change with every Render deploy, so find the chunks by the strings quoted below:

- `fullPageParts-BubNBXXw.js`: the sign-in, sign-up, password-reset and verification pages of Render's current auth variant, and their copy.
- `errors-DhYZqaaG.js`: how those pages classify a failed call.
- `VerifyEmail-6IAJK94K.js` and the OAuth callback shell (`CallbackShell`), which import the same banner.
- `index-C1TLYQNg.js`, read 2026-12-12 by the `/pm-brainstorm` that filed w7/m1091: the older variant, which the bundle still ships for accounts on `auth_variant: legacy`.
- `PageLoadError-b_AEEoi6.js`: the signed-in dashboard's page-load error.

## Render's behaviour

- **The message.** Render's auth pages show a critical (red) banner above the form reading **"Too many attempts. Please try again in a few minutes."** (the copy key `rateLimited`).
- **When.** The banner shows when a call comes back with the error code `rate_limited`, as an HTTP 429, or with a message matching `/\brate limit(?:ed|\s+exceeded)\b/i`.
- **Where.** The same banner covers every auth operation: `signIn`, `signUp`, `resetPasswordRequest`, `resetPasswordConfirm`, `verifyOtp`, `verifyEmail` and `resendVerification`. The form stays on the page with what the person typed.
- **The older variant** says "Too many login attempts. Please try again in a few minutes." on sign-in only.
- **Inside the dashboard**, a throttled page load reads "Too many requests. Wait a moment, then try again." (`rate-limited`). That page is not part of sign-in.
- **No numbers.** Neither the bundle nor Render's docs give a budget, a window or a lockout: the page names no wait beyond "a few minutes", and the 429's `Retry-After` is not shown.

## bex's budgets

bex counts **submits only**: the `POST /self-service/<flow>?flow=<id>` that checks a password, sends a code or redeems one. Creating a flow, reading it back and every other Kratos path go unbudgeted. Render's banner, likewise, follows an attempt and never a page load. The budgets live in [`deploy/gitops/charts/kratos-submit-limits/middleware.yaml`](../../deploy/gitops/charts/kratos-submit-limits/middleware.yaml), one Traefik RateLimit per flow, keyed by the client's address (`True-Client-IP`), an IPv6 client's by its `/64`.

### What an ordinary run submits

One run of each flow through the dashboard on dev-7 (2026-12-13, the browser's network log, counting requests to Kratos):

| Flow | Submits | Everything else (unbudgeted) |
| --- | --- | --- |
| Sign-up | 2 (`profile`, then `password`) | flow creation, the verification flow read |
| Verification | 1 (the code), and 1 more per **Resend** | — |
| Sign-in | 1 (`password`); 2 with a second factor, which is the same login flow | flow reads |
| Account recovery | 2 (the email, then the code) | flow creation; the new password is a settings flow |

### The budgets

| Flow | Burst | Then | Why |
| --- | --- | --- | --- |
| Sign-in (`login`) | 10 | 1 every 30 s | A person who mistypes a password a few times, or signs in with a second factor, stays under 10. Ten is about five ordinary sign-ins at once from one address, which covers a family or an office behind one NAT. |
| Sign-up (`registration`) | 10 | 1 every 30 s | Two submits per sign-up, so five people behind one address can sign up together. |
| Account recovery (`recovery`) | 5 | 1 every 5 min | Each email submit sends a mail. An ordinary recovery is 2 submits, or 3 to 4 with a mistyped code or a second request. The tighter budget is for the inbox it fills. |
| Verification (`verification`) | 5 | 1 every 5 min | Each resend sends a mail. An ordinary verification is 1 submit, or 2 to 3 with a resend. |

Past a budget, Traefik answers `429 Too Many Requests` with `Retry-After` before Kratos sees the request, so a refused recovery or verification sends no mail. The dashboard then shows Render's words on all four forms, keeping the email the person typed.

### How far one client gets

The buckets are Traefik's own, held in memory, so they are looser than the table reads. All of these were confirmed in Traefik v3.7.17's source and on the mock cluster (w7/m1091 t003):

- **Idle reset.** A client's bucket is forgotten after `1 + period / average` seconds without a request: 31 s for sign-in and sign-up, 301 s for recovery and verification. A client that waits that long starts again with a full burst. One client therefore gets at most about 10 sign-in guesses per 31 s, or 5 recovery mails per 5 minutes, through one bucket.
- **Per replica.** Each Traefik replica keeps its own buckets. Production runs 3 replicas.
- **Per entrypoint.** HTTPS (`websecure`) and HTTP (`web`) would keep separate buckets. The origin also answers `auth.bex.co` on plain HTTP, so since w7/107 the `web` routes answer a submit `307` to HTTPS and forward nothing, which leaves one budget per client.
- **Reloads.** Every Traefik configuration reload empties every bucket. Production reloads about 470 times a day as Apps and domains change.
- **IPv6** is counted per `/64` since 2027-01-01, the smallest block one subscriber holds, so every address in it spends one budget. IPv4 is counted per address.

Taken together, one client can reach about 3 × 10 sign-in guesses per 31 s, against unlimited before. That is still too few to guess a password. A shared bucket across replicas, kept through reloads, needs Traefik's Redis-backed RateLimit and a platform Redis, filed as a follow-up. A per-account lockout is not built: Kratos has none and `.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM` rules out a bex-side one.
