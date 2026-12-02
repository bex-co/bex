# w4 · m632 — An agent told to set up bex follows `https://api.bex.co/agents.md`, as Render's agents follow `render.com/agents.md`

**Worker:** worker4 **Goal:** any coding agent given one URL can configure bex's MCP server and skills for itself and verify the connection, with a per-agent setup contract for Claude Code, Cursor, Codex, OpenCode, Pi, Claude Desktop and Codex Desktop. **Status:** blocked (t001–t003 and t005–t008 done; t004 waits for production to run `26ddc02ff5`, then t009)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Write `agents.md`, the seven setup contracts and `tasks.md` — **DONE** | 1h30m | w4/m743/t007, w4/m631/t005, w4/729 |
| [t002](done/t002.md) | bex-api serves them at `https://api.bex.co/agents.md` and `/agents/<tool>.md` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A test keeps the contracts true — **DONE** | 45m | t002 |
| [t004](t004.md) | Live: an agent sets bex up from `https://api.bex.co/agents.md` alone | 1h | t003 |
| [t005](done/t005.md) | File the bex.co pointer as a follow-up — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h35m**.

## Definition of done

`https://api.bex.co/agents.md`, the seven `https://api.bex.co/agents/<tool>.md` contracts and `/agents/tasks.md` answer 200 `text/markdown; charset=utf-8` without auth, mirror Render's procedure and field names with bex's values, and carry the configured MCP URL. A CI test fails when a contract names a skill, tool, plugin command or MCP URL bex does not have. A headless Claude Code given only the URL sets bex up and `list_workspaces` answers. The bex.co pointer is filed as a gated follow-up.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one more aspect of render parity for w4`, 2026-11-24 (the aspect: how a coding agent connects to bex, as Render's agent docs describe), each item re-verified by an independent agent on 2026-11-24/25 before filing; filed by `/pmx them all to w4` at `origin/main` `50a5ddfdfc`.
- **Evidence (verified 2026-11-24/25):** `render.com/llms.txt` "Start here" routes setup to `render.com/agents.md` (six steps) and seven `render.com/agents/*.md` setup contracts plus `render.com/agents/tasks.md`, all served as `text/markdown`. `bex.co/agents.md` answers 404; bex.co documents Claude Code, Cursor and headless clients but not Codex, OpenCode, Pi or the desktop apps, and has no procedure. No board item or doc covers it.
- **Goal linkage:** ADR008 AI-native (agents are first-class users); Render parity of the agent setup path.
- **Expected outcome:** an agent sets bex up from one URL, as it sets Render up.
- **Why now:** it ties w4/m629 (OAuth), w4/m631 (plugin) and w4/729 (`npx skills add`) into one entry point, so it comes after them.
- **Render parity:** included. The proposal's recommendation, not a user decision: serve from `api.bex.co` because the dashboard's `/agents/*` is taken by cloud-agent sessions and bex.co's source is unavailable (w21/blocked/008); Render serves its files from its marketing host, and the bex.co pointer is filed as a gated follow-up (t005).

## Parked 2026-12-02

t001–t003 and t005–t008 shipped in `26ddc02ff5`. bex-api serves `GET /agents.md`, `GET /agents/{claude,cursor,codex,opencode,pi,claude-desktop,codex-desktop}.md` and `GET /agents/tasks.md` without a credential as `text/markdown; charset=utf-8` (`lego/backend/internal/agentsetup`), rendered with the install's `BEX_OAUTH_RESOURCE` and `BEX_DASHBOARD_URL`. `TestAgentSetupContractsNameWhatBexShips` checks every MCP URL, tool, skill, plugin, marketplace, Pi source, client ID and `--tool` value against its source of truth, and `TestAgentSetupContractCheckCatchesDrift` shows each check fires. ADR025 § One URL for an agent, § OpenCode and § Codex Desktop; the ADR018 row "Agent setup from one URL" records differences (a)–(i), unsigned. Filed w4/788 (bex.co pointer, t005), w4/789, w4/790 and w4/791. Each task's `done/` file has the evidence; t005–t008 were done ahead of t004 because none needs the live run.

Choices made while implementing, each in its task file:

- The contracts carry Render's OAuth client ID field (`claude`, `cursor`, `codex`), where the milestone text predates w4/m743 and said bex has none (DCR).
- Cursor's preferred setup is the local plugin copy and Reload Window, so its `Restart required` is Yes; Codex's adds `codex mcp login bex`, since its plugin does not open the sign-in.
- OpenCode's preferred setup is merging the API-key config by hand and `npx skills add bex-co/bex`: bex has no OpenCode installer (w4/789).
- Each contract's Fallback reference is ADR025 on GitHub, because `bex.co/docs/mcp-server` is stale (w4/788).

**Gate:** pin must carry `26ddc02ff5`; nothing is needed from the user. **Next:** confirm `curl -s -o /dev/null -w '%{http_code} %{content_type}' https://api.bex.co/agents.md` answers `200 text/markdown; charset=utf-8` (and each `/agents/<tool>.md` and `/agents/tasks.md`), then run t004 as written (Claude Code from the URL with a minted QA key, OpenCode's config, revoke the key), update the ADR018 row's first sentence with the walk, then t009.
