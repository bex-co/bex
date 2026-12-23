# w5 · m1156 — Signing out of the mobile app ends everything the session started

**Worker:** worker5 **Goal:** after sign-out the phone gets no more alerts, keeps no workspace data and leaves no live token; a lost connection alone never signs anyone out. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One server call removes this device's push from every workspace](done/t001.md) — **DONE** | 1h | — |
| t002 | [Sign-out removes push before it revokes the token](done/t002.md) — **DONE** | 1h15m | t001 |
| t003 | [A session that ended without a usable token also stops alerts on the phone](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Push opt-in belongs to the account, and sign-out clears what the phone cached](done/t004.md) — **DONE** | 1h | t002 |
| t005 | [A token refreshed while signing out is revoked, not kept](done/t005.md) — **DONE** | 1h | t002 |
| t006 | [A lost connection during a token refresh does not sign the user out](done/t006.md) — **DONE** | 45m | t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 30m | t001, t002, t003, t004, t005, t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 30m | t001, t002, t003, t004, t005, t006, t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t008 |
| t010 | [Closeout](done/t010.md) — **DONE** | 15m | t009 |

## Definition of done

- Signed out after visiting two workspaces, the server holds no active subscription for that phone's session, and the sign-in screen appears without waiting for the network.
- A session refused at start-up also stops alerts.
- The same account keeps its push choice; another account starts with alerts off.
- No cached inbox, repository suggestion or workspace choice remains after sign-out.
- A token refreshed during sign-out is revoked.
- A 401 followed by a failed connection leaves the user signed in.

## Source + Goal linkage

- **Source:** a static security scan of `mobile/` that the user supplied on 2026-12-22, triaged the same day against `main` and the backend by reading the source. Nothing was run on a device.
- **Goal linkage:** ADR048 (the mobile companion) and ADR012 (sessions and logout).
- **Expected outcome:** a phone that was handed on or signed out shows nothing more from the old account, and people on poor connections stop being signed out.
- **Why now:** alerts can go on after sign-out today, and neither the app nor the server's revoke stops them.
- **Behavior shown to the user before filing (2026-12-22):** the per-account opt-in, clearing repository suggestions at sign-out and staying signed in on a lost connection. The user then asked for the items to be filed.
- **Render parity:** included, because t001 adds a server call. The app itself has no Render counterpart.
- **Release:** the app may ask for t001's field only once production serves it; `mobile/scripts/check-production-schema.js` refuses an earlier release.

## Findings from the triage

- Surviving alerts are medium: titles and bodies are short status copy on a lock screen, and opening one is refused.
- Leftover local data and unrevoked tokens are low: the first needs the phone's storage or a backup, the second a narrow race plus the token itself.
- The wrongful sign-out (t006) is not in the scan; the triage found it.

## Evidence (2026-12-23)

Automated only: mounted tests over the real session manager, OAuth transport, boundary link and providers (`mobile/scripts/startup-requests-tests.js`), unit tests, and the store test against Postgres. No physical device was used. Undoing each fix in a scratch copy made at least one test fail.

| Definition of done | Test |
| --- | --- |
| No active subscription after two workspaces; sign-in does not wait | `TestRevokeDeviceSessionReachesEveryWorkspaceOfThatSessionOnly`, `TestPGStoreDevicePushSubscriptions`, "sign-out ends the phone's alerts in every workspace before it revokes the token" |
| A session refused at start-up stops alerts | "a session refused at start-up stops alerts on the phone and leaves nothing cached" |
| Push choice per account | "alerts come back with the same account and stay off for another" |
| Nothing cached after sign-out | the two tests above, and "a repository use still being recorded at sign-out is not stored" |
| A token refreshed during sign-out is revoked | "signing out during a refresh revokes the new token and keeps none" |
| A 401 and a failed connection keep the session | "a 401 and a lost refresh keep the session, which opens again online" |

- **Limit:** an Android phone signed out offline can still show an alert until it is online again, because Firebase deletes a token only over the network. iOS stops at once.
- **Also fixed on the way:** two restores at once share one refresh, so neither revokes the other's token.
- **Release:** the app now asks for `revokeNotificationDeviceSession`, so the next mobile release waits for a production pin that serves it (`mobile/scripts/check-production-schema.js`).
