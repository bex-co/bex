# bex for Pi

bex integration for the [Pi coding agent](https://pi.dev): bex's skills plus the bex MCP server, in one installable package, as Render's [render-pi-plugin](https://github.com/render-oss/render-pi-plugin) is for Render.

Like Render's, it ships the skills and the MCP server, not the slash commands, subagent or Blueprint hook of bex's Claude Code and Cursor plugins.

## Install

```bash
pi install https://github.com/bex-co/bex-pi-plugin
```

[`bex-co/bex-pi-plugin`](https://github.com/bex-co/bex-pi-plugin) holds only this package. Pi installs the package's runtime dependencies, including its MCP adapter, so there is nothing else to install. Restart Pi so it loads the package's skills and MCP adapter.

## What you get

- **Skills**: the 21 `bex-*` skills, the same ones `bex skills install` installs, loaded by the model and invocable as `/skill:bex-*`.
- **bex MCP access** via `pi-mcp-adapter`, at `https://api.bex.co/mcp`: OAuth with Render's public client ID `pi` by default, or `BEX_API_KEY` for CI.

MCP is lazy and proxy-only. On a clean first run, the adapter makes one best-effort connection to cache the server's tool list, but it does not open an OAuth flow, so the first session reports once that the bex server requires authentication (an HTTP 401). That is expected: Pi and the skills load normally. Run `/mcp-auth bex` when you want the bex tools.

## Auth

- **OAuth (recommended, interactive):** run `/mcp-auth bex` in a session, sign in to bex in the browser and approve Pi on bex's consent page. No API key needed.
- **`BEX_API_KEY` (CI, non-interactive):** set it to a bex API key (dashboard **Settings → API Keys**) before starting Pi. The adapter reads it only when it connects and sends it as the bearer, as Render's package does with `RENDER_API_KEY`.

The bex server is configured by this package rather than read from your MCP config, so it stays apart from MCP servers you set up yourself: `/mcp setup`, `/mcp enable` and `/mcp disable` do not apply to it.

Headless Linux OAuth needs an unlocked system credential store. Use `BEX_API_KEY` when none is available.

## Skills-only mode

Run `pi config` and disable this package's extension while leaving its skills enabled.

## Update or remove

```bash
pi update --extensions
pi remove https://github.com/bex-co/bex-pi-plugin
```

If you installed the package from `https://github.com/bex-co/bex`, run `pi remove https://github.com/bex-co/bex` before you install it from here. That source still updates, but it clones all of bex.

## Development

```bash
npm ci
npm run verify   # typecheck + lint + tests
```

`skills/` and `LICENSE` are generated, as is the repository's root `package.json`: edit the skills pack in `lego/cli/internal/skills/` or this `package.json`, then run `go run ./hack/plugins` from `lego/cli`. CI runs `npm run verify` in `cli-test.yml`.

Once those tests pass on `main`, `sync-plugins.yml` publishes the package to `bex-co/bex-pi-plugin` with `go run ./hack/plugins -pi-package <empty dir> -pi-source <source>`: the manifest, `src/`, `skills/`, `LICENSE` and this README without this section. A new `version` in `package.json` also gets a `v<version>` tag there, for pinned installs (`pi install https://github.com/bex-co/bex-pi-plugin@v1.0.0`). Raise it when you change the package.

## License

MIT. Adapted from Render's render-pi-plugin; see [LICENSE](LICENSE).
