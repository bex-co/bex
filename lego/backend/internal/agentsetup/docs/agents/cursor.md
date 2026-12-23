# Cursor + bex: Deploy and manage your bex apps from Cursor.

[Cursor](https://cursor.com/) can combine repository context with live bex service, deploy, log, metric, and database data.

## Setup contract

- Preferred setup method: Cursor plugin
- Preferred setup command: `git clone --depth 1 --filter=blob:none --sparse https://github.com/bex-co/bex /tmp/bex-plugin && git -C /tmp/bex-plugin sparse-checkout set plugins/cursor && mkdir -p ~/.cursor/plugins/local && cp -R /tmp/bex-plugin/plugins/cursor/bex ~/.cursor/plugins/local/bex; then Developer: Reload Window`
- MCP provided by: bex plugin
- Config file: `~/.cursor/mcp.json (global) or .cursor/mcp.json (project)`
- Manual OAuth command: `Add https://api.bex.co/mcp to ~/.cursor/mcp.json as "bex" with "auth": {"CLIENT_ID": "cursor"}, then click Connect`
- API key fallback config: `{"mcpServers":{"bex":{"url":"https://api.bex.co/mcp","headers":{"Authorization":"Bearer ${env:BEX_API_KEY}"}}}}`
- OAuth client ID: `cursor`
- API key environment variable: `BEX_API_KEY`
- Skills supported: Yes
- Skills command: `git clone --depth 1 --filter=blob:none --sparse https://github.com/bex-co/bex /tmp/bex-plugin && git -C /tmp/bex-plugin sparse-checkout set plugins/cursor && mkdir -p ~/.cursor/plugins/local && cp -R /tmp/bex-plugin/plugins/cursor/bex ~/.cursor/plugins/local/bex; then Developer: Reload Window`
- Skills fallback command: `npx skills add bex-co/skills`
- Skills directory: `Plugin-managed; ~/.cursor/skills/ for standalone skills`
- Auth: OAuth
- Restart required: Yes
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md)

## Quick start

1. _Install Cursor_ from [cursor.com](https://cursor.com/) and open your project.

2. _Install the bex plugin._ bex is not in Cursor's marketplace yet, so `/add-plugin bex` does not find it. Copy the plugin into Cursor's local plugin folder (a copy, not a symlink: Cursor skips a symlink that leaves that folder):

   ```shell
   git clone --depth 1 --filter=blob:none --sparse https://github.com/bex-co/bex /tmp/bex-plugin
   git -C /tmp/bex-plugin sparse-checkout set plugins/cursor
   mkdir -p ~/.cursor/plugins/local
   cp -R /tmp/bex-plugin/plugins/cursor/bex ~/.cursor/plugins/local/bex
   ```

   Then run _Developer: Reload Window_. The plugin includes bex skills, rules, commands, an assistant, and MCP configuration. On Teams and Enterprise, an admin can instead import `https://github.com/bex-co/bex` as a team marketplace.

3. _Connect with OAuth._ Open Cursor's MCP settings, select _Connect_ for bex, and approve the browser prompt (`cursor-agent mcp login bex` from the CLI). No bex API key is required.

4. _Verify the connection._ Ask Cursor to run `list_workspaces`, choose a workspace if needed, then try _"Deploy this project to bex and show me the Blueprint first."_

## MCP and authentication

- MCP install command: `Copy plugins/cursor/bex from bex-co/bex to ~/.cursor/plugins/local/bex`
- MCP config file: `~/.cursor/mcp.json`
- OAuth: Supported

The plugin configures `https://api.bex.co/mcp` with OAuth and the public client ID `cursor`. Without the plugin, add the same server to `~/.cursor/mcp.json` or a project-level `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "bex": {
      "url": "https://api.bex.co/mcp",
      "auth": {
        "CLIENT_ID": "cursor"
      }
    }
  }
}
```

For manual or non-interactive setup, Cursor can instead read a bearer token: replace `auth` with `"headers": {"Authorization": "Bearer ${env:BEX_API_KEY}"}`.

See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for manual configuration and the [bex plugin](https://github.com/bex-co/bex/tree/main/plugins/cursor/bex) for its bundled capabilities.

## Example prompts

- _Deploy:_ Deploy this project to bex and explain the Blueprint before applying it.
- _Debug:_ Check the latest failed deploy, fix the cause, and verify the next deploy.
- _Database:_ Create a bex Postgres database and connect it to this service with DATABASE_URL.
- _Status:_ Summarize the health, recent deploys, and error logs for my bex services.

## Common workflows

### Deploy from the editor

- Ask Cursor to inspect the repository and propose a `render.yaml` Blueprint.
- Review the services, databases, and environment variables.
- Apply the plan, then check the first deploy.

### Debug a failed deploy

- Ask Cursor to fetch the latest failed deploy logs.
- Let it identify and fix the code, configuration, or environment issue.
- Verify the next deploy reaches a healthy state.

### Update environment variables

- Ask Cursor to inspect the service's current environment variables.
- Review the proposed additions or changes without exposing secret values.
- Apply the update and confirm the service redeploys successfully.
