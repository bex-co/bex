# m8 verified invite-link qualification

This gate must pass before claiming that
`https://dashboard.bex.co/team-invite/<token>`, `/org-invite/<token>` (the links
invite emails carry) or `/invite#invite=<token>` (links sent before them) opens
the signed bex mobile app. Simulator routing and valid JSON association files are useful smoke evidence,
but neither proves the OS-to-signing-identity trust chain.

## Signing-identity gate

The repository intentionally contains no guessed signing identity. Obtain both
values from the actual release identities and configure them as GitHub Actions
repository variables:

- `BEX_MOBILE_APPLE_TEAM_ID` — the exact 10-character Team ID that signs
  `co.bex.mobile`.
- `BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS` — one or more comma-separated
  SHA-256 certificate fingerprints for the keys that actually sign the
  distributed Android app. Include both Play App Signing and direct/EAS release
  certificates when both distributions are supported.

Both variables must be present together. A partial or malformed configuration
fails the dashboard image build. With both absent, the server publishes valid
but deliberately disabled documents (`details: []` and `[]`), so a web fallback
continues to work without falsely claiming a verified native association.

Never derive these values from a debug/simulator build, invent placeholders, or
paste private keys, provisioning profiles, keystores, EAS credentials, invite
tokens, OAuth codes, or session credentials into evidence.

## Hosted-document checks

After deploying the configured dashboard image, verify both URLs without
redirects:

```bash
curl --fail --silent --show-error --dump-header /tmp/aasa.headers \
  --output /tmp/aasa.json \
  https://dashboard.bex.co/.well-known/apple-app-site-association
curl --fail --silent --show-error --dump-header /tmp/assetlinks.headers \
  --output /tmp/assetlinks.json \
  https://dashboard.bex.co/.well-known/assetlinks.json
```

Require HTTP 200, `Content-Type: application/json`, no redirect, the exact
`TEAMID.co.bex.mobile` / `co.bex.mobile` identities, and only the exact
`/invite` path, plus `/team-invite/*` and `/org-invite/*` once they are claimed.
Claim those two only after a release with `mobile/app/+native-intent.ts` is what
people run: the Apple document applies to every installed version at once, and
an older one opens them on a missing screen. Validate both bodies with a JSON
parser. The public certificate fingerprints may be compared to the release artifacts, but redact unrelated
headers and do not include an invite token in these requests or evidence.

The pre-implementation production check on 2026-08-02 returned the dashboard
SSR HTML shell with `200 text/html` at both URLs. That is negative baseline
evidence, not a verification pass.

## Physical-device matrix

Use signed release-equivalent builds, one physical supported iOS device and one
physical supported Android device. Expo Go, simulators, and debug certificates
do not satisfy this gate.

| Scenario                                                | Required result                                                                                                                                                                                                 |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| App installed, valid `/invite?invite=<token>`           | The OS opens `co.bex.mobile`; after auth restoration, the app shows the explicit acceptance flow without leaving the bearer token in the visible URL.                                                           |
| App installed, valid `/invite#org-invite=<token>`       | The same flow, titled as an organization invitation; accepting joins the organization, not a workspace.                                                                                                         |
| App installed, emailed `/team-invite/<token>`           | The app opens the workspace invitation; the token is in no visible URL.                                                                                                                                         |
| App installed, emailed `/org-invite/<token>`            | The app opens the organization invitation; accepting joins the organization.                                                                                                                                    |
| Signed in, before the tap                               | The screen names the workspace or organization and who sent the invitation. Without a connection it shows the general text after at most eight seconds, and **Accept invitation** stays.                        |
| Workspace invitation accepted, then **Go to workspace** | Status opens in the workspace just joined, with the menu's check mark there, also after the app is closed and opened again. After an organization invitation the button is **Open Status**.                     |
| Link of a workspace the account is already in           | The screen says so and offers **Go to workspace**; nothing is accepted.                                                                                                                                         |
| Signed in, link revoked, expired or already accepted    | The screen says which at once, without **Accept invitation**, and **Back to Status** leaves it.                                                                                                                 |
| App running, invite link opened after another link      | The app offers the invitation of the last link, also after going back from an earlier one or after a `bex://` link; accepting joins that one.                                                                   |
| App closed, valid link, signed in                       | **Accept invitation** and, below it, **Back to Status**. The second opens a loaded Status, where a swipe from the left edge opens the menu. Nothing is accepted, and the same link offers the invitation again. |
| App closed, valid link, signed out                      | **Sign in to review** and, below it, **Not now**, which opens the sign-in screen. After signing in, the app opens on Status, and the same link offers the invitation.                                           |
| Android, app closed, valid link, **Back to Status**     | Go home, run `adb shell am kill co.bex.mobile`, and open bex by its icon and by Recents: **Status** opens each time, and after a log out the sign-in screen. The link still opens the invitation.               |
| App closed, valid link, signed in, then an alert        | From the home screen, tap an alert of the open workspace: its page opens, and Back leads to Status. After an **Accept invitation** without an answer it opens once the person leaves that screen.               |
| **Sign in to review**, then **Approve**, on Android too | The invitation is in front again, with **Accept invitation**; after **Deny**, with **Sign in to review**. From the sign-in screen it ends on Status, where the first Back leaves the app.                       |
| Signed in with another email                            | Accepting reports that the invite was sent to a different address; nothing is joined.                                                                                                                           |
| App absent                                              | The same HTTPS URL opens the dashboard invitation fallback and supports sign-up/sign-in.                                                                                                                        |
| Wrong path, subpath, HTTP, or custom scheme             | It does not enter the production invite flow. An invite already waiting stays, one button away.                                                                                                                 |
| Missing, malformed, oversized, expired, or reused token | It fails safely according to the invite-flow matrix; no workspace is joined accidentally.                                                                                                                       |
| Android verification                                    | `adb shell pm get-app-links co.bex.mobile` reports `dashboard.bex.co` verified for the installed release signature.                                                                                             |
| iOS verification                                        | A fresh install after association deployment opens the app from Mail/Safari without an interstitial; long-press still offers the website fallback.                                                              |
| Signing rotation                                        | Old and new Android release fingerprints overlap in `assetlinks.json` until every supported build has migrated; iOS Team ID remains the release Team ID.                                                        |

Record device model, OS version, release build identifier, commit, timestamp,
and pass/fail. Use a disposable workspace and redacted test identity. Association
CDN caches may delay changes, so a stale device result must not be relabeled as
an application pass; capture the hosted document and retry only after the OS
cache refreshes.

## Current release status

Blocked: this checkout contains neither the production Apple Team ID nor an
Android production signing-certificate fingerprint, and no physical-device
matrix has run. Source tests and simulator exports must remain labeled as such.
The local keychain's `PTLM7BZQMM` development Team ID is not sufficient: every
installed provisioning profile belongs to a different bundle ID, so none proves
that team can distribute `co.bex.mobile`.
