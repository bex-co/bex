# w5 · m1156 — Signing out of the mobile app ends everything the session started

**Worker:** worker5 **Goal:** after sign-out the phone gets no more alerts, keeps no workspace data and leaves no live token; a lost connection alone never signs anyone out. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One server call removes this device's push from every workspace](t001.md) | 1h | — |
| t002 | [Sign-out removes push before it revokes the token](t002.md) | 1h15m | t001 |
| t003 | [A session that ended without a usable token also stops alerts on the phone](t003.md) | 45m | t002 |
| t004 | [Push opt-in belongs to the account, and sign-out clears what the phone cached](t004.md) | 1h | t002 |
| t005 | [A token refreshed while signing out is revoked, not kept](t005.md) | 1h | t002 |
| t006 | [A lost connection during a token refresh does not sign the user out](t006.md) | 45m | t005 |
| t007 | [Render parity](t007.md) | 30m | t001, t002, t003, t004, t005, t006 |
| t008 | [Simplify](t008.md) | 30m | t001, t002, t003, t004, t005, t006, t007 |
| t009 | [Test coverage](t009.md) | 45m | t008 |
| t010 | [Closeout](t010.md) | 15m | t009 |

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
