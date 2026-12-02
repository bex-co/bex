# bex plugin for Cursor

Deploy, debug, and monitor applications on [bex](https://bex.co) from Cursor, as Render's plugin does for Render. Installing it gives Cursor:

- `rules/`: bex's platform constraints and a `render.yaml` checklist;
- `skills/`: the 20 `bex-*` skills, the same ones `bex skills install` installs;
- `agents/`: the `bex-assistant` agent;
- `commands/`: `deploy-to-bex` and `check-bex-status`;
- `hooks/`: after the agent edits a `render.yaml`, a suggestion to validate it with `bex blueprints validate` (it never runs the CLI itself);
- `.mcp.json`: bex's MCP server `bex` at `https://api.bex.co/mcp`, which Cursor signs in to over OAuth the first time you use its tools, with the public client ID `cursor`, as Render's plugin does: no API key and no `~/.cursor/mcp.json` entry, and bex's consent page asks you to approve Cursor.

## Install

bex is not in Cursor's marketplace yet, so `/add-plugin bex` does not find it. Until it is, install the plugin one of two ways:

- **Local plugin.** Copy this directory to `~/.cursor/plugins/local/bex` (a copy, not a symlink: Cursor skips a symlink that leaves that folder), then run **Developer: Reload Window**:

  ```sh
  git clone --depth 1 --filter=blob:none --sparse https://github.com/bex-co/bex /tmp/bex-plugin
  git -C /tmp/bex-plugin sparse-checkout set plugins/cursor
  mkdir -p ~/.cursor/plugins/local
  cp -R /tmp/bex-plugin/plugins/cursor/bex ~/.cursor/plugins/local/bex
  ```

  `cursor-agent --plugin-dir <this directory>` loads it for one CLI session instead.

- **Team marketplace** (Teams and Enterprise). An admin imports `https://github.com/bex-co/bex` under Dashboard → Plugins & MCPs → New marketplace → Import from a repository. Cursor reads the repository's `.cursor-plugin/marketplace.json`, which lists this plugin.

The first bex tool call opens bex's sign-in and consent pages in your browser (`cursor-agent mcp login bex` from the CLI).

The `bex blueprints validate` suggestion needs the bex CLI (https://bex.co/docs/cli#install-bex) and `bex login`. The hook needs `jq`; without it, it stays silent.

## Maintainers

This directory is generated: edit `lego/cli/internal/skills/packgen/cursor/` and the skills pack in `lego/cli/internal/skills/`, then run `go run ./hack/plugins` from `lego/cli`.
