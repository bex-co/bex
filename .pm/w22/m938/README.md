# w22 · m938 — Public sandbox URLs are metered, alerted and can be shut off by an operator, and pass an adversarial review before they are turned on

**Worker:** worker22 **Goal:** the cost and abuse bounds ADR104 D11 requires before Render's sandbox public URLs open to every workspace. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Meter bytes served through public sandbox URLs per workspace and fold them into `SandboxWorkspaceEgressHigh` | 1h15m | w22/m937/t006 |
| [t002](t002.md) | A platform ceiling on the edge's connections, with 503 and `Retry-After` past it, and no per-workspace cap | 1h | w22/m937/t006 |
| [t003](t003.md) | Operator kill switch: stop one sandbox's or one workspace's public URLs for abuse, audited, with a runbook | 1h | w22/m937/t006 |
| [t004](t004.md) | Adversarial review of the public path before w22/m939 turns it on | 1h15m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 20m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h30m**.

## Definition of done

1. promtool cases show the sandbox egress alert firing on bytes served through public URLs alone; on dev-N a 50 MiB response appears in `bex_sandbox_port_bytes_total`.
2. A load test past the edge's ceiling gets 503 with `Retry-After` while another sandbox's URL keeps serving; no per-workspace cap exists.
3. On dev-N an operator hold takes one sandbox's URLs offline within 10 s with an audit row, and clearing it restores them.
4. The adversarial review is recorded, and each finding is fixed with a regression test or filed.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-10), verified the same day, item 3.
- **Goal linkage:** [ADR104](../../../docs/ADR104-sandbox-render-parity.md) D11: "Render's own numbers are not a substitute for bex's cost and abuse controls, so the following are requirements for the milestones that ship these rows"; Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** public sandbox URLs cannot cost bex unseen bandwidth, starve the shared edge or stay online after abuse, and the path has been attacked before customers use it.
- **Why now:** w22/m939 opens the URLs to every workspace and depends on this; the egress meter cannot see proxied responses (`egressmeter/meter.go` excludes pod CIDRs and node addresses).
- **Render parity task:** omitted. Everything here is operator-internal: no REST, GraphQL, MCP or dashboard change, and no tenant-visible limit beyond a platform ceiling.
