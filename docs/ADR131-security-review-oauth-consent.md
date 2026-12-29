# ADR131: Security review — the dashboard's OAuth login, consent and device bridge

- **Status**: Accepted (reviewed and fixed 2026-12-21; published 2026-12-23, once the fix was in production)
- **Trigger**: three changes widened what the dashboard's login bridge decides without anyone reviewing it as a whole. w7/079 (`81fa47630c`, 2026-11-17) made the login page's server answer a Hydra login challenge for any browser holding a live Kratos session, so a signed-in person's first authorization asks for no password ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)). w4/m743 (`3acf471395`) seeded Render's public agent ids `claude`, `codex`, `cursor` and `pi` with loopback callbacks and made bex's Hydra match `localhost` on any port. w7/m465 made a workspace able to require Google sign-in, which bex-api reads from the consent's `bex_sign_in` stamp ([ADR012 §9b](ADR012-auth.md#9b-workspace-enforced-google-login-w7m465)).
- **Lineage**: a focused pass in the ADR028 lineage, after [ADR127](ADR127-security-review-node-fence.md). None of ADR117–ADR127 covers `hydra-login.ts`, w7/079, w4/m743 or w7/m465, and the scheduled repository security audits of 2026-11-22 to 2026-12-20 never read `hydra-login.ts` or `hydra-consent.ts`.
- **Fix**: `ad5a999fe7` (2026-12-21), in production since the deploy pinned to `882ad4b76eee`.

## Scope

- `dashboard/src/common/server-fn/hydra-login.ts`, `hydra-consent.ts` and `hydra-device.ts`, and the `/auth/login`, `/auth/consent` and `/auth/device` routes.
- Every Hydra client production registers (`scripts/ops/auth-bootstrap-client.sh`, which `deploy.yml` runs on each deploy) and the dashboard's client registries (`OAUTH_PLATFORM_CLIENTS`, `OAUTH_TRUSTED_CLIENTS` and `OAUTH_OPS_CLIENTS` in `dashboard/deploy/deployment.yaml`).
- bex-api's reading of the consent's stamp (`lego/backend/internal/api/auth.go`).

The attacker is one of: a program on the member's own device that is not the app the member chose (another OS user, a hostile package's install script, a malicious mobile app), which can listen on a loopback port or claim a private-use URI scheme and open a URL in the default browser; any website the member visits; or any OAuth client, registered or using one of the fixed public ids.

Every case was reproduced on bex's Hydra v26.2.0 build and Kratos v26.2.0 in throwaway containers, with dummy identities, the dashboard at `bbf80470e0` and the clients `auth-bootstrap-client.sh` seeds. Nothing in the hunt ran against production. An independent verifier, given the code paths and the reproduction but not the conclusions, confirmed each finding from the code.

## Clients

| client | type | consent before the fix | consent after the fix | who receives its code |
| --- | --- | --- | --- | --- |
| `bex-bootstrap`, API keys | confidential, `client_credentials` | none (no authorization) | unchanged | the holder of the secret |
| Render CLI `429024F5E608930E2A65EF92591A25CC` | public, device grant | no page, after the member's Authorize on the device page | unchanged by this fix; since 2026-12-26 the consent page on every login | whoever started the device flow, after the member's Approve |
| `bex-desktop` | public, loopback on any port | no page (`skip_consent`) | the consent page on every authorization | a program listening on a loopback port |
| `bex-mobile` | public, private-use scheme `co.bex.mobile:/oauth2redirect` | no page (`skip_consent`) | the consent page on every authorization | an app that handles the scheme |
| `claude`, `codex`, `cursor`, `pi` | public; loopback, vendor https or custom-scheme callbacks | the page, then none for 1 hour after an approval (Hydra's `skip`) | the page every time on loopback and custom-scheme callbacks; the 1-hour memory kept on https callbacks, since 2026-12-26 for each callback on its own | loopback: a local program; https: the vendor |
| registered clients (public registration was closed on 2026-12-22, ADR012 §7) | the registrant's choice | as the agent ids | as the agent ids | the registrant |
| `bex-obs`, `bex-openstatus` | confidential, exact https callback | no page, behind the ops-workspace check | unchanged | the holder of the secret |

## Invariants and verdicts

| # | Invariant | Verdict | Evidence |
| --- | --- | --- | --- |
| I1 | The session-backed login accept grants nothing; the consent decides | **Fixed** | it held for the clients that get a consent page. For the headless clients, the login accept plus the headless consent was the whole flow: a signed-in browser handed `bex-desktop` and `bex-mobile` a code with no page rendered |
| I2 | No authorization that a party other than the member starts delivers a code without the member's interaction ([RFC 8252 §8.6](https://www.rfc-editor.org/rfc/rfc8252.html#section-8.6), [RFC 6749 §10.2](https://www.rfc-editor.org/rfc/rfc6749.html#section-10.2)) | **Fixed** (F1, F2) | `clientIdentityAssured` gates every headless accept; the `extra/native` leg of `scripts/auth-oauth21-e2e.sh`; the unit tests "headless only when the code's recipient identifies the client (RFC 8252 §8.6)" |
| I3 | An interceptor cannot finish the mobile exchange without the app's verifier ([ADR012 §8b](ADR012-auth.md#8b-first-party-native-mobile-client-w11m2)) | Holds for interception; impersonation **fixed** (F1) | §8b's reasoning covers an app that intercepts the real app's callback, not one that starts its own authorization with its own verifier. §8b now states the consent-page invariant that covers the second |
| I4 | `prompt=login`, an exceeded `max_age`, an `id_token_hint` naming another person and request objects are left to Kratos or Hydra | Holds | the first three reach Kratos's re-authentication form; `prompt=none` without a remembered browser is answered `login_required`, and a request object is refused by Hydra before the dashboard sees it |
| I5 | A token minted from a password session never counts as signed in with Google | Holds | a token whose login the session accept answered carries `ext.bex_sign_in=password`, and bex-api reads only `ext.bex_sign_in`. A real Google sign-in cannot run on the local harness; `signInOf`'s unit tests cover it |
| I6 | A device login needs the consenting member's Approve on the consent page | Holds (restated 2026-12-26; the review checked the device page's Authorize POST) | every device login stops at the consent page of the account signed in there, and the poll stays `authorization_pending` until that account approves; the `extra/device` leg of `scripts/auth-oauth21-e2e.sh`; the unit tests "a device login (RFC 8628, `bex login`) is the member's to approve". I7 covers the decision itself |
| I7 | A consent decision needs a same-origin POST, the session that owns the challenge and the CSRF token | Holds (restated 2026-12-28; the review saw a 403 for all three) | none of the three accepts or rejects anything. A cross-site POST is refused with 403. Since 2026-12-25 another person's session presenting the member's token, and since 2026-12-26 a wrong token, goes back to the consent page with a 303, which says that another account is signed in, or asks again (`handleConsentDecision`); the unit tests "refuses a cross-site POST (foreign Origin) without touching Hydra", "decides nothing on a forged CSRF token" and "answers approve with the wrong-account page once another account has signed in" |
| I8 | A login challenge answered by a browser that did not start it goes nowhere | Holds | Hydra refuses the login verifier (`request_forbidden`, no CSRF value), so no code is issued, and the starting browser is back on the login page |
| I9 | `auth-bootstrap-client.sh` said the mobile client keeps explicit consent | Was stale; corrected | it registered `bex-mobile` with `skip_consent: true` and the private-use scheme since the https callback was reverted (ADR012 §8b) |
| I10 | A remembered consent is safe to accept headless | **Fixed** (F2) for public clients without an https callback | Hydra v26.2.0 marks a public loopback client's consent skippable for an hour after an approval, with and without `prompt=none`. Since 2026-12-23 the dashboard also checks the approval itself, and since 2026-12-26 that it was given on the same callback ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)) |

## Findings

### F1 — the platform's public native clients were accepted with no page

- **Where:** `hydra-consent.ts` `isTrusted` → `rememberedOrPlatform` accepted every `skip_consent` client headless. `bex-desktop` (loopback on any port, with `bex.sensitive`) and `bex-mobile` (private-use scheme) are public `skip_consent` clients.
- **Precondition:** a program on the member's device that can listen on a loopback port (desktop) or handle `co.bex.mobile:` (phone), and a dashboard session in the default browser. Since w7/079 a plain dashboard sign-in was enough; before it, a browser Hydra remembered.
- **Impact:** the program opened one authorize URL with its own PKCE verifier and received a token with `openid offline_access bex.read bex.write` (plus `bex.sensitive` for desktop), 168-hour access and a refresh token, with nothing for the member to see. A platform client's token passes `AuthorizeMintClass` (`lego/backend/internal/core/base.go`), so it could mint API or SSH keys that outlive the grant, and platform grants are not listed as agent grants.
- **Severity:** High, bounded by the need for hostile code already on the member's device.
- **Fix:** a headless accept now also needs `clientIdentityAssured`: an RFC 8628 device login, whose Authorize click came first; a confidential client, which redeems its code only with its secret; or a code sent to an https redirect. Every other consent shows the page, and a `prompt=none` request that would need it is answered `consent_required` (OIDC Core §3.1.2.6). `skip_consent` stays the platform marker, so the approval is still a sign-in and never reported as an agent grant.

### F2 — a remembered consent of a public loopback client was replayed headless

- **Where:** the same gate, through Hydra's `skip`. bex's Hydra v26.2.0 build marks a public loopback client's consent skippable for an hour after an approval.
- **Precondition:** F1's, plus the member's approval of that client in that browser within the last hour: `claude`, `codex`, `pi`, or `cursor`'s localhost or custom-scheme callback, or a registered client's loopback callback.
- **Impact:** a token with the scopes the member had approved. It is a third-party client's token, which the mint gate refuses.
- **Severity:** Medium.
- **Fix:** as F1. A remembered consent is still accepted headless for an https callback or a confidential client, and the consent page says an approval is remembered only when the next authorization will skip it.

Registration changes alone would not have fixed F2, which is why the fix is a gate in the consent route rather than new client settings. It adds no mechanism to Hydra or Kratos ([`.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM`](../.pm/DO_NOT_DO.md)).

## Since the review

- A device login is approved on the consent page (user decision 2026-12-26, [ADR012 §8a](ADR012-auth.md#8a-official-render-cli-device-login-w4m27)). `clientIdentityAssured` no longer counts it, the consent page names the account and shows the code, and the device page pairs the code without a click of its own.
- `vscode` and `zed` joined the fixed agent ids (w4/m629). VS Code's `https://vscode.dev/redirect` hands the code on to a `vscode://` address, so the gate treats it as a private-use callback and shows the page every time.
- A session Kratos cannot check grants nothing on the headless path either, and the page offers a retry while the challenge is live (w39/m3).
- A remembered approval answers only for the callback it was given on, and a consent Hydra would skip is accepted or asked again, never shown as it is, so every approval of an agent on the page is listed and audited (2026-12-26, [ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)).
- Public client registration is closed, so every client is one the operator seeded (ADR012 §7).

Each narrows the gate; none reopens F1 or F2.

## Residuals

- RFC 8628 phishing: a member who approves a device login someone else started grants that party a CLI token. Render's `render login` page has the same property; the consent page shows the code to compare and asks to approve only a login the member just ran.
- `CONSENT_CSRF_SECRET` is optional in the deployment. Without it, the CSRF token is a plain hash of the challenge and the Kratos session id, and a token computed for another session passes the CSRF check; the same-origin check and the subject check still refuse the decision. Defense in depth only.
- The consent page cannot tell bex's own apps from another program that uses their client id. It says so by asking: since 2026-12-25 (owner's decision) it tells the member to approve only a sign-in they just started from that app, where it had labelled every client "Unverified third-party app" ([ADR012 §7](ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9)).
- The mobile app can sign in without the page again only through a claimed https redirect that keeps the code. The one [ADR012 §8b](ADR012-auth.md#8b-first-party-native-mobile-client-w11m2) describes bridges to the private-use scheme, so it keeps the page.

## Render parity

What a person sees changes: bex Desktop and bex mobile sign-ins, and every authorization of an agent on a loopback or custom-scheme callback, show bex's consent page. The one-hour remembered approval stays for https callbacks and confidential clients, and since 2026-12-26 covers only the callback it was given on. Render shows its own authorization page to agent clients ([ADR018](ADR018/identity-workspaces-account.md), "Agent sign-in to the MCP server"), and no Render evidence says it remembers an approval, so showing the page each time is not recorded as a divergence. bex Desktop and bex mobile have no Render counterpart.

## Verification

- **Before and after on the local harness.** Before the fix, `bex-desktop` on `127.0.0.1` and `localhost`, `bex-mobile`, a second `claude` authorization inside the hour (with and without `prompt=none`) and `bex-desktop` with `prompt=none` each delivered a code with no page rendered. After it, each stops at the consent page or at `consent_required`.
- **Tests that fail on the old code:** `dashboard/src/common/server-fn/__tests__/hydra-consent.test.ts`, "headless only when the code's recipient identifies the client (RFC 8252 §8.6)" (a remembered loopback consent, an `OAUTH_TRUSTED_CLIENTS` public client on loopback, `prompt=none` answered `consent_required`, and the confidential and https cases that stay headless); `consent-page.test.tsx`, "says the approval is remembered only when the next authorization will skip the page"; the `extra/native` leg of `scripts/auth-oauth21-e2e.sh`, which signs a browser in at the dashboard and checks that `bex-desktop` (`127.0.0.1` and `localhost`), `bex-mobile` and a remembered `claude` show the consent page, that approving yields an active token and that `prompt=none` is answered `consent_required`.
- **On production,** after the fix was deployed: on 2026-12-22 at 06:20Z (pin `882ad4b76eee`), and again on 2026-12-23 at 12:07Z (pin `93e023a28f2b`, which also carries a later change to the consent route). The QA user signed in with `scripts/qa-login.sh`, and curl walked one `bex-desktop` authorization with PKCE S256, a random `127.0.0.1` port and scope `openid offline_access bex.read bex.write bex.sensitive`, with no human action: `oauth.bex.co/oauth2/auth` 302 → `dashboard.bex.co/auth/login?login_challenge=…` 302 (the signed-in session answered it) → `oauth2/auth?login_verifier=…` 302 → `dashboard.bex.co/auth/consent?consent_challenge=…` **200, the consent page**, naming "bex Desktop (Zed)" and offering approve and deny. There was no redirect to the loopback callback and no code. Nothing was approved or denied, the challenge was left to expire, and the session was revoked with `scripts/qa-login.sh --logout`.
