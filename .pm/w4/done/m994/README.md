# w4 · m994 — Deploy history reads as Render's, and a cron job's deploy cannot be canceled

**Worker:** worker4 **Goal:** the Deploys list and deploy page say who or what canceled a deploy, show an image deploy's digest and reference, use Render's status words and its disabled Rollback, and canceling a cron job's deploy is refused on every surface as Render's contract says **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Canceling a cron job's deploy is refused on REST, GraphQL and MCP, and the dashboard offers no Cancel — **DONE** | 1h | — |
| [t002](done/t002.md) | Deploys list rows say who or what canceled a deploy — **DONE** | 1h15m | — |
| [t003](done/t003.md) | An image deploy's row and header show its digest and reference — **DONE** | 1h15m | — |
| [t004](done/t004.md) | Deploy status reads in Render's words — **DONE** | 1h | — |
| [t005](done/t005.md) | Older deploys that cannot be rolled back show a disabled Rollback — **DONE** | 30m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

9 tasks, 380m (6h20m).

## Definition of done

- Canceling a cron job's deploy answers `400` on REST, GraphQL and MCP, `deployActions` says so, and the dashboard offers no Cancel for it.
- Deploys list rows read Render's cancel sentences and show an image deploy's digest and reference; the deploy page and list use Render's status words with no "Deactivated"; older non-rollbackable rows show a disabled Rollback.
- All copy is in eight locales and every point above has a test.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 4 (deploys and rollbacks, as Render's [deploys](https://render.com/docs/deploys), [rollbacks](https://render.com/docs/rollbacks) and [deploy-hooks](https://render.com/docs/deploy-hooks) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle (entry `index-srwP8GAU.js`, chunks `index-C1TLYQNg.js`, `DeployDetailsHeader-DeGwstbD.js`, `CancelReasonText-DEKCFOK-.js`, `ExternalImageSHA-4QQEhsef.js`, fetched signed out 2026-12-10) show; three read-only research agents, each claim re-checked by hand at `origin/main` `6c5f840845` and every citation below re-checked at `ce86b8fc05` before filing; deduplicated with `scripts/pm-search.py`), filed by `/pm` to w4 on the user's request.
  - Render: the pinned cancel description ("Not supported for cron jobs.") and the bundle chunks quoted in each task.
  - bex: `Service.Cancel` (`service.go:1424`) has no service-type check; the list's cancel text, image row, status words and Rollback cell are cited in t002–t005.
  - Not duplicated: w1/m762 (done) added "Canceled by you" to the deploy page only; w1/232 (done) fixed the suspended wording on the page; w1/157 (done) removed cron Rollback and left Cancel; w34-routine/549 (open) validates the `status` filter, which this keeps.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): the pinned contract refuses this cancel, and the Deploys list is where users read their deploy history; none of these differences has a sign-off in [ADR018 § deploys](../../../../docs/ADR018/deploys.md).
- **Expected outcome:** A cron job's build can't be canceled through any client, as on Render, and the deploy history answers who canceled what and which image went out without opening each deploy.
- **Why now:** The cron cancel gap was written down in w1/157 and never filed. The list fixes reuse fields the deploy page already selects (w1/m762) and Render's chunks are in hand.
- **Render parity task:** included, because this milestone changes REST, GraphQL, MCP and dashboard behavior.

## Results (2026-12-12)

- Dev-4 was not used; component and Go tests are the evidence.
- t001: `Service.Cancel` refuses a cron job's deploy with `400` ("canceling a deploy is not supported for cron jobs") before reading the row; REST, GraphQL `cancelDeploy` and MCP `cancel_deploy` share it (`TestCronCancelIsRefusedOnEverySurface`), `deployActions` reports cancel `unavailable`, and the Deploys rows and deploy page offer no Cancel for a cron job. Render publishes no error code, so `400` is unverified. The platform's own cleanup of a build-source carrier (`abortTriggeredBuild`) still cancels through the internal path.
- t002: the list query selects `canceledBy` and `canceledWithApiKey` (resolved once per page by the existing batched resolver, `TestCancelersAndTriggersOnTheListAreOneReadPerPage`), and rows read "Canceled by you", the person's avatar and email, "via API", "Canceled when [deploy] started" linking the replacement, and the suspend sentence.
- t003: an image deploy's row reads `<7-char digest> <tag glyph> <tag>` (the reference's tag alone before the digest is known); the deploy header titles it by its tag, or the digest a reference pins, with the id below.
- t004: "Deploy succeeded" for a replaced deploy (list, header, timeline, filter), "Deploy failed" for any failed step on the page and rows, "Started", "Predeploy". Wire values are unchanged.
- t005: an older row with no Cancel and no available Rollback shows a disabled Rollback; none on a cron job.
- Render parity (t006): compared with the pinned cancel operation and the bundle chunks cited in the tasks; recorded on the ADR018 "Cancel deploy" row and the m994 paragraph. Drift kept and written down: a live deploy still reads "Live" (Render's header reads "Deploy succeeded"), and the Events feed and status filter keep one label per failure.
- Simplify (t007): reviewed the diff; the cron Cancel gate reuses the existing cron-type check, nothing further to remove.
- Test coverage (t008): Go tests above; dashboard tests for each cancel reading, the digest row with and without a digest, every status word, the three disabled-Rollback cases and the cron rows.

