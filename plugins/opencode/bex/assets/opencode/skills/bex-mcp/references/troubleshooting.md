# bex MCP Troubleshooting

## Connection Errors

### "MCP server not found" or tool not available

**Cause:** MCP server not configured in the AI tool.

**Fix:** Follow the current setup and verification workflow in [bex-access.md](bex-access.md).

### "Connection refused" or timeout

**Cause:** Network issue or incorrect URL.

**Fix:** Confirm the endpoint is `https://api.bex.co/mcp` (streamable HTTP) using [bex-access.md](bex-access.md), check internet connectivity, and account for corporate firewalls that might block MCP connections.

### "Transport error" or "SSE not supported"

**Cause:** Using the wrong transport or URL.

**Fix:** Reconfigure the client for streamable HTTP from the current MCP documentation fetched through [bex-access.md](bex-access.md).

## Authentication Errors

### "Unauthorized" or 401

**Cause:** OAuth sign-in not completed or expired, or a missing, mistyped, or revoked API key. The bearer token must be the whole key, the one string that starts with `bex_`; the key's secret alone is refused.

**Fix:** For OAuth, sign in again (`/mcp` in Claude Code, or `claude mcp login bex`, `claude mcp login plugin:bex:bex` with bex's plugin; **Connect** in Cursor's MCP settings, or `cursor-agent mcp login bex`; `codex mcp login bex` with bex's plugin or a `--oauth-client-id codex` setup; **MCP: List Servers** in VS Code; **Authenticate** in Zed's MCP server settings). For an API-key setup, check the configured header or environment variable against [bex-access.md](bex-access.md), restart the client, and verify with `list_services()`. If the key was revoked or lost, create a new one in the bex dashboard (**Settings → API Keys**) and replace the configured bearer token.

### "Forbidden" or 403

**Cause:** The signed-in account or API key doesn't have access to the requested resource, or wrong workspace.

**Fix:** Verify the intended workspace and confirm that the authenticated account has access to it, following [bex-access.md](bex-access.md).

## Tool-Specific Issues

Use the current client-specific setup instructions fetched through [bex-access.md](bex-access.md). Also check these local failure modes:

### Cursor

- Config file: `~/.cursor/mcp.json`
- Must be valid JSON (no trailing commas)
- Restart Cursor fully after config changes (not just reload window)
- If multiple MCP servers are configured, ensure the `bex` key is unique

### Claude Code

- Confirm the configured server appears in the client's MCP server list.
- Replace a stale setup with `claude mcp remove bex`, then re-add it with the setup command in `SKILL.md`.

### Codex

- If the MCP configuration reads its token from an environment variable, it must be set in the shell or environment where Codex starts.
- Restart Codex after changing its MCP configuration or credential environment.
- If Codex reports "Dynamic client registration not supported", the server was added without a client ID; re-add it with `--oauth-client-id codex` as in `SKILL.md`.

### VS Code

- If starting bex fails with "Cannot start an MCP server before the session runtime has been created", choose **Show locally configured servers…** in **MCP: List Servers** and start it there.
- If VS Code reports "Dynamic Client Registration not supported", the server has no client ID; add `"oauth": {"clientId": "vscode"}` as in `SKILL.md`.

### Zed

- If Zed reports "Authorization server supports neither CIMD nor DCR", the server has no client ID; add the `oauth` block from `SKILL.md`.
- If Zed says "A client secret is required to connect this server", add `"client_secret": ""` beside `client_id`.

## Workspace Issues

### "No workspace selected"

**Cause:** The call named no `workspaceId` and the account can reach more than one workspace. bex runs a call without `workspaceId` only for an account with a single workspace; it never picks one of several.

**Fix:** Follow the workspace workflow in [bex-access.md](bex-access.md): call `list_workspaces()`, ask the user which workspace to use, and retry the call with its ID as `workspaceId`.

### Operations return empty results

**Cause:** The workspace has no services, or the call named another workspace.

**Fix:** Call `list_workspaces()` to find the intended workspace and pass its ID as `workspaceId` on the call. Verify credential access before concluding that no resources exist.

## MCP vs CLI Fallback

Use the supported fallback selection in [bex-access.md](bex-access.md), then inspect the current CLI or MCP capability surface instead of relying on a fixed comparison table.
