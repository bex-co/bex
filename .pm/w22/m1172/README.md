# w22 · m1172 — An agent session's sandbox clones without file contents, so its first model request comes about 40 s sooner

**Worker:** worker22 **Goal:** the agent starts working about half a minute sooner on every turn: the driver clones history without file contents and reads the delivery baseline from the clone, and the boot is timed by phase so the next step is chosen from data. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The driver clones with `--filter=blob:none`, falling back to a full clone when the remote refuses a filter | 2h | — |
| [t002](t002.md) | The delivery baseline comes from the clone's own refs instead of 2–3 `ls-remote` calls | 1h | t001 |
| [t003](t003.md) | `bex_agent_session_boot_seconds{phase}` times the clone, the checkout, setup and the first model request | 1h | — |
| [t004](t004.md) | Production before and after: time to the first model request, and git credential mints per turn | 45m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h50m**.

## Definition of done

1. Driver tests: the first clone passes `--filter=blob:none` and falls back to a full clone when the remote refuses it, and a fresh clone's dispatch runs no `ls-remote`.
2. On production, over the 7 days after the pin and the agent image that carry t001 to t003: sandbox running → first model request has a p50 of at most 30 s and a p90 of at most 40 s on the larger repository sessions use (before: 66 s and 71.2 s), and prompt accepted → first model request has a p50 of at most 35 s (before: 69 s).
3. Over the same 7 days, git credential mints per turn are no higher than before (about 31), and `bex_agent_session_boot_seconds` has a sample for every phase of every turn.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 1. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 7 days to 2026-12-15T02:30Z, 259 turns, 233 of them first turns):**
  - Prompt accepted → sandbox running and the turn started: 4.2 s at p50, 6.0 s at p90.
  - Sandbox running → first model request: **64.4 s at p50, 71.2 s at p90**; 66 s for the larger of the two repositories in use, 31 s for the smaller.
  - In one dispatch at 02:00Z, git credential mints show the clone starting about 8 s after the sandbox ran, pod CPU stayed at 2 to 3 cores until about 65 s, and the first model call came at about 70 s.
  - Every turn gets a fresh sandbox, so later turns pay it again (64 to 68 s).
  - 0 of 900 sessions in 30 days booted from a snapshot. ADR111 builds one only for a repository environment with setup steps (D3, `lego/backend/internal/agentsessions/repo_environment_builds.go`), production has none, and a snapshot is refused once the agent image changes, which it does on every deploy.
  - `git-setup.ts` runs a plain `git clone`, then 2 to 3 `ls-remote` calls for the delivery baseline, each a token mint (p50 0.38 s).
- **How Devin does it:** Devin builds a snapshot when a repository is added and only pulls the latest code at session start ([ADR111](../../../docs/ADR111-agent-repo-environment-snapshots.md) quotes its documentation).
- **Goal linkage:** pillar 5, [ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md). Every turn of every session waits for this before the agent does anything.
- **Expected outcome:** the agent starts about 35 to 40 s sooner on every turn, and the boot is timed by phase.
- **Why now:** it is the largest avoidable wait on the agent path, paid on every turn, and the fix is local to the driver.
- **Follow-up, filed only after t004 measures:** if sandbox running → first model request stays above 15 s at p50, file a clone-only snapshot for every repository a session or automation uses, rebuilt when the agent image changes, as Devin does. That amends ADR111 D3, which refuses Build now with `AGENT_REPO_ENVIRONMENT_NOTHING_TO_BUILD`, and touches REST, GraphQL, MCP and the dashboard, so it is its own milestone with a Devin parity task.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. For agent sessions the reference is Devin, and a user sees only that the agent starts sooner.
- **Not filed (2026-12-14):** reusing one GitHub token for a session's git requests (about 31 mints a turn, 0.38 s each) changes a security mechanism and needs the user's decision first. t002 removes two or three mints per dispatch without one.
