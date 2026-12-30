# Render One-Off Jobs page

Read 2026-12-11 for w6/m999 from Render's public dashboard bundle, without signing in: entry chunk `index-CyDLP_q0.js`, the page's lazy chunk `Jobs-*.js` (component `Jobs`), and the `common-*.js` helpers. No signed-in walk was made, because it needs a Render service with a paid plan and a job to list, so everything below is the bundle's code, not a screenshot. The docs page [render.com/docs/one-off-jobs](https://render.com/docs/one-off-jobs) says the job's logs are "on the base service's One-Off Jobs page".

## The sidebar

- The service sidebar (`KW`'s items, entry chunk) puts **One-Off Jobs** last in **Manage**, after Compute, Environment, Shell, Previews and Disk, and before a static site's Redirects/Rewrites and Headers.
- It is drawn only when the viewer holds the `viewServerJobs` permission and `common`'s `o(service)` holds: the service's `userFacingTypeSlug` is `web`, `cron`, `worker` or `pserv`. A static site has no entry.
- On a Free plan the title carries the same bolt upgrade badge as Shell and Disk (`renderTitle`). A cron job's own sidebar lists **One-Off Jobs** last in Manage as well, after Environment and Shell, with no badge (the cron plans have no Free plan).
- The route is `jobs` under every service type's tree, drawn by the one lazy `Jobs` component. A static site's route table has it too, but with no sidebar entry and no job to list.

## The page

- **Query.** `jobs(serverId)` polled every 10 seconds (`pollAndRefetch`, `fetchPolicy: network-only`): `id`, `serviceId`, `startCommand`, `planId`, `createdAt`, `startedAt`, `finishedAt`, `status`, `reason`. There is no cursor: the page shows what the query returns, and when exactly 100 come back it adds "Want to see more one-off jobs? Fetch them via the API." with the API link `api-docs.render.com/reference/list-job`.
- **Loading and failure.** A spinner while loading. A failed read shows a warning notice, "Something went wrong while loading one-off jobs for this {Web Service|Private Service|Background Worker|Cron Job}."
- **Empty state.** A Block titled "One-off jobs", with "Run standalone actions using this service's latest build image. Learn more." (the link goes to Render's one-off jobs docs) and the line "There are no one-off jobs for this {web service|private service|background worker|cron job}."
- **Free plan.** Above the list, or above the empty state, the same upgrade dialog as Shell and Disk, titled "Enable One-Off Jobs", with the sentence "One-off jobs are not supported for free compute plans."
- **The list.** An accordion with one item per job, newest as the query returns them, all closed.
  - **The row** shows the job's id in bold, then its status badge, and its created time, relative.
  - **The status** comes from the timestamps first. No `finishedAt` and a `startedAt` is **Running** (neutral, animated); no `startedAt` is **Pending** (warning). With a `finishedAt`, `succeeded` is **Succeeded** (success), `failed` **Failed** (critical), `canceled` **Canceled** (neutral).
  - **The open item** has a definition list: Job ID, Plan ID, Start command (each copyable), Created, Started and Finished (the last two only when set, all relative times).
  - **A failed job** has a critical "Error" notice with its failure reason above the logs.
  - **The logs** are the service Logs explorer embedded in the item, with its type filter limited to job logs, no URL search, no instance ids, filtered to the job's id. Its range is Live while the job has not finished, and from a minute before the job was created to a minute after it finished otherwise. A job created more than 169 hours ago shows, instead of logs, "Job logs are only retained in Render for 7 days. Use Log Streams to ship logs in real time to your logging provider."
  - **The logs' height** (read 2026-12-29, `Jobs-CQq-zp2k.js` and `Logs-ClXibqWp.js`). The page puts no box around the explorer. The explorer, toolbar included, reaches from its own top to 80 px above the window's bottom, and is never under 460 px.
- **No Cancel.** The bundle has no cancel control, no create control and no delete anywhere in the page. A job is created through the API or the CLI and stopped through `POST /v1/services/{id}/jobs/{jobId}/cancel`; the dashboard only reads.

## Decisions this settles for bex

- The page is read-only, as Render's is. The milestone's Cancel button has no Render counterpart, so it is not built (Render parity first; [ADR008](../ADR008-vision.md#render-parity-first)).
- A failed job's Error notice carries the operator's sentence (`AppJob` status message), stored with the job and answered as `reason` by REST, GraphQL and MCP (w6/265).
- A job older than the workspace plan's log retention (the Logs page's `logRetention` days) shows "Job logs are only retained for {count} days." in place of its logs. Render's own 169-hour threshold is not copied: bex's retention is the plan's (w6/265). Render's second sentence, "Use Log Streams to ship logs in real time to your logging provider.", follows it, "Log Streams" linking `/observability#log-streams` (w2/m1102; the sentence is the live page's, quoted by w6/265, and is not in Render's public bundle).
- bex's `jobs(serviceId, cursor, limit)` is paged, so the page asks for 100 and shows Render's "Want to see more" sentence at exactly 100.
