# w22 · m1216 — Every repository a session or automation uses has a snapshot, so the agent's first model request comes within 15 s of its sandbox running

**Worker:** worker22 **Goal:** a session's sandbox boots from a clone-only snapshot of its repository and only pulls the latest code, as Devin's sessions boot from the latest successful build's snapshot, so the agent starts about 25 s sooner on every turn than the clone [w22/m1172](../blocked/m1172/README.md) left. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Measure where the clone's 38 s goes and what a boot from a build image costs | 1h | — |
| [t002](t002.md) | Design: amend ADR111 so every repository a session or automation uses gets a clone-only build that survives an agent image change | 1h | t001 |
| [t003](t003.md) | A repository with no setup steps, or no environment, builds and its sessions boot from the build | 1h30m | t002 |
| [t004](t004.md) | A snapshot stays bootable when the agent image changes | 1h30m | t002 |
| [t005](t005.md) | The driver's clone-only build and snapshot boot, and a boot metric that tells them from a clone | 45m | t002 |
| [t006](t006.md) | REST, GraphQL, MCP and the dashboard show every such repository's build | 1h15m | t003 |
| [t007](t007.md) | Production: 7 days of boots from snapshots | 45m | t003, t004, t005, t006 |
| [t008](t008.md) | Devin parity | 30m | t003, t004, t005, t006 |
| [t009](t009.md) | Simplify | 15m | t008 |
| [t010](t010.md) | Test coverage | 45m | t008 |
| [t011](t011.md) | Closeout | 10m | t007, t009, t010 |

Total: **11 tasks, ~9h25m**.

## Definition of done

1. Tests: a repository a session or automation used, with no setup steps or no environment at all, gets a clone-only build on first use, on Build now and on the daily refresh; the next session on it boots from that build and starts from the latest code; and after an agent image change the next session still boots from a snapshot. [ADR111](../../../docs/ADR111-agent-repo-environment-snapshots.md) D3, D4 and its Not adopted list say so, and its **Status:** line names this milestone.
2. On production, over the 7 days after bex-api and the agent image first run a pin carrying t003 to t005: sandbox running → first model request has a p50 of at most 15 s on the larger repository sessions use (now 40.2 s), and prompt accepted → first model request a p50 of at most 20 s (now 43.6 s), so the snapshot's pull does not move the wait in front of sandbox running.
3. Over the same 7 days, every turn on a repository whose current environment version has a successful build boots from a snapshot, through every agent image change in the window, and t007 names each turn that did not and why.
4. Agent settings → Repository environments, REST, GraphQL and MCP show each such repository's newest build (status, time, log) and Build now, as Devin shows a repository's snapshot, with or without setup steps.

## Source + Goal linkage

- **Source:** promoted from [w22/116](../done/116.md), 2026-12-22, which [w22/m1172](../blocked/m1172/README.md) t004 filed under its follow-up rule (sandbox running → first model request above 15 s at p50). Each pointer below was checked at `1b3c9fe4d8`.
- **Evidence (production, 2026-12-20T07:00Z to 2026-12-22T10:08Z, 91 turns; w22/m1172's unblock record of 2026-12-22):** sandbox running → first model request p50 40.2 s and p90 43.1 s on the larger repository (64 turns), 26.4 s on the smaller (17). `bex_agent_session_boot_seconds`: `clone` mean 38.0 s over 90 boots, `checkout` 1.8 s, `setup` 0.05 s, `first_model_request` 1.07 s. The clone is the boot. The same blobless clone takes 10.4 s on 2 CPUs from a local server; since `db5fc041e7` sessions clone with `blob:limit=1m`, 17.4 s locally, which is above 15 s before any network: no fix to the proxy or the clone reaches this milestone's target alone.
- **Why no snapshot helps today:**
  - A build needs setup steps. `QueueAgentRepoEnvironmentBuild` refuses an environment with none (`lego/backend/internal/store/agent_repo_environment_builds.go:170`, `AGENT_REPO_ENVIRONMENT_NOTHING_TO_BUILD` at `lego/backend/internal/agentsessions/repo_environment_builds.go:271`), the daily refresh lists only environments with setup steps (`agent_repo_environment_builds.go:605`), and `prebuiltImage` boots none without them (`repo_environment_builds.go:332`). A repository with no environment row has no build at all. 0 of 900 sessions in 30 days booted from a snapshot.
  - A build is refused once the agent image changes (ADR111 D4), and production builds a new agent image on every deploy: 10 pins from 2026-12-20 to 2026-12-22. The refresh rebuilds an older agent image's build only once it is `buildImageSettle` (1 h) old and in the repository's 20-minute slot of a 2-hour spread (`lego/backend/internal/agentsessions/repo_environment_builder.go:57-69,193-195`), so each deploy would send sessions back to cloning for 1 to 3 hours. Definition of done point 3 holds only once that is solved (t004).
- **How Devin does it:** every session boots from the latest successful build's snapshot of its repositories, and a build runs when a repository is added, not only when a blueprint has steps; at session start "the latest code is pulled" ([ADR111](../../../docs/ADR111-agent-repo-environment-snapshots.md) Context, quoting [Blueprints § Builds and sessions](https://docs.devin.ai/onboard-devin/environment/blueprints), checked 2026-11-14; t002 checks it again).
- **Goal linkage:** pillar 5, [ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md) and [ADR111](../../../docs/ADR111-agent-repo-environment-snapshots.md). Every turn of every session waits for the clone before the agent does anything.
- **Expected outcome:** the agent's first model request comes within 15 s of its sandbox running on the larger repository, and each repository's snapshot is visible and rebuildable from Agent settings, the API and MCP.
- **Why now:** w22/m1172's definition of done point 2 (p50 ≤ 30 s) cannot hold with the clone alone; it needs this milestone or the user's acceptance of ~40 s through `/unblock w22`. The build pipeline, the prebuilt boot and the surfaces exist since w9-routine/m407; what is missing is a build for repositories with no setup steps and a snapshot that outlives a deploy.
- **Devin parity included (t008):** the environment's REST, GraphQL and MCP fields and the dashboard change (a build for a repository with no setup steps or no environment, Build now no longer refused for it), and for agent sessions the reference product is Devin.
