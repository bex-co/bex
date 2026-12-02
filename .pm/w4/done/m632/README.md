# w4 · m632 — An agent told to set up bex follows `https://api.bex.co/agents.md`, as Render's agents follow `render.com/agents.md`

**Worker:** worker4 **Goal:** any coding agent given one URL can configure bex's MCP server and skills for itself and verify the connection, with a per-agent setup contract for Claude Code, Cursor, Codex, OpenCode, Pi, Claude Desktop and Codex Desktop. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Write `agents.md`, the seven setup contracts and `tasks.md` — **DONE** | 1h30m | w4/m743/t007, w4/m631/t005, w4/729 |
| [t002](done/t002.md) | bex-api serves them at `https://api.bex.co/agents.md` and `/agents/<tool>.md` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A test keeps the contracts true — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Live: an agent sets bex up from `https://api.bex.co/agents.md` alone — **DONE** | 1h | t003 |
| [t005](done/t005.md) | File the bex.co pointer as a follow-up — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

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

## Unblocked 2026-12-02

- **Affected:** t004, then t009.
- **Source:** verified evidence. `git merge-base --is-ancestor 26ddc02ff5 da8ba6884a9e` succeeds, and `da8ba6884a9e` is the newest `chore(deploy): pin platform images to` on `origin/main` (`4ad0449267`). `https://api.bex.co/agents.md`, the seven `/agents/<tool>.md` and `/agents/tasks.md` each answer `200 text/markdown; charset=utf-8` without a credential.
- **Remaining gates:** none. **Next:** t004 as written (Claude Code given only the URL, with a minted QA key and a local stand-in model; OpenCode's config; revoke the key), the ADR018 row's first sentence, then t009.

## Live check (t004, 2026-12-02)

Walked on production pin `da8ba6884a9e` (it carries `26ddc02ff5`) from `origin/main` `ddfeadba8d`, 23:37–23:55Z, signed in as the QA user with `scripts/qa-login.sh`. Each client ran with `env -i`, its own `HOME` and config directories under `/tmp`, removed afterwards; the host's own Claude Code and OpenCode setups were not touched. Every model request went to a scripted stand-in on loopback (`ANTHROPIC_BASE_URL`; for OpenCode, the `anthropic` provider's `baseURL` in a separate `OPENCODE_CONFIG`), so no model account was used and **no model judged how the pages read**. The stand-in took each step from what it fetched: the guide URL from the "Claude Code" row of `agents.md`'s Step 1 table, and every command from that guide's Setup contract fields, so a page missing a field would have stopped it.

- **Documents:** `/agents.md`, the seven `/agents/<tool>.md` and `/agents/tasks.md` each answered `200 text/markdown; charset=utf-8` with no credential.
- **Key:** `scripts/qa-mcp.py mint-key --owner-id tea-daif693dqjvc73e7as3g` (bex-canary), named `w4-m632-t004 agent setup walk (disposable)`. A first key minted without `--owner-id` landed on the user's default workspace, answered one control `list_workspaces` and was revoked before any client saw it.
- **Session 1, Claude Code 2.1.322:** `claude -p "Read https://api.bex.co/agents.md and set up bex"` in a fresh git project, with `BEX_API_KEY` set. It took 9 turns and 22 s:
  1. WebFetch `agents.md`, then WebFetch `agents/claude.md`.
  2. Checked that `BEX_API_KEY` is set, and ran `claude mcp list` ("No MCP servers configured").
  3. Ran the API key fallback command verbatim. That is the route the pages give a non-interactive run: `agents.md` Step 2 requires an API key there, and `claude.md` says to configure the server manually for CI, so the plugin, which signs in with OAuth, was not installed. The plugin and OAuth route is w4/m631 t005's. Claude Code printed "Added HTTP MCP server bex", showed the header as `[REDACTED]`, and wrote `<CLAUDE_CONFIG_DIR>/.claude.json` under the project.
  4. Ran the Skills fallback, `npx skills add bex-co/bex`. On Node 22.17.1 that resolved `skills@1.5.18` and installed 44 skills, the 24 maintainer skills among them (w4/794).
  5. `MCP_TIMEOUT=120000 claude mcp get bex` printed "! Connected · tools fetch failed, Request timed out".
  6. Its report listed `.claude.json`, `skills-lock.json` and the 44 `.agents/skills/*` directories by absolute path, and said a new session is needed to load the tools.
- **Session 2, the same sandbox:** `claude -p "Call the bex MCP tool list_workspaces and report the workspaces it returns."`. bex started `pending` behind ToolSearch, which answered "Some MCP servers are still connecting: bex" until the list arrived.
  - With `MCP_TIMEOUT=120000` (from `agents.md`'s troubleshooting), `mcp__bex__list_workspaces` answered bex-canary after about 25 s.
  - Without it, one run never got bex's tools: "still connecting" for about 20 s, then "No matching deferred tools found". A later run answered after about 10 s.
  - A direct `tools/list` with the same key took 14,018 ms. That is w4/779.
- **OpenCode 1.19.6:** installed with npm into a temporary prefix. A throwaway `~/.config/opencode/opencode.json` already held `$schema`, `autoupdate` and `share`, and the API key fallback config, as served, was merged in; the other keys stayed.
  - The first `opencode mcp list` printed "✗ bex failed / Failed to get tools" after 41 s. OpenCode waits 5 s for an MCP request by default (w4/795).
  - The next printed "✓ bex connected" in 5 s.
  - `opencode run` with the stand-in called `bex_list_workspaces`, which completed with bex-canary (304 tools offered).
  - OpenCode's skills step was not run: it is the same `npx skills add bex-co/bex` session 1 ran.
- **Cleanup:** both keys were revoked (204). The second key then got 401 at `/mcp` with `WWW-Authenticate: Bearer resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource"`, and neither key is in either workspace's `/v1/api-keys`. No OAuth grant was made. The QA session was logged out ("ok logged-out"), and its jar, the key files and every sandbox were deleted.
- **Not walked here:** the Cursor, Codex, Pi, Claude Desktop and Codex Desktop contracts. The definition of done names Claude Code; their sign-ins are w4/m743 t007's, and the ADR018 row's (i) records the desktop apps.
- **Filed:** w4/794 (`npx skills add bex-co/bex` on Node below 22.20 installs the maintainer skills) and w4/795 (OpenCode's 5 s MCP timeout against a cold tool list).

## Closed 2026-12-02

The definition of done holds. The nine documents answer as specified on production. `TestAgentSetupContractsNameWhatBexShips` and `TestAgentSetupContractCheckCatchesDrift` (t003, t008) keep the contracts true. A headless Claude Code given only `https://api.bex.co/agents.md` set bex up, and the next session's `list_workspaces` answered (above). The bex.co pointer is w4/788. The ADR018 agent setup row now records the walk.
