# w1 · m1128 — The dashboard sets a service's port only through `PORT`, and Settings has no Max shutdown delay row, as on Render

**Worker:** worker1 **Goal:** neither Settings nor the create flow has a port control, the port is set through the `PORT` variable or found by detection as on Render, and Settings has no Max shutdown delay row while the API and Blueprint keep the field. **Status:** done (t001–t003 and t005–t008 in `efdea073fa`; t004 walked on production pin `6891292baf61` in eight locales at 1440 and 390 px on 2026-12-15)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Settings drops the Port section; every hint that sent users there names `PORT` — **DONE** | 1h | — |
| [t002](done/t002.md) | The create flow drops its Port field — **DONE** | 45m | — |
| [t003](done/t003.md) | Settings drops the Max shutdown delay row; REST, GraphQL, MCP and Blueprint keep the field — **DONE** | 30m | — |
| [t004](done/t004.md) | Index, loading frames and eight locales — **DONE** | 30m | t001, t002, t003 |
| [t005](done/t005.md) | ADR018 says the dashboard sets the port through `PORT`, and records the API's explicit port as a bex extension awaiting sign-off — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 4h30m**.

## Definition of done

1. No service's Settings page has a Port section or a Max shutdown delay row, and the create flow has no Port field, in all eight locales, with frames matching the pages at 1440 and 390 px.
2. On production, a disposable Free web service created without a port goes live on its detected port, and a `PORT` variable moves it on the next deploy.
3. REST `PATCH`, MCP `update_service` and a Blueprint sync still set `maxShutdownDelaySeconds`.
4. ADR018's Graceful shutdown UI cell reads `—`, its Open ports row says the dashboard sets the port through `PORT`, and the API's explicit port fields are recorded as a divergence awaiting the user's sign-off, with their retirement filed.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` (2026-12-14: a service's Settings page), verified against Render's bundle and docs and bex's `main` at `39c9e63788`, filed by `/pmx them to w1`. Item 5, reshaped at verification: it now covers the create flow's Port field too, since Render has no port field on any service page.
- **Evidence (2026-12-14):** Render's public dashboard bundle, read 2026-12-14 without sign-in (entry `index-CyDLP_q0.js`, 504 chunks; the Settings page is in `index-C1TLYQNg.js`). Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here. No service page has a port field (the only `Port` label is a datastore's read-only connection port), and no page has a shutdown delay control (the field appears only in a Blueprint sync line). Render's docs set the port with `PORT` ([web-services](https://render.com/docs/web-services)) and the shutdown delay through the API or `render.yaml` ([deploys](https://render.com/docs/deploys) § Setting a shutdown delay). bex honors `PORT` first and detects bound ports ([ADR089](../../../../docs/ADR089-render-container-compatibility.md) § D3), so the Port controls are no longer needed for the reason [w4/m121](../../../w4/done/m121/README.md) added them.
- **Dropped at verification:** replacing General's Compute Plan row with Render's "Instance Type is now Compute Plan. Read the announcement." notice. That notice announces Render's own rename and links to Render's blog post; bex has no such announcement (`bex.co/blog` and `bex.co/changelog` carry none), and its Compute Plan row already leads to the same Compute page.
- **Recommendation recorded in place of an open decision (not a user decision):** remove both dashboard controls, under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): ADR018 records no sign-off for either. The alternative, keeping either control, needs the user's sign-off in its ADR018 row. The API's explicit port fields are left in place and recorded as awaiting sign-off (t005), as their retirement reaches API clients.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a service's port and shutdown delay are set where Render users set them, and the dashboard has no controls Render's lacks.
- **Why now:** [w1/m1124](../m1124/README.md) and [w1/m1125](../m1125/README.md) reshape the same General card and section list.
- **Render parity:** included: the dashboard changes, and t001 may change API message text.

## Unblock (2026-12-15, `/loopx w1`)

- **Affected:** t004 (its production walk, step 3) and t009.
- **Source:** verified evidence, no user decision. The newest pin on `origin/main` is `196bbabe0e` (`chore(deploy): pin platform images to 6891292baf61`), and `git merge-base --is-ancestor efdea073fa 6891292baf61` succeeds. Production's `dashboard` Deployment has rolled out the image that pin names (`bex-dashboard@sha256:a79a8c6e262f…`, 1/1 ready), and `bex-api` runs the pinned `bex-operator@sha256:3cd3a89186aa…`.
- **Production has changed the same page since:** that pin also carries [w1/m1200](../../blocked/m1200/README.md) (`732a442d2f`, `6891292baf`: Delete or suspend as Render's bare button group, Publish Directory as a row of Build, no Static Site section). The walk judges this milestone's definition of done against the page as it now stands, and names any difference that belongs to w1/m1200 rather than to this one.
- **Remaining gates:** none. The walk creates only Free fixtures in `bex-canary`, so it spends nothing.
- **Next:** t004's production walk as written (DoD 1–3), then t009 closes the milestone when the definition of done holds.
- **Outcome (same day):** the walk held ([t004](done/t004.md)). Two Free web services created from the dashboard's form with no Port field and no port sent went live, one on its image's 8080 and one on 10000, and `PORT=8081` moved the second on its next deploy. In eight locales at 1440 and 390 px neither Settings page had a Port section or a Max shutdown delay row and each frame matched its page (32 runs), and the create page's frame matched its page with no Port field for either source (16 runs). REST `PATCH`, MCP `update_service` and two Blueprint syncs set `maxShutdownDelaySeconds` and read it back. The definition of done holds, and the milestone closed.
