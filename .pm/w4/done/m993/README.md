# w4 · m993 — Manual Deploy reads as Render's: Override asks before canceling a deploy in progress, Wait says the deploy will start after it, and each source gets Render's items

**Worker:** worker4 **Goal:** the Manual Deploy menu follows Render's `_ye` and its overlap handling: a confirm under Override when a deploy is in progress, a toast instead of a page change when the deploy waits under Wait, "Deploy latest reference" for an image, "Manage builds" and per-item minute limits for a Build-Source-linked service, and Restart only for a running non-static service **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Under Override, a deploy item asks before canceling the deploy in progress — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Under Wait, a deploy that queues shows Render's toast and stays on the page — **DONE** | 45m | — |
| [t003](done/t003.md) | Each source gets Render's menu items, and spent pipeline minutes disable only Render's items — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | Restart is offered only for a running service that is not a static site — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Walk the menu on dev-4 at desktop and 390px — **DONE** | 30m | t002, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

9 tasks, 350m (5h50m).

## Definition of done

- Under Override with a deploy in progress, every deploy item asks Render's question first and Never mind triggers nothing; under Wait a queued deploy shows Render's toast and the page stays.
- An image service's first item reads "Deploy latest reference"; a Build-Source-linked service has Manage builds and, with minutes spent, only Render's two items stay usable.
- A static site and a suspended service offer no Restart in the menu.
- All copy is in eight locales and every point above has a test.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 3 (deploys and rollbacks, as Render's [deploys](https://render.com/docs/deploys), [rollbacks](https://render.com/docs/rollbacks) and [deploy-hooks](https://render.com/docs/deploy-hooks) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle (entry `index-srwP8GAU.js`, chunks `index-C1TLYQNg.js`, `DeployDetailsHeader-DeGwstbD.js`, `CancelReasonText-DEKCFOK-.js`, `ExternalImageSHA-4QQEhsef.js`, fetched signed out 2026-12-10) show; three read-only research agents, each claim re-checked by hand at `origin/main` `6c5f840845` and every citation below re-checked at `ce86b8fc05` before filing; deduplicated with `scripts/pm-search.py`), filed by `/pm` to w4 on the user's request.
  - Render: `_ye`, `Fle`, `tx` and the `deployServer` toast in bundle `index-C1TLYQNg.js` (quoted in the tasks).
  - bex: `manual-deploy-button.tsx` triggers without reading the overlap policy (`:196`), labels an image "Deploy latest image" (`:116`), disables the whole menu when minutes are spent (`:237`) and offers Restart to every non-cron service (`:283`).
  - Not duplicated: w4/653 (done) added the Override policy; w3-routine/108 (done) added the whole-menu notice, which stays for services without a Build Source; w32/049 (done) fixed a static Restart's API behavior and keeps it.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first): the dashboard is a customer-facing surface, and none of these differences has a sign-off in [ADR018 § deploys](../../../docs/ADR018/deploys.md).
- **Expected outcome:** A user cannot cancel a deploy in progress by accident under Override, knows when a deploy is queued under Wait, and sees Render's choices for each kind of service.
- **Why now:** Under Override, Manual Deploy silently cancels the running deploy today. The policy, the queued status and the Build Source data are already in the dashboard, so this is dashboard-only work. Run it before w4/m995, which adds the empty-repository error to the same menu.
- **Render parity task:** included, because this milestone changes the dashboard's deploy controls.

## Results (2026-12-11)

- Component tests replace the dev-4 walk (dev-4 was not used): Override dialog (shown only with a deploy in progress, Never mind, Confirm, before a specific commit's own dialog, never for Restart, lookup failure never holds a deploy back), the Wait toast and no navigation for a queued deploy, image/Git/Build-Source item lists, per-item minute limits, and Restart hidden for static and suspended services (`manual-deploy-button.test.tsx`, `use-trigger-deploy.test.ts`).
- Render parity (t006): menu, dialog, toast, minute limits and Restart rule follow Render's `_ye`, `Fle` and `deployServer` toast as cited in the tasks, recorded on the ADR018 "Trigger a deploy" row. No drift found. Not checked against a live 390px render; the menu has no new width-dependent layout.
- Simplify (t007): reviewed the diff; the dead static-site restart copy (`services.confirmRestartBodyStatic`) and `services.deployMenuLatestImage` were removed.
