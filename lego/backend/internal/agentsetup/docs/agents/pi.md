# Pi + bex: Deploy and manage your bex apps from Pi.

[Pi](https://pi.dev) uses the bex Pi package to add bex skills and hosted MCP tools for services, deploys, logs, metrics, and databases.

## Setup contract

- Preferred setup method: bex Pi package
- Preferred setup command: `pi install https://github.com/bex-co/bex`
- MCP provided by: bex Pi package
- Config file: `~/.pi/agent/settings.json`
- Manual OAuth command: `/mcp-auth bex`
- API key fallback command: `Set BEX_API_KEY before starting Pi`
- API key environment variable: `BEX_API_KEY`
- Skills supported: Yes
- Skills command: `pi install https://github.com/bex-co/bex`
- Skills fallback command: `npx skills add bex-co/bex`
- Skills directory: `~/.pi/agent/git/github.com/bex-co/bex/plugins/pi/bex/skills/`
- Auth: OAuth
- Restart required: Yes
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://github.com/bex-co/bex/tree/main/plugins/pi/bex#auth)

## Quick start

1. _Install Pi and the bex package._

   ```shell
   npm install -g --ignore-scripts @earendil-works/pi-coding-agent
   pi install https://github.com/bex-co/bex
   ```

   Pi installs a git source whole, and `bex-co/bex` is a large repository: the first install clones about 1 GB.

2. _Restart Pi_ so it loads the package's skills and MCP adapter.

3. _Connect with OAuth_ from a Pi session:

   ```text
   /mcp-auth bex
   ```

   Approve the browser prompt. A single 401 before authentication is expected while the adapter initializes. In the session that ran `/mcp-auth bex`, ask the agent to reconnect with `mcp({ connect: "bex" })` before the first bex tool call.

4. _Verify the connection._ Ask Pi to run `list_workspaces`, choose a workspace if needed, then try _"Deploy this project to bex."_

## MCP and authentication

- MCP install command: `pi install https://github.com/bex-co/bex`
- MCP config file: `~/.pi/agent/settings.json`
- OAuth: Supported

The package owns its bex MCP connection, so Pi's generic `/mcp setup`, `/mcp enable`, and `/mcp disable` commands do not control it. It signs in with the public OAuth client ID `pi`. For CI or headless Linux without an unlocked credential store, set `BEX_API_KEY` before starting Pi instead of using OAuth.

See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for the full authentication reference and the [Pi package](https://github.com/bex-co/bex/tree/main/plugins/pi/bex) for update and removal instructions.

## Example prompts

- _Deploy:_ Deploy this project to bex and explain the Blueprint before applying it.
- _Debug:_ Check the latest failed deploy, fix the cause, and verify the next deploy.
- _Database:_ Create a bex Postgres database and connect it to this service with DATABASE_URL.
- _Status:_ Summarize the health, recent deploys, and error logs for my bex services.

## Common workflows

### Deploy from the terminal

- Ask Pi to inspect the repository and propose a `render.yaml` Blueprint.
- Review the services, databases, and environment variables.
- Apply the plan, then check the first deploy.

### Debug a failed deploy

- Ask Pi to fetch the latest failed deploy logs.
- Let it identify and fix the code, configuration, or environment issue.
- Verify the next deploy reaches a healthy state.

### Add a database

- Ask Pi to create a bex Postgres database.
- Store its internal connection string as `DATABASE_URL`.
- Add migrations to the service's pre-deploy command.
