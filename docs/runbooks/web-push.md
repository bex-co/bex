# Runbook — Browser web push (VAPID)

**Owner:** notifications · **Source:** [ADR052](../ADR052-notifications.md) D3c · **Status:** implemented (w2/m76)

This runbook enables **browser** Web Push for the dashboard. It is independent of native Expo push ([mobile-push.md](mobile-push.md)). There are **no Apple, Google, Expo, or app-store prerequisites**: bex talks to the browser vendor's push service with a VAPID keypair you mint locally.

Without the VAPID keypair, bex-api constructs no VAPID sender, makes no push-service network calls, and the dashboard reports that browser push is not configured. Native Expo availability is unchanged.

## 1. Preconditions

- A control-plane database (`BEX_CP_DB_URI`); subscriptions and deliveries are durable there.
- Dashboard served over **HTTPS** (or `localhost`). Service workers and `PushManager` require a secure context.
- A signed-in workspace member in a Chromium or Firefox profile you can use for verification.

Do not put the VAPID **private** key in Git, issues, shell history, or any dashboard/mobile binary. The public key is handed to browsers as `applicationServerKey` and is not a secret.

## 2. Install or rotate the VAPID keypair

Preview and install `bex-system/bex-webpush` from a history-disabled shell (the script never prints the private key):

```bash
DRY_RUN=1 scripts/webpush-secret.sh
scripts/webpush-secret.sh
```

The contact push services see (RFC 8292 `sub`) is not in the Secret. Production sets it in `lego/operator/config/prod/api-settings.yaml` as `BEX_WEBPUSH_SUBSCRIBER`, a `mailto:` address or an `https:` origin; elsewhere it is `mailto:webpush@bex.local`.

The installer creates or updates the Secret through a mode-0600 temporary env file and waits for the bex-api rollout. The checked-in Deployment reads both keys through `optional: true` Secret references, so an absent Secret is the honest disabled state. No Git file holds it, so a cluster rebuild loses it; `PushTransportNotConfigured` warns for `webpush` while a bex-api replica runs without it ([mobile-push.md § 6](mobile-push.md#6-disable-and-rollback) says how to leave a transport off on purpose).

For rotation:

1. Run `scripts/webpush-secret.sh` (it mints a new pair, or installs the one whose private key `BEX_WEBPUSH_VAPID_PRIVATE_KEY` in `.env` holds).
2. Wait for every bex-api replica to become Ready.
3. Members must **re-enable** browser notifications: a public-key change invalidates existing `PushManager` subscriptions. Dead endpoints return 404/410 and are pruned.

## 3. Member enablement

On `/notifications`:

1. Save the shared event / quiet-hours policy under **Mobile push** (there is no second policy for the browser).
2. Under **Browser notifications**, choose **Enable in this browser**.
3. Grant the permission prompt.

This covers the selected workspace: its policy, and the page's On or Off. To get another workspace's alerts in the same browser, select it, set its policy and enable there too. **Disable in this browser** also acts on the selected workspace alone.

Signing out of the dashboard, or deleting the account, unregisters the browser in every workspace, drops its subscription and closes the alerts it still shows, so the browser shows no more of that account's alerts; if the unregister did not get through, bex-api prunes the row at the next delivery (§4). When the same account signs in on that browser again, alerts resume by themselves in every workspace they were on for. A browser that refuses to subscribe without a click shows a toast with **Enable in this browser**, once. Signing in as another account drops a subscription that is not that account's and closes the alerts it still shows. A session that only expires drops nothing. A session revoked from another device, by an account recovery or by an operator ends the browser's alerts too, whether or not the browser is opened again, and they resume when the same account signs in there. The page shows alerts as on only when the subscription is the signed-in account's.

Unsupported browsers, a denied permission, and a server without VAPID keys each show an explicit state instead of a silent toggle.

## 4. Delivery operations

One source event creates one logical member notification plus at most one durable delivery per active Expo installation **and** per active browser subscription. Web push encrypts the closed JSON envelope (`title`, `body`, `data`) with RFC 8291 `aes128gcm` and authenticates with an RFC 8292 VAPID JWT. Outcomes:

- HTTP 201/202: mark the delivery delivered (no Expo-style receipt poll).
- 404/410: revoke **that** browser subscription and stop sending to its endpoint.
- 429 / 5xx / 408: bounded retry; the subscription stays.
- 400/413: terminal payload failure; do not prune.

Before each send, and between sends, bex-api asks Kratos whether the browser's session was revoked ([ADR052](../ADR052-notifications.md) D4). A revoked one ends the registration: the log says `push evidence operation=prune result=session_revoked`. When Kratos does not answer, the alert waits a minute and is tried again, and the push worker logs `read a browser's session`.

Payloads contain only short status copy and an allowlisted **relative** route. The service worker (`/push-sw.js`) ignores absolute or protocol-relative click targets.

## 5. Verification

1. Enable browser notifications as above.
2. Induce a `deploy_failed` in that workspace, on a service the member would be notified about (same recipe as deploy-notification email).
3. Confirm an OS notification appears and that clicking it opens the in-app route.
4. In DevTools → Application → Notifications / Push, unsubscribe the browser (or revoke the site permission) and induce another event: the worker should log a prune (`410` / `404`) and the subscription list should drop that browser.

To prove the disabled path, remove `bex-system/bex-webpush` (or unset both keys on a host-run bex-api), restart, and confirm `GET /v1/notification-settings/push/availability` returns `"webPushAvailable": false` with no `vapidPublicKey`.

## 6. Browser caveats

| Browser | What we verified | Caveat |
| --- | --- | --- |
| Chromium / Firefox desktop | Code + loopback HTTP classification tests; live OS-notification walk is operator evidence on a HTTPS dashboard | Requires a secure context and a granted permission. |
| iOS Safari | **Vendor-documented only** (not live-tested in this milestone) | `PushManager` exists only after the site is **added to the Home Screen** (installed PWA). A tab in Safari is not enough. Full PWA installability (manifest/offline) is separate work. |
| Corporate TLS intercept | Documented | Some proxies block vendor push endpoints (`*.push.services.mozilla.com`, FCM / WNS endpoints). Delivery then retries as transient; it is not a bex application bug. |

## 7. Troubleshooting

- **Permission denied** — the dashboard says so; recover in the browser site settings, then enable again.
- **Toggle missing / “server has not enabled”** — Secret absent or holding one key of the two (which fails bex-api startup).
- **Notification click does nothing** — the envelope `route` must be a same-origin path starting with `/` and not `//`.
- **Alerts arrive late, all at once** — bex-api could not reach Kratos's admin API (`BEX_KRATOS_ADMIN_URL`) and held them; look for `read a browser's session` in its log.
- **Repeated 410** — the browser dropped the subscription (key rotation, site data cleared); the member re-subscribes.
