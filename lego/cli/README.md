# bex CLI

`bex` uses the pinned upstream [Render CLI](https://github.com/render-oss/cli) command implementation, but defaults to Bex's API, stores interactive credentials at `~/.bex/cli.yaml` and persistent CLI state at `~/.bex/state`, and overlays Bex help chrome via `internal/branding` (no fork). Run-time hints that name `render <command>` (errors, `ea blueprints` next steps in text and JSON/YAML `meta.next`) say `bex <command>`.

## Install

Pick either channel; both install the same signed release binaries for macOS and Linux (arm64 + amd64).

**Install script** — detects OS/arch, verifies the Sigstore-signed `checksums.txt` (requires [`cosign`](https://docs.sigstore.dev/cosign/system_config/installation/) v2.4.2 or newer on PATH), installs atomically to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex/main/scripts/install-bex.sh | sh
```

Options via environment: `BEX_VERSION=0.1.0` pins an exact version, `BEX_INSTALL_DIR=/usr/local/bin` retargets the directory, and `GITHUB_TOKEN` (if set) authenticates the release lookup — useful on shared/CI egress IPs that hit GitHub's anonymous rate limit.

**Homebrew:**

```bash
brew install bex-co/tap/bex     # upgrades later via: brew upgrade bex
```

Confirm the install with `bex -v` — it prints bex's release version (e.g. `bex v0.1.0` plus `compatible with Render CLI v2.46.1`) and tells you when a newer release exists.

Both channels consume the [`bex-cli/v*` GitHub releases](https://github.com/bex-co/bex/releases); every release ships four platform archives, `checksums.txt`, and a keyless cosign signature bundle — the provenance-verification command is in the [Bex CLI guide](../../docs/bex-cli.md). Windows is not currently built; use WSL.

## Install from a checkout (contributors)

Install the Go version declared in [`go.mod`](go.mod), then build:

```bash
cd lego/cli
go build -o ../../bin/bex .
../../bin/bex --help
```

To make it available on your `PATH`, move or copy `../../bin/bex` into a directory already on `PATH`.

## Use

```bash
bex login
bex workspaces -o json
bex services -o json
bex logout
```

`bex edit .` (or just `bex .`) opens the current folder in bex desktop; see [`bex edit`](../../docs/bex-cli.md#open-code-in-bex-desktop-bex-edit-and-bex-path).

`bex s3 cp cat.jpg s3://photos/cat.jpg` copies a file to bex object storage with no other tool to install, and `bex s3 ls`, `mv`, `rm`, `sync`, `mb`, `rb`, `presign`, `cors`, `lifecycle` and `info` do the rest; a twelve-hour key is made for you after `bex login`, and `bex s3 env|keys|public` serve other S3 clients, persistent keys and publishing a bucket; see [`bex s3`](../../docs/bex-cli.md#buckets-objects-sync-and-presigned-urls-bex-s3).

`bex agent run --repo acme/api --wait "…"` runs a Cloud Agent and exits by the outcome; see [`bex agent`](../../docs/bex-cli.md#cloud-agents-bex-agent).

`bex agent automations apply -f .bex/automations/` keeps Agent Automations in files; see [`bex agent automations`](../../docs/bex-cli.md#agent-automations-bex-agent-automations).

`bex agent chat ags-…` attaches to a session live. A message typed while a turn runs is queued on the server (`queued — sends when this turn ends`, several can wait, and a later `chat` lists them), `/stop` ends only the running turn and leaves the session open, `/cancel` cancels after a confirmation, and Ctrl-C or `/quit` leave the session and its queue running; see [`bex agent chat`](../../docs/bex-cli.md#live-sessions-bex-agent-chat). `bex agent send` against a running session queues the message the same way, and with `--wait` or `--follow` waits for that message's own turn (exit 1 if the server dropped it); `bex agent stop ags-…` ends only the running turn from a script (exit 7 when none runs, 8 while it is still starting).

For CI, create a bex API key in the dashboard (**Settings → API Keys**) or with `POST /v1/api-keys`. To list resources on a fresh runner, also set `BEX_WORKSPACE` to the workspace ID or name. This example reads the key from a CI secret named `CI_API_KEY` and the ID from `WORKSPACE_ID`.

```bash
BEX_API_KEY="$CI_API_KEY" BEX_WORKSPACE="$WORKSPACE_ID" bex services -o json
```

Give the key read access to services, Postgres, Key Value and projects. To save the workspace for the whole job, set `BEX_API_KEY` and run `bex workspace set "$WORKSPACE_ID"` once.

Like `services`, the commands `postgres list`, `keyvalues list`, `projects`, `sandboxes list` and even `logs -r <id>` require a selected workspace. With a resource ID, `deploys create`, `deploys list`, `restart` and `services instances` work without one.

```yaml
# GitHub Actions
- name: Deploy
  env:
    BEX_API_KEY: ${{ secrets.BEX_API_KEY }}
  run: bex deploys create ${{ secrets.BEX_SERVICE_ID }} --wait --confirm -o json
```

The launcher sends the first of these that is set: `RENDER_API_KEY`, `BEX_API_KEY`, `BEX_ACCESS_TOKEN`, then the stored login. A Render API key (`rnd_…`) in `RENDER_API_KEY` is never sent to a bex host: it counts as unset unless `RENDER_HOST` names another host. A bex key or token in `BEX_API_KEY` or `BEX_ACCESS_TOKEN` is never sent to Render's API: with `RENDER_HOST` there and no `RENDER_API_KEY`, `bex` stops and says what to change. The editor `bex edit` opens and the `ssh` that `bex agent ssh` runs get your environment as you set it. `BEX_ACCESS_TOKEN` still works, for an OAuth access token or a key. `BEX_API_KEY` works since `bex` v0.8.0 (`bex --version`): v0.7.0 and older ignore it and ask for `bex login`. With those, `BEX_ACCESS_TOKEN=<key>` (or `RENDER_API_KEY=<key>`) does the same thing, because each is sent as the bearer. A caller that wants a 15-minute token can still exchange the key's id and secret (`client_credentials`); see [CI and automation](../../docs/bex-cli.md#ci-and-automation).

The login uses Bex's device-verification flow. It persists the upstream YAML schema under `~/.bex/cli.yaml` with mode `0600`; it does not touch `~/.render/cli.yaml` in normal use.

Against the default Bex API, `bex services` and `bex deploys list` save `dashboard_url: https://dashboard.bex.co` into a config that has none yet (no login, or an environment credential), so their Dashboard action opens the Bex dashboard. A saved origin, a custom API host and the credential itself are never touched or persisted.

For a local Bex API, set `BEX_HOST` rather than `RENDER_HOST`:

```bash
BEX_HOST=http://localhost:8090/v1/ bex workspaces -o json
```

## Update

`bex -v` prints bex's release identity (`bex vX.Y.Z` plus `compatible with Render CLI v2.46.1`) and reports when a newer [`bex-cli/v*` release](https://github.com/bex-co/bex/releases) exists. After a command, `bex login` included, bex tells of a newer release by the rules of Render CLI's own notice: at most once a day on stderr, to a person at a terminal or, in one line, to an AI coding agent; never in CI or after `-o json`/`-o yaml`. `BEX_NO_UPDATE_NOTIFIER=1` or your own `RENDER_CLI_DISABLE_UPDATE_NOTIFIER=1` turns it off ([details](../../docs/bex-cli.md#configuration)).

Every hint names the command for your install channel — `bex upgrade` for install-script binaries, `brew upgrade bex` for Homebrew. To update, replace the binary with the newer release:

- **Install script:** re-run the one-liner above — it always installs the newest release.
- **Homebrew:** `brew update && brew upgrade bex`.
- **From a checkout:** `git pull`, then rebuild with the same `go build` above (such builds report `vdev` and never check for updates).

Maintainer knobs live elsewhere: the pinned upstream version and its bump procedure in [`UPSTREAM_RENDER_CLI.md`](UPSTREAM_RENDER_CLI.md), and release-version injection (`BEX_CLI_VERSION` → `scripts/ops/bex-cli-build.sh`, tagged `bex-cli/vX.Y.Z`) in the [Bex CLI guide](../../docs/bex-cli.md).

For release archives, configuration, CI credentials, and known upstream-branding limitations, use the canonical [Bex CLI guide](../../docs/bex-cli.md).
