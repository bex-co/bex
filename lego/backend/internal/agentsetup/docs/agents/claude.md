# Claude Code + bex: Deploy and manage your bex apps from Claude Code.

[Claude Code](https://docs.anthropic.com/en/docs/claude-code) can combine local code changes with live bex service, deploy, log, metric, and database data.

## Setup contract

- Preferred setup method: Claude Code plugin
- Preferred setup command: `In Claude Code: /plugin marketplace add bex-co/bex; then /plugin install bex@bex-plugins`
- MCP provided by: bex plugin
- Config file: `~/.claude.json (manual fallback)`
- Manual OAuth command: `claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp`
- API key fallback command: `claude mcp add --transport http bex https://api.bex.co/mcp --header "Authorization: Bearer $BEX_API_KEY"`
- OAuth client ID: `claude`
- API key environment variable: `BEX_API_KEY`
- Skills supported: Yes
- Skills command: `In Claude Code: /plugin install bex@bex-plugins`
- Skills fallback command: `npx skills add bex-co/bex`
- Skills directory: `Plugin-managed; ~/.claude/skills/ for standalone skills`
- Auth: OAuth
- Restart required: No
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md)

## Quick start

1. _Install Claude Code_, then start it in your project.

   ```shell
   npm install -g @anthropic-ai/claude-code
   claude
   ```

2. _Install the bex plugin_ in Claude Code:

   ```text
   /plugin marketplace add bex-co/bex
   /plugin install bex@bex-plugins
   ```

   The plugin includes bex skills, commands, an assistant, and the hosted bex MCP server. `bex-co/bex` is a large repository; from a shell, a sparse checkout fetches only the plugin:

   ```shell
   claude plugin marketplace add bex-co/bex --sparse .claude-plugin plugins
   claude plugin install bex@bex-plugins
   ```

3. _Connect with OAuth._ The first time Claude uses a bex MCP tool, or from `/mcp`, approve the browser prompt. Claude Code names the plugin's server `plugin:bex:bex`, so the shell form is `claude mcp login plugin:bex:bex`. No bex API key is required.

4. _Verify the connection._ Ask Claude to run `list_workspaces`, choose a workspace if needed, then try _"Deploy this project to bex."_

## MCP and authentication

- MCP install command: `/plugin install bex@bex-plugins`
- OAuth: Supported

The plugin configures `https://api.bex.co/mcp` with the public OAuth client ID `claude`. For CI or another non-interactive environment, configure the server manually with `BEX_API_KEY`:

```shell
claude mcp add --transport http bex https://api.bex.co/mcp --header "Authorization: Bearer $BEX_API_KEY"
```

bex's tool list is large. If `claude mcp list` reports that the tools fetch timed out, start Claude Code with `MCP_TIMEOUT=120000`.

See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for the full authentication and troubleshooting reference, and the [bex plugin](https://github.com/bex-co/bex/tree/main/plugins/claude-code/bex) for what it bundles.

## Example prompts

- _Deploy:_ Deploy this project to bex and explain the Blueprint before applying it.
- _Debug:_ Check the latest failed deploy, fix the cause, and verify the next deploy.
- _Database:_ Create a bex Postgres database and connect it to this service with DATABASE_URL.
- _Status:_ Summarize the health, recent deploys, and error logs for my bex services.

## Common workflows

### Deploy a project

- Ask Claude to inspect the repository and propose a `render.yaml` Blueprint.
- Review the services, databases, and environment variables.
- Apply the plan, then check the first deploy and health endpoint.

### Debug a failed deploy

- Ask Claude to fetch the latest failed deploy logs.
- Let it identify and fix the code, configuration, or environment issue.
- Verify the next deploy reaches a healthy state.

### Add a database

- Ask Claude to create a bex Postgres database.
- Store its internal connection string as `DATABASE_URL`.
- Add migrations to the service's pre-deploy command.
