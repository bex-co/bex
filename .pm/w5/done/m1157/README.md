# w5 · m1157 — Links and requests in the mobile app stay inside the chosen workspace and permission

**Worker:** worker5 **Goal:** a link opens only what belongs to the workspace on screen, each request is checked for its own permission, and a bad link disturbs nothing. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A detail screen opens only for the workspace on screen](done/t001.md) — **DONE** | 1h15m | — |
| t002 | [Prove what a workspace switch does to an open detail screen](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [The confirmation names the workspace](done/t003.md) — **DONE** | 30m | t001 |
| t004 | [Every request names the permission it needs](done/t004.md) — **DONE** | 1h | — |
| t005 | [Reads pause while their permission is unconfirmed](done/t005.md) — **DONE** | 45m | t004 |
| t006 | [An invalid invite link leaves a waiting invite alone](done/t006.md) — **DONE** | 30m | — |
| t007 | [The sign-in callback checks the address that arrived, and redeems a code once](done/t007.md) — **DONE** | 1h15m | — |
| t008 | [Simplify](done/t008.md) — **DONE** | 30m | t001, t002, t003, t004, t005, t006, t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t008 |
| t010 | [Closeout](done/t010.md) — **DONE** | 15m | t009 |

## Definition of done

- A link to another workspace's item shows the generic unavailable screen and offers no action.
- A test settles whether a workspace switch can bring an old detail back, and it cannot.
- The confirmation dialog names the workspace.
- Every operation declares its permission; a new one that does not fails a test.
- No restricted read is sent while its permission is unconfirmed.
- An invalid invite link leaves a stored invite and an acceptance in progress alone.
- One sign-in code is redeemed once, and a callback at the wrong address is refused.

## Source + Goal linkage

- **Source:** a static security scan of `mobile/` that the user supplied on 2026-12-22, triaged the same day against `main` and the backend by reading the source. Nothing was run on a device.
- **Goal linkage:** ADR048 and ADR087 (role views, links and workspace changes).
- **Expected outcome:** nobody acts on an item believing it is in another workspace, and sign-in on Android does not depend on which observer answers first.
- **Why now:** the app already differs from what ADR087 says about foreign links, and t007 must precede the next release's device check.
- **Behavior shown to the user before filing (2026-12-22):** the unavailable screen for another workspace's link, and the permission table for new queries. The user then asked for the items to be filed.
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## Findings from the triage

- All of these are low: the server authorizes every read and action itself.
- The scan's claim that a drawer switch keeps the old detail open looks wrong; t002 settles it.

## Evidence (2026-12-23)

Automated only: the real layout, providers, detail routes and Expo Router's own reading of `app/` (`mobile/scripts/access-recovery-tests.js`), the real session manager and OAuth transport (`mobile/scripts/startup-requests-tests.js`), and unit tests. No physical device was used. Undoing the fixes one at a time in a scratch copy made a test fail for each, but for the composer's own hold on the repository re-read, which the request gate also refuses.

| Definition of done | Test |
| --- | --- |
| Another workspace's item: unavailable, no action | "a link to another workspace's item reads like one to an item that does not exist, and asks nothing else" (four kinds and the log screen); its own workspace: "a link to an item of the workspace on screen opens it, and offers its actions" |
| A switch cannot bring an old detail back | "a workspace switch closes an open detail, whether a tap or a link opened it" |
| The dialog names the workspace | the "opens it, and offers its actions" and composer tests |
| Every operation declares its permission | "names the permission of every operation", `access-link.test.ts` |
| No restricted read while unconfirmed | "activity reads stop while can_view_activity alone is unconfirmed, and catch up once", "the composer reads nothing unconfirmed, keeps its form, and reads once when access returns" |
| A bad invite link leaves the waiting one alone | "an invalid invite link says so, and the waiting invite is one step away", and the controller's test |
| One exchange per code; a wrong address is refused | "one callback seen by two observers redeems its code once, whatever else it carries", "a callback at another address is refused unredeemed, and one that failed can be tried again" |

- **The scan's drawer claim is refuted (t002).** A link does leave its parameters on `(app)`, but the navigator marks them as used, so the new stack starts at the tabs. Nothing had to change.
- **No extra wait on a tap (t001):** the lists now read `ownerId` too, so a page opened from one reads its activity beside the item. Only a link to an item no list has named waits for the item first; a link straight to the logs costs one read.
- **FORBIDDEN is part of the one screen:** bex-api answers it for a workspace the caller is not in and for a session that does not exist.
- **Release:** the sign-in check on iOS and Android (rows 1, 10 and 11 of `mobile/e2e/m2-real-device.md`) belongs to the next release (`mobile/README.md`).
