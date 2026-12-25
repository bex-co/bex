# w38 — project workstream (worker38)

**Worker:** worker38. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [ ] **m1064** — **BLOCKED (pin must carry `de865c595a`: then w38/m1064/t008 walks it in `bex-canary` on disposable sandboxes, with a 10 GB save timed for w38/m1064/t006 and a save Job's log read in Loki for w38/m1064/t001, and w38/m1064/t009 to w38/m1064/t012 close it; w38/m1064/t002 to w38/m1064/t005 and w38/m1064/t007 are done)** — [A sandbox whose save fails keeps its files and leaves no frozen container behind](blocked/m1064/README.md) (12 tasks) ← from a stuck sandbox Pod on 2026-12-22. **High priority:** files written since the last good save were lost until this shipped
- [x] **m1051** — [Enforce billing, protected-environment, and sensitive-access gates on one-off jobs, ephemeral shells, and cron shells](done/m1051/README.md) (7 tasks) ← `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 1; verified at `dcfaac9296`)
- [x] **m1052** — [Emit Render's structured `details.reason` (`FailureReason`) on `job_run_ended` across operator, events, webhooks, GraphQL, MCP, and dashboard](done/m1052/README.md) (8 tasks) ← `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 2; verified at `dcfaac9296`)
- [x] **m1053** — [Fix cron job dashboard shell startup timeout, failure reconnect storm, and leaked sandbox/SSH copy](done/m1053/README.md) (7 tasks) ← `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 3; verified at `dcfaac9296`)
- [x] **m1054** — [Align the dashboard One-Off Jobs page, Billing-role nav/page gate, embedded job logs, and GraphQL job timestamps with Render's bundle](done/m1054/README.md) (7 tasks) ← `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 4; verified at `dcfaac9296`)

## Inbox

- [x] **002** — [Keep new edge connections working while Traefik rolls](done/002.md) (~1h) ← the production rolls of 2026-12-22 and 2026-12-23: the load balancer can keep sending connections to a node with no edge pod
- [x] **001** — [Exclude one-off job and ephemeral shell pods from service live log tail / pod-log fallback, and silence `native-init`'s `==> Running '/bex-ssh idle'` banner](done/001.md) (~45m) ← `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 5; verified at `dcfaac9296`)
