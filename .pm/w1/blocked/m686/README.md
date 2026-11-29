# w1 · m686 — A new workspace's first resource lands in "My project" › "Production", as on Render

**Worker:** worker1 **Goal:** a workspace that has never created a resource puts its first one in a new "My project" › "Production", as Render's create forms do, over Render's `firstServiceCreationCompleted` query. **Status:** blocked (pin must carry `928c9bd2fc`: t004's production walk of what needs no new workspace; and the user's decision on the first create, then t008; t001–t003 and t005–t007 done, and t004 walked on dev-1)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | GraphQL `firstServiceCreationCompleted(ownerId)` over a durable workspace fact — **DONE** | 1h30m | — |
| [t002](done/t002.md) | The create forms put a new workspace's first resource in "My project" › "Production" and hide the Project field, as Render's do — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Re-disposition the ledger's `firstServiceCreationCompleted` row from n/a to matched — **DONE** | 30m | t002 |
| [t004](t004.md) | Walk a fresh workspace's first and second creates on dev-1 and production | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 5h30m**.

## Definition of done

1. GraphQL `firstServiceCreationCompleted(ownerId)` answers false for a workspace that never created a service, Postgres or Key Value, and true afterwards, whatever surface created it and even after deletes; existing workspaces answer true.
2. In such a workspace with no projects, the first resource created from any of the seven create forms lands in project "My project", environment "Production", and the form hides its Project field; the second create creates no project.
3. The ledger row says matched with evidence, and ADR018 records the behavior; walked on production in a disposable workspace.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): `index` defines "My project" and "Production" and the hook that creates them when `firstServiceCreationCompleted === false` and the workspace has no projects; `NewServiceSourceCode`, `NewDatabase` and `NewRedis` call it, and the Key Value form hides its Project/Environment fields while it applies; `owner` holds the query. No flag gates it. render.com's docs do not describe it.
- **Reverses a disposition:** [w1/m645](../../done/m645/README.md)'s ledger called this query a growth experiment (n/a). The bundle shows it is neither flagged nor limited to one form, and where a new customer's first resource lives is visible behavior, so parity applies; the user may drop this milestone to keep the n/a.
- **bex today (checked 2026-11-26):** no first-service fact and no default project; a new workspace's first resource has no project.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a new workspace's first resource is grouped as on Render, so the project page (w1/m682) is where a newcomer finds it.
- **Why now:** independent of w1/m682–m685, and small; the ledger row is wrong today.
- **Render parity task:** included (t005): a GraphQL query and dashboard forms.

## Verdict (2026-11-29): work

- **Render:** `bash scripts/render-dashboard-ops.sh check` reads the same entry chunk as the copy this milestone was written from (`index-D5V4ZgbE.js`, 459 chunks), and the query is still in it. The hook reads no feature flag. The README was right, except that the service, cron job and Postgres forms leave out the Project field too, not only Key Value's. What Render does is in [project-environments.md](../../../../docs/render-artifacts/project-environments.md) § For w1/m686.
- **bex:** it had no such query, the ledger row was `n/a`, and a new workspace's first resource had no project.

## What shipped

- **The record (t001).** `tenants.first_service_created` (migration 0358) becomes true when the first service, Postgres or Key Value create succeeds. Nothing clears it.
  - **Existing workspaces:** all of them get `true`, whatever they hold. Nothing durable records what a workspace created and then deleted, and a wrong `false` would put a customer's next resource in a project they never made. The migration gives every row already there `true`, then changes the default to `false` for later ones, so a replica on the previous release also gets it right.
  - **The query:** GraphQL `firstServiceCreationCompleted(ownerId: String!): Boolean!` can be read by any member. Anyone else gets `NOT_FOUND`. If the record is false but the workspace holds a resource, the read corrects it. If a read it needs fails, it answers an error, never `false`.
  - **The number:** main took 0357 while this was being built, so this migration moved from 0357 to 0358.
- **The forms (t002).** `useFirstResource` is the rule, and the seven forms, the Postgres and Key Value loading frames and the shell all read it. `useFirstProject` is the submit.
- **The docs (t003, t005).** The ledger row says matched. ADR018, ADR032 and the Render artifact say what bex now does. Follow-up: [w1/192](../../192.md).

## Walks (t004)

- **dev-1, 2026-11-29, on the final code before its last rebases.** Its bex-api and the dashboard's dev server, in Chromium, with a new identity and workspace for each case (all disposable). dev-1 does not enforce payment.
  - **The backfill, on dev-1's own database.** It was at migration 352 with 14 workspaces. Some had deleted everything they had created, and some had no record of creating anything. All 14 answered true after the migration, and a new workspace answered false. After the renumbering, the migration was undone and applied again as 0358, after main's 0357, and all 22 workspaces then there answered true.
  - **First and second creates (DoD 1, 2).** The first web service form, from the New menu, had no Project or Environment field. Its submit read the record, then the projects, made `My project` with `Production`, and created the service there, where the project page showed it. The next form's row read `No project`, and its create made no project.
  - **The create makes the record.** With no page open, the stored record stayed false after a refused create and after a preview. It was true right after the create, before anything could read it. After all its resources and its project were deleted, a workspace still answered true, and its form had its row.
  - **A create refused after its project was made.** bex-api really refused it: the request was changed to ask for PostgreSQL 9. The form kept its name and showed `My project` / `Production`. The retry sent no second `createProject`, and one project held the database. In another workspace, whose only project was an empty `My project` (made through the API, as a failed create leaves it), a reloaded form read `No project` and made none.
  - **Two first creates at the same moment.** Two browsers' `createProject` requests were held until both had been sent. bex-api answered one `created` and one `CONFLICT`. One `My project` held both resources.
  - **Other cases.** A resource made through the API while a form was open: the form made no project. A form opened from an environment's create URL in a workspace that had created nothing: it kept `Shop` / `Staging`.
- **Frames, dev-1: 288 runs, in all eight languages at 1440 and 390 px.** Postgres and Key Value, in three workspaces: one with no Project row, one opened from an environment's URL, and one that had already created a resource. The dashboard files did not change during the runs. No run was refused, and bex-api's own count of refusals stayed at 0.
  - **Frame against page (96 runs, no hover, every loader read held before and after the sample).** Every frame had as many rows as its form: 8 and 5 without the Project row, 9 and 6 with it. At 1440 px nothing differed. At 390 px only the rows of [w1/182](../../182.md) and the action bar of [w1/190](../../190.md) differed, by the same amounts with and without the Project row.
  - **After the page mounted:** nothing moved in any of the 192 frame runs. None of the 96 opened after a preload drew a frame.
  - **Direct loads (96 runs):** no frame was drawn and no row appeared or went. At 390 px the last row shrank 4 px (w1/190) in all 48 runs, with or without the Project row.
  - **The window never scrolled**, and nothing scrolled sideways.
  - **The hovered runs** called the router's own preload instead of moving the pointer.
  - **The service form** was not swept. Its frame has no Project row, and its form shows one only after a source is chosen.
- **The first sweep (192 runs) does not count, and is in none of these numbers.** bex-api was refusing reads. It allows each session 60 sign-in checks a minute (`BEX_AUTH_FAILURE_LIMIT`; the refusal's `cause` is `credential`), and a page load sends about seven requests. The answer is `429 AUTH_OVERLOADED`, while the request budget still reads nearly full.
  - **What a refusal looks like:** when the record cannot be read, the form shows its Project row, by design, and drops it at the next good read. A refused run therefore looks like a frame that does not match its form.
  - **Fixed for the rerun:** the first sweep did not record refusals, so it could not tell which runs they had affected. The rerun dropped and repeated any run with one, and raised this limit on dev-1 only. dev-1 is back to its default.
- **Left on dev-1.** dev-1's OpenBao token for bex-api had expired (it lasts 24 hours, and dates from 2026-11-26), so deleting this walk's 17 workspaces (disposable) stopped partway. They are marked as being deleted, and their members no longer have access.
  - **Gone:** their 13 databases and Key Values, deleted by name in those workspaces' own namespaces.
  - **Still there:** the 17 workspaces, their projects and environments, 17 identities, and two free web services. No workspace that was there before was touched. `bash scripts/dev-env.sh 1 down` would clear them, along with everything else on dev-1.

## What `/simplify` found (t006)

Three reviews (reuse, quality, efficiency). The fixes:

- **A race.** The submit read the projects, then the record. If another form made its project and its resource between the two reads, this form saw no project and a true record, and created its resource outside the project. It now reads the record first. A test puts the old order back and fails.
- **Less work.** Only the three routes that can use the record load it. Polling stops once the workspace has a project. The three cluster lists run together, and a failed one cannot stop another that finds something.
- **Clearer code and comments.** `busy` and `unplaced` are one value with three states. The service form uses its input builder again. The hook that writes the record no longer has the getter's name. Several comments were wrong and are fixed, one of which said the opposite of what the query answers.
- **Tests that claimed too much** were strengthened or reworded.

Not taken: a shared wrapper for two short blocks, a second code path that would save one request per workspace, and a combined query that would lose the project list when the record fails.

## Tests (t007)

- **Backend, on real Postgres:**
  - The backfill runs on a database that already holds six kinds of workspace, including ones whose resources were all deleted and one with no record left of what it created. It is also rolled back and applied again.
  - Every surface is covered: a service, a Postgres and a Key Value over REST, GraphQL, MCP and in a Blueprint, and a cron job. Each covers a refused create, previews and a project before it, the stored record straight after it, and the answer after everything is deleted.
  - Eight simultaneous `createProject` calls make one project and one environment, and the other seven can read both.
- **Dashboard:** the rule and the submit run on a real Apollo client over a fake bex-api that keeps its rules. They cover each retry, lost answer and race. All seven real forms, the frames, the loaders, the shell and the local stub are tested too.
- **Breaking the code on purpose:** 48 deliberate breaks, one at a time, were all caught: 34 before `/simplify`, and 14 on the code it changed. One first slipped through because of a missing test, now added. Another, not among the 48, did not bring back the race it was meant to, and its correction is.

## Production (t004 step 2)

**Nobody can make a first create on production as the QA user.** On 2026-11-29, `workspaceCreationPolicy(plan: "hobby")` answered `mode: "all", paymentRequired: true` there, and `createWorkspace` has answered `PAYMENT_REQUIRED` for the QA user before, Hobby included (w4/m630, w21/m416). Never enter payment details or change a workspace's plan or billing to get around this. It leaves out DoD 2's first create, and the form and frames without a Project row. No deploy changes that, so it needs the user's decision:

- **A:** give the QA user a workspace that has never created a resource and can create free ones without payment details; or
- **B:** accept the dev-1 walk for the first create. DoD 3 and t004 then say so.

Once a pin carries the commit, a worker can check the rest without that decision. It runs as the QA user in `bex-canary`, on disposable free resources.

1. Confirm that the pin's `deploy.yml` run and rollouts have finished. Record the pin before and after each check. Load pages one at a time, record every answer that is not a 200, and do not count that run. At the first `429`, send nothing else, record the request and its code, and back off for ten minutes. A refused read makes a form show its Project row, so never report that as a defect without its answers.
2. **DoD 1, existing workspaces:** each of the QA user's workspaces answers `true`. A workspace the QA user is not in answers `NOT_FOUND`.
3. **DoD 2, the second create:** in `bex-canary`, each of the seven forms has its Project row at 1440 and 390 px. A free Key Value, or a free web service if the workspace already has a free Key Value, created with `No project` lands in no project, and no project is made. An environment's create URL keeps its environment. If it needs an environment, make it in a disposable project.
4. **Frames with the row:** Postgres and Key Value, at `/new/…` and at an environment's URL, in all eight languages at 1440 and 390 px. Hold every loader read, open the page after a hover, and load it directly. Compare with w1/182 and w1/190. Report the frame against the page separately from anything that moves after the page mounts, and check that the window cannot scroll.
5. **Only with A:** in that workspace, check the frames and forms without the row **before** the first create, because the first create ends them for good. Then do the first and second creates, and check that the first lands in `My project` / `Production`. Delete what it made by id, then delete the workspace if it was made for this walk. Check that the QA user's other workspaces are unchanged.
6. Delete every fixture by its recorded id, after checking its name. Leave the account's language in English, log out and confirm it. If the decision is still open, park again with it as the only gate. Once it is made and DoD 1–3 hold, run t008.

## Parked (2026-11-29)

Shipped in `928c9bd2fc`. The rebases before that push changed one line of it: w3/140 also took the swept-verb count in `lego/backend/internal/api/server_test.go` from 532 to 533, so it is 534 and its history names both verbs. The ship gates passed on `928c9bd2fc` itself. The dev-1 walks and frame runs above are from before those rebases and were not repeated.

Two gates:

1. **Clears by itself:** pin must carry `928c9bd2fc`. When this was parked, production's newest pin was `2b53f15d5bfa` (`48571bdd9c`), which does not carry it. Then a worker runs [Production](#production-t004-step-2) steps 1–4 and 6, with nothing needed from the user.
2. **Needs the user (`/unblock w1`):** A or B in [Production](#production-t004-step-2), for the first create. With A, a worker also runs step 5. With B, DoD 3 and t004 say that dev-1 is where the first create was walked.

Then t008. Nothing here has been walked on production. The one read made there was the `workspaceCreationPolicy` query above, and the QA user was then logged out.
