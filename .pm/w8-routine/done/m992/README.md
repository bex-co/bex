# w8-routine · m992 — A sandbox lifecycle event answers Render's `trigger` (what caused it) and `source` (the surface it came through), and the drawer's Events tab words both as Render's does

**Worker:** worker8 **Goal:** `sandboxEvents` answers each lifecycle event's `trigger` from Render's 2026-12-24 enum (`CONNECTION GROUP_SUSPENDED IDLE_TIMEOUT MANUAL SYSTEM WORKSPACE_SUSPENDED`). For a transition that a request made, it also answers that request's `source` (`API CLI DASHBOARD SDK`), and `apiKeyName` wherever Render's drawer reads it. An explicit verb reads `MANUAL`, wake-on-exec and the URL wake read `CONNECTION`, the idle sweep reads `IDLE_TIMEOUT`, and bex's own transitions read `SYSTEM`. An event stored before the change still reads a valid pair. The dashboard's Events tab labels the trigger and the source, and words a suspend's detail line, as Render's drawer does. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The ledger records Render's 2026-12-24 lifecycle-event shape, with the trigger and source each bex transition will answer — **DONE** | 45m | — |
| [t002](done/t002.md) | bex records the cause as the trigger and the surface as a new `source`, and reads a stored surface trigger as `MANUAL` with that source — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | GraphQL `SandboxLifecycleEvent` answers `source` (`apiKeyName` split out to w8-routine/496) — **DONE** | 45m | t002 |
| [t004](done/t004.md) | The drawer's Events tab and Details label the trigger and the source, and word a suspend's detail line, as Render's drawer does — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | Production walk: each transition's pair on GraphQL and in the drawer, and an event stored before the change — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 6h30m**.

## Definition of done

On production, in `bex-canary` as the QA user, with one disposable default-plan sandbox:

1. Walk one sandbox through these transitions: create it with `bex sandboxes create`, suspend it with `bex sandboxes suspend --wait`, wake it with `bex sandboxes exec`, suspend it through REST with an API key made for the walk, wake it with a request to an exposed port's public URL, let it idle-suspend, and stop it from the dashboard. GraphQL `sandboxEvents` then answers each event with the trigger and source that t001 tabulates. The CLI and REST suspends and the dashboard stop read `MANUAL`, with `CLI`, `API` (or `SDK` by its user agent) and `DASHBOARD`. The exec's wake reads `CONNECTION` with `CLI`. The idle suspend reads `IDLE_TIMEOUT` with no source. The URL wake reads `CONNECTION` with no source. The API key's events carry the key's `apiKeyId` and its creator as `user` (`apiKeyName` is [w8-routine/496](../../blocked/496.md)'s).
2. The drawer's Events tab shows each of those events' trigger and source in Render's words: "Manual", "New command or file transfer", "Idle timeout" and bex's word for `SYSTEM` for triggers, and Dashboard, CLI, SDK or API for sources. While the sandbox is suspended, the tooltip of its Suspended badge, in the drawer's header and on its row of the Sandboxes list, gives the cause as Render's drawer words it: "Reached configured idle timeout (N)" after the idle suspend, "<email> via CLI" after the CLI suspend, "<the key creator's email> via API" after the REST suspend, or whichever form t001 records for that case.
3. An event stored before the change still reads a valid pair. On production, the events of w8-routine/m990's walk sandbox `sbx-dcmm5kkabnpc73btreu0` (disposable, terminated 2026-12-24, its record kept until about 2027-01-23) read its CLI `suspend --wait` as `MANUAL` with `CLI`, and its URL wakes as `CONNECTION`. A real-store test reads every legacy surface trigger (`SDK`, `CLI`, `API`, `DASHBOARD`) on every lifecycle type the same way.
4. Unit tests cover each record site's pair, the legacy read, the GraphQL fields with the key-members grant withheld, and the dashboard's labels and detail lines. Each test fails with its half of the change reverted.
5. `docs/render-artifacts/sandbox-groups.md` records the 2026-12-24 shape in § Render's group pages (Events), and its Events and Trigger rows in § What bex can report say what bex answers. ADR104's explicit-suspend row no longer lists surfaces as triggers.

## Parked (2026-12-24)

- **Shipped.** t001 to t004 in `1202a6b6ba`. bex records each lifecycle event's cause as its trigger and its request's surface as a new `source` (migration 0454), and reads a stored surface trigger as `MANUAL` through that surface at read time. GraphQL answers `source`. The drawer's card shows Trigger, By and API key in Render's words in eight locales, and a suspended sandbox's status badge opens Render's tooltip with the cause in the drawer's header and on the Sandboxes table. The ledger and ADR104 say so. Each task's `done/` file records its choices and tests.
- **The gate.** The production walk (t005) needs a pin that carries `1202a6b6ba`. The roll also ends the window in which old replicas write surface triggers.
- **Next, once it clears.** t005 walks DoD lines 1 to 3 in `bex-canary`. Then t006 compares the surfaces with Render's bundle of the day, and t007 to t009 close the milestone. Two of those tasks are mostly done already. `/simplify` ran over t002 to t004's diff before `1202a6b6ba`: it inlined a one-use cause helper, gave the status component the sandbox instead of three of its fields, and folded the card's two By rows into one. t008's mutation checks ran too, as `done/t002.md` lists, and each one fails a test. So t007 covers only what t006 changes, and t008 checks only the dashboard halves.
- **Filed.** [w8-routine/496](../../blocked/496.md), parked on the user: whether `apiKeyName` may reach members who cannot list another member's keys.

## Unblocked (2026-12-25)

- **Affected:** w8-routine/m992/t005 to w8-routine/m992/t009.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `4ba1b7dc61`, pinning `4bfa55e7c815`, and `git merge-base --is-ancestor 1202a6b6ba 4bfa55e7c815` holds, so production runs t002 to t004's bex-api and dashboard, and the roll that ended old replicas' surface triggers is over.
- **Next:** t005 walks DoD 1 to 3 as written, then t006 to t009 close the milestone. No gate is left.

## Amended (2026-12-24, w8-routine/m992/t001)

- **`apiKeyName` is split out to [w8-routine/496](../../blocked/496.md), behind the user's decision.** Basis: the `/loopx` worker rule "Only the user widens what an existing grant reaches", and evidence. A key's name is its Hydra client's `client_name`, which `tenant_members` does not keep. `ListAPIKeys` gives another member's key names only to `can_manage`, so answering the name on every event read would let a Viewer, Contributor or Developer read it. Render's fragment does not select `apiKeyName`, so Render shows no key name either. DoD lines 1 and 2 now read the key's id and its creator, and t003 and t004 shipped `source` without the name.
- **The suspend line is the Suspended badge's tooltip**, in the drawer's header and on a suspended row of the Sandboxes list, not a line on the event card. Render's bundle shows it only there (t001). DoD line 2 says so.

## Findings from triage (2026-12-24, `adb5d0fdba`)

**The premise holds on `origin/main`.** No commit since the note was filed changes `events.go`'s triggers.

- `lifecycleTrigger` answers the request's surface (`TriggerSDK`, `TriggerCLI`, `TriggerAPI`, `TriggerDashboard`), or `SYSTEM` when no request made the transition (`lego/backend/internal/sandbox/events.go:94-115`).
- The sites that record the surface as the trigger are the create, `recordCreated` (`events.go:144`) and its settles (`creating.go:192`, `:235`, `:251`). So are the explicit verbs' phase events (`service.go:2469`, `phaseLifecycle`), a terminate during creating (`creating.go:533`) and a terminate of an errored sandbox (`creating.go:557`).
- The cause is already the trigger at a few sites. Wake-on-exec and the URL wake record `CONNECTION` (`resumeForActivity`, `idle.go:360`), and the idle sweep records `IDLE_TIMEOUT` (`idle.go:561`). A group delete's terminate (`service.go:2338`, `groups.go:808`), an errored create (`creating.go:329`) and an ended sandbox read from its record (`events.go:446`) record `SYSTEM`.
- A completion event copies its request's trigger (`settleLifecycle`, `events.go:205`).
- `recordLifecycleAt` attributes an event to its caller unless the trigger is `SYSTEM` or `IDLE_TIMEOUT` (`events.go:131`). After the split, that rule needs to key off whether a request made the transition.
- The store has one `trigger` column (`lego/backend/internal/store/sandbox_lifecycle_events.go:48`, migration 0350). The next free migration is 0454. Events are kept 35 days (`SandboxLifecycleEventRetention`), so legacy rows age out by about 2027-01-28. A rolling deploy also means old replicas keep writing surface triggers until the roll ends, so the legacy read has to happen at read time. A migration's `UPDATE` alone would not cover those rows.
- GraphQL `SandboxLifecycleEvent` has `trigger`, `apiKeyId` and `creationSource`, but no `source` or `apiKeyName` (`lego/backend/internal/sandbox/group_pages_surfaces.go:261`, `lego/backend/internal/api/testdata/schema.graphql:3697`). `resolveLifecyclePeople` blanks the user, email and key id unless the key-members grant allows them (`events.go:390`), and `apiKeyName` needs the same gate.
- The list's `Sandbox.trigger` reads the created event's trigger (`group_sandboxes.go:344`), and the drawer's Details show it (`dashboard/src/features/sandbox-group-pages/components/sandbox-drawer.tsx:508`). After the split, a create's trigger stops being its surface. t001 reads what Render's Details show there.
- The dashboard maps triggers in `TRIGGER_LABEL` (`dashboard/src/features/sandbox-group-pages/lib/sandbox-view.ts:348`). The event card shows a Trigger row and an API key row (`components/sandbox-event-details.tsx:43`). There are eight locales under `features/sandbox-group-pages/locales/`.
- No REST, MCP or CLI surface answers sandbox events. The only reader is GraphQL `sandboxEvents` (`group_pages_surfaces.go:431`).

**Render (from [w8-routine/495](../495.md), the dashboard bundle read 2026-12-24, entry `index-D8BgFBVb.js`).**

- The fragment `sandboxLifecycleEventFields` selects `lifecycleType trigger source user { id email avatarDownload { url } }`.
- The `trigger` enum is `CONNECTION GROUP_SUSPENDED IDLE_TIMEOUT MANUAL SYSTEM WORKSPACE_SUSPENDED`, and `source` is `API CLI DASHBOARD SDK SSH`.
- The drawer labels each trigger and source, and words a suspend's detail line from the trigger, the source, the user's email and `apiKeyName`.

**Choices the worker makes, and reports under `decisions:`.**

- **The trigger of a create, its ready and a terminate.** Render's enum has no create value. t001 reads the drawer's created card and Details. If they settle nothing, bex answers `MANUAL` with the source.
- **The source of a URL wake.** A public URL request comes through none of Render's sources, so bex answers none.
- **`apiKeyName` for a deleted key.** bex reads the key's name when the events are read. A deleted key's event shows no name, and the card keeps the key id. Render does not say what it does here.
- **How a legacy row reads.** At read time, a stored `SDK`, `CLI`, `API` or `DASHBOARD` trigger reads as `MANUAL` with that value as the source. On a create, it reads as whatever t001 settles for a create.

**Not tasked here.**

- `GROUP_SUSPENDED` and `WORKSPACE_SUSPENDED`. bex has no suspended group, and a workspace suspension is ADR046's. The note leaves this undecided, and bex records neither value.
- The `SSH` source. An SSH login's resume is [w8-routine/m991](../m991/README.md)'s. w8-routine/m991/t001 recorded Render's "Requested via SSH", and w8-routine/m991/t007 files what differs. This milestone adds the `source` field that w8-routine/m991 then fills.
- The weekly `render-dashboard-ops` job compares operations and flags only, so it did not see the enum change. t006 files a note if comparing the enums of the fragments bex mirrors is worth a job change.

## Production walk (2026-12-25, w8-routine/m992/t005)

Production pin `4bfa55e7c815` (carries `1202a6b6ba`), 03:05–03:17 UTC, `bex-canary`, the QA user by a headless device login, the CLI built from `main`, and a headless Chromium at 1440×900 on the QA session. `X` is `qa-20261225-m992-sbx1` (`sbx-dcmtr01phmpc73d86di0`, disposable, `1c-2g`, `--expose-ports 8080 --idle-timeout 300`). `K` is the walk's API key `qa-20261225-m992-walk` (`27bcd209-c203-46ca-ae25-22427a0a161d`, disposable, all permissions), whose creator is the QA user.

1. **DoD 1 holds.** `sandboxEvents` read each transition as t001's table says:
   - `bex sandboxes create --wait` (03:05:36): CREATED `MANUAL` `CLI` with the user, and READY `MANUAL` `CLI` with no user.
   - `bex sandboxes suspend --wait` (03:05:46): SUSPENDING and SUSPENDED `MANUAL` `CLI` with the user.
   - `bex sandboxes exec X -- …` (03:07:17): RESUMING and READY ("Resumed") `CONNECTION` `CLI` with the user.
   - REST `POST /v1/sandboxes/X/suspend` with `K` and a `curl` user agent (`202`, 03:07:28): SUSPENDING and SUSPENDED `MANUAL` `API`, `apiKeyId` `K` and the user `K`'s creator.
   - `curl https://X--8080.onbex.co/` (03:08:02): RESUMING and READY `CONNECTION` with no source and no user. Nothing listened on 8080, so the request got `502` after 21 s.
   - The idle sweep (03:13:12, 5 min 7 s after the URL wake): SUSPENDING and SUSPENDED `IDLE_TIMEOUT` with no source and no user.
   - One more resume, `bex sandboxes exec` under `BEX_API_KEY` `K` (03:14:10): RESUMING and READY `CONNECTION` `CLI`, `apiKeyId` `K` and its creator.
   - Terminate from the Sandboxes list's row menu (03:14:26): TERMINATED `MANUAL` `DASHBOARD` with the user.
   - Beyond the DoD, a group delete's terminate read `SYSTEM` with no source. The sandbox was `qa-20261225-m992-sbx2` (`sbx-dcmtvi045n1s738heb60`, disposable) in the group `qa-20261225-m992-grp` (`sbg-dcmtvh5jn49c73br9l20`, disposable). Its create was answered before the sandbox ran, so the sweep settled its READY, which read `SYSTEM` with no source as the table says.
2. **DoD 2 holds.**
   - The Events tab's cards read Trigger "Manual", "New command or file transfer" or "Idle timeout", and By "<the QA user's email> via CLI", "via API", "via Dashboard", or "CLI" alone on the create's Ready card. The cards of `K`'s events add API key `27bcd209-…`, and the URL wake's and the idle suspend's cards have no By row.
   - The Suspended badge's tooltip read the same in the drawer's header and on X's row of the Sandboxes list: "<the QA user's email> via CLI" after the CLI suspend, "<the QA user's email> via API" after the REST suspend, and "Reached configured idle timeout (5m)" after the idle suspend.
   - No transition in the walk produces `SYSTEM` on a card the drawer can open. The group-delete sandbox's group is gone, so its drawer does not open. The "bex" label for `SYSTEM` stays with `sandbox-drawer.test.tsx` and `sandbox-view.test.ts`.
3. **DoD 3 holds.** w8-routine/m990's `sbx-dcmm5kkabnpc73btreu0` (disposable, terminated 2026-12-24 18:30, all its events stored before the pin) read its two CLI `suspend --wait`s (18:22:36 and 18:28:55) as SUSPENDING and SUSPENDED `MANUAL` `CLI` with the user. Its three resumes (18:22:49, 18:28:43, 18:28:58), its URL wakes among them, read RESUMING and READY `CONNECTION` with no source. Its create read `MANUAL` `CLI`, its idle suspend `IDLE_TIMEOUT` and its terminate `MANUAL` `CLI`. Each stored `CLI` trigger reads as `MANUAL` through `CLI` by the read-time mapping, since the rows have no `source`.

**Cleanup.** `K` was revoked at 03:16:21. A second revoke answered `API key not found`, the key left the listing, and it is refused with `401`. Its four events still carry `apiKeyId` `K`. Both sandboxes read `terminated`, and X's port URL answers `404`. The group answers `404`. The CLI was logged out, both Kratos jars were logged out and deleted, and the walk's config, state files and key file were deleted. X lived 8 min 50 s and `sbx2` 8 s, both `1c-2g`. At list price ($0.084 a CPU-hour used, $0.0133 a GB-hour allocated) the walk cost under $0.02.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/495](../495.md) on 2026-12-24 by `/loopx w8-routine`. w8-routine/m990/t002 filed that note the same day, while choosing the trigger a URL wake records.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for the sandbox drawer's Events ([sandbox-groups.md](../../../../docs/render-artifacts/sandbox-groups.md)), whose event shape Render changed after bex mirrored it on 2026-11-26.
- **Expected outcome:** a client written against Render's current schema reads a known `trigger` and a `source` on every bex lifecycle event. The drawer shows who or what suspended a sandbox in Render's words, instead of a surface in the Trigger row.
- **Why now:** every new event bex writes adds another surface-as-trigger row, and w8-routine/m991's SSH logins will add a source bex has nowhere to put. Render parity is included because the change alters a GraphQL type and the dashboard's Events tab in every workspace.
