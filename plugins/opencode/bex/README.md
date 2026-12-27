# bex OpenCode Plugin

Use bex from OpenCode to deploy apps, validate Blueprints, debug failed deploys, monitor services, and work through common platform workflows, as Render's OpenCode plugin does for Render.

## What you get

- An OpenCode plugin with a `bex_validate_blueprint` tool
- Automatic validation when an agent edits `render.yaml`, `render.yml` or bex's legacy `bex.yml`
- The 21 bundled `bex-*` skills for deploys, debugging, monitoring, migrations, sandboxes, and service configuration, the same ones `bex skills install` installs
- OpenCode commands for `/deploy-to-bex` and `/check-bex-status`
- A bex-focused `@bex` subagent
- Optional bex MCP server configuration

## Installing the plugin

Install the OpenCode plugin, skills, commands, and agent from GitHub:

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash
```

The installer requires Node.js 18+ or Bun, and curl or wget, with which it downloads `bex-co/bex-opencode-plugin`'s tarball. It writes files to OpenCode's config directory: `$OPENCODE_CONFIG_DIR` when set, otherwise `$XDG_CONFIG_HOME/opencode`, otherwise `~/.config/opencode/`:

- `plugins/bex.ts`
- `skills/bex-*/SKILL.md`, with their references
- `commands/deploy-to-bex.md`
- `commands/check-bex-status.md`
- `agents/bex.md`

On upgrades, unchanged bundled files update automatically and obsolete bundled files are removed. A tracking manifest (`.bex-opencode-manifest.json`) records installed file hashes. Your modified files and unrelated files are preserved. Use `--force` to replace modified files:

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash -s -- --force
```

Preview changes without writing files:

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash -s -- --dry-run
```

Install into a different OpenCode config directory with `--config-dir <path>`.

Restart OpenCode after installation.

## Configuring bex MCP

If you want OpenCode to use bex MCP tools, run the installer with `--enable-mcp`:

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash -s -- --enable-mcp
```

This merges the following server into `opencode.json`:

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

It preserves your existing `opencode.json` fields and skips an existing `mcp.bex` entry, including disabled or custom authentication settings, unless you pass `--force`.

Create a bex API key in your [account settings](https://dashboard.bex.co/settings#api-keys) and set it as `BEX_API_KEY` in the environment of the process that launches OpenCode, then verify the connection:

```bash
opencode mcp list
```

The generated configuration uses API-key authentication with OAuth disabled, as Render's does.

## Setting up the bex CLI

The plugin validates Blueprints with the bex CLI.

1. Install the bex CLI: https://bex.co/docs/cli#install-bex

2. Authenticate:

```bash
bex login
```

3. Select the workspace used for validation and verify access:

```bash
bex workspace set <workspace-id>
bex whoami -o json
bex blueprints validate ./render.yaml --output json
```

For API-key authentication, set `BEX_API_KEY` instead of running `bex login`. OpenCode must inherit these environment variables. Validation sends the Blueprint to bex for checking; it does not create or deploy resources.

The plugin passes the requested filename explicitly and resolves relative paths from the OpenCode session directory. It validates after `write`, `edit`, `multiedit` and `apply_patch` changes, including moved files, and skips reads and deletions. The explicit validation tool runs once per invocation.

The validation tool follows your OpenCode permission rules: it asks for `read` on the file, and first for `external_directory` when the file, symlinks followed, is outside the project.

## Using the plugin

Good first prompts:

- `Help me deploy this project to bex.`
- `Validate my render.yaml for bex.`
- `Debug a failed bex deployment.`
- `How are my bex services doing?`

You can also run:

```text
/deploy-to-bex
/check-bex-status
```

## Removing the plugin

Delete what the installer wrote from OpenCode's config directory: `plugins/bex.ts`, `skills/bex-*`, `commands/deploy-to-bex.md`, `commands/check-bex-status.md`, `agents/bex.md` and `.bex-opencode-manifest.json`, and the `mcp.bex` entry from `opencode.json`. Then restart OpenCode.

## Maintainers

The skills under `assets/opencode/skills/` and `LICENSE` are generated: edit the skills pack in `lego/cli/internal/skills/`, then run `go run ./hack/plugins` from `lego/cli`. Everything else here is this plugin's own, adapted from Render's [OpenCode plugin](https://github.com/render-oss/render-opencode-plugin) at commit `99c82d0`.

Once the tests below pass on `main`, `.github/workflows/sync-plugins.yml` publishes this plugin to [`bex-co/bex-opencode-plugin`](https://github.com/bex-co/bex-opencode-plugin) with `go run ./hack/plugins -opencode-plugin <empty dir> -opencode-source <owner>/<repo>` from `lego/cli` (w4/797): `assets/`, `LICENSE`, an `install.sh` that downloads that repository's tarball with curl or wget, and this README, whose Maintainers section sends changes back here. The `install.sh` in this directory clones `bex-co/bex` with git, so the command documented before 2026-12-23 keeps working; the published one is generated from it.

Run the tests, then the real-OpenCode integration test, which installs the plugin with `install.sh` into an isolated OpenCode and drives it with a scripted local model and a fake bex CLI:

```bash
npm ci
npm run verify
npm install --prefix /tmp/bex-opencode-cli opencode-ai@1.19.6
OPENCODE_BIN=/tmp/bex-opencode-cli/node_modules/.bin/opencode npm run test:integration
```

Set `OPENCODE_INTEGRATION_KEEP=1` to retain temporary test artifacts.

## License

MIT. See [LICENSE](LICENSE).
