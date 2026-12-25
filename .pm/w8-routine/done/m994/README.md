# w8-routine · m994 — The sandbox drawer's Events tab folds a transition's start and end into one card, as Render's does, and a terminated card reads "Ran for"

**Worker:** worker8 **Goal:** the drawer's Events tab draws a sandbox's lifecycle as Render's `wpe` folds it. A create and its Ready read as one Created card, with the create's Duration before its Source. A suspend that ended reads as one Suspended card with its Duration, and a resume that ended as one Resumed card with its Duration. A failed suspend run, a failed resume, an errored create and an errored-then-terminated sandbox read as Render's single failure cards, and a Terminated card has Render's "Ran for" row. All of it is in eight locales, computed from the events `sandboxEvents` already answers. **Status:** done

## Tasks (in order)

| id                | title                                                                                                                                                                                                     | est   | depends_on |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ---------- |
| [t001](done/t001.md)   | The ledger records Render's fold of the day: which events fold, each folded and failure card's title and rows, and how a fold meets a page boundary, a live update and a command between start and end — **DONE** | 45m   | —          |
| [t002](done/t002.md)   | The drawer folds Created with Ready, Suspending with Suspended and Resuming with Ready into one card with Render's Duration, and the loading frame draws the folded first page — **DONE** | 1h30m | t001       |
| [t003](done/t003.md)   | The failure cards and "Ran for", in eight locales — **DONE** | 1h    | t002       |
| [t004](done/t004.md)   | bex-api's `durationSeconds`: the drawer stops reading it, and the schema keeps or drops it on the evidence — **DONE** | 30m   | t002       |
| [t005](done/t005.md)   | Production walk: a disposable sandbox's create, suspend, resume and terminate read as Render's folded cards — **DONE** | 45m   | t003, t004 |
| [t006](done/t006.md)   | Render parity — **DONE** | 20m   | t005       |
| [t007](done/t007.md)   | Simplify — **DONE** | 15m   | t006       |
| [t008](done/t008.md)   | Test coverage — **DONE** | 30m   | t006       |
| [t009](done/t009.md)   | Closeout — **DONE** | 10m   | t007, t008 |

Total: **9 tasks, about 5h45m**.

## Definition of done

1. On production, in `bex-canary` as the QA user, one disposable sandbox is created with `bex sandboxes create`, suspended with `bex sandboxes suspend --wait`, woken with `bex sandboxes exec`, and terminated. Its drawer's Events tab then shows one Created card (Duration, then Source), one Suspended card with Duration, one Resumed card with Duration, the command's card, and a Terminated card with "Ran for". No Ready, Suspending or Resuming card is shown for a transition that ended, and each card's Trigger, By and API key rows read as w8-routine/m992 left them.
2. `sandbox-drawer.test.tsx` covers each fold and each failure form in t001's table: a lone Suspending, a failed suspend run with "Failed attempts" when there is more than one, a failed resume ("Resume failed"), an errored create ("Failed to start"), an errored-then-terminated sandbox ("<label> · terminated"), and a fold whose start arrives on an earlier page through **Load earlier events**. Each test fails with its fold reverted.
3. The loading frame draws the folded first page, so a fresh sandbox's frame shows one Created card instead of Created and Ready. Superseded 2026-12-25 by [w8-routine/515](../515.md): the frame is now Render's three skeleton rows (`qB`), which draw no card, as parity asks.
4. Every new string is in all eight locales of `dashboard/src/features/sandbox-group-pages/locales/`.
5. `docs/render-artifacts/sandbox-groups.md` records Render's fold in § Lifecycle events, and its Events row in § What bex can report says that bex folds as Render does. `durationSeconds` is either gone from the schema with its tests, or kept with the reason recorded in the ledger (t004).

## Source + Goal linkage

- **Source:** promoted from [w8-routine/506](../506.md) on 2026-12-25 by `/loopx w8-routine`. w8-routine/m992/t006 filed that note from Render's dashboard bundle `index-D8BgFBVb.js` (chunk `index-C1TLYQNg.js`, function `wpe`) and from w8-routine/m992/t005's production walk, where the drawer showed 17 cards for 15 lifecycle events and 2 commands.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for the sandbox drawer's Events tab ([sandbox-groups.md](../../../../docs/render-artifacts/sandbox-groups.md)), in every workspace.
- **Expected outcome:** a sandbox's timeline on bex is as long as on Render. A create reads as one Created card and a suspend or resume as one card with its duration, instead of a start card and an end card. A settled create's `SYSTEM` Ready, which the drawer would show with Trigger "bex", is folded away as Render's fold hides it.
- **Why now:** w8-routine/m992 just made each card's rows match Render's, so the fold is what is left between bex's Events tab and Render's. Every new kind of transition, such as w8-routine/505's SSH resume, adds another pair of cards until the fold lands.
- **Render parity is included** because the change alters the dashboard's Events tab in every workspace. No REST, MCP or CLI surface answers lifecycle events, on Render or on bex (w8-routine/m992/t006).
- **Known limit:** bex records no failed lifecycle event today. Every lifecycle event answers `outcome: SUCCESS` (`lego/backend/internal/sandbox/events.go:528`), and the ledger's Events row says Errored is not reported. So the failure cards are reached only by tests until bex records failures. Recording failed transitions is not part of this milestone: t006 files it as its own item if Render's live data shows them. **Narrowed 2026-12-25 (t001):** Render's ERRORED folds take any outcome, and bex records an errored create's ERRORED (`failCreate`). So "Failed to start" and "Errored · terminated" can show on production. Only "Failed attempts" and "Resume failed" are reached by tests alone (t006 decided against a note).

## Unblocked (2026-12-25)

- **Affected:** w8-routine/m994/t005, w8-routine/m994/t006 and w8-routine/m994/t009.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `8bd4b04b0a`, pinning `e62bf451d981`, and `git merge-base --is-ancestor b10b3c353a e62bf451d981` holds, so production's dashboard draws the fold, the failure cards and "Ran for". The same pin carries w8-routine/m996's `87b3ecc412`, so the walk's drawer also lists the cards oldest first with a Time row.
- **Next:** t005 walks DoD 1 as written on one disposable `1c-2g` sandbox (sandboxes have no free plan), t006 compares its cards with t001's fold table, and t009 closes the milestone. No gate is left.

## Parked again (2026-12-25)

- **The pin is not what production runs.** `deploy.yml` writes the pin (`8bd4b04b0a`, step "pin image digests in GitOps") before it rolls. Deploy run 51795136400, which wrote it, then failed at "roll bex onto the freshly-pushed image": `bex-controller-manager` was still on its old digest, and Argo's `bex-operator` and `bex-platform-prod` read OutOfSync and Progressing. That `bex-platform-prod` sync began at 08:45Z and waits on a tenant node that pulls no image ([w41/030](../../../w41/done/030.md), as [w2/137](../../../w2/blocked/137.md) records). The dashboard roll never ran, and every deploy run since skipped its build and deploy jobs. So production still runs pin `46118435a76a` (run 51746400841, the last roll that landed), which lacks `b10b3c353a`. The "Unblocked" record above read the pin alone.
- **The walk showed it.** t005's first walk (15:19–15:21 UTC, its file has the cards) found the drawer from before this milestone: eight cards for seven lifecycle events and one command, newest first, with no fold, no Ran for and no Time row. The served dashboard holds none of "Ran for", "Failed to start" or "Resume failed" in its 46 loaded chunks, and its entry chunk was built at 07:31 UTC. The walk's events are the ones t001's table folds into five cards, so nothing points at the fold itself.
- **Gate.** ``pin must carry `8bd4b04b0a` ``, that is the next pin after the failed one, and its deploy run's `deploy` job must succeed, so that the served dashboard holds "Ran for". The stuck sync is w41/030's, or needs the platform's owner to end it. This worker has no cluster access (`fetch-app-kubeconfig.sh` finds no `HCLOUD_TOKEN`).
- **Next, once it clears.** Check the deploy run and the served bundle before the walk. Then t005 walks DoD 1 again as written, t006 compares the cards with t001's table, and t009 closes the milestone.

## Unblocked again (2026-12-25)

- **Affected:** w8-routine/m994/t005, w8-routine/m994/t006 and w8-routine/m994/t009.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `53562fa34a`, pinning `bcce2314e232`. That pin carries `b10b3c353a` and the gate's `8bd4b04b0a` (`git merge-base --is-ancestor`). Its deploy run 51842543815 rolled it this time: the `deploy` job succeeded at 20:44:23Z, and `scripts/loopx-guard.py` now counts a pin only once its deploy job rolled it (w8-routine/518). The served dashboard holds the change: its entry chunk `index-CJCK7XxT.js` was built at 20:28:53Z, and its English catalog `resources-en-CQMYyTcN.js` holds `sandboxGroupPages.eventRanFor` ("Ran for"), "Failed to start" and "Resume failed" (509 chunks crawled from the entry, 21:21–21:27Z).
- **Next:** t005 walks DoD 1 again as written on one disposable `1c-2g` sandbox in `bex-canary` (sandboxes have no free plan), t006 compares its cards with t001's fold table, and t009 closes the milestone. No gate is left. w8-routine/519's `f2a783c6af` (the Events panel's kept count and scroll anchor) is not in this pin, and the walk does not depend on it.

## Closed (2026-12-25)

- **DoD 1:** t005's second walk on production pin `bcce2314e232`: `sbx-dcne00p1u5qs73bkf6d0` (disposable, `1c-2g`, 28 s, under $0.01) drew Created (Duration, then Source), Suspended, Resumed, the command and Terminated with Ran for, and no Ready, Suspending or Resuming card.
- **DoD 2:** `sandbox-drawer.test.tsx`, `sandbox-timeline.test.ts` and `event-pages.test.ts` pass on `origin/main` after w8-routine/519 (92 tests, from a scratch install). w8-routine/519 changed what the fold-on-an-earlier-page test expects of the scroll position, not the fold; t008 proved each fold test fails with its fold reverted.
- **DoD 3:** superseded by w8-routine/515 (above).
- **DoD 4 and 5:** "Ran for", "Failed attempts", "Resume failed", "Failed to start" and "<label> · terminated" are in all eight locales; the ledger's § Lifecycle events records the fold and its Events row says bex folds as Render does; `SandboxLifecycleEvent` has no `durationSeconds` in the schema.
- **Render parity (t006):** Render's bundle has not moved since t001, every card matches t001's table, and no drift is left beyond [w8-routine/511](../511.md), which shipped.
