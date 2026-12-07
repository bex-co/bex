# w1 · m683 — An environment's settings are Render's page at `/project/<id>/environment/<envId>/settings`, opened from the section's ••• menu

**Worker:** worker1 **Goal:** each environment has Render's settings page and ••• menu, and bex's settings dialog is retired. **Status:** blocked (your decision: how the plan gates are checked on production, t008 § Next, after the user's decision; then t012. t001–t007 and t009–t011 done; everything else in DoD 1–5 held on pin `2b53f15d5bfa`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The route `/project/<id>/environment/<envId>/settings`, with Render's title and breadcrumbs — **DONE** | 1h | — |
| [t002](done/t002.md) | The Name card — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The Permissions card: Default or Protected — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The Connections card, its confirm modal and toast — **DONE** | 1h | t001 |
| [t005](done/t005.md) | The Environment Groups card and the Networking card — **DONE** | 1h | t001 |
| [t006](done/t006.md) | The Delete Environment card, with the last-environment refusal — **DONE** | 1h | t001 |
| [t007](done/t007.md) | The section's ••• menu: Block cross-environment connections and All settings; retire the settings dialog — **DONE** | 45m | t004, w1/m682 t005 |
| [t008](t008.md) | The settings page's pending frame, and a walk on dev-1 and production | 45m | t002, t003, t005, t006, t007 |
| [t009](done/t009.md) | Render parity — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Simplify — **DONE** | 15m | t009 |
| [t011](done/t011.md) | Test coverage — **DONE** | 45m | t009 |
| [t012](t012.md) | Closeout | 10m | t010, t011 |

Total: **12 tasks, about 8h45m**.

## Definition of done

1. Each environment section's ••• menu offers Block cross-environment connections (confirm modal, Render's toast, plan gate) and All settings, which opens `/project/<id>/environment/<envId>/settings`.
2. The settings page has Name, Permissions, Connections, Environment Groups, Networking and Delete Environment with Render's words, validation and gates; other `…/environment/<envId>/<page>` URLs land on the project.
3. Deleting needs `sudo delete environment <name>`; a project's only environment shows Render's refusal; the REST/GraphQL/MCP outcome of the last-environment probe is recorded.
4. `environment-settings-dialog.tsx` and the card's Rename / Settings / Delete are gone.
5. The pending frame matches the ready page at 1440 and 390 px; walked on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): `index` holds the settings page's cards ("Environment name is required", "Name is already used by another environment in this project", "For staging and development", "Best for production", "Restrict connections", "Yes, remove restrictions", `sudo delete environment`, "projects require at least one environment"); the `Project` chunk holds the ••• menu ("Block cross-environment connections", "All settings"). render.com/docs/projects documents "••• → All settings".
- **bex today (checked 2026-11-26):** settings are a dialog (`environment-settings-dialog.tsx`); `/project/<id>/environment/<envId>/settings` answers NotFound; nothing refuses deleting the last environment.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the path Render's docs describe works on bex, and a Render URL to an environment's settings opens the same page.
- **Why now:** w1/m682 adds the section this menu sits on; the dialog's controls (protection, isolation, IP rules) already exist and only change place and words, so the gap is the page and the menu.
- **Render parity task:** included (t009): dashboard UI, and possibly a coded last-environment refusal on REST/GraphQL/MCP.

## Walks (t008)

- **Local, 2026-11-27** — `yarn local-bex` (its seeded `storefront` project: a protected, isolated Production holding one env group, and Staging; the stub now seeds every environment with the allow-all pair, as the real store does, and `LOCAL_BEX_PLAN` sets its workspace's plan) with the dashboard's dev server, in Chromium, instead of `dev-1` (a dashboard-only change):
  - DoD 1: Staging's ••• menu on Hobby showed `Block cross-environment connections` disabled with its Pro badge and `Upgrade to unlock this feature`, then `All settings`, which opened `/project/prj-local0001/environment/env-localstaging/settings` titled `storefront / Staging / Settings`, with the trail storefront › Staging and the sidebar's back link `Environment`. Production's toggle (isolated, Hobby) asked `Remove restrictions`, and `Yes, remove restrictions` toasted `Cross-environment connections allowed for Production.`
  - DoD 2: the Name card refused an empty name (`Environment name is required`) and `Production` (`Name is already used by another environment in this project`), and renamed Staging to `QA` (trail and title followed). Permissions saved Protected without asking and asked Render's `Remove restrictions` before Default. Connections showed Render's Pro gate on Hobby; Environment Groups listed Production's `production-shared` and Staging's `No environment groups found`; Networking showed the Scale gate's reset on Hobby and the editor on Scale. `…/environment/env-localproduction/anything` and `…/environment/evm-nope/settings` landed on the project; `…/environment/env-localproduction` stayed the project page.
  - DoD 3: deleting QA needed `sudo delete environment QA`, toasted `Deleted environment QA successfully.` and landed on Project Settings; Production, then the only environment, showed Render's refusal with its button disabled. The API outcome: Render's API was not probed (no Render API key in the run), so the API is unchanged and the probe is w1/181.
  - DoD 4: `environment-settings-dialog.tsx` and the section's Rename / Settings / Delete are gone; `rg EnvironmentSettingsDialog dashboard/src` finds nothing.
  - DoD 5: with the Environments read held 5 s (`LOCAL_BEX_HOLD_OPS=Environments`), the pending frame against the ready page, navigating straight and after a preload: the heading, the section navigation and every card's height and inner rows matched in all eight languages at 1440 and 390 px, on Hobby (the Connections gate and the Networking reset) and on Scale (the editor), 64 comparisons; the window itself never scrolled. The Environment Groups table previews one row, so an environment with none (`No environment groups found`) moves the cards under it by 21 px.
  - The Permissions, Connections and Networking cards and the menu's toggle by component tests for a non-Admin (Render shows them only to a member who may change them).
- **Production, 2026-11-29** ([t008](t008.md#production-walk-2026-11-29)): DoD 1 and 2 held on pin `a55c5c8850e2` at 1440 and 390 px (the Hobby plan gate was simulated in the browser). DoD 3 was seen while the pin was moving to `9444905dee6d`, so it is not tied to either one. DoD 5 did not hold: the frame did not draw the environment its project's page had already read.
- **Production, 2026-11-29, pin `2b53f15d5bfa`** ([t008](t008.md#second-production-walk-2026-11-29-pin-2b53f15d5bfa)): everything `bex-canary` can show held at 1440 and 390 px, on this one pin. All 108 loading frames matched the page to 0 px, and nothing moved after the page mounted in any of 216 runs. The plan gates in DoD 1 and 2 were only simulated.

## Unblock (2026-11-29)

- **Affects:** t008 (step 3, the production walk), then t012.
- **Source:** verified evidence. Production's newest pin when this was recorded, before the walk, `chore(deploy): pin platform images to a55c5c8850e2` (`1fa5985cc2`), carries `cf73fe4fab` (`git merge-base --is-ancestor cf73fe4fab a55c5c8850e2` exits 0), so the gate `pin must carry cf73fe4fab` holds. The pin also carries w1/m682 (`7d4d5df684`, the sections the ••• menu sits on). It does not carry w1/m684 (`fb80cde92b`), so the Environment Groups card's New Env Group opens the create dialog and the menu still has Generate Blueprint. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** t008 step 3 as the QA user in `bex-canary` on a disposable project with two environments, one isolated and one holding an env group: DoD 1–5 at 1440 and 390 px, each pending frame against its ready page in all eight locales. Then the project and everything in it is deleted, the session is logged out, and t012 runs.

## Production walk and the loading frame (2026-11-29)

t008 ran as the QA user in `bex-canary` on a project (disposable) that it then deleted with everything in it ([t008](t008.md#production-walk-2026-11-29)). DoD 1 and 2 held at 1440 and 390 px on pin `a55c5c8850e2`. `bex-canary` is on Scale, so the Hobby gate was simulated in the browser and is not a production result.

The pin moved to `9444905dee6d` during the walk. DoD 3 and some of the frame measurements came after it, so they cannot be tied to either pin. The next walk repeats DoD 3.

DoD 5 did not hold. The frame drew one fixed environment, although the project's page had already read the real one:

- With no env groups, the cards below Environment Groups landed 21 px higher than in the frame. With two, they landed 52.5 px lower.
- The frame of a project's only environment left out its notice (95.5 px at 1440, 141 at 390).
- With three inbound IP rules, the frame drew two (102 and 174 px).

The 0.5 px difference with one env group is gone too. The frame now draws the environment from the cached list, and shares the page's role and plan decisions ([t008](t008.md#the-fix-2026-11-29)). Locally it matches in all eight locales at both widths. Production checks it again once a pin carries the fix.

## Parked (2026-11-29)

**Gate:** pin must carry `65f594d2ac`. Nothing is needed from the user. Then a worker runs [t008 § Next](t008.md#next-once-the-pin-carries-the-fix) and t012.

## Unblock (2026-11-29, pin `2b53f15d5bfa`)

- **Affects:** t008 (§ Next, the production walk), then t012.
- **Source:** verified evidence.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to 2b53f15d5bfa` (`48571bdd9c`, 14:08:05Z), carries `65f594d2ac` (`git merge-base --is-ancestor 65f594d2ac 2b53f15d5bfa` exits 0). So the gate `pin must carry 65f594d2ac` holds.
  - **Its `deploy.yml` run (46268628409) finished at 14:18:38Z, and it failed** at the wait for the Postgres proxy, which is now [w1/195](../195.md). The steps that rolled bex-api and the dashboard succeeded, and this page does not use the proxy.
  - **Production serves this pin's dashboard.** This was checked again for this walk, from the pinned index digest (`bex-dashboard@sha256:55fc90e9…`) through its amd64 manifest to its layer. All 11 asset files on the live sign-in page are in it. Eight of those are not in the previous pin's image (`sha256:1c287022…`), and none are only there.
- **Also on this pin:**
  - w1/m684 (`fb80cde92b`): New Env Group opens a page instead of a dialog, and the ••• menu has no Generate Blueprint.
  - w1/m685 (`e2cd0ab5b2`): the Move Services modal. It is walked under its own item.
  - w4/759 (`41ddf1c6ec`): "Use my IP address" in the Networking card's rules editor. It landed after the frame fix, so DoD 5 also checks it.
  - w1/m686 (`928c9bd2fc`) is not on it. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** [t008 § Next](t008.md#next-once-the-pin-carries-the-fix) as the QA user in `bex-canary`, repeating every check the last walk could not tie to one pin. Then the project and everything in it is deleted, the session is logged out, and t012 runs.

## Parked again (2026-11-29, pin `2b53f15d5bfa`)

[t008's second walk](t008.md#second-production-walk-2026-11-29-pin-2b53f15d5bfa) redid DoD 1–5, including everything the first walk could not tie to one pin. It all held on `2b53f15d5bfa`, apart from [the plan gates](t008.md#the-plan-gates-are-not-a-production-result), which production has only shown simulated. Nothing new was filed.

**Gate: your decision** (`/unblock w1`). [t008 § Next](t008.md#next-after-the-users-decision) describes both choices:

- **A.** Let a worker check the gates in `tian-personal`, on a disposable project that it then deletes.
- **B.** Accept the simulated check.

t012 runs after either one.
