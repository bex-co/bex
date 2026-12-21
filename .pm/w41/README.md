# w41 — project workstream (worker41)

**Worker:** worker41. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [x] **m1** — [Render contract round 15: re-pin Render's 2026-12-21 OpenAPI and give every change a verdict](done/m1/README.md) (9 tasks) ← `/pm-brainstorm one aspect of render parity to w41` (2026-12-21, item 1; verified at `a86545a736`) — **DONE 2026-12-21**: pinned `a5782bb1d3b0…`; 17 operations changed, not 8 (the drift job lost `$ref`s through a response status, fixed), each with a verdict and owner; the five `errorCode` values have no producer and every pinned value is held to answering; `commitId` is refused 400 until w41/m2; the pricing fixtures read again, with the concurrency change filed as [w41/002](002.md)
- [x] **m2** — [A Build Source builds a chosen commit over REST and MCP, and a build of a commit behind the branch head turns auto-deploy off on the services it deploys, as on Render](done/m2/README.md) (8 tasks) ← `/pm-brainstorm one aspect of render parity to w41` (2026-12-21, item 2; verified at `a86545a736`) — **DONE 2026-12-21**: REST, GraphQL and MCP take `commitId` with scope `none` or `custom` (400 otherwise); a build behind the branch head turns auto-deploy off on each service it deploys (`auto_deploy_disabled` `{reason: manual_deploy}`); Render's Python SDK 1.16.0 walked it unmodified, the TypeScript SDK 1.17.0 has no build-source call; the dashboard's queued-service gap is [w41/003](003.md)
- [ ] **m3** — [Environment protection and network isolation need Pro, and a refused plan check is 403, as on Render](m3/README.md) (8 tasks) ← `/pm-brainstorm one aspect of render parity to w41` (2026-12-21, item 3; verified at `a86545a736`); supersedes [w1/180](../w1/done/180.md)
- [ ] **m4** — [Render docs round 15: re-read the 31 changed pages and give the two new ones a row](m4/README.md) (8 tasks) ← `/pm-brainstorm one aspect of render parity to w41` (2026-12-21, item 4; verified at `a86545a736`)

## Inbox

- [ ] **001** — [Render's sandbox plans `16c-32g`, `32c-64g` and `32c-128g` are refused by name, with the capacity reason](001.md) (~40m) ← `/pm-brainstorm one aspect of render parity to w41` (2026-12-21, item 5; verified at `a86545a736`)
- [ ] **002** — [A sandbox group runs 5,000 concurrent sandboxes on Pro and 10,000 on Scale, as on Render](002.md) (~1h) ← found by [w41/m1/t005](done/m1/done/t005.md) (2026-12-21): render.com/pricing and render.com/docs/sandboxes-limits raised the per-group default from 1,000
- [ ] **003** — [The Build and deploy dialog counts a queued service as started, as Render's does](003.md) (~45m) ← found by [w41/m2/t005](done/m2/done/t005.md) (2026-12-21): the dashboard does not read `queuedServices`, so a queued deploy reads as one that didn't start
