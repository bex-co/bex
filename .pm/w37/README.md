# w37 — project workstream (worker37)

**Worker:** worker37. This is a general-purpose bex workstream. It may take work anywhere in the project. The milestones below record scheduled work and history.

## Milestones

- [ ] **m889** — **BLOCKED (user: authorize a push of the Free limits guide and its sidebar entry to the private `bex-co/eden-cms-v2` docs repository, or publish the guide there directly)** — [Publish Free limits and link them from service settings](blocked/m889/README.md) (7 tasks; Create picker placement done)
- [ ] **m890** — **BLOCKED (needs sanitized Render list/retrieve captures, or a Render test workspace and API key from the user with permission to use paid pre-deploy compute)** — [Match Render’s terminal deploy-event payloads](blocked/m890/README.md) (7 tasks) ← /pm-brainstorm for w37
- [x] **m926** — [GraphQL and MCP refuse what REST refuses, and read the percentile asked for](done/m926/README.md) (7 tasks) — **DONE 2026-12-10** ← /pm-brainstorm for w37, 2026-12-09 (absorbs w34-routine/154, w34-routine/280, w34-routine/547)
- [x] **m927** — [A metrics query is fully validated before an empty answer](done/m927/README.md) (7 tasks) — **DONE 2026-12-10** ← /pm-brainstorm for w37, 2026-12-09 (absorbs w34-routine/479, w34-routine/153, w34-routine/478)
- [x] **m923** — [A resource named twice is read once](done/m923/README.md) (7 tasks) — **DONE 2026-12-10** ← /pm-brainstorm for w37, 2026-12-09 (absorbs w34-routine/414, w34-routine/541)
- [x] **m924** — [Host and Path filters and Group by host are Pro features, as on Render](done/m924/README.md) (7 tasks) — **DONE 2026-12-10** ← /pm-brainstorm for w37, 2026-12-09
- [x] **m925** — [Zoom a Metrics chart to an event cluster or a dragged span, as Render's does](done/m925/README.md) (7 tasks) — **DONE 2026-12-10** ← /pm-brainstorm for w37, 2026-12-09
- [ ] **m943** — **BLOCKED (pin must carry `4332df2922`, then t004's live check on production as the QA user: a session caller with two workspaces gets Render's `no workspace selected` sentence with no `workspaceId` and is served in each named workspace, and a one-workspace API key is served without one; then close out)** — [An MCP call with no `workspaceId` refuses to guess among several workspaces, as Render's does](blocked/m943/README.md) (8 tasks; t001–t003 and t005–t007 done) ← /pm-brainstorm one aspect of render parity for w37, 2026-12-09 (the MCP server's workspace and access contract, item 1)
- [ ] **m944** — **BLOCKED (pin must carry `7416104012`, then t004's live check on production as the QA user: `query_render_postgres` on a private database answers Render's "This database blocks all external connections …" refusal with `isError: true` and runs no SQL, the same database with `0.0.0.0/0` answers rows, and the dashboard SQL console still queries it while private; then close out)** — [`query_render_postgres` honors the database's IP allowlist, as Render's does](blocked/m944/README.md) (8 tasks; t001–t003 and t005–t007 done) ← /pm-brainstorm one aspect of render parity for w37, 2026-12-09 (the MCP server's workspace and access contract, item 2)
- [ ] **m945** — [A call naming one workspace and a resource in another gets Render's answer, not not-found](m945/README.md) (7 tasks) ← /pm-brainstorm one aspect of render parity for w37, 2026-12-09 (the MCP server's workspace and access contract, item 3; after m943 t002)
- [ ] **m946** — [`select_workspace` and `get_selected_workspace` hold an MCP session's workspace, as Render's do](m946/README.md) (8 tasks) ← /pm-brainstorm one aspect of render parity for w37, 2026-12-09 (the MCP server's workspace and access contract, item 5; after m943 t002; build is the recommendation under ADR008, the user has not signed off)
- [ ] **m947** — [A refused write never reads `success` in the audit log, as Render's `status` means](m947/README.md) (10 tasks) ← /pm-brainstorm one aspect of render parity to w37, 2026-12-10 (the workspace audit log, item 1; verified at `933fe620c7`; absorbs the audit-log slice of w34-routine/114–117, 119–122, 126, 128, 150, 152, 160, 165, 187, 192, 196, 198, 201, 260, 455)
- [ ] **m948** — [Every audit-log actor is a person's `usr-` id, whichever key reads it](m948/README.md) (8 tasks) ← /pm-brainstorm one aspect of render parity to w37, 2026-12-10 (the workspace audit log, item 2; verified at `933fe620c7`; absorbs w34-routine/456, 266 and the rest of 142)
- [ ] **m949** — [Creating or deleting a project records its environments' events, as Render's audit log does](m949/README.md) (8 tasks) ← /pm-brainstorm one aspect of render parity to w37, 2026-12-10 (the workspace audit log, item 3; verified at `933fe620c7`)

- [x] **m897** — [Keep valid results in mixed MCP metrics requests](done/m897/README.md) (6 tasks) — **DONE 2026-12-09** ← transferred from w6/250
- [x] **m898** — [Filter Total Requests from the chart](done/m898/README.md) (6 tasks) ← transferred from w2/105

## Inbox

- [ ] **001** — **BLOCKED (needs an authorized disposable Render upload endpoint with origin byte counts, or access to a Render test workspace from the user)** — [Measure Render’s slow-upload cutoff against bex](blocked/001.md) (~45m active) ← /pm-brainstorm for w37
- [ ] **003** — [Unknown MCP tools and GraphQL root fields answer as unknown for scoped keys and narrow OAuth tokens, not `api_key_permission_denied`](003.md) (~35m) ← transferred from w34-routine/550 (/pm-brainstorm one aspect of render parity for w37, 2026-12-09 (the MCP server's workspace and access contract, item 4); after m943 t002
- [ ] **004** — [A Postgres's Metrics charts mark its database events, and a cluster's badge zooms, as Render's do](004.md) (~2h; may promote) ← w37/m925 t004 (Render parity follow-up), 2026-12-10
- [ ] **005** — [The Scaling and Disk pages' Recent Metrics charts zoom on a drag, with Render's Reset zoom](005.md) (~1h) ← w37/m925 t004 (Render parity follow-up), 2026-12-10
- [ ] **006** — [A single event's badge on a Metrics chart opens that event in the timeline, as Render's does](006.md) (~1h) ← w37/m925 t004 (Render parity follow-up), 2026-12-10
- [ ] **007** — [With no workspace selected, an MCP call's invalid argument is refused in Render's order](007.md) (~1h) ← w37/m943 t005 (Render parity follow-up), 2026-12-10
- [ ] **008** — [A `resourceId` nothing the caller can view holds answers Render's `resource <id> was not found`](008.md) (~45m) ← w37/m945 t004 (Render parity follow-up), 2026-12-10
- [x] **002** — [Name the selected range in empty charts](done/002.md) (~45–60m) ← transferred from w6/259
