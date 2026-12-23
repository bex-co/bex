# Codex CLI + bex: Deploy and manage your bex apps from Codex CLI.

[Codex CLI](https://developers.openai.com/codex/) can combine local code changes with live bex service, deploy, log, metric, and database data from your terminal.

## Setup contract

- Preferred setup method: Codex plugin
- Preferred setup command: `codex plugin marketplace add bex-co/bex; then codex plugin add bex@bex-plugins; then codex mcp login bex`
- MCP provided by: bex plugin
- Config file: `~/.codex/config.toml`
- Manual OAuth command: `codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex`
- API key fallback command: `codex mcp add bex --url https://api.bex.co/mcp --bearer-token-env-var BEX_API_KEY`
- OAuth client ID: `codex`
- API key environment variable: `BEX_API_KEY`
- Skills supported: Yes
- Skills command: `codex plugin add bex@bex-plugins`
- Skills fallback command: `npx skills add bex-co/skills`
- Skills directory: `Plugin-managed; ~/.agents/skills/ for standalone skills`
- Auth: OAuth
- Restart required: No
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md)

## Quick start

1. _Install and start Codex CLI._

   ```shell
   npm install -g @openai/codex
   codex
   ```

2. _Install the bex plugin._ bex is not in Codex's plugin library yet, so add bex's marketplace first, then install the plugin from a shell or from `/plugins`:

   ```shell
   codex plugin marketplace add bex-co/bex
   codex plugin add bex@bex-plugins
   ```

   `bex-co/bex` is a large repository; `codex plugin marketplace add bex-co/bex --sparse .agents/plugins --sparse plugins/codex` fetches only the marketplace and the plugin. The plugin includes bex skills and the hosted bex MCP server.

3. _Connect with OAuth._ Run `codex mcp login bex` and approve the browser prompt. Until you do, Codex warns at startup that the bex MCP server is not logged in and lists no bex tools. No bex API key is required.

4. _Verify the connection._ Ask Codex to run `list_workspaces`, choose a workspace if needed, then try _"Deploy this project to bex."_

## MCP and authentication

- MCP install command: `codex plugin add bex@bex-plugins`
- MCP config file: `~/.codex/config.toml`
- OAuth: Supported

The plugin provides the bex MCP server with OAuth and the public client ID `codex`. Without the plugin, add the server manually:

```shell
codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex
codex mcp login bex
```

For CI, set `BEX_API_KEY` and use `--bearer-token-env-var BEX_API_KEY` instead. See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for the full configuration reference and the [bex plugin](https://github.com/bex-co/bex/tree/main/plugins/codex/bex) for plugin details.

## Example prompts

- _Deploy:_ Deploy this project to bex and explain the Blueprint before applying it.
- _Debug:_ Check the latest failed deploy, fix the cause, and verify the next deploy.
- _Database:_ Create a bex Postgres database and connect it to this service with DATABASE_URL.
- _Status:_ Summarize the health, recent deploys, and error logs for my bex services.

## Common workflows

### Deploy from a Blueprint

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
