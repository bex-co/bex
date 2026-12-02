# OpenCode + bex: Deploy and manage your bex apps from OpenCode.

[OpenCode](https://opencode.ai/docs/) can combine repository context with bex skills and live infrastructure data from the hosted bex MCP server.

## Setup contract

- Preferred setup method: OpenCode config file
- Preferred setup command: `Merge the API key fallback config into ~/.config/opencode/opencode.json; then npx skills add bex-co/bex`
- MCP provided by: Config file
- Config file: `~/.config/opencode/opencode.json`
- API key fallback command: `Set BEX_API_KEY, then merge the API key fallback config into ~/.config/opencode/opencode.json`
- API key fallback config: `{"mcp":{"bex":{"type":"remote","url":"https://api.bex.co/mcp","enabled":true,"oauth":false,"headers":{"Authorization":"Bearer {env:BEX_API_KEY}"}}}}`
- API key environment variable: `BEX_API_KEY`
- Skills supported: Yes
- Skills command: `npx skills add bex-co/bex`
- Skills fallback command: `npx skills add bex-co/bex`
- Skills directory: `~/.config/opencode/skills/`
- Auth: API key
- Restart required: Yes
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md)

## Quick start

1. _Install OpenCode._

   ```shell
   curl -fsSL https://opencode.ai/install | bash
   ```

2. _Create a bex API key_ in your [account settings](https://dashboard.bex.co/settings#api-keys) and set it as `BEX_API_KEY`.

3. _Add the bex MCP server_ to `~/.config/opencode/opencode.json`, merged with the settings already there:

   ```json
   {
     "mcp": {
       "bex": {
         "type": "remote",
         "url": "https://api.bex.co/mcp",
         "enabled": true,
         "oauth": false,
         "headers": {
           "Authorization": "Bearer {env:BEX_API_KEY}"
         }
       }
     }
   }
   ```

4. _Install the bex skills._

   ```shell
   npx skills add bex-co/bex
   ```

5. _Restart OpenCode and verify._ Ask it to run `list_workspaces`, choose a workspace if needed, then try _"Deploy this project to bex."_

## MCP and authentication

- MCP install command: `Merge the API key fallback config into ~/.config/opencode/opencode.json`
- MCP config file: `~/.config/opencode/opencode.json`
- OAuth: Not supported yet

The config reads the API key from `BEX_API_KEY`. OpenCode's documented bex setup does not use OAuth, although the bex MCP server supports it for other clients.

See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for the full authentication reference.

## Example prompts

- _Deploy:_ Deploy this project to bex and explain the Blueprint before applying it.
- _Debug:_ Check the latest failed deploy, fix the cause, and verify the next deploy.
- _Database:_ Create a bex Postgres database and connect it to this service with DATABASE_URL.
- _Worker:_ Add a background worker and a bex Key Value queue to this project.

## Common workflows

### Deploy from the terminal

- Ask OpenCode to inspect the repository and propose a `render.yaml` Blueprint.
- Review the services, databases, and environment variables.
- Apply the plan, then check the first deploy.

### Debug a failed deploy

- Ask OpenCode to fetch the latest failed deploy logs.
- Let it identify and fix the code, configuration, or environment issue.
- Verify the next deploy reaches a healthy state.

### Add async processing

- Ask OpenCode to add a background worker service.
- Create a bex Key Value instance for the queue.
- Add graceful shutdown handling and verify the worker starts cleanly.
