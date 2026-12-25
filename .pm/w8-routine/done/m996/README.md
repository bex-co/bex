# w8-routine · m996 — The sandbox drawer's Events tab lists its cards oldest first, opened at its end, loads earlier events on reaching the top, and ends every card with Time, as Render's does

**Worker:** worker8 **Goal:** the drawer's Events tab reads a sandbox's timeline in Render's order. The folded cards run oldest first in a panel opened at its end, so the newest card is at the bottom. Scrolling within 20 px of the top loads earlier events, with "Loading earlier events" while they load and no button, and the cards in view hold their place as a page lands. Day dividers are drawn only when the cards span more than one day, and every card ends with a Time row (`MMM D h:mm:ss A z`), in eight locales. The loading frame follows. **Status:** done (t001–t005, t008 and t009 shipped in `87b3ecc412`; t006 walked it on production pin `bcce2314e232` on 2026-12-25, t007 filed w8-routine/523, t010 closed it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The ledger records Render's order of the day: the list anchored at its end, the load near its top, the day dividers and which cards end with Time — **DONE** | 30m | — |
| [t002](done/t002.md) | The drawer draws the folded cards oldest first in a panel of their own, opened at its end, and a new event at the end stays in view — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Earlier events load when the list is scrolled within 20 px of its top, with no button, and the cards in view keep their place — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Day dividers only when the cards span more than one day, and the loading frame follows — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Every card ends with a Time row in Render's shape, in eight locales — **DONE** | 1h | t001 |
| [t006](done/t006.md) | Production walk: a disposable sandbox with more than one page of events reads oldest first and loads its first page on scroll — **DONE** | 45m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 6h45m**.

## Definition of done

1. On production, in `bex-canary` as the QA user, one disposable sandbox gets more than 50 events: a create, then more than 50 commands with `bex sandboxes exec`. Its drawer's Events tab opens scrolled to its end, with the newest command's card at the bottom and the Created card not loaded. Scrolling to the top shows "Loading earlier events", then the earlier cards above, with the Created card first and the cards in view not moved. No day divider is drawn while every card is from one day. An expanded card's last row is Time, in the reader's zone. No **Load earlier events** button is shown.
2. `sandbox-drawer.test.tsx` covers each part, and each test fails with its part reverted: the order oldest first, the panel opened at its end, a polled event at the end kept in view, the load within 20 px of the top and not further down, the cards in view kept where they were as a page lands, "Loading earlier events" and no line for a failed page, which the next scroll to the top reads again (Render's shows none, t001), no button, no divider for one day and one per day across days, and the Time row last on each card kind t001 names (a lifecycle card with Duration, Ran for or a failure row; a command; a snapshot).
3. The loading frame draws what the loaded tab draws for a fresh sandbox under the new rules (t004). Superseded 2026-12-25 by [w8-routine/515](../515.md): the frame is now Render's three skeleton rows (`qB`), as parity asks.
4. Every new string is in all eight locales of `dashboard/src/features/sandbox-group-pages/locales/`, and a string the change leaves unused (`sandboxGroupPages.loadEarlierEvents`) is gone from all eight.
5. `docs/render-artifacts/sandbox-groups.md` § Lifecycle events: the fold records Render's order, load, dividers and Time row from t001. Its "The order and the Time row" bullet under **What bex does** says bex draws them as Render does, or names each difference that is left with its item.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/511](../511.md) on 2026-12-25 by `/loopx w8-routine`. w8-routine/m994/t006 filed that note from Render's dashboard bundle `index-D8BgFBVb.js` (chunk `index-C1TLYQNg.js`, the events hook `Ape`, the divider rule `$B`, the time format `kV`), read 2026-12-25 by w8-routine/m994/t001.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for the sandbox drawer's Events tab ([sandbox-groups.md](../../../../docs/render-artifacts/sandbox-groups.md)), in every workspace.
- **Expected outcome:** a user moving between Render and bex reads a sandbox's timeline in the same direction: the create at the top, the newest event at the bottom where the panel opens, earlier events by scrolling up, and each card's exact time in its own row instead of only in a tooltip.
- **Why now:** w8-routine/m994 made the cards Render's folded cards, so their order, their paging and their last row are what is left between bex's Events tab and Render's. w8-routine/m994 built the fold oldest first (`oldestFirst`) and reverses it for today's newest-first list, so this milestone builds on that code as it is on `main`, before production carries it (w8-routine/m994 is parked until the pin carries `b10b3c353a`).
- **Render parity is included** because the change alters the dashboard's Events tab in every workspace. No REST, MCP or CLI surface answers lifecycle events, on Render or on bex (w8-routine/m992/t006), and `sandboxEvents` keeps its newest-first answer: the order is the drawer's.
- **Not in this milestone:** w8-routine/m994's own walk, parity check and closeout (w8-routine/m994/t005, w8-routine/m994/t006, w8-routine/m994/t009). A live update through a subscription (`sandboxEventsSubscription`), which bex does not answer: the drawer polls its newest page (`useSandboxEvents`), and t002 keeps that.

## Progress (2026-12-25)

- t001 to t005, t008 and t009 are done: the ledger re-read, the order and the panel's end, the load near the top, the dividers and the frame, the Time row in eight locales, `/simplify` and the tests with twenty mutation spot-checks. DoD 2 to 5 hold on `main`; DoD 2's "error line" reads as Render's panel has none (t001).
- Beyond the plan, as Render's panel does (t001): Return to Bottom away from the end, the reader's place kept across tabs, every card opening (a command with no full command on its summary), and the summary's tooltip as the log explorer's timestamp card with From previous. The earlier pages now stay under a newer event (`lib/event-pages.ts`), which the polled newest page used to drop.
- Drift filed: [w8-routine/514](../514.md) (Render's read-ahead and page sizes) and [w8-routine/515](../515.md) (Render's three-row loading state).

## Parked again (2026-12-25)

- **The pin carries the change, but production never rolled onto it.** The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `8bd4b04b0a`, pinning `e62bf451d981`, which carries `87b3ecc412`. Deploy run 51795136400 wrote that pin and then its `deploy` job failed, because Argo's `bex-platform-prod` sync, begun 08:45Z, is stuck on a tenant node that pulls no image ([w41/030](../../../w41/done/030.md)). Every deploy run since, to 51807182850 at 15:28Z, skipped its build and deploy jobs. So production still runs `46118435a76a`, as [w8-routine/m994](../m994/README.md) found on its walk the same day.
- **The served dashboard agrees.** At 15:29Z its English catalog (`resources-en-CPz-rzph.js`) still holds `sandboxGroupPages.loadEarlierEvents`, which `87b3ecc412` removed, and has no `sandboxGroupPages.eventTime`, which it added. No sandbox was created, since the walk could only see the drawer from before this milestone.
- **Gate.** ``pin must carry `8bd4b04b0a` ``, that is the next pin after the failed one, and its deploy run's `deploy` job must succeed, so that the served English catalog holds `sandboxGroupPages.eventTime`. The stuck sync is w41/030's, or needs the platform's owner to end it. [w8-routine/518](../518.md) makes `board` stop listing an item on a pin that never rolled.
- **Next, once it clears.** Check the deploy run and the served catalog before the walk. Then t006 walks DoD 1 as written on one disposable `1c-2g` sandbox, t007 compares its record with the ledger, and t010 closes the milestone.

## Unblocked (2026-12-25)

- **Affected:** w8-routine/m996/t006, w8-routine/m996/t007, w8-routine/m996/t010. **Source:** verified evidence, the gate's own checks.
- **The gate holds.** The newest pin commit on `origin/main`, `53562fa34a` (`chore(deploy): pin platform images to bcce2314e232`), carries `8bd4b04b0a`, and `bcce2314e232` carries `87b3ecc412` (`git merge-base --is-ancestor`). Deploy run 51842543815 rolled it: its `deploy` job succeeded. The served English catalog `resources-en-CQMYyTcN.js`, fetched at 21:40Z, holds `sandboxGroupPages.eventTime` ("Time") and `sandboxGroupPages.loadingEarlierEvents`, and no `sandboxGroupPages.loadEarlierEvents`.
- **Since this milestone shipped,** w8-routine/514 (the read-ahead and 50, 100 or 150-event pages, `4a1d5f23bd`) and w8-routine/515 (Render's three skeleton rows, `a36eff212f`) changed the same panel, and production carries both. w8-routine/519's list cap (`f2a783c6af`) is not in `bcce2314e232`.
- **Next.** t006 walks DoD 1 on one disposable `1c-2g` sandbox, with the panel as it is today: the read-ahead may ask for the earlier page before the reader reaches the top. t007 compares the record with the ledger and Render's bundle of the day, and t010 closes the milestone.

## Closed (2026-12-25)

- **DoD 1** holds on production (t006): a disposable `1c-2g` sandbox with 58 events opened its Events tab at its end on the newest command, with the Created card not loaded. A scroll to the top showed "Loading earlier events" and landed the earlier cards above, Created first, without moving the cards in view. There was no divider and no button, and Time ended each expanded card in the reader's zone, at 1440 px and 390 px. The walk also saw w8-routine/514's read-ahead ask on the way up and w8-routine/515's three skeleton rows.
- **DoD 2 to 5** held on `main` before the walk (Progress) and still do: `sandbox-drawer.test.tsx` and the locales are as t009 and t005 left them, and DoD 3 is superseded by w8-routine/515. The ledger's "The order and the Time row" bullet now records the walk and the one drift it found.
- **Render parity** (t007): Render's bundle has not moved since t001, and the one drift is filed as [w8-routine/523](../../523.md), the row layout of a lifecycle or snapshot card.
