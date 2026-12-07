# w1 · m763 — The Shell's terminal fills the window, and Maximize fills all of it, as Render's do

**Worker:** worker1 **Goal:** a paid service's Shell sizes its terminal as Render's does: from the box's top to the window's bottom, never shorter than 300 px, recomputed and refit when the window or the page above it changes. A Maximize button puts the terminal over the whole window, kept in `?mode=maximize`. Escape outside the terminal brings it back, and every toggle refits and focuses the terminal. The Shell's loading frames preview the computed box. **Status:** done (t001–t009 done; the code shipped in `9a5c2d3620` and `50e99a1637`, and production's pin `34931b9411e2` passed t005's re-walk of the toggle on 2026-12-05)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's size rule, Maximize and their loading frame in `docs/render-artifacts/shell-page.md` — **DONE** | 20m | — |
| [t002](done/t002.md) | The Shell's box takes Render's height, measured, and the Free sample Render's 300 px — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Maximize and Minimize: one shared button, `?mode=maximize`, Escape outside the terminal, refit and focus — **DONE** | 2h | t002 |
| [t004](done/t004.md) | The Shell's loading frames preview the computed box, the disabled Maximize and the maximized overlay — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Verify in a real browser: locally, then on production in `bex-canary` — **DONE** | 1h30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h20m**.

## Definition of done

1. **Height.** On a paid service's Shell, the terminal's box is no longer a fixed 430 px. The box is w1/m692's `ShellFrame`: the terminal over its status bar. It runs from its top to the window's bottom less what sits under it, by the rule in § The height in bex. It is never shorter than 300 px. The terminal's waits and the refusal in its place draw the same box, so a state that comes or goes still moves nothing (w1/m692). The status bar and everything else w1/m692 shipped are unchanged.
2. **Recomputed.** The height is recomputed on a window resize, debounced 100 ms. It is also recomputed when what sits above the box changes height, such as a description wrapping after a language change or w1/198's header. Each new height refits the terminal and sends its size to the gateway.
3. **Maximize.** A "Maximize" button with Render's icon sits at the right end of the instance picker's row. Its users:
   - It is the deploy log's `MaximizeButton` (w9/003), made to serve both. There is no second button.
   - It is not drawn where no terminal can open: the refusal in the terminal's place (w4/726), and a ticket mint that was refused (Render hides it when `startShell` fails).
   - Pressed, the box and a "Minimize" button go over the whole window, 16 px in from each edge. The box reaches the window's bottom less 16 px, and is never shorter than 300 px.
   - The terminal keeps its session and scrollback across a toggle: no remount and no new ticket. After each toggle it refits, and the terminal has focus.
4. **The URL.** Maximizing writes `?mode=maximize` with a replace, so no history entry is added. Minimizing removes it. Other search params and the hash are kept. A direct load or a navigation with it opens maximized. The picker's URL changes (w1/m691) and the `?instance=` redirect keep it.
5. **Escape.** While maximized, an Escape that reaches the document minimizes. This covers focus on the Minimize button, on the page, or nowhere. An Escape typed into the focused terminal goes to the shell, and the Shell stays maximized: xterm.js 5.5 stops the keys it handles, as Render relies on, so `vim`'s Escape still works.
6. **The Free plan.** The sample terminal under w1/m693's upgrade dialog is Render's 300 px (`min-h-[300px]`), not the 430 px box. So is the refusal a refused caller reads in its place, so the two still match. The Free frame previews 300 px.
7. **Loading frames.** Two frames draw the picker's row with a disabled Maximize and the box at the height the page will compute: the route's pending component, and the service layout's frame for the Shell tab. On `?mode=maximize` they draw the maximized overlay.
   - The frame and the ready page match to 0 px in en, de, es, ja, ko, pt, ru and zh. This holds at 1440 and 390 px, and at 1440×700, where the 300 px minimum applies. It holds after a real hover, with the service's read held, and on a direct load, maximized and not.
   - Movement after mounting is reported separately, including a direct load's hydration from the server's height.
   - The window never scrolls sideways.
8. **The phone.** At 390 px the picker's row keeps "Instance", the picker and the button on one line. Below 640 px the button shows only its icon, with its label as its accessible name and tooltip, as w1/m692's "Start a new shell" does.
9. **The agent session's Terminal sheet** (`ShellTerminal fill`, `session-terminal-sheet.tsx:189`) still fills its sheet, with a test.
10. **Tests.** Component tests cover:
    - the height rule (minimum, gap, maximized);
    - the button toggling `?mode=maximize`;
    - a load with it set;
    - Escape outside the terminal minimizing, and Escape inside it reaching the shell;
    - the button hidden on a refusal and a refused mint;
    - the frames' height.

    The tests that pin `h-[430px]` are rewritten for the new rule, not deleted. `dashboard/yarn lint` and `yarn test` pass.

11. **Production.** It serves the commits, and the QA user in `bex-canary` sees the sized terminal and Maximize on a disposable paid service: the reload stays maximized, and Escape minimizes. Production needs a paid service. If `bex-canary`'s billing is not `excluded`, this item is parked with the user's A/B, its cost stated, as w1/m692's is.

## What Render does

Read 2026-12-04 from Render's public dashboard bundle, without signing in. The chunks are the entry `index-BKQZv9BH.js`, `ServiceShellStarter-Co7beW02.js`, `useSSHAddress-aR7vpZir.js` and `utils-BUZs2TEw.js`. The copy is untrusted; it was grepped, never executed. Chunk hashes change with every deploy, so find the code by the strings below. No flag gates any of it: `ServiceShellStarter`'s only flag is still `shell_local_echo`.

- **The rule** (`useSSHAddress`, its export `c`): `({top, windowHeight, isFullscreen}) => Math.min(Math.max(avail, 300), max)`.
  - **In the page:** `avail = windowHeight − top − 48 − 48` and `max = windowHeight − 96`.
  - **Maximized:** `avail = windowHeight − top` and `max = windowHeight`.
  - `top` is the terminal container's `getBoundingClientRect().top`.
- **When** (`ServiceShellStarter`):
  - The height starts at 300, and a layout effect sets it on mount.
  - The window's `resize` and a `ResizeObserver` on the terminal's container call it through lodash's `debounce` at 100 ms.
  - Each new height refits the terminal (`fit`), which sends its size.
  - On a toggle, the pending call is cancelled. On the next animation frame the rule runs again, the terminal refits, and the terminal is focused.
- **The button:**
  - It reads "Maximize" with a Maximize icon (kind `secondary`), or "Minimize" with a Minimize icon (kind `ghost`), size `medium`.
  - It is not drawn when `startShell` failed. The terminal is hidden then too, and the error shows in its place.
  - In the page it sits at the right end of the instance picker's row (`row-start-1`, `[grid-column:-3/-2]`, `justify-self-end`), over a divider (`border-t`, `mt-3`) above the terminal.
  - Maximized, the button and the terminal move into `fixed z-above-all top-0 left-0 w-full h-screen page-primary p-4`. The button is in a right-aligned row with `mb-3` above the terminal. The picker and the page's header stay behind.
- **The URL:** on mount it reads `?mode=maximize`. On each change it sets or deletes `mode`, keeps the other params, and calls `history.replaceState` only when the state changed.
- **Escape:** while maximized, a `document` `keydown` listener (utils' shared one) minimizes on `Escape`, with no other check. xterm.js cancels the keys it handles (`preventDefault` and `stopPropagation`), so an Escape typed into the focused terminal never reaches it and goes to the program.
- **The loading frame** (`useSSHAddress`) draws:
  - a placeholder for the picker (`h-10 w-44`) when the service can have instances;
  - a disabled secondary "Maximize" with its icon;
  - the divider;
  - a box measured by the same rule, not maximized, starting at 300, on `resize` without the debounce.

  It does not read `?mode=maximize`, so a maximized load draws the frame in the page and jumps when the page lands.

- **The Free plan's sample terminal** (`index`, the block with `min-h-[300px] page-primary p-4`) is 300 px. Its lines are absolutely placed, and the upgrade dialog floats over it. It does not use the rule.

## bex today

Verified 2026-12-04 on main `9a7a083a5c`.

- **The box.** `ShellFrame` (`dashboard/src/common/components/shell-frame.tsx:26`) is `h-[430px]`: the terminal over w1/m692's status bar. Every state draws it:
  - the live terminal (`ReconnectingShellTerminal`, `dashboard/src/common/components/shell-terminal.tsx`);
  - the panel's waits for the decision and the instance list (`dashboard/src/features/services/components/web-shell-panel.tsx:67`);
  - the refusal (`ShellRefusal`, `web-shell-panel.tsx:91`);
  - the Free sample (`dashboard/src/features/services/components/shell-sample-terminal.tsx`);
  - the frames (`dashboard/src/common/components/route-skeletons.tsx:4080` for Free and `:4141` for the Web Shell, in `ServiceShellCardsSkeleton`, which `ServiceShellSkeleton` and the service layout's frame (`case "shell"`, `:4986`) draw).
- **The refit.** The terminal already refits when its container resizes: `ResizeObserver(resize)` at `shell-terminal.tsx:661` calls `fit.fit()` and sends a `resize` frame. A new box height refits it. Focusing it from outside needs a way in, since `term` lives in the effect.
- **The picker's row.** `web-shell-panel.tsx:57` is `flex h-8 items-center gap-2` at the touch height, with "Instance" and the 220 px picker. Below that row the Web Shell card has the box, then the SSH fallback line (absent when SSH is refused), and the card's padding. The SSH card follows (`service-shell-page.tsx`).
- **The page's padding.** The tab's column sits in `p-4 sm:p-6` inside `[data-page-scroll]` (`dashboard/src/features/services/components/service-detail-layout.tsx`). The service header is hidden on the Shell tab (w3-routine/106).
- **The measuring precedent.** `useLogPanelHeight` (`dashboard/src/features/logs/hooks/use-log-panel-height.ts`) handles the page-padding gap. It:
  - measures the unscrolled top inside `[data-page-scroll]`;
  - listens to the window's `resize`;
  - watches the page's content with a `ResizeObserver`;
  - keeps a fixed height in the server render.
- **The button.** `MaximizeButton` (`dashboard/src/features/logs/components/log-explorer.tsx:99`) takes a whole `LogExplorer`.
  - It is icon-only (`size="icon-sm"`), with `aria-keyshortcuts="M"` and the hints "Maximize (M)" / "Exit full screen (M or Esc)".
  - Its users are `log-explorer.tsx:59`, `deploy-log-panel.tsx:337` and `build-log-panel.tsx:182`.
  - The logs' overlay is `LOG_MAXIMIZED_CLASS` (`log-toolbar-layout.ts:48`): `fixed inset-0 z-50 … p-4 sm:p-6`.
  - The copy `logs.maximize` "Maximize" is in all eight locales. No key says "Minimize": the logs' `logs.minimize` says "Exit full screen".
- **The route.** `dashboard/src/routes/services.$serviceId.shell.tsx:24` validates only `instance`. The picker's navigations keep the search (`search: true`), and the `?instance=` redirect passes the rest along. So `mode` needs adding to `validateSearch`, or those navigations drop it.
- **Tests that pin 430 px:**
  - `web-shell-panel.test.tsx:264` and `:434`;
  - `web-shell-terminal.test.tsx:183`;
  - `route-skeletons.test.tsx:1213` and `:1301`.
- **xterm.js** is 5.5.0. Its `cancel(e, force)` calls `preventDefault` and `stopPropagation`, and `_keyDown` forces it for the keys it handles, Escape included.

## The height in bex

Render's terminal is the last thing on its page, and it ends 96 px above the window's bottom. bex's terminal sits in the Web Shell card, with the SSH fallback line and the card's padding under it, and the SSH card after that. The parity-sufficient reading:

- **In the page:** the box grows until the Web Shell card's bottom edge sits at the window's bottom less the page's bottom padding (16 px below 640 px, 24 px from 640). The card is not sliced at the fold, and the SSH card starts below it, as the deploy log's flush panel leaves what follows at the fold.
  - So the gap under the box is the card's tail plus that padding. Measure the card's tail: an attribute on the card, read with `closest`. A fixed number would break when the fallback line wraps (one to three lines across eight languages at 390 px).
  - The box is never shorter than 300 px.
  - Measure the unscrolled top, as `useLogPanelHeight` does, so a scrolled page computes the same.
  - On a Free page the box is the 300 px sample (DoD 6), with no rule.
- **Maximized:** the box reaches the window's bottom less the overlay's 16 px padding (Render's `p-4`), at least 300 px.
- **Server render:** the server cannot measure. Server-render a CSS estimate close to the computed height, such as `max(300px, calc(100svh - <the top at this breakpoint>))`, so a direct load hydrates with little or no movement. Report what moves.

## Decisions the next worker makes and reports

Each is the Render-consistent choice unless bex's layout has no Render counterpart. List each in the result's `decisions:`.

- The gap above (the Web Shell card's bottom at the window's bottom less the page's padding), where Render subtracts a fixed 96 px from a page with nothing under the terminal.
- The Free sample at Render's 300 px, down from w1/m693's 430 px box. The refusal on a Free page shrinks with it.
- "Minimize" as Render's word, under a new key in eight locales. The logs keep "Exit full screen".
- Below 640 px the Shell's button shows only its icon (DoD 8). Render shows its label at every width.
- The frames draw the maximized overlay on `?mode=maximize`, where Render's frame draws the page and jumps.

## Source + Goal linkage

- **Source:** promoted from [w1/175](../../done/175.md) (`/pm-brainstorm one aspect of render parity to w1` item 5, filed 2026-11-26) by `/loopx w1` on 2026-12-04. Render's code was re-read on 2026-12-04 for this milestone. The note was filed before w1/m692 put the Shell in the fixed 430 px box with the status bar ([w1/m692](../../blocked/m692/README.md), parked on the user's keep-or-match choice in [w1/203](../203.md)), before w1/174's failure sentences, and before w3-routine/124 reworked the Shell's frame ([w3-routine/124](../../../w3-routine/done/124.md)). This milestone builds on all three and changes only the box's height.
- **Goal linkage:** Render parity first ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)): the Shell's page in [shell-page.md](../../../../docs/render-artifacts/shell-page.md), whose § Instances lists the terminal's size and Maximize as filed and not matched.
- **Expected outcome:** on a tall screen the Shell shows as much output as the window holds. Maximize gives it the whole window, and a reload keeps it there. The page never moves when it lands, at any width or language.
- **Why now:** w1/m692 and w1/174 have settled what sits inside the box, so the box's size is the remaining layout difference. [w1/198](../198.md), the header above the terminal, is measured by the same rule whenever it lands, so neither waits on the other.
- **Render parity task:** included. The change touches the dashboard's Shell page. REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`, the gateway and MCP are unchanged, and t006 confirms it.

## Unblock (2026-12-04, pin `ff009a4e12d5`)

- **Affected:** w1/m763 t005 (the production walk) and t009.
- **Source:** verified evidence for the pin.
  - **The pin carries the change.** Production's newest pin, `chore(deploy): pin platform images to ff009a4e12d5` (`4278f65466`, 2026-12-04 21:54:39Z), carries `9a5c2d3620` (`git merge-base --is-ancestor 9a5c2d3620 ff009a4e12d5` exits 0); the previous pin, `3c628aa47aea`, does not.
  - **Its `deploy.yml` run (47428430591) deployed it.** The `build` job ran 21:27:52–21:45:30Z and the `deploy` job 21:53:16–22:01:03Z, both successful. The eight `deploy.yml` runs since, up to `17669ff20c`, skipped their `build` and `deploy` jobs; the one in flight at 22:43Z is for `e9f9c5a1fa`, a board-only commit.
  - **Production serves this pin's dashboard.** At 22:44:03Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:e4b14cd9…`, its 582 script and style files read from its amd64 layer), as were the Shell route's chunk `services._serviceId.shell-CDSs17a2.js`, which reads `?mode=maximize`, and `service-detail-layout-CfB6NbDf.js`. The served `index-afR0mT-f.js` carries the new `services.shellMinimize` "Minimize".
- **Next:** t005's production walk as the QA user in `bex-canary`: re-check its billing is `excluded`, create a disposable Starter web service from a public image (not built from a build source, w1/215), and at 1440 and 390 px see the sized box, Maximize, a reload staying maximized, Escape on the page minimizing and Escape inside `vi` reaching the shell; watch a direct load in Korean and Chinese at 390 px, where the server's estimate was 24 and 64 px short locally; delete the service by its recorded id after a name and workspace check and confirm it is gone, log out (401). Then t009 if the definition of done holds.
- **Outcome (2026-12-04):** t005's production walk ([t005 § Production walk](done/t005.md#production-walk-2026-12-04-pin-ff009a4e12d5)) held at 1440 and 390 px: the sized box, Maximize over the window less 16 px with `?mode=maximize` and no history entry, the reload staying maximized, Escape on the page and on Minimize minimizing, Escape inside `vi` reaching it with the Shell still maximized, one ticket across the toggles, and direct loads in eight languages matching the server's frame except Korean and Chinese at 390 px, which grow 24 and 64 px as found locally. But the first toggle after a load, or after a minute's idle, moved the box 250 to 640 ms after the click, once the root's session read answered, where Render's moves at once ([t005 § The defect](done/t005.md#the-defect-the-first-toggle-after-a-load-or-after-a-minutes-idle-waited-for-a-session-read)). The route now reads `mode` from the router's location, so the box moves on the click. The fixture was deleted by id and the session logged out (401).

**Next** (once production runs `50e99a1637`): t005's re-walk of the toggle as the QA user in `bex-canary` on a disposable Starter web service from a public image: at 1440 and 390 px, the first Maximize after a load, and a Maximize and an Escape after more than a minute's idle, move the box on the click or the key; the reload stays maximized and Escape inside `vi` reaches the shell; delete the fixture by id and log out (401). Then t009.

## Unblock (2026-12-05, pin `34931b9411e2`)

- **Affected:** w1/m763 t005 (the toggle's re-walk on production) and t009.
- **Source:** verified evidence for the pin.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to 34931b9411e2` (`d5946b6034`, 2026-12-05 04:22:31Z), carries `50e99a1637` (`git merge-base --is-ancestor 50e99a1637 34931b9411e2` exits 0); the previous pin, `ff009a4e12d5`, does not.
  - **Its `deploy.yml` run (47475877868) deployed it.** The `build` job ran 03:58:15–04:21:09Z and the `deploy` job 04:21:16–04:28:52Z, both successful. The three `deploy.yml` runs since, up to `1fb320af5e`, skipped their `build` and `deploy` jobs.
  - **Production serves this pin's dashboard.** At 04:37:45Z the live sign-in page's 11 script and style files, the Shell route's chunk `services._serviceId.shell-ag2IZ5Zh.js` and `service-detail-layout-Ce8Gwjay.js` were byte for byte those of the pinned image (`bex-dashboard@sha256:fb25de85…`, its amd64 app layer).
- **Next:** t005's re-walk of the toggle as the QA user in `bex-canary`, then t009.
- **Outcome (2026-12-05):** the re-walk ([t005 § Production re-walk](done/t005.md#production-re-walk-2026-12-05-pin-34931b9411e2)) held at 1440 and 390 px. The first Maximize after a load, and a Maximize and an Escape after 62 s idle, moved the box 12 to 30 ms after the click or the key, in the same animation frame as the URL, while the session read each sent answered 209 to 599 ms after it; on pin `ff009a4e12d5` the box had waited for that read. The reload stayed maximized, and Escape inside `vi` reached it with the Shell still maximized. The fixture was deleted by id (404 after) and the session logged out (401). The milestone closed with t009.
