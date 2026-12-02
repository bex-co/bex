# bex plugin for Codex

Deploy, debug, and monitor applications on [bex](https://bex.co) from Codex, as Render's plugin does for Render. Installing it gives Codex:

- the 20 `bex-*` skills (`bex-deploy`, `bex-debug`, `bex-monitor`, …), the same ones `bex skills install` installs;
- bex's MCP server `bex` at `https://api.bex.co/mcp`, which Codex signs in to over OAuth with the public client ID `codex`, as Render's plugin does: no API key and no `codex mcp add`, and bex's consent page asks you to approve Codex;
- `scripts/validate-render-yaml.sh`, a helper that runs `bex blueprints validate`.

## Install

From a shell:

```sh
codex plugin marketplace add bex-co/bex
codex plugin add bex@bex-plugins
```

Or add the marketplace, then open `/plugins` in Codex and install bex from the bex marketplace.

`bex-co/bex` is a large repository. A sparse checkout fetches only the marketplace and the plugin:

```sh
codex plugin marketplace add bex-co/bex --sparse .agents/plugins --sparse plugins/codex
```

Then sign in once:

```sh
codex mcp login bex
```

It opens bex's sign-in and consent pages in your browser. Until you sign in, Codex warns at startup that the bex MCP server is not logged in and lists no bex tools, as it does for Render's plugin (Codex 0.163.0, 2026-12-02).

## Set up the bex CLI

Many workflows and the validation helper use the bex CLI: install it (https://bex.co/docs/cli#install-bex), run `bex login`, and check access with `bex whoami -o json`.

## Maintainers

This directory is generated: edit `lego/cli/internal/skills/packgen/codex/` and the skills pack in `lego/cli/internal/skills/`, then run `go run ./hack/plugins` from `lego/cli`.
