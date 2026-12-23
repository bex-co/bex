---
name: bex-mcp
description: >-
  Connects and configures the bex MCP server for AI coding tools—setup per
  tool (Claude Code, Cursor, Codex, VS Code, Zed), authentication, workspace selection,
  capability discovery, and troubleshooting. Use when MCP is not configured, list_services()
  fails, the user asks about bex MCP setup, or an action skill needs MCP
  but it's not connected yet.
  Trigger terms: MCP, bex MCP, list_services, MCP setup, MCP server,
  OAuth, API key, Bearer token, api.bex.co/mcp, workspace selection.
  Don't use for bex CLI install or auth (use bex-cli), other vendors'
  MCP servers, or bex actions when MCP is already connected and a
  task-specific bex skill applies.
license: MIT
compatibility: bex MCP server (hosted at api.bex.co/mcp)
metadata:
  author: bex
  version: "1.2.0"
  category: operations
---

# bex MCP Server

The bex MCP server lets AI coding tools manage bex resources directly. Its tools follow Render's MCP server, so the same tool names work. This skill covers **setup**, **authentication**, **workspace selection**, **capability discovery**, and **troubleshooting**.

Action skills (bex-deploy, bex-debug, bex-monitor) use MCP tools for their workflows. If MCP is not connected, use the bex CLI when it can complete the task, or set up MCP using this skill.

Before configuring, troubleshooting, or using bex MCP, read `references/bex-access.md` for the current server, authentication, workspace, capability-discovery, and fallback workflow.

## When to Use

- `list_services()` fails or MCP tools are unavailable
- First-time bex MCP setup for any AI tool
- User asks how to connect their AI tool to bex
- Switching workspaces or troubleshooting auth errors
- Discovering which MCP tools exist and what they do

## Current Setup and Capabilities

Follow `references/bex-access.md` to fetch the current MCP documentation, configure the client, verify read-only access, select the intended workspace, and inspect the tools actually available. Do not rely on a memorized tool catalog.

If the user has not identified their AI tool, ask which tool they use before giving client-specific setup instructions. Prefer the browser-based OAuth sign-in when the client supports MCP's authorization discovery: no credential is stored in its configuration.

### Claude Code

```bash
claude mcp add --transport http --client-id claude bex https://api.bex.co/mcp
```

Claude Code discovers bex's OAuth server from the endpoint's 401 and signs in with the public client ID `claude`, as for Render. Sign in from a session with `/mcp`, or ahead of time with `claude mcp login bex` (`claude mcp login plugin:bex:bex` when the server came from bex's Claude Code plugin, which configures it already); both open the bex dashboard login in a browser. Verify with `list_services()`. To replace a stale configuration, run `claude mcp remove bex` before adding it again.

For a headless Claude Code, pass a bex API key (see `references/bex-access.md`) as the bearer token instead:

```bash
claude mcp add --transport http bex https://api.bex.co/mcp --header "Authorization: Bearer ${BEX_API_KEY}"
```

### Cursor

Cursor signs in with the public client ID `cursor`, as for Render. bex's Cursor plugin configures the server already; without it, add this to `~/.cursor/mcp.json` (or a project's `.cursor/mcp.json`):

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

Select **Connect** for bex in Cursor's MCP settings, or run `cursor-agent mcp login bex` from the CLI; both open the bex dashboard login in a browser, and no API key is needed. Verify with `list_services()`.

For a headless Cursor, replace `auth` with a bex API key (see `references/bex-access.md`) as the bearer token, where `BEX_API_KEY` holds the key, and restart Cursor:

```json
{
  "mcpServers": {
    "bex": {
      "url": "https://api.bex.co/mcp",
      "headers": {
        "Authorization": "Bearer ${env:BEX_API_KEY}"
      }
    }
  }
}
```

### Codex

Codex signs in with the public client ID `codex`, as for Render. bex's Codex plugin configures the server already; without it, add the server with the client ID:

```shell
codex mcp add bex --url https://api.bex.co/mcp --oauth-client-id codex
```

Then sign in with `codex mcp login bex`, which opens the bex dashboard login in a browser, and no API key is needed. Verify with `list_services()`.

For a headless Codex, or for CI, send a bex API key (see `references/bex-access.md`) as the bearer instead, where `BEX_API_KEY` holds the key:

```shell
codex mcp add bex --url https://api.bex.co/mcp --bearer-token-env-var BEX_API_KEY
```

### VS Code

VS Code signs in with bex's public client ID `vscode`. Add this to `.vscode/mcp.json` in the workspace, or to the user `mcp.json`:

```json
{
  "servers": {
    "bex": {
      "type": "http",
      "url": "https://api.bex.co/mcp",
      "oauth": {
        "clientId": "vscode"
      }
    }
  }
}
```

Run **MCP: List Servers** (choose **Show locally configured servers…** if the list offers it), start **bex**, and choose **Allow** when VS Code asks to authenticate; the bex dashboard login opens in a browser, and no API key is needed. Verify with `list_services()`.

### Zed

Zed signs in with bex's public client ID `zed`. Add this to Zed's `settings.json`:

```json
{
  "context_servers": {
    "bex": {
      "url": "https://api.bex.co/mcp",
      "oauth": {
        "client_id": "zed",
        "client_secret": ""
      }
    }
  }
}
```

Keep the empty `client_secret`: the client is public and has no secret, but Zed asks for one when the key is missing. Then select **Authenticate** for bex in Settings → AI → MCP Servers, which opens the bex dashboard login in a browser. Verify with `list_services()`.

### Other clients

Follow the current OAuth or API-key configuration fetched through `references/bex-access.md`. If the configuration reads its bearer token from an environment variable, that variable must be set where the client starts; restart the client after changing it.

### Empty results and workspace selection

If `list_services()` connects successfully but returns no services, check the call's `workspaceId`. Use `list_workspaces()` if the intended workspace has not been confirmed, then pass that ID explicitly on related resource calls. Implicit session selection is deprecated: a call without `workspaceId` and no session selection runs only for an account with a single workspace. Also verify that the signed-in account or API key has access to the intended workspace. If API-key auth is configured, check that `BEX_API_KEY` is available where the client starts. Do not diagnose the server URL as the primary problem when the MCP call itself succeeds.

### Blueprint capabilities

Inspect the current tools for `create_blueprint`, `plan_blueprint`, `approve_blueprint`, `update_blueprint`, and `get_blueprint`; these are public-alpha capabilities. Use **bex-deploy** for their lifecycle and approval workflow. If these tools are absent, use a capable bex CLI (`bex ea blueprints`) or the bex dashboard instead of assuming all MCP clients expose the same tool set.

## Troubleshooting

See `references/troubleshooting.md` for connection errors, auth failures, timeout issues, and tool-specific quirks.

## References

| Document | Contents |
|----------|----------|
| `references/bex-access.md` | Current MCP and CLI access, authentication, workspace, capability-discovery, and authorization workflow |
| `references/troubleshooting.md` | Connection errors, auth failures, tool-specific issues, timeout handling |

## Related Skills

- **bex-deploy** — Deploy flows using MCP tools
- **bex-debug** — Debug failures using MCP logs and metrics
- **bex-monitor** — Monitor health using MCP metrics
- **bex-cli** — CLI alternative when MCP is unavailable

<!-- shared:documentation-retrieval -->
## Current documentation retrieval

bex implements Render's documented platform behavior, so this skill links Render's documentation as the reference for how a feature behaves, and bex's own documentation (`https://bex.co/docs`) for its CLI and MCP server. Read Render's pages for behavior only: operate through bex (`bex` CLI, `https://api.bex.co/mcp`, `https://dashboard.bex.co`), never through the Render CLI, MCP server or dashboard those pages mention. Where bex's behavior differs, bex's documentation wins.

Whenever this skill directs you to consult current documentation:

1. Retrieve the linked Markdown document directly with an available URL-fetching tool or HTTP client, such as `curl`. Do not substitute web-search summaries for the document.
2. Confirm that retrieval succeeded and returned the expected document, then read its contents. Saving a file or printing its path is not sufficient.
3. If the request fails or your tool cannot read the Markdown response, open and read the linked HTML version instead.
4. If neither version can be retrieved, disclose that the current reference is unavailable and follow any topic-specific fallback in the skill. Use bundled guidance only for stable constraints, and do not guess at changeable platform details.

When a task requires multiple references, apply this workflow to each one and distinguish the documents you verified from those that remain unavailable.
<!-- /shared:documentation-retrieval -->
