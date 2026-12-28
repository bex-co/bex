# Runbook — Mobile push setup, rotation, and verification

**Owner:** mobile workstream · **Source:** [ADR048](../ADR048-mobile.md) D2 · **Status:** implemented; physical release qualification pending

This runbook enables Expo Push Service delivery for the bex mobile companion. Push is optional: with `BEX_PUSH_PROVIDER` unset, bex-api constructs no push transport and makes no Expo network calls. Supervision, email notifications, and device-subscription cleanup continue to work.

## 1. Preconditions

- An EAS project bound to the `co.bex.mobile` iOS bundle and Android application IDs.
- `EXPO_PUBLIC_EAS_PROJECT_ID` set to that public project ID at mobile build time.
- APNs and FCM v1 credentials provisioned for the EAS project.
- Expo enhanced push security enabled and a dedicated access token minted.
- A control-plane database (`BEX_CP_DB_URI`); subscriptions, inbox entries, delivery attempts, and receipts are durable there.
- Disposable signed-in test members and physical iOS and Android devices for release qualification.

Follow Expo's [push setup](https://docs.expo.dev/push-notifications/push-notifications-setup/) for the platform credentials. Do not put the Expo access token in `EXPO_PUBLIC_*`, `app.json`, Git, an issue, shell history, or a mobile binary. The EAS project ID is public configuration; the access token is a server credential.

### Credential inventory (audited 2026-09-11)

Public identifiers only; every secret lives in EAS or the cluster Secret.

| Credential | Where it lives | State |
| --- | --- | --- |
| EAS project `@puncsky/bex-mobile` | `app.json` `extra.eas.projectId` + all three `eas.json` profiles | `dba70c4b-4aae-4bf9-a461-a19bcae69b3a` |
| Apple Team | provisioning profile in the shipped `.ipa` | `PTLM7BZQMM` (Stargately, Inc.) |
| iOS push entitlement | App ID capability → `aps-environment` in the profile | `production` — present |
| APNs auth key (`.p8`) | EAS iOS credentials | key `K988RCCWG7` — present |
| FCM v1 service account | EAS Android credentials | `firebase-adminsdk-fbsvc@mobile-bex.iam.gserviceaccount.com` — present |
| Android upload keystore | EAS Android build credentials | SHA-256 `38:3B:…:DC:71` |
| Expo access token | `bex-system/bex-push` (prod) | **missing** (read 2026-12-25): the Secret does not exist, so phone push is off. The 2026-09-11 audit found it installed; the cluster rebuilt on 2026-12-18 has never had it. Install it with [§ 2](#2-install-or-rotate-the-server-credential) |
| Expo **enhanced push security** | Expo account/project setting | **off** — token is not yet enforced |
| Play App Signing key | Play Console → Setup → App integrity | **not yet recorded** (see below) |
| Association repo vars | GitHub repo **Variables** (not secrets) | **both set 2026-09-16** — associations ship configured from the next dashboard build (see below) |

Read back the EAS-side rows at any time with `eas credentials -p ios` / `-p android` (interactive).

### App association files

`dashboard/public/.well-known/apple-app-site-association` and `assetlinks.json` are **generated build artifacts, not hand-maintained files.** `dashboard/package.json`'s `build` script runs `node scripts/generate-mobile-associations.mjs` before every `vite build`, so anything edited into them by hand is overwritten on the next build and never reaches production. Editing them is always the wrong move.

They are produced from two GitHub Actions **repository variables**, already wired through `.github/workflows/deploy.yml` → `dashboard/Dockerfile` build args:

| Variable | Value to set |
| --- | --- |
| `BEX_MOBILE_APPLE_TEAM_ID` | `PTLM7BZQMM` |
| `BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS` | comma-separated SHA-256 fingerprints |

The generator refuses a one-platform association: set both or neither. Unset emits valid, empty, honestly-disabled documents. Both were set on 2026-09-16, so the next dashboard build publishes configured associations. To change them:

```sh
gh variable set BEX_MOBILE_APPLE_TEAM_ID --body PTLM7BZQMM
gh variable set BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS --body '<upload-sha256>,<play-sha256>'
```

Preview the exact artifacts without a deploy:

```sh
cd dashboard && BEX_MOBILE_APPLE_TEAM_ID=… BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS=… \
  BEX_MOBILE_ASSOCIATION_OUTPUT_DIR=/tmp/assoc node scripts/generate-mobile-associations.mjs
```

The documents claim exactly one path, `/invite`, matching `app.json`'s Android intent filter. The OAuth callback is deliberately **not** claimed — see [ADR012](../ADR012-auth.md): the mobile redirect is a private-use custom scheme, and claiming `/oauth2redirect` points iOS at a route the dashboard does not serve. A regression test enforces this.

The fingerprints variable takes a **list**, which is what the Play re-signing problem needs. The EAS upload keystore fingerprint alone only covers internal-distribution APKs; Google re-signs Play uploads, so a Play-delivered build will not verify against it. **Before any Play-track install is used for qualification**, add the Play App Signing SHA-256 from Play Console → Setup → App integrity → App signing key certificate alongside it.

Nitro serves both documents as `application/json` — `dashboard/server/plugins/mobile-association-content-type.ts` overrides the `text/plain` that Nitro's static handler otherwise assigns to Apple's intentionally extensionless filename. After deploying, verify with Apple's CDN (`https://app-site-association.cdn-apple.com/a/v1/dashboard.bex.co`) and Google's [Statement List Generator and Tester](https://developers.google.com/digital-asset-links/tools/generator), then reinstall the app — both platforms fetch the statement at install time.

## 2. Install or rotate the server credential

Put the dedicated token in the repo-local, gitignored `.env`, or export it from a secret manager into a history-disabled shell:

```text
BEX_PUSH_PROVIDER=expo
BEX_EXPO_PUSH_ACCESS_TOKEN=<out-of-band Expo access token>
```

Preview and install it into the cluster selected by the current kubeconfig:

```bash
DRY_RUN=1 scripts/push-secret.sh
scripts/push-secret.sh
```

The installer creates or updates `bex-system/bex-push` through a mode-0600 temporary env file, never prints the token, and waits for the bex-api rollout. The checked-in Deployment uses optional Secret references, so an absent Secret is the honest disabled state.

The Secret is in no Git file, so a cluster rebuild loses it: run the installer again afterwards. `PushTransportNotConfigured` (a warning, so one line in the daily digest) fires for `expo` while a bex-api replica runs without it, and for `webpush` while the [browser keypair](web-push.md) is missing.

For rotation:

1. Mint a new dedicated Expo access token without revoking the old token.
2. Run `scripts/push-secret.sh` with the new token.
3. Wait for every bex-api replica to become Ready.
4. Trigger one disposable notification and prove its Expo receipt succeeds.
5. Revoke the old token in Expo.

Do not configure `BEX_EXPO_PUSH_URL` in production. It exists only for a loopback/TLS fake-provider test; an HTTP non-loopback value is rejected at startup.

## 3. Build-time mobile configuration

Copy `mobile/.env.template` to a gitignored mobile env file and set:

```text
EXPO_PUBLIC_EAS_PROJECT_ID=<public EAS project UUID>
```

Remote notifications require a native development or release build after adding `expo-notifications`; Expo Go is not release evidence. On Android, the client creates the `bex-alerts` channel before requesting a token. The permission prompt is shown only after the user explicitly enables notifications in the app.

The app is not active while the system asks. Once it is again and has checked access, it goes on with that **Enable** by itself, so one tap is enough. A denial, a workspace switch or a sign-out meanwhile ends it. Android before 13 does not ask.

Denial is normal. A denied device remains usable, shows the disabled state, and can open OS settings later. The choice belongs to the account: the same person keeps alerts after signing back in, and another account on the same phone starts with them off.

While somebody is signed in, an Android phone keeps an alert until it is tapped or swiped away, or until its item is read in the app: opened there, or read with **Mark all read**. A launch, a workspace switch and an access check that gets no answer leave every alert, those of other workspaces included, and so does reading the item on the dashboard or on another phone. For this the app never writes a badge of 0 on Android, because `expo-notifications` answers one by removing every alert the app shows. On iOS the badge is the open workspace's unread count, 0 included.

Logout clears the local inbox, the badge and the alerts the phone still shows first, and never waits for the network. A session refused at start-up clears the same. Then it stops the alerts, before the token is revoked:

1. The app calls `revokeNotificationDeviceSession(deviceId, sessionId)` (REST `DELETE /v1/notification-device-subscriptions/{deviceId}/sessions/{id}`), which revokes what this installation registered during this login session in every workspace. A registration by a newer session of the same phone stays.
2. If that call fails, revokes nothing, times out after 8 seconds, or cannot be made because the session was refused at start-up, the phone drops its native push token, and the provider then answers `DeviceNotRegistered` (§4). A start that finds no stored session does the same, whatever became of it: a session that was lost or cannot be read, or an app installed again on an iPhone, which keeps the installation id. A phone that never registered, or has registered nothing since it last dropped its token, is left alone.
3. iOS drops the token without a network. Android has to reach Firebase, so an offline attempt fails. The app remembers a drop that did not succeed and tries it again at each start, each change of the network and each return to the app. A closed app does not try, so an alert can still arrive until somebody opens the app: on an Android phone, online, if the app was closed before the phone was back online; on either system if it was closed while step 1 still waited for its answer, where an iPhone needs no network at that start. To stop the alerts without the phone, revoke the mobile app as described next.

Revoking the mobile app under Settings → Connected agents (or everything, with **Disconnect all**), or with `/api revoke-oauth-grant` ([runbook](oauth-grant-cutoff.md)), revokes the push registrations of all the member's phones on the server. This is the path for a lost phone: it needs nothing from the phone.

Each phone has its own installation id, which stays out of the phone's backups: a phone restored from another one's backup registers under an id of its own. An app updated from a version that did back it up takes a new id at its next registration, and the push token moves to it, so the phone is alerted once.

Alerts are on only once bex-api has accepted the registration. If turning them on fails, times out or is cut off by a workspace switch, the app shows the error or the disabled state, the account's choice stays off, and the phone drops its push token again (step 2). The same happens to an account that had alerts on, as long as the server may still have a registration from before this phone last dropped its token; its next reconnect or start tries again. A phone that is registered keeps its token when a later repair fails.

**Disable** ends this phone's registration in whichever workspace bex-api has it, and turns the account's choice off once bex-api has answered. Whatever the app was registering when Disable was tapped is not sent, or is ended with it. After a workspace switch, a reconnect or a return to the app, the screen says **Checking permission…** and offers no Disable until the open workspace is registered.

Only the app registers the phone: at each start with alerts on, and when the system replaces the push token while the app is open. Once an Expo token was read, the Expo SDK would also register the phone by itself at every launch, signed in or not, so the app turns that off after each read.

Opting in again obtains a token and registers as usual. A sign-in during the cleanup registers after it. Registering again after a sign-out or a workspace switch restarts the registration's `createdAt`, and an event from before that is not sent to the phone. An alert still queued at a sign-out or an opt-out, for quiet hours or a retry, is dropped; one queued at a workspace switch still arrives when the phone switches back.

## 4. Delivery and receipt operations

One source event creates one logical member notification and at most one durable delivery per active installation. Provider sends use a stable notification ID, collapse ID, and Android tag. This prevents logical replay duplicates and lets the operating system replace a retry where supported; it does not turn Expo/APNs/FCM into an exactly-once transport.

Expo ticket success means only that Expo accepted the request. The worker persists the ticket and checks its [push receipt](https://docs.expo.dev/push-notifications/sending-notifications/) after the provider's recommended delay. Outcomes are handled as follows:

- success: mark the durable delivery delivered;
- pending/missing receipt: poll again within the bounded receipt window;
- throttling or provider outage: bounded exponential retry;
- `DeviceNotRegistered`: revoke the exact device subscription and stop sending to its token;
- malformed payload or invalid credentials: terminal failure and operator-visible metric, without logging the provider message or token.

Payloads contain only the fixed schema version, logical notification ID, closed event type, short status copy, and an allowlisted relative route containing an opaque resource ID. They never contain environment values, prompts, repository content, logs, credentials, provider endpoints, or member email addresses.

## 5. Release qualification

The steps on the phone are the rows of [`mobile/e2e/m5-push.md`](../../mobile/e2e/m5-push.md). `node scripts/new-device-checks.js` in `mobile/` lists the rows that are new or changed since the last release.

Use disposable devices/subscriptions and redact every captured identifier. On both a physical iOS device and a physical Android device, prove:

1. Permission not-determined, denied, granted, and later-revoked states.
2. Token registration, rotation, app reinstall/account switch, and explicit logout cleanup.
3. Foreground, background, and terminated delivery.
4. Exactly one visible alert for one durable `deploy_failed` event and one durable `server_failed` event under normal provider behavior.
5. Quiet-hours deferral, timezone change, a DST boundary, and critical bex-schedule bypass without claiming the iOS Critical Alerts entitlement.
6. Inbox deduplication, unread count, badge reconciliation, and read state.
7. A tap opens the exact authorized service route; absolute URLs, queries, fragments, traversal, unknown routes, extra payload keys, stale IDs, and unauthorized resources fail closed.
8. A transient provider failure retries without a storm; `DeviceNotRegistered` prunes the disposable token.
9. Cleanup removes every disposable subscription, notification, delivery, and captured token artifact.

Simulator UI and deep-link tests are useful but do not satisfy this release gate. Record redacted device/OS/build identifiers, source event ID, logical notification ID, timestamps, receipt class, visible-count result, and cleanup result in `mobile/e2e/`; never record a push token or Expo credential.

## 6. Disable and rollback

To stop new push network traffic, remove `BEX_PUSH_PROVIDER` and `BEX_EXPO_PUSH_ACCESS_TOKEN` from `bex-system/bex-push` or delete that Secret, then restart bex-api. The app's **Alerts** tab keeps filling: the inbox does not need push ([ADR052](../ADR052-notifications.md) D3c). Existing subscriptions remain available for repair; the worker does not send while the transport is disabled. Re-enabling with a valid token resumes durable pending work subject to its retry/retention bounds. While browsers have no transport either, nothing new is queued.

`PushTransportNotConfigured` then warns every day. If push is to stay off, leave the transport out of the alert (`bex_push_transport_configured{transport!="expo"}` in `deploy/gitops/base/rules/alerting_rules.yml`, and its cases in `push_transport_alerts_test.yml`), and say so with the date in the [credential inventory](#credential-inventory-audited-2026-09-11).
