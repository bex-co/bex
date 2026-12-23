# Codex Desktop + bex: Deploy and manage your bex apps from Codex Desktop.

[Codex Desktop](https://developers.openai.com/codex/app/) is the Codex experience in the ChatGPT desktop app. The bex plugin gives it bex skills and live access to services, deploys, logs, metrics, and databases.

## Setup contract

- Preferred setup method: Codex Desktop plugin
- Preferred setup command: `With Codex CLI installed: codex plugin marketplace add bex-co/bex; then Plugins → bex → Install`
- MCP provided by: bex plugin
- Config file: `~/.codex/config.toml`
- Manual OAuth command: `With Codex CLI installed: codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex`
- API key fallback command: `With Codex CLI installed: codex mcp add bex --url https://api.bex.co/mcp --bearer-token-env-var BEX_API_KEY`
- OAuth client ID: `codex`
- API key environment variable: `BEX_API_KEY`
- Skills supported: Yes
- Skills command: `Plugins → bex → Install`
- Skills fallback command: `npx skills add bex-co/skills`
- Skills directory: `Plugin-managed; ~/.agents/skills/ for standalone skills`
- Auth: OAuth
- Restart required: No
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md)

## Quick start

1. _Install or update the ChatGPT desktop app_, then select _Codex_.

2. _Install the bex plugin._ bex is not in Codex's plugin library yet. With Codex CLI installed, add bex's marketplace with `codex plugin marketplace add bex-co/bex`, then open _Plugins_, select _bex_, and select _Install_.

3. _Connect with OAuth._ Approve the browser prompt when Codex asks you to sign in to bex (`codex mcp login bex` from Codex CLI). No bex API key is required.

4. _Verify the connection._ Ask Codex to run `list_workspaces`, choose a workspace if needed, then try _"Deploy this project to bex."_

## MCP and authentication

- MCP install command: `Plugins → bex → Install`
- MCP config file: `~/.codex/config.toml`
- OAuth: Supported

The plugin provides `https://api.bex.co/mcp` with the public OAuth client ID `codex`. Codex Desktop and Codex CLI share `~/.codex/config.toml`, so a marketplace or manual MCP configuration added in one is available in both clients.

See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for manual and API-key alternatives. Use the [Codex CLI guide](https://api.bex.co/agents/codex.md) for terminal-only setup.

## Example prompts

- _Deploy:_ Deploy this project to bex and explain the Blueprint before applying it.
- _Debug:_ Check the latest failed deploy, fix the cause, and verify the next deploy.
- _Database:_ Create a bex Postgres database and connect it to this service with DATABASE_URL.
- _Status:_ Summarize the health, recent deploys, and error logs for my bex services.

## Common workflows

### Deploy a project

- Ask Codex to inspect the repository and propose a `render.yaml` Blueprint.
- Review the services, databases, and environment variables.
- Apply the plan, then check the first deploy.

### Debug a failed deploy

- Ask Codex to fetch the latest failed deploy logs.
- Let it identify and fix the code, configuration, or environment issue.
- Verify the next deploy reaches a healthy state.

### Add a database

- Ask Codex to create a bex Postgres database.
- Store its internal connection string as `DATABASE_URL`.
- Add migrations to the service's pre-deploy command.
