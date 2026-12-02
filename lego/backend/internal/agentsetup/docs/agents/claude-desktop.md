# Claude Desktop + bex: Manage your bex apps from Claude Desktop.

[Claude Desktop](https://claude.ai/download) can use the hosted bex MCP server to inspect services, create supported resources, query databases, and read logs and metrics from chat.

## Setup contract

- Preferred setup method: Claude Desktop custom connector
- Preferred setup command: `Settings → Connectors → Add custom connector`
- MCP provided by: Custom connector
- Config file: `~/Library/Application Support/Claude/claude_desktop_config.json (macOS); %APPDATA%\Claude\claude_desktop_config.json (Windows) for API-key fallback`
- Manual OAuth command: `Add https://api.bex.co/mcp with OAuth client ID claude, then click Connect`
- API key fallback command: `Add an Authorization request header with a human-provided bex API key`
- OAuth client ID: `claude`
- API key environment variable: `BEX_API_KEY`
- Skills supported: No
- Auth: OAuth
- Restart required: Yes
- Verify: `list_workspaces`
- Fallback reference: [Full setup details](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md)

## Quick start

1. _Install Claude Desktop_ from [claude.ai/download](https://claude.ai/download).

2. _Add bex as a custom connector._ Open _Settings → Connectors → Add custom connector_ and enter:

   - Name: `bex`
   - Server URL: `https://api.bex.co/mcp`
   - OAuth Client ID: `claude` under _Advanced settings_

3. _Connect with OAuth._ Click _Add_, then _Connect_, sign in to bex and approve access in your browser. Restart Claude Desktop and open a new chat if the connector does not appear immediately.

4. _Verify the connection._ Ask Claude to run `list_workspaces`, choose a workspace if needed, then try _"Show the latest deploy status for each of my services."_

## MCP and authentication

- MCP install command: `Settings → Connectors → Add custom connector`
- OAuth: Supported

OAuth is the recommended setup and does not require a bex API key. To use an API key instead, add an `Authorization` request header with the value `Bearer <YOUR_API_KEY>` when you create the connector.

See the [MCP setup reference](https://raw.githubusercontent.com/bex-co/bex/main/docs/ADR025-connect-an-agent.md) for API-key alternatives. Claude Desktop does not read your local repository; use [Claude Code](https://api.bex.co/agents/claude.md) for repo-aware changes.

## Example prompts

- _Status:_ List my bex services and show the latest deploy status for each.
- _Database:_ Create a bex Postgres database and connect it to my web service.
- _Debug:_ Pull the latest error logs for my API service and summarize the likely cause.
- _Metrics:_ Summarize CPU, memory, and request latency for my web service this week.

## Common workflows

### Create a service

- Ask Claude to create a supported service from a public Git repository.
- Review the proposed plan and environment variables.
- Confirm the action, then check the first deploy.

### Create and query a database

- Ask Claude to create a bex Postgres database.
- Connect it to a service with `DATABASE_URL`.
- Run read-only SQL queries to inspect the data.

### Investigate an incident

- Ask Claude for recent error logs and service metrics.
- Have it summarize the likely cause and affected time range.
- Review the recommendation before applying supported changes.
