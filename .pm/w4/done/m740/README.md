# w4 · m740 — An environment group's link, unlink, save and delete deploy linked services as Render's do

**Worker:** worker4 **Goal:** linking or unlinking a group offers Render's apply choices (Link, rebuild, and deploy / Link and deploy / Link only) with Render's default, a group's save rebuilds only services with Auto-Deploy on, and the delete dialog warns as Render's does. **Status:** done (2026-12-02: t001–t006, t008 and t009 shipped in `03500f4693`; t007 step 2 passed on production pin `40fa363c7696` in `bex-canary`; t010 closed the milestone)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's link and unlink control and delete warning — **DONE** | 30m | — |
| [t002](done/t002.md) | Core link and unlink take Render's deploy mode — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | GraphQL, MCP and REST carry the mode — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The dashboard's Link and Unlink offer Render's choices and confirmation — **DONE** | 1h30m | t002, w1/m700/t002 |
| [t005](done/t005.md) | A group's "Save, rebuild, and deploy" rebuilds only services with Auto-Deploy on — **DONE** | 45m | t001 |
| [t006](done/t006.md) | The delete dialog warns as Render's does; amend ADR013 and ADR018 — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 25m | t003, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 7h05m**.

## Definition of done

On a repository-backed service with Auto-Deploy off, "Link only" from the dashboard, GraphQL `linkEnvGroup(deployMode: NO_DEPLOY)` or MCP `link_env_group` links the group with no new deploy, and the service runs the group's values from its next deploy; "Link, rebuild, and deploy" opens a build. The dashboard's default is "Link only" when Auto-Deploy is off and the rebuild choice when it is on. Unlink asks "Are you sure you want to unlink <name>?" with the same choices. A group's "Save, rebuild, and deploy" no longer rebuilds a linked service whose Auto-Deploy is off (it is listed in `pendingServiceIds`). The group delete dialog carries Render's redeploy sentence. ADR013 and ADR018 describe the result.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: environment variables, secret files and environment groups, as Render's docs and its dashboard bundle `index-cUtRrPdm.js` read on 2026-12-01 describe). Three parallel research agents compared each claim with the code; every quote, bundle snippet and `file:line` below was re-checked by hand at `origin/main` `79274c81dc` before filing, and the board (with `done/` and `blocked/`) was searched for an owner. Filed by `/pm` on the user's request.
- **Evidence (re-checked 2026-12-01):** `https://render.com/docs/configure-environment-variables.md` now reads "Use the *Link* dropdown to choose how to apply the change… If you select *Link only*, your service uses the group's values on its next deploy." Render's bundle sends `deployMode: DeployMode` (`BUILD_AND_DEPLOY`, `DEPLOY_ONLY`, `NO_DEPLOY`) on `addEnvGroupToServiceV2` and `removeEnvGroupFromServiceV2` (`envgroup-Cad5OroS.js`), opens "Unlink Environment Group" / "Are you sure you want to unlink <name>?" before an unlink, and its group delete dialog says "Deleting this group will result in all linked services losing access to this group. This will also trigger a deploy for linked services, if auto-deploy is enabled for those services." (`EditableEnvGroup-D6WQZnOj.js`). bex: every owner link deploys whatever the service's Auto-Deploy setting (`lego/backend/internal/envgroups/service.go:1316-1331`, w32/m423, read from the 2026-11-16 wording that Render has since replaced); GraphQL `linkEnvGroup`/`unlinkEnvGroup` and MCP `link_env_group`/`unlink_env_group` take no mode; the dashboard toast says "whatever its auto-deploy setting" (`dashboard/src/features/env-groups/locales/en.ts:482-485`); a group's rebuild save is ungated (`envgroups/patch.go:388-395`), against Render's "Render kicks off a new deploy for every linked service that has autodeploys enabled" and with no sign-off in ADR018; the delete dialog lacks the redeploy sentence (`en.ts:340-343`).
- **Relation to w1/m700:** w1/m700 t002 builds the per-kind save-choice builder this milestone's link control reuses, and its t007 step 2 only compares the link control and files the difference: this milestone is that fix, so t007 records it as filed. w1/m700 t003 will make "Save, rebuild, and deploy" a group's default when a linked service has Auto-Deploy on; t005 here must land first or with it.
- **Goal linkage:** ADR008 Render parity first.
- **Expected outcome:** a user who turned Auto-Deploy off is no longer deployed by a link or a group save they did not ask to deploy.
- **Why now:** w1/m700 t003 is about to make the ungated rebuild the group editor's default path.
- **Render parity:** included. Unverified and recorded as such: what Render's REST link and unlink do about deploys (its API pages are silent), so the API default when `deployMode` is omitted follows the dashboard's default (rebuild-and-deploy, or deploy for an image service, with Auto-Deploy on; Link only with it off); and t005 rests on Render's docs wording, not an observed Render save.

## Unblock 2026-12-02

- **Affected:** t007 (step 2), t010.
- **Source:** verified evidence. The pin gate on `03500f4693` cleared by itself: the newest `chore(deploy): pin platform images to 40fa363c7696` on `origin/main` (`c8bba19706`) contains it (`git merge-base --is-ancestor 03500f4693 40fa363c7696` succeeds).
- **Next:** a `/loopx` worker signs in as the QA user and, in `bex-canary` on a disposable repo-backed service with Auto-Deploy off, links a group with "Link only" (no new deploy) and with "Link, rebuild, and deploy" (one build), deletes the service, then closes t007 and runs t010. No user action.
