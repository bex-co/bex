# `bex` CLI

`bex` is a Bex-configured executable of the upstream [Render CLI](https://github.com/render-oss/cli). It imports the pinned upstream command package: commands, flags, parsing, request construction, and most runtime behavior are upstream. The Bex bridge changes the default API origin and local configuration location, registers Bex-native commands (`bex code`, `bex edit`, `bex upgrade`) alongside the imported command tree, and applies a help-chrome branding overlay, a fixed-prefix explicit-login prompt rewrite, and a run-time `render <command>` → `bex <command>` rewrite (`internal/branding`) without modifying upstream implementations.

The current pin and its update procedure are recorded in [`lego/cli/UPSTREAM_RENDER_CLI.md`](../lego/cli/UPSTREAM_RENDER_CLI.md).

## Install

One line — detects OS/arch, verifies the Sigstore-signed `checksums.txt`, installs to `~/.local/bin` (`BEX_VERSION` pins, `BEX_INSTALL_DIR` retargets). Requires [`cosign`](https://docs.sigstore.dev/cosign/system_config/installation/) **v2.4.2 or newer** on PATH so the installer shares the same release-workflow identity policy as `bex upgrade` (releases are signed with cosign v3 as a Sigstore protobuf bundle, which older cosign cannot read; the installer checks the version and names the requirement):

```bash
curl -fsSL https://raw.githubusercontent.com/bex-co/bex/main/scripts/install-bex.sh | sh
```

Or via Homebrew: `brew install bex-co/tap/bex` — the formula in [bex-co/homebrew-tap](https://github.com/bex-co/homebrew-tap) is rendered by `scripts/ops/bex-cli-formula.sh` and pushed automatically by the release workflow (with the `BEX_TAP_PUSH_KEY` secret: the private half of a write **deploy key** scoped to only the tap repo, which exists only as that `production-release` secret; without it the release fails before it publishes anything).

Both end with the CLI's one-time [usage-telemetry notice](#cli-usage-telemetry): the installer prints it and records it as shown, and Homebrew shows it as caveats.

Both channels consume the `bex-cli/v*` GitHub releases: when such a tag is published, CI creates Linux and macOS archives, `checksums.txt`, and a keyless cosign signature bundle over the checksums (GitHub-OIDC signed; no key custody). Each release's notes list only the CLI's own user-facing changes since the previous `bex-cli/v*` release — the monorepo's other churn is never a CLI change — with install, upgrade, and verify guidance; the Homebrew tap commit carries the same highlights. To verify a download's provenance manually (cosign v2.4.2 or newer):

```bash
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'github.com/bex-co/bex/.github/workflows/cli-release.yml' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

For a checkout, build the same binary locally:

```bash
cd lego/cli
go build -o ../../bin/bex .
../../bin/bex --help
```

The importer requires the Go version declared in [`lego/cli/go.mod`](../lego/cli/go.mod).

## Interactive login

```bash
bex login
bex workspaces -o json
bex services -o json
bex logout
```

`bex login` starts the existing Bex-compatible device flow and opens the dashboard, where you approve it with one click on a page that names your account and shows the code your terminal printed. By default, the imported CLI writes its upstream YAML schema to `~/.bex/cli.yaml`, with the upstream CLI's restrictive `0600` file mode, and keeps persistent state (telemetry `installation_id`, the one-time analytics notice marker) under `~/.bex/state`. It does not read or write `~/.render/` unless you explicitly override it with a `RENDER_*` environment variable. Existing machines that previously shared `~/.render/state/installation-id.txt` with a `render` binary mint a **new** bex `installation_id` on first run after this change — that id was never bex's, so it is not copied.

The browser login stores an access token that lasts seven days and a refresh token. The CLI refreshes automatically: in the token's last day every command refreshes it, which ends the access token before it, and a long-running `bex agent` command (`chat`, `--follow`, `--wait`, `wait`) picks up the login another command wrote instead of failing with `401` (w3-routine/m404). `bex logout` revokes the stored OAuth credential then removes the local Bex config. Do not copy either token into source code, shell history, or logs.

## Configuration

These are Bex-owned inputs. An explicitly set corresponding `RENDER_*` variable wins, as an intentional escape hatch for upstream CLI developers; do not set `RENDER_*` in normal Bex use. The one exception is a Render API key: Render's docs tell its users to export theirs (`rnd_…`) as `RENDER_API_KEY`, and bex never sends it to a bex host. With such a key in the environment, bex signs in with `BEX_API_KEY`, `BEX_ACCESS_TOKEN` or the login `bex login` stored, as if the variable were unset, unless `RENDER_HOST` names a host other than bex's (w8-routine/481). The programs `bex glm`, `bex code` and `bex edit` start still see the user's `RENDER_API_KEY`. A non-empty `RENDER_CLI_CONFIG_DIR` relocates both `cli.yaml` and `state/`. A non-empty `RENDER_CLI_CONFIG_PATH` selects an exact config file without writing siblings next to it; state still follows the Bex directory default unless a directory override is also set.

| Bex variable | Effect |
| --- | --- |
| `BEX_CLI_CONFIG_DIR` | Directory containing `cli.yaml` **and** `state/` (installation id, notice marker); default is `~/.bex`. |
| `BEX_CLI_CONFIG_PATH` | Exact local YAML path; takes precedence over the directory for the config file. Does not write siblings next to that file; state stays under `BEX_CLI_CONFIG_DIR` or `~/.bex/state`. |
| `BEX_HOST` | REST base URL; default `https://api.bex.co/v1/`. Use e.g. `http://localhost:8090/v1/` for a local API. |
| `BEX_WORKSPACE` | Active workspace id or name. A name is resolved to its id once per command (one `GET /v1/owners?name=` request; an id costs none). Only a value shaped like an id (`tea-` and 20 characters) is taken for one, so a workspace named `tea-house` is resolved as a name. Only a command that reads the active workspace resolves it. For such a command, an unknown name exits 1 with `no workspace named "<x>"`, and a name shared by several workspaces asks for the id. Help, `--version`, `workspaces`, `whoami`, `workspace set`, `login`/`logout`, `upgrade`, `docs`, `skills`, `code` (and its provider launchers), `edit` (and `bex <path>`), `analytics notice`/`send`, `workflows init`/`dev` and `workflows … --local`, `s3` commands using `BEX_S3_ACCESS_KEY_ID` + `BEX_S3_SECRET_ACCESS_KEY` (`s3 keys`, `s3 public` and `s3 info <bucket>` still read the workspace), static shell completion and an explicit `--workspace` never look the name up. Tab completion for agent sessions and automations resolves the name on demand and returns no suggestions if the lookup fails. A command that addresses a resource directly without reading the active workspace (`ownerId`) — by typed resource ID (`pg get dpg-…`, `pg get dpg-…-a`, `deploys list srv-…`), service-instance ID (`ssh srv-…-<instance>`), typed `--group sbg-…` (`sandbox-groups images`/`builds`/`credentials`), or agent session ID or dashboard URL (`agent get ags-…`, `agent get https://dashboard.bex.co/agents/ags-…`) — tries the name but is not blocked by it, so a stale name never prevents recovery (w8-routine/064, w32/117, w32/118); commands that still read the active workspace (such as `sandboxes`, `sandboxes snapshots`, `sandbox-groups images`/`builds`/`credentials` without a typed `--group sbg-…` ID, `sandbox-groups environment set`, `postgres`/`keyvalues` with `--project` or `--environment`, `ea objects`, `s3`, and `agent automations`/`skills`/`secrets`) refuse an unknown name instead. Without a usable login the value passes through and the login error is reported as usual. An explicit `RENDER_WORKSPACE` is never resolved. **Upstream CLI limitation (Render CLI v2.38.0, w32/119):** `services create` (including `--from`), `services update`, `services delete`, `ssh <srv-id>`, and interactive service TUI views (`deploys`/`jobs`/`instances`/`restart`) still check the saved `workspace` in `cli.yaml` (`validate.WorkspaceMatches` ignores `RENDER_WORKSPACE`), so overriding a different saved workspace fails client-side (`resource in workspace does not match…`, or `No service found` on `ssh <srv-id>`). Workarounds: run `bex workspace set <workspace>`, point `BEX_CLI_CONFIG_PATH` at a config without a saved `workspace` (such as CI with `BEX_API_KEY`), or pass the service name to `bex ssh`. |
| `BEX_OUTPUT` | Default output mode accepted by the upstream CLI. |
| `BEX_API_KEY` | A bex API key for non-interactive use, as `RENDER_API_KEY` is for Render's CLI: the launcher sends it as the bearer, with no login and no exchange ([CI and automation](#ci-and-automation)). It outranks `BEX_ACCESS_TOKEN` and a stored login. It is not persisted by the bridge, and `bex logout` neither revokes nor unsets it. Works since `bex` v0.8.0; v0.7.0 and older ignore it, and take the key in `BEX_ACCESS_TOKEN` instead. |
| `BEX_ACCESS_TOKEN` | An already-issued OAuth access token for an unattended invocation, used when `BEX_API_KEY` is unset. An API key works here too, because both variables are sent as the bearer. It is not persisted by the bridge. `bex logout` neither revokes nor unsets this environment credential. |
| `BEX_NO_UPDATE_NOTIFIER` | Any non-empty value disables the update check entirely. By default `bex -v` prints the bex version and a separate `compatible with Render CLI v…` line for the upstream version used in that build. It checks this repo's `bex-cli/v*` releases for a newer version. After a blank line it prints either "You are using the latest version" or the update notice below, on one line when stdout is not a terminal. After a command, bex tells of a newer bex release by the rules of Render CLI's own notice (v2.38.0 and later), on stderr and at most once a day: to a person at a terminal (stdin, stdout and stderr all terminals, `TERM` not `dumb`, `CI` not `1` or `true`) as `Update available: vX → vY`, the upgrade command and `Release notes: <release page>`; to an AI coding agent (Render's markers, such as `CLAUDECODE` or `CODEX_THREAD_ID`, outside CI), terminal or not, as one line, `Update available: vX → vY. To upgrade, run: bex upgrade. Release notes: <release page>`. `bex login` follows the same rules. It never shows after `-o json` or `-o yaml` (or `BEX_OUTPUT`/`RENDER_OUTPUT` set to either), even when stdout and stderr share a terminal, nor on a run that showed the telemetry notice; such a run leaves it to the next one. The upgrade command is `bex upgrade`, or `brew upgrade bex` for a Homebrew-owned binary, which hears of a release only six hours after it was published, once its tap can have it. Your own `RENDER_CLI_DISABLE_UPDATE_NOTIFIER=1` (or `true`) turns this notice off too, as it does Render's; `bex -v` still checks. A lookup is reused for four hours (`~/.bex/cache/bex-cli-update.json`), a command waits at most 300 ms for one still running, and failures are always silent. The imported CLI's own post-command notice, which names Render CLI releases, never prints: the launcher sets `RENDER_CLI_DISABLE_UPDATE_NOTIFIER=1` for it alone, and gives the programs a command starts (the agent `bex glm` starts, say) your own value back. |
| `BEX_CLI_DISABLE_ANALYTICS` | Any non-empty value disables CLI usage telemetry (see below). Telemetry is otherwise on once the one-time notice has been shown: one event per invocation to bex-api, never to Render. |

The launcher sends the active workspace from `bex workspace set` or `BEX_WORKSPACE` to the configured API in `X-Bex-Workspace`. Service names on `/v1/services/{name}/…` resolve only in that workspace, including renamed services, deploys, restart, instances and jobs. A missing name returns 404; it never falls through to another workspace. Without a selection, a name must be unique across visible workspaces or the API returns `409 SERVICE_NAME_AMBIGUOUS` with the candidate IDs. Service IDs remain global addresses and authorize against the resource's workspace. This header is a bex extension; Render's corresponding paths accept IDs.

For example, a local run never needs a `RENDER_*` setting:

```bash
BEX_HOST=http://localhost:8090/v1/ bex workspaces -o json
```

## CLI usage telemetry

Eligible `bex` invocations send a usage event to bex-api (`POST /v1/cli-telemetry-events`, w5/m92): the command path, duration, exit code, OS/arch, output format, TTY/CI/agent signals (environment-variable _names_ only, never values), the active workspace id, and a stable per-machine install id. Each request also carries an `X-Bex-CLI-Version` header naming the launcher's own release, stored beside the pinned upstream version so release adoption is measurable (w5/m94); the two are separate fields, and a request without the header is accepted and recorded as unknown. Command arguments, prompts, and secret values are never collected. Sending is best-effort and cannot fail your command; the upstream sender chooses detached or bounded synchronous delivery according to the execution environment. Events are attributed to your authenticated identity server-side, retained under the platform audit-retention window, and never shared with Render.

Every Bex-native command reports exactly once, with its command names only (ADR113 D7). Most return through the imported CLI's post-run hook like any Render command. The ones that hand the terminal to another program can never reach that hook, so they report themselves immediately before they replace the process: the provider launchers (`bex glm`, `bex muse`, `bex kimi`, `bex deepseek`), `bex edit` and `bex <path>`, `bex agent open` when it opens bex desktop, and `bex agent ssh`. `bex s3` hands the terminal to no program: it is bex's own client, returns through the same hook as any Render command, and reports once per command (`bex s3 cp`, `bex s3 sync`, and so on). A root `--version` answer emits one event with completion kind `version`, a deliberate divergence from upstream, which treats version as a non-event. None carries the arguments handed to the launched program, and all honor exactly the opt-outs and the one-time notice below. The outcomes `bex agent` reports by exit code (3 a failed turn, 4 canceled, 6 an automation run that started no session) are stored as completion kind `explicit_exit` with that code, not as CLI failures, and so is the `2` of a Bex-native command's wrong command line. `lego/cli/telemetry_coverage_test.go` fails when a new process-replacing call site lands without a self-report and a contract test.

The ops-only [CLI usage board](https://obs.bex.co/d/bex-cli-usage/cli-usage) visualizes observed adoption, repeat usage, command outcomes/duration, and agent/CI signals, sliced by either version axis. It does not measure all installed CLIs: opt-outs, unavailable authentication, and early initialization failures are absent — an unauthenticated run in particular has no identity to attribute an event to, so it is silent by construction. See [metric definitions](runbooks/cli-analytics.md).

Opt out with `BEX_CLI_DISABLE_ANALYTICS=1` (or the cross-tool `DO_NOT_TRACK=1`, which the imported CLI honors directly). An explicit `RENDER_CLI_DISABLE_ANALYTICS` is left untouched as the upstream-developer escape hatch.

Nothing is sent until you have been told (ADR113 D5, the same gate as Render's CLI). The first `bex` command you run in a terminal prints a one-time notice on stderr after its output: what is collected, that it goes to Bex and not to Render, and how to opt out. That run sends nothing; later runs send. If you opted out, the notice says so and names the variable you set. The notice is recorded in `~/.bex/state/analytics/bex-notice-shown` (under `BEX_CLI_CONFIG_DIR` when you set it), so it shows once per machine. The rule has three edges:

- **CI.** With `CI=true` (or `1`) a run sends without a notice and records nothing, as Render's CLI does.
- **No terminal.** A run whose stderr is not a terminal cannot show the notice, so it sends nothing until a terminal run has shown it. `scripts/install-bex.sh` prints the notice at the end of an install and records it, so a headless install (an agent in a container with an API key) reports from its first run. `bex analytics notice` does the same for any other installer. The Homebrew formula shows the notice in its caveats but cannot record it, so a Homebrew install is disclosed on its first terminal run.
- **Process-replacing commands.** `bex glm` and the other provider launchers, `bex edit`, `bex agent open` and `bex agent ssh` hand the terminal to another program, so they cannot print afterwards. They send nothing until a later run has shown the notice. `bex --version` waits the same way.

The imported CLI's own notice, which names Render, never prints: the launcher records it as shown on every run.

## CI and automation

`BEX_API_KEY` authenticates a CI job without a login or token exchange. To list resources on a fresh runner, also set `BEX_WORKSPACE` to the workspace ID or name. This example reads the key from a CI secret named `CI_API_KEY` and the ID from `WORKSPACE_ID`.

```bash
BEX_API_KEY="$CI_API_KEY" BEX_WORKSPACE="$WORKSPACE_ID" bex services -o json
```

Give the key read access to services, Postgres, Key Value and projects. To save the workspace for the whole job, set `BEX_API_KEY` and run `bex workspace set "$WORKSPACE_ID"` once.

`bex services` includes at most 20 Key Value instances. For a complete Key Value inventory, [page through the API](#listing-every-key-value-instance).

Like `services`, the commands `postgres list`, `keyvalues list`, `projects`, `sandboxes list` and even `logs -r <id>` require a selected workspace. With a resource ID, `deploys create`, `deploys list`, `restart` and `services instances` work without one.

`BEX_API_KEY` works since `bex` v0.8.0: the launcher gained it in `8227312bc`, after v0.7.0 (`bex --version` names yours). v0.7.0 and older ignore it and answer ``Error: run `bex login` to authenticate``. Give them the key as `BEX_ACCESS_TOKEN=<key>` (or `RENDER_API_KEY=<key>`) instead, which they send as the bearer; in the workflow below, that is `BEX_ACCESS_TOKEN: ${{ secrets.BEX_API_KEY }}`.

Create the key in the dashboard (**Settings → API Keys**) or with `POST /v1/api-keys`. A key is one string, `bex_<id>_<secret>`, shown once when it is created. bex-api accepts it as `Authorization: Bearer`, as Render accepts a Render API key. It acts as its workspace's machine identity until it is revoked. The owner of a key created before this form existed composes the same string from the key's id and secret.

In GitHub Actions, keep the key in a repository secret and pass it to the step that runs `bex`, after the steps that install it ([Install](#install); the installer needs cosign on the runner):

```yaml
- name: Deploy
  env:
    BEX_API_KEY: ${{ secrets.BEX_API_KEY }}
  run: bex deploys create ${{ secrets.BEX_SERVICE_ID }} --wait --confirm -o json
```

- **Precedence.** The launcher sends the first of these that is set and not empty: `RENDER_API_KEY` (left untouched, as every explicit `RENDER_*` variable is, except a Render-issued `rnd_…` key, which is never sent to a bex host: see [Configuration](#configuration)), `BEX_API_KEY`, `BEX_ACCESS_TOKEN`, then the login `bex login` stored.
- **`BEX_ACCESS_TOKEN` still works.** It carries an OAuth access token. It also takes a key, because both variables are sent as the bearer.
- **Keep the key secret.** Do not print it, enable shell tracing around it, make it a job artifact or write it to `cli.yaml`.
- **Humans should use device login** in a terminal.

**Short-lived tokens.** A caller that wants a credential that expires can still exchange the key. Send `grant_type=client_credentials` with the key's id as `client_id` and its secret as `client_secret` to the OAuth token endpoint: `https://oauth.bex.co/oauth2/token` on hosted bex, as named by `https://api.bex.co/.well-known/oauth-protected-resource`. The credentials go in the form body (`client_secret_post`); HTTP Basic is refused with `401 invalid_client`. The returned `access_token` lasts 15 minutes and goes in `BEX_ACCESS_TOKEN` (verified on production, 2026-09-15).

`bex logout` manages the stored interactive OAuth session only. It neither revokes nor unsets `BEX_API_KEY` or `BEX_ACCESS_TOKEN`: unset the variable when the job ends, and revoke a key in the dashboard or with `DELETE /v1/api-keys/{id}`.

## Listing every Key Value instance

**`bex kv list` and the Key Value rows in `bex services` stop at 20 matches.** The [Render CLI v2.43.0 client](https://github.com/render-oss/cli/blob/87602d9d18fc6792ae22a645cc0d6dcb9468428d/pkg/keyvalue/repo.go#L27-L50) used by bex reads one [API page](https://api-docs.render.com/reference/list-key-value). Project and environment filters apply before the limit. Even when there are more matches, the commands exit successfully and print no cursor. A list of 20 can be incomplete.

For one instance, use `bex kv get "$id" -o json` or `bex kv get "$name" -o json`. Both can find a store beyond the first page. If a name repeats, add `--project` and `--environment` or use the ID.

For a full inventory, query `GET /v1/key-value` with the workspace ID and any filters on every request. After a full page, pass the last entry's `cursor` to the next request. A short or empty page ends the list.

This Python 3 example reads `BEX_API_KEY` and `WORKSPACE_ID` from the environment. Use a [CI key](#ci-and-automation) with Key Value read access and a `tea-…` workspace ID. Leave `ENVIRONMENT_ID` unset for the whole workspace. For one project, run `bex environments "$project_id" -o json` and run the example once per environment, setting `ENVIRONMENT_ID` to its `evm-…` ID each time.

The script prints one ID and name per line. Check the exit status before relying on the inventory because a later request can fail.

```bash
python3 - <<'PY'
import http.client
import json
import os
from urllib.parse import urlencode

query = {"ownerId": os.environ["WORKSPACE_ID"], "limit": 100}
if not query["ownerId"]:
    raise SystemExit("Set WORKSPACE_ID")
if "ENVIRONMENT_ID" in os.environ:
    query["environmentId"] = os.environ["ENVIRONMENT_ID"]
    if not query["environmentId"]:
        raise SystemExit("Set ENVIRONMENT_ID or unset it for the whole workspace")

headers = {"Authorization": "Bearer " + os.environ["BEX_API_KEY"]}
api = http.client.HTTPSConnection("api.bex.co", timeout=30)
while True:
    api.request("GET", "/v1/key-value?" + urlencode(query), headers=headers)
    response = api.getresponse()
    if response.status != 200:
        raise SystemExit(f"Key Value list failed with HTTP {response.status}")
    page = json.load(response)
    for row in page:
        store = row["keyValue"]
        print(store["id"], store["name"])
    if len(page) < query["limit"]:
        break
    cursor = page[-1]["cursor"]
    if not cursor or cursor == query.get("cursor"):
        raise SystemExit("Key Value cursor did not advance")
    query["cursor"] = cursor
PY
```

## Reading a whole build log

In a script, `bex logs` prints **one page**. The history API accepts `--limit` values up to 1000 and serves a page that size. It keeps lines with the same timestamp together, so a page can contain extra lines. The CLI prints the entries in JSON, YAML or text and drops the API's `hasMore`, `nextStartTime` and `nextEndTime` fields.

**A deploy can log more lines after `finishedAt`.** On a successful web deploy, the primary URL block follows the live line by 1–6 milliseconds. If the release is still serving five minutes later, the port confirmation and its documentation link can appear then. To include those lines, read again after five minutes. Extending the time range doesn't make the command wait.

**Read a finished deploy.** Replace the two IDs below. This Bash example uses `jq` and GNU `date` (`gdate` on macOS with GNU coreutils installed). Choose a finished deploy from `bex deploys list "$svc" -o json`. The example prints one JSON object per line. Check the exit status before using the result, because a later page can fail after earlier lines have been printed.

```bash
set -eo pipefail
export LC_ALL=C
svc=srv-… dep=dep-…
bld="bld-${dep#dep-}" # the deploy's build
clock=date
if command -v gdate >/dev/null; then clock=gdate; fi

read -r start finish < <(bex deploys list "$svc" -o json |
  jq -r --arg dep "$dep" '
    first(.[] | select(.id == $dep and .finishedAt != null)) //
      error("No finished deploy with that ID on this page") |
    "\(.createdAt) \(.finishedAt)"')
end=$("$clock" -u -d "$finish +5 minutes" +%FT%T.%NZ)
while :; do
  page=$(bex logs -r "$svc" --type build --direction forward \
    --start "$start" --end "$end" --limit 100 -o json | jq -cs '.')
  [[ $page != '[]' ]] || break
  jq -c --arg bld "$bld" '
    .[] | select(any(.labels[]?; .name == "build" and .value == $bld))' <<< "$page"
  last=$(jq -er '.[-1].timestamp' <<< "$page")
  start=$("$clock" -u -d "$last +0.000000001 second" +%FT%T.%NZ)
  if [[ $start > $end ]]; then break; fi
done
```

Both bounds are inclusive. Like the API's forward cursor, the next read starts one nanosecond after the last timestamp on the **unfiltered** page. That keeps a full page of tied timestamps from repeating. The `build` label selects the deploy's build even when a neighboring deploy also logged during that window. A deploy's build ID is `bld-` followed by the deploy ID's 20 characters, the `buildId` of its `build_started` event. Lines without the label are omitted.

For an export that must check whether the server finished searching, use `GET /v1/logs` with `ownerId`, `resource`, `type=build`, `build=<build ID>`, `direction=forward`, `startTime` and `endTime`. While `hasMore` is true, pass both returned cursors as the next `startTime` and `endTime`. A partial search can return no entries and still have more to scan. The CLI can't distinguish that case from the end of the log.

**Follow a running build.** Start `bex logs -r <service> --type build --tail` before `bex deploys create`. It streams new lines only. Stop it with Ctrl-C.

**Use the interactive viewer.** In a terminal, run `bex logs -r <service> --type build --start <createdAt>` without `-o` to include later messages. Scroll up for older pages. This view can include other deploys.

## Bex-native commands

**A wrong command line exits `2`.** `bex code`, `bex upgrade`, `bex agent` and `bex s3` exit `2`, with nothing on stdout, for a word after a group that names none of its subcommands, arguments a command refuses, and a flag it does not have. The unknown word gets cobra's suggestions: `bex agent wiat ags-…` prints `unknown command "wiat" for "bex agent"` and `Did you mean this?` with `wait`. Without a word, a group prints its help, and `bex code` its providers' status, and exits `0`. The provider launchers and `bex edit` hand every argument to another program, so they refuse none. The imported Render commands keep the pinned Render CLI's codes, which differ: a refused argument or flag exits `1` (`bex pg get` with no id, `bex services --bogus`), and a word after a group that does nothing itself prints that group's help and exits `0` (`bex workspace frob`, `bex pg frob`). `bex skills` keeps Render's `skills` commands and flags, and exits `1` the same way (w8-routine/368).

### Coding-agent launchers: `bex glm` / `bex muse` / `bex kimi` / `bex deepseek`, managed by `bex code`

Each launcher starts a [Claude Code](https://claude.com/claude-code) instance connected to that provider's Anthropic-compatible endpoint — the integration pattern every one of these providers documents officially. They are Bex-native additions beside the imported Render commands; Claude Code is an external runtime dependency, never forked — the seams are exactly its documented environment variables (`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CONFIG_DIR`, model-slot variables), injected at exec time.

| Command | Provider endpoint | Default model |
| --- | --- | --- |
| `bex glm` | `https://api.z.ai/api/anthropic` (Z.ai coding plan) | `glm-5.2` |
| `bex muse` | `https://api.meta.ai` (Meta Model API) | `muse-spark-1.2` |
| `bex kimi` | `https://api.moonshot.ai/anthropic` (Moonshot platform) | `kimi-k3` |
| `bex deepseek` | `https://api.deepseek.com/anthropic` | `deepseek-chat` |

- **Prerequisite:** `claude` on `PATH` (`npm install -g @anthropic-ai/claude-code`).
- **Isolation:** every provider gets its own `CLAUDE_CONFIG_DIR` under `~/.bex/code/claude-<name>` (base overridable with `BEX_CODE_HOME`) — settings, history, and permissions are independent, instances run in parallel, and a personal `~/.claude` setup is neither read nor modified. Inherited `ANTHROPIC_*`/`CLAUDE_CONFIG_DIR` values are stripped so the personal environment cannot leak in.
- **Keys are bring-your-own, captured once.** A provider's first launch opens its API-key console, takes one hidden paste, **verifies the key live** against the provider's Messages endpoint (only an explicit 401/403 fails), and stores it owner-only in `~/.bex/code/keys.toml` — the key is injected into the child process environment at launch and written into no configuration file. The environment (`ZAI_API_KEY`/`GLM_API_KEY`, `META_MODEL_API_KEY`/`META_API_KEY`, `MOONSHOT_API_KEY`/`KIMI_API_KEY`, `DEEPSEEK_API_KEY`) always overrides the store. `bex code` / `bex code keys` show status; `bex code keys set|unset <provider>` manage the store (piped stdin works for scripting).
- **Passthrough:** everything after the provider name goes to `claude` unchanged — `bex glm --continue`, `bex glm -p "one prompt"`, `bex glm --help` for Claude Code's own flags. The catalog lives in `lego/cli/internal/code/provider.go`; adding a provider is a data change. A Bex-served provider catalog and Bex-brokered keys (via `bex login`) are the forward path.

### Open code in bex desktop: `bex edit` and `bex <path>`

`bex edit` hands its arguments, unchanged, to the bex desktop editor's launcher. The launcher's names and locations are a cross-repo contract: [bex-desktop ADR002](https://github.com/bex-co/bex-desktop/blob/main/docs/adrs/ADR002-cli-command-bex-desktop.md).

- **The name `bex` belongs to this CLI.** bex desktop installs its own terminal command as `bex-desktop`. Desktop builds before ADR002 linked it as `bex`, and `scripts/install-bex.sh` says so when it replaces such a link.
- **Lookup order:**

  1. `bex-desktop` on `PATH`.
  2. On macOS, `/Applications` or `~/Applications` `Bex.app` (or `Bex Preview` / `Bex Nightly` / `Bex Dev`) `/Contents/MacOS/cli`.
  3. On Linux, `~/.local/bex.app/bin/bex`, then the other channels' `~/.local/bex-*.app/bin/{bex,cli}`.

  It never runs a `bex` from `PATH`, and it skips any candidate that resolves to itself. If no launcher is found, it fails with an install hint.

- **Passthrough:** paths, `path:line[:col]`, `-n`/`-a`/`-e`/`-w`, `-` for stdin, `--diff OLD NEW` and `ssh://` URLs. Relative paths resolve in the current directory. `bex edit --help` shows this command's help; every other flag belongs to the editor.
- **Agent sessions:** `bex edit ags-<id>` reads the session from the API and opens its sandbox's `/workspace` over SSH. It uses the same target as the dashboard's Open in Zed ([ADR054](ADR054-open-in-zed.md)). A sandbox that closed starts when the editor connects ([ADR054 D9](ADR054-open-in-zed.md#d9--an-ssh-login-wakes-a-closed-session-w10m597-2026-11-23)). You need `can_view_sensitive` on the session and an SSH key registered with bex. A canceled or archived session says why it cannot be opened. An existing file or folder named `ags-…` is opened as a path.
- **Shorthand:** `bex <path> …` is `bex edit <path> …` when the first argument exists and looks like a path: `.`, `..`, `~`, or a value that starts with `./`, `../`, `/` or `~/` or contains a `/`, optionally with `:line[:col]`.
  - A bare word is always a command, even beside a same-named folder: `bex docs` runs `docs`, while `bex ./docs` opens the folder.
  - A path-shaped argument that does not exist is an error, not a new file. `bex edit <path>` creates it on purpose.
  - Bare `bex`, flags, and URLs are never rewritten.
- **Interactive only:** with no terminal on stdout or stderr, or with `CI` set, both forms fail fast instead of launching a GUI. Scripts can call `bex-desktop` directly.
- **Telemetry:** one launch event with the command path `bex edit`, as for `bex code`. It never includes the paths or other arguments.

### Cloud Agents: `bex agent`

`bex agent` drives Cloud Agents, bex's cloud coding agents, from a terminal or a CI job. It is a thin client of the agent-session REST contract ([ADR094](ADR094-coding-agent-mcp.md), attachments [ADR095](ADR095-agent-attachments.md)) and authenticates like every other command (`bex login`, or `BEX_API_KEY` in CI). Sessions are created in the active workspace (`bex workspace set` or `BEX_WORKSPACE`).

| Command | What it does |
| --- | --- |
| `bex agent run [flags] <task…>` | Start a session. `--repo` (a repository the workspace has connected on GitHub; any other is refused with `AGENT_SESSION_REPO_NOT_CONNECTED`), `--branch`, `--agent` (default `claude`), `--model`, `--template` (the sandbox's size, one of the templates `bex agent models` lists: `agent`, 2 CPU and 4 GB, or `agent-4c-8g`, 4 CPU and 8 GB; without it the workspace's default, which `bex agent env set --default-template` changes and which starts as `agent`; the API refuses any other name and lists the ones there are, and a sandbox killed for memory names its template and the next larger one), `--title`, `--tag` (repeatable), `--attach FILE` (repeatable; uploaded first, found under `/attachments`, where each message puts the files again as you sent them, so a change the agent makes to one is not kept), `--output-schema FILE` (read the result from `outcome.result`), `--max-spend USD`, `--github-cli on\|off\|inherit` (the session's own `gh`, `agentConfig.githubCli`, which only a workspace admin names: a non-admin's on or off is refused with `AGENT_SESSION_GITHUB_CLI_LOCKED`, reason `admin_required`; off turns it off for this session; on turns it on against a workspace whose `gh` is off and is refused, reason `mandatory`, while the workspace's off is mandatory; a child session can only turn it off; without the flag, or `inherit`, the field is left out and the session follows the workspace; `get` shows the binding, `inherit` for a repo session that names none, and `bex agent update --github-cli` changes it later), `--skill NAME[:ARGUMENTS]` (a workspace skill to use this turn, repeatable, up to 5, [ADR099](ADR099-agent-skills.md)), `--secret NAME` (a workspace agent secret, repeatable) and `--secret-from-env NAME[=VAR]` (sends the local env var `VAR`, default `NAME`, as an inline secret for this session only; values are never taken on the command line, [ADR098](ADR098-agent-session-secrets.md)). `-f FILE` reads the task from a file (`-` for stdin). |
| `bex agent send <ags-id> <message…>` | Start the next turn, with `--attach`, `--output-schema`, `--skill`, `--secret` and `--secret-from-env` for that turn, and `--model` to switch the session's model from that turn on (`bex agent models` lists the choices; in `chat`, `/model ID`). While a turn runs, the server queues the message instead (see Waiting below); a queued message switches the model when it runs. |
| `bex agent wait <ags-id>…` | Wait until up to 20 sessions end their turn (`--any`: the first one). |
| `bex agent get <ags-id>` | Show a session and its outcome: state, summary, PR, shared files, result, model cost. When a settled session's latest turn was stopped with `stop`, a `Stopped` row says what became of its unpushed work: `Turn N was interrupted before it finished. Your changes are kept until 2026-11-16 10:00 PST.` (or that they are being saved, were continued, or were lost and why). The text view reads the turn with one extra request that asks for no transcript part; `-o json\|yaml` is the API's session answer and reads nothing more. |
| `bex agent list` | List the workspace's sessions (`--state`, `--phase`, `--tag`, `--repo`, `--archived`, `--mine`, `--created-by` (repeatable, up to 20), `--automation` (an `aut-` id or a name), `--parent`, `--since`/`--until` (RFC 3339 or an age: `24h`, `7d`), `--limit`, `--cursor`). |
| `bex agent logs <ags-id>` | Print the transcript: the agent's messages and one line per tool call (`--turn N`, `--reasoning`; `-o json` prints one transcript row per line). `--follow` streams until the turn ends. A turn stopped with `stop` ends with `■ Turn N was interrupted before it finished.` and, when its unpushed work was kept, is being saved, was continued or was lost, the dashboard's sentence for it (`Your changes are kept until …`, `Your unpushed changes were lost when the retained sandbox expired.`); with `-o json` that turn is printed as the API sent it, after its rows. |
| `bex agent files <ags-id>` | List the files the agent shared (`--direction input` or `all` for the attached ones; `--turn N`). `--download DIR` saves them, checks each SHA-256, never overwrites without `--force`, asks for a new link when a 15-minute download link has expired, and still lists the files that landed when one fails. |
| `bex agent cancel <ags-id>` | Stop the running turn and close the session. |
| `bex agent stop <ags-id>` | End the running turn only: the session stays open and its queued messages run next. Asks for no confirmation. Prints `Stopping the current turn. The session stays open and any queued messages run next; /cancel ends it.` (`-o json` prints the API's answer instead); exit `7` when no turn is running, `8` when the turn is still starting. The turn settles within a few seconds (the server's 15 s tick is only the fallback for a request another replica served), so `bex agent wait` follows it. |
| `bex agent archive` / `unarchive <ags-id>…` | Archive (hide from the default list, read-only) or unarchive one or more sessions. A failure does not stop the others; the command then exits 1 naming each. |
| `bex agent delete <ags-id>` | Delete the session, its transcript and its files (its pull request stays). Asks on a terminal; elsewhere needs `--confirm`. |
| `bex agent tags <ags-id> (<tag>… \| --clear)` | Replace the session's tags, as the API does. |
| `bex agent update <ags-id> --github-cli on\|off\|inherit` | Change the session's settings after it started, as its **Settings** in the dashboard do (`PATCH /v1/agent-sessions/{id}`, w10/m599): `--github-cli` sets its own `gh`, `agentConfig.githubCli`, and `inherit` sends an explicit `null` to follow the workspace's setting, or that of the automation or parent session that started it. Only a workspace admin changes it (`AGENT_SESSION_GITHUB_CLI_LOCKED`, reason `admin_required`), and `on` is refused while the workspace's `gh` off is mandatory (reason `mandatory`). An off refuses the session's next `gh` call and its child sessions'; `gh` returns at its next turn. A child session can only turn `gh` off, and an archived session is refused (`AGENT_SESSION_ARCHIVED`). |
| `bex agent tree <ags-id>` | The tree of child sessions the session belongs to, indented, with state and spend ([ADR102](ADR102-agent-child-sessions.md)). |
| `bex agent cost <ags-id>` | The session's model cost in total and per turn: requests, tokens, models. |
| `bex agent chat [<ags-id>]` | Watch and steer a session live in the terminal (alias `attach`); see [below](#live-sessions-bex-agent-chat). |
| `bex agent handoff [<task…>]` | Hand this checkout's work, uncommitted changes included, to a new session; see [below](#move-work-between-your-machine-and-a-cloud-agent-bex-agent-handoff-pickup-ssh). |
| `bex agent pickup <ags-id>` | Check out a session's branch here to continue its work locally. |
| `bex agent ssh <ags-id> [-- <ssh args…>]` | Open a shell on the session's sandbox with your ssh; a sandbox that closed starts when you connect. |
| `bex agent open <ags-id>` | Open the sandbox in bex desktop (like `bex edit ags-…`) when the session can be opened over SSH, or else print and open the session's dashboard page (`--dashboard` forces it). |

- **Picking and completion.** On a terminal, a command whose one argument is a session (`get`, `logs`, `files`, `cancel`, `stop`, `open`, `delete`, `tree`, `cost`, `chat`) or an automation may leave it out: it lists your 20 most recent sessions (or the workspace's automations) and asks for a number, as Devin's `-r` does. Without a terminal an omitted argument is a usage error, as before. Shell completion (`bex completion …`) suggests session IDs (`ags-…`) and both automation names and IDs (`aut-…`). The picker lists each automation once by name. The workspace lookup and the list request share a 2-second limit. If either fails, Tab quietly returns no suggestions.
- **Sessions by URL.** Every `<ags-id>` may also be the session's dashboard URL (`https://dashboard.bex.co/agents/ags-…`, on any dashboard origin), as Devin's CLI takes a session URL ([ADR106](ADR106-cli-cloud-agents-automations.md) D3). `run --parent <ags-id>` starts a child session; its spend counts against the parent's ceiling.
- **Waiting.** `run` and `send` return as soon as the turn starts. `--wait` polls until it ends; `--follow` streams the transcript while it runs. `--follow` (and `logs --follow` in text) read the live stream ([ADR047](ADR047-cloud-coding-agent-sessions.md) D9): a single-use read ticket from `attach-ticket`, then the gateway's server-sent events with the ticket in `X-Bex-Agent-Ticket` (no bearer), reconnecting with a fresh ticket after a drop and printing each item once. A deployment without the stream, or `logs --follow -o json` (one transcript row per line), polls as before. `--timeout 30m` bounds either one. REST has no blocking wait (`wait_agent_sessions` is MCP-only), so the CLI polls the session with backoff (2 s rising to 15 s; `--follow` backs off the same way while the agent is quiet) and survives up to five consecutive transient failures (a 429, a gateway 5xx or a dropped connection), waiting at least as long as a `Retry-After` asks. Once the session has settled, `--follow` reads the transcript one last time with the same tolerance. If that read still fails, the command warns on stderr that the end of the transcript may be missing, then prints the session and exits by its state as usual: the result is already known (w32/010).
- **Sending to a running session.** The server queues the message (up to 10 per session) and runs it as its own turn when the running one ends. `send` prints `Queued (position N): it runs when the session's running turn ends.` on stderr, the API's answer (the session with `queuedMessage`) on stdout, and exits 0. With `--wait` or `--follow` it then waits for **that message's** turn, not the running one: it polls `GET /v1/agent-sessions/{id}/queued-messages` (2 s rising to 15 s, surviving the same transient failures) until the message is no longer pending, then reads the session and does what the flag does for a message that starts a turn at once: `--wait` waits for the session to settle and exits by its state, `--follow` streams the turn. stdout is then the settled session, as for a direct send. If the message left the queue and the session has had no new turn (the server dropped it, or someone removed it), `send` prints `the queued message was not started; see the session` on stderr and exits 1. `--timeout` covers the queue wait too: a deadline while the message is still queued exits 124 with `the message is still queued after …`, leaves it queued and prints the API's answer to the send; Ctrl-C exits 130 and also leaves it queued. A server from before the queue refuses the message with `409 AGENT_SESSION_TURN_IN_FLIGHT`, exit 1, as it always did.
- **Exit codes.** These apply to `run`/`send` with `--wait` or `--follow`, to `wait`, and to `logs --follow`; `7` and `8` are `stop`'s. With several sessions, a failure wins over a cancel, which wins over needs-input. A plain `get` always exits 0.

  | Code  | Meaning                                                          |
  | ----- | ---------------------------------------------------------------- |
  | `0`   | the turn succeeded                                               |
  | `1`   | the CLI or the API failed (network, auth, a refused request)     |
  | `2`   | usage error                                                      |
  | `3`   | the turn failed; stderr names its `failureReasonCode`            |
  | `4`   | the session was canceled                                         |
  | `5`   | reserved for `needs_input`, which sessions never enter           |
  | `6`   | `automations run` started no session (skipped, denied, failed)   |
  | `7`   | `stop`: no turn is running, so there was nothing to stop         |
  | `8`   | `stop`: the turn is still starting; try again once it is working |
  | `124` | `--timeout` elapsed while the session was still working          |
  | `130` | interrupted (Ctrl-C or SIGTERM)                                  |

- **Output.** `-o json` (or `yaml`) prints the API's own answer on stdout: the session view, a JSON array for several sessions or for `files`. YAML keeps every integer digit for digit, whatever its size (a file's `size`, an id in the session's own `outcome.result`). While `--follow` streams, the transcript goes to stderr so stdout stays parseable.
- **Idempotent create.** Each `run` sends one `Idempotency-Key` and repeats the create, with the same key, after a dropped connection, a 429 or a gateway 5xx. A retry can therefore never start a second session. Pass `--idempotency-key` to make re-running the whole command safe as well, for example keyed on the CI run id.
- **A blank flag.** A flag that names something, `""` or spaces (a CI variable that is empty), is a usage error (exit 2) before anything is sent, not read as left out: `--parent`, `--idempotency-key`, `--repo`, `--attach`, `--output-schema`, `-f`, `--notes`, `--remote`, `files --download`, a secret's `--scope`, `--repo` and `--from-env`, an automation's `--timezone`, and every filter of `list`. Four kinds keep a meaning. A blank `--branch`, `--model`, `--template` or `--title` is the default, as on the API. On `handoff` a blank `--repo` or `--idempotency-key` is the remote's repository or the commit's own key. A blank `--cursor` is the first page. On `automations update` an empty `--repo`, `--branch`, `--model`, `--template`, `--title` or `--output-schema` removes the field. `bex s3` refuses a blank `--region`, `--include` or `--exclude` the same way.

```bash
# In CI: fix a failure, wait for the outcome, and keep the agent's report.
bex agent run --repo acme/api --attach test-output.txt --output-schema schema.json \
  --max-spend 5 --timeout 45m --wait -o json \
  "Make the failing test in test-output.txt pass" > outcome.json
bex agent files "$(jq -r .id outcome.json)" --download ./agent-files
```

### Live sessions: `bex agent chat`

`bex agent chat <ags-id>` (alias `attach`; or `run … --chat`) is a session live in the terminal, Devin's `devin --cloud` ([ADR106](ADR106-cli-cloud-agents-automations.md) D2). It prints a header (`ags-… · repo@branch · model · state · $spent`), the transcript so far, then the agent's work as it happens: its text, one line per tool call (`▸ Bash go test ./...`), a summary at each turn's end (state, PR, cost). `--reasoning` also shows reasoning. With no session and the run flags or a task (`chat --repo acme/api "…"`), it starts one first; with neither, it picks one of your recent sessions.

- **Input is line mode,** not a full-screen UI, so scrollback, tmux and pipes keep working. A message typed while a turn runs is queued on the server, marked `queued — sends when this turn ends (position N)`, and runs as its own turn once the running one ends (bex takes no messages into a running turn); typing again adds another message, up to 10, and a reattached `chat` lists what is still queued. `/stop` ends only the running turn and leaves the session open (`/cancel` ends the session; `bex agent stop` is `/stop` for scripts). Between turns a message is sent at once.
- **Commands:** `/attach FILE` and `/skill NAME[:ARGS]` go with the next message; `/files`, `/open`, `/tags`, `/tree`, `/cost` and `/archive` run the `bex agent` command of that name on the session; `/cancel` asks, then cancels; `/help`; `/quit` or `/exit`.
- **Leaving is not cancelling.** Ctrl-D, Ctrl-C and `/quit` leave; the session keeps running and `bex agent chat <ags-id>` attaches again. There are no permission prompts: cloud sessions run unattended.
- **`--read-only`** watches without sending (for a session you can read but not steer), following each turn someone else starts.
- **A terminal only:** without one, `chat` exits 2 and points to `run --follow` / `logs --follow`.

### Move work between your machine and a Cloud Agent: `bex agent handoff | pickup | ssh`

These are Devin's `/handoff`, `/pickup` and `devin ssh` ([ADR106](ADR106-cli-cloud-agents-automations.md) D5/D6), built on git and SSH you already use. No new bex-api route is involved: a session started on an existing `bex-agent/*` branch begins from it.

- **`handoff [<task…>]`** commits the worktree as it is (tracked changes, plus untracked files `.gitignore` does not exclude; `--tracked-only` sends tracked changes only) through a temporary index: your index, worktree, stash and HEAD stay as they are. It shows the branch, the commit it starts from, a diffstat and the untracked files it sends, then asks (`--confirm` skips; without a terminal, `--confirm` is required). It pushes that commit with your own git to `bex-agent/handoff-<commit>` on `--remote` (default `origin`, whose `github.com` URL names the repository unless `--repo` does), then starts the session there with every `run` flag (`--model`, `--max-spend`, `--secret`, `--skill`, `--attach`, `--wait`, `--follow`) or `--chat`. `--notes FILE` uploads notes the agent finds under `/attachments`. A create the API refuses deletes the pushed branch again. The idempotency key is the commit plus the task, so re-running after a dropped connection resumes the same session. Your local agent's conversation does not travel (bex has no local agent of its own); say what matters in the task or the notes. The pull request targets the repository's default branch.
- **`pickup <ags-id>`** fetches the session's branch from `--remote` and switches to it: a new local branch tracks it; an existing one fast-forwards, and one that has diverged is refused with the commands to reconcile it. Uncommitted changes are refused unless `--stash` stashes them first (untracked files too). The checkout's remote must be the session's repository. Before the agent has pushed, it says so and exits 1. `--wait` waits for the turn to end first; otherwise a running session is noted, since it may push more. The cloud session is untouched and still takes messages.
- **`ssh <ags-id> [-- <ssh args…>]`** runs your `ssh` against the session's sandbox (`ags-…@ssh.bex.co`, as `bex edit ags-…` uses), with your registered SSH key, `~/.ssh/config` and agent. A sandbox that closed starts when you connect: the gateway says so on stderr and the shell opens once it is up ([ADR054 D9](ADR054-open-in-zed.md#d9--an-ssh-login-wakes-a-closed-session-w10m597-2026-11-23)). A canceled or archived session, or a server that offers no SSH into agent sandboxes, says so and exits 1. Port forwarding is not available ([ADR106](ADR106-cli-cloud-agents-automations.md) OD1, `w1/145`). In `chat`, `/ssh` prints this command, since `chat` reads the terminal's input itself, and `/pickup` runs `pickup` in the current directory.

### Agent Automations: `bex agent automations`

`bex agent automations` (aliases `automation`, `aut`) manages [Agent Automations](ADR101-agent-automations.md): one schedule plus the session each fire starts, run as the member who created the automation. It is a thin client of `/v1/agent-automations` ([ADR106](ADR106-cli-cloud-agents-automations.md) D7): the API checks the schedule, the template, the creator and the spend; the CLI shapes requests and prints answers. `<automation>` is an `aut-` id or a name in the active workspace.

| Command | What it does |
| --- | --- |
| `list [--mine]` | The workspace's automations with the schedule in words, next fire and status (`--limit`, `--cursor`). |
| `get <automation>` | One automation: schedule, next and last fire, failures in a row, template summary, version. |
| `create --name NAME <schedule> [template flags] <task…>` | Create one. `--disabled` creates it paused. |
| `update <automation> [flags] [<task…>]` | Change only what the flags and a new task name; everything else keeps its stored value. The write carries the version it read, so a concurrent edit is refused (`AGENT_AUTOMATION_CONFLICT`: re-run to apply on top). |
| `delete <automation>` | Delete it and its run history; its sessions stay. |
| `pause` / `resume <automation>` | Stop or restart firing; `resume` re-validates the automation. |
| `run <automation>` | Fire it once now (the schedule does not move). With `--wait`/`--follow`/`--timeout`, wait on the session and exit by its state; a run that started nothing exits **6**. |
| `take-over <automation>` | A workspace admin becomes its creator; it then runs as them. |
| `runs <automation>` | Run history: fire time, outcome, session, missed ticks, error. |
| `apply -f FILE\|DIR\|-` | Create or update automations from definition files (below). |
| `export (<automation>… \| --all)` | Print automations as definitions `apply` reads. |

`delete`, `take-over` and an `apply` that writes ask on a terminal and need `--confirm` elsewhere.

- **Schedule flags.** `create` takes exactly one of `--every hour --minute M`, `--every day --at HH:MM`, `--every week --at HH:MM --on mon,thu`, `--once TIME` or `--cron "M H DoM Mon DoW"`. `--timezone` is an IANA name and defaults to this machine's (`$TZ`, else the `/etc/localtime` link), printed on stderr; with no IANA name found the command asks for `--timezone`. `--ends TIME` stops firing (exclusive; a bare date `YYYY-MM-DD` includes that whole day) and `--no-end` removes it. `--once` and `--ends` take RFC 3339 or `YYYY-MM-DDTHH:MM` read in the time zone. On `update`, a new `--every`/`--once`/`--cron` keeps the time zone, the end and the stored fields the new frequency still uses (a day schedule switched to `--every week --on mon` keeps its `--at`), and drops the rest; other schedule flags change only their field.
- **Template flags** are `run`'s: `--repo`, `--branch`, `--agent`, `--model`, `--template`, `--title`, `--tag`, `--max-spend`, `--github-cli`, `--skill`, `--secret`, `--output-schema`, and the task as arguments or `-f FILE`. A template on the platform model needs `--max-spend` (`AGENT_AUTOMATION_SPEND_LIMIT_REQUIRED`). `--github-cli on\|off\|inherit` is `template.agentConfig.githubCli`, the `gh` of the sessions the automation starts (only a workspace admin sets or changes it, and an on is refused under a mandatory off, with `AGENT_AUTOMATION_GITHUB_CLI_LOCKED` as on `run`); without a binding they follow the workspace's automations default. On `update` no flag keeps the stored binding and `inherit` removes it; a change reaches running sessions at their next `gh` call. `get` shows it, and `export`/`apply` carry it like any template field (`githubCli: null` in a file returns to inheriting). `--attach`, `--secret-from-env`, `--idempotency-key` and `--parent` belong to a single session and are refused with the reason.
- **Definition files.** A definition is the REST create body, in YAML or JSON: `name`, `enabled`, `triggers`, `template`, `overlapPolicy` (`skip`, the only policy so far) and `notifications`. A file may hold several YAML documents; a directory contributes its `*.yaml`, `*.yml` and `*.json`. Any other key (such as `id` or `version` pasted from `get -o yaml`) is refused before anything is sent; `export` prints the right shape.
- **`apply`** matches each definition by name: a missing automation is created, a changed one updated (with the version it read), the rest left alone. It compares only the fields a file sets, because the API fills defaults such as the title, and an update keeps what the file leaves out: a `template` or `notifications` object is sent with the file's fields laid over the stored ones, so a file may name only `template.task`, while `triggers` are replaced as the file writes them. To clear a field, set it empty. It never deletes: an automation missing from the files stays. `--dry-run` prints the plan and each changed field without writing. An automation someone else created answers `AGENT_AUTOMATION_NOT_CREATOR`; a workspace admin can `take-over` it first. One failed definition does not stop the others, and the command exits 1 naming how many failed. An automation the platform paused (`pausedReason`) is not resumed by `enabled: true`; `apply` says to `resume` it.
- **`export`** prints each automation's `name`, `enabled`, `triggers`, `template`, `overlapPolicy` and `notifications` as YAML documents (`-o json`: a JSON array), so `export | apply -f -` changes nothing.
- **Output.** `-o json` (or `yaml`) prints the API's own answer; `apply -o json` prints the plan, with each written automation under `automation`.

```yaml
# .bex/automations/nightly-deps.yaml
name: nightly-deps
triggers:
  - type: schedule
    schedule:
      { frequency: week, at: "03:00", weekdays: [mon], timezone: Europe/Berlin }
template:
  repo: acme/api
  task: Update dependencies, run the tests, open a draft PR.
  agentConfig: { agent: claude }
  maxSpendUSD: 5
  secretNames: [NPM_TOKEN]
```

```bash
# Preview in a pull request, apply on main.
bex agent automations apply -f .bex/automations/ --dry-run
bex agent automations apply -f .bex/automations/ --confirm
# Test one now; fail the job if it started nothing or the session failed.
bex agent automations run nightly-deps --wait --timeout 45m -o json > session.json
```

### Workspace agent configuration: `bex agent secrets | skills | env | models`

These manage what sessions and automation templates refer to by name ([ADR106](ADR106-cli-cloud-agents-automations.md) D8), each a thin client of its route. Writes to skills and the environment need a workspace admin; the API enforces it.

| Command | What it does |
| --- | --- |
| `secrets list` | The workspace's agent secret names ([ADR098](ADR098-agent-session-secrets.md)); values are never shown. |
| `secrets set NAME [--from-env VAR]` | Create or replace a secret. The value comes from `--from-env`, a hidden prompt on a terminal, or stdin (one trailing newline dropped), never from an argument. |
| `secrets delete NAME` | Delete it (asks, or `--confirm`). Sessions that name it then fail to start. |
| `skills list` | The workspace skills ([ADR099](ADR099-agent-skills.md)): name, version, enabled, triggers, description. |
| `skills get NAME [--version N]` | Print the skill's SKILL.md, or one saved version of it. |
| `skills create -f SKILL.md` / `skills update NAME -f SKILL.md` | Save a whole SKILL.md (YAML frontmatter with `name` and `description`, then the body); `-` reads stdin. Each save keeps a version. |
| `skills versions NAME` / `skills delete NAME` | The version history (`--limit`, `--cursor`); delete the skill and its history. |
| `env` | The agent environment: network tier, custom hosts, whether sessions get the GitHub CLI (`gh`) and whether its off is mandatory, the automations `gh` default (`inherit`, `on` or `off`), default model (marked when it is turned off, with the platform default that runs instead), whether the workspace allows all catalog models or keeps an allowlist (`Models allowed`), the platform catalog models members may choose and the ones an admin turned off, default sandbox template with its size, model source, monthly spend cap and month-to-date spend. |
| `env set …` | Change only what the flags name: `--network-tier`, `--custom-host` (repeatable, replaces the list) or `--no-custom-hosts`, `--default-model` (`""` returns to the provider default; on the platform model one of the models `env` and `models` list), `--models all` (`allowAllModels`: every platform catalog model, one added to the catalog later included) or `--models ID,ID…` (an allowlist, even when it names every catalog model: it replaces the platform catalog models members may choose and turns the catalog's others off, and a model added to the catalog later stays off until an admin turns it on; it must keep the catalog's default, else `AGENT_ENVIRONMENT_MODELS_INVALID`; a session, message or automation naming a turned-off model is refused with `AGENT_SESSION_MODEL_NOT_OFFERED`, and one already on it runs the workspace default from its next turn), `--default-template` (the sandbox template sessions and automation runs naming none run on, one of those `models` lists; `""` returns to `agent`; sessions created afterwards use it), `--github-cli on\|off` (off turns `gh` off for the workspace's sessions: turns dispatched afterwards get no `gh` configuration and a running session's next `gh` call is refused with a message naming the setting, while Git pushes to the session branch and the `bex` MCP tools keep working; on, the default, turns it back on), `--automations-github-cli on\|off\|inherit` (`automationsGithubCliEnabled`, the `gh` of the sessions automations start; `inherit` sends an explicit `null` and follows `--github-cli`; an automation's own binding wins; on is refused with `AGENT_ENVIRONMENT_GITHUB_CLI_LOCKED` while the off is mandatory), `--github-cli-mandatory on\|off` (`githubCliMandatory`: while `gh` is off, no automations default, automation or session turns it back on, and saving one that would is refused with a `…_GITHUB_CLI_LOCKED` code, reason `mandatory`; no effect while `gh` is on), `--idle-timeout MINUTES` (`idleTimeoutMinutes`, how long the sandbox of a session a person started stays up after its turn ends or its last editor disconnects, 5 to 120; Enterprise workspaces only, any other plan is refused with `PLAN_FEATURE_REQUIRED` and keeps 5; automations' and child sessions' sandboxes close when their turn ends; `env` shows it as `Idle timeout`), `--spend-cap USD\|default`, `--model-key-stdin` (the workspace's own model key, from stdin or a hidden prompt) or `--clear-model-key`. |
| `models` | Whether the workspace is ready for sessions, the GitHub connection, and each agent with whether it can reach its model and the model a session runs when it names none; below, the models an agent can choose from (the platform model catalog models the workspace's admins left on), the default marked, and the sandbox templates a session can name with `--template`, each with its CPU and memory and the workspace default marked. A fixed-model agent (`deepseek`, `muse`) shows its one model; on the workspace's own key any model its provider serves is accepted. |

Workspace skills are what cloud sessions read; skills for the coding agents on your own machine are [`bex skills`](#compatibility-and-branding-limits).

### Self-update: `bex upgrade`

`bex upgrade` updates a raw-binary install in place. It resolves the newest `bex-cli/v*` GitHub release, downloads the archive for the running OS/arch, **verifies it before installing** — the release's cosign keyless signature over `checksums.txt` (pinned to the bex-cli release workflow's Fulcio identity), then the archive's SHA-256 against that signed `checksums.txt` — and atomically replaces the running binary (a failure at any step leaves the original untouched).

- **`bex upgrade -n` / `--check`** reports whether a newer release exists without installing it.
- **Already current / dev builds:** a matching version no-ops with "already up to date"; a `dev` build (no release identity) refuses.
- **Package-manager installs are left alone.** When the binary lives under a Homebrew path (Cellar / `opt/homebrew` / Linuxbrew), `bex upgrade` prints `brew upgrade bex` instead of overwriting files the package manager owns.
- Signature verification is in-process (no `cosign` binary required) and **fail-closed**: if the sigstore trusted root can't be fetched, or the signature/identity/checksum doesn't verify, the upgrade aborts.

## SSH into a sandbox

Render's changelog of 2026-12-23 says to "connect using any standard SSH client with your sandbox's ID as the SSH username: `ssh sbx-abc123@ssh.oregon.render.com`". On bex use the same username on bex's one SSH host, with the key you registered for services:

```sh
ssh sbx-…@ssh.bex.co
ssh sbx-…@ssh.bex.co 'echo ok'
```

The shell starts where `bex sandboxes exec` commands start, and a suspended sandbox resumes when you log in. A login that cannot open says why in the banner. The sandbox drawer in the dashboard has a Shell tab that opens the same shell in the browser. `bex ssh sbx-…` keeps the pinned Render CLI's answer, `No service found with name or ID 'sbx-…'`, as Render's own CLI does: it has no sandbox SSH. The details are [ADR104 § SSH into a sandbox](ADR104-sandbox-render-parity.md#ssh-into-a-sandbox-w8-routinem991).

## Canceling a running query over `bex psql`

Pressing Ctrl+C in `bex psql` (and in any psql connected to a `*.db.bex.co` external URL) does **not** stop the running statement: psql, including 18.x, sends PostgreSQL's legacy cancel request, a plaintext packet with no TLS server name. bex's shared external endpoint routes every connection by TLS SNI and never decrypts it (ADR009 § TLS passthrough), so that packet has nowhere to go. The query runs to completion and the session stays usable. This is a user-signed difference from Render (w8-routine/m87, ADR018).

To cancel, use either of these, which do reach the database:

- a client built on **libpq 17 or newer that calls `PQcancelCreate`/`PQcancelBlocking`** (the TLS cancel connection carries the server name), for example a driver's cancel method backed by that API;
- `SELECT pg_cancel_backend(<pid>)` from a second session to the same database (`SELECT pg_backend_pid()` in the first session names the pid).

Internal connections from services in the same workspace are not affected.

## Secret files must be UTF-8 text

`--secret-file name:./path` (on `services create`) sends the file as a JSON string, the only shape Render's API takes on every surface. The pinned client sends `string(data)`, and JSON encoding replaces every invalid UTF-8 byte with U+FFFD, so a **binary** file (a keystore, `.p12`, DER certificate) reaches `/etc/secrets/` silently altered, with the command still exiting 0 (w8-routine/029). The unmodified `render` binary does the same against Render. Text files of any size up to the limit round-trip byte for byte.

For a binary file, store it base64-encoded and decode it when the service starts:

```bash
base64 < keystore.p12 > keystore.b64            # locally (macOS or Linux)
bex services create … --secret-file keystore.b64:./keystore.b64
# in the start command:
base64 -d /etc/secrets/keystore.b64 > /tmp/keystore.p12
```

The dashboard's Upload files reads a file as text, as Render's does, so a binary file is added and saved with its invalid bytes replaced by U+FFFD, with no warning (w4/808), and a leading byte-order mark is dropped (w4/815). Upload the base64 copy there too.

## Object storage: `bex ea objects`

`bex ea objects list|put|get|delete` is Render's early-access object storage, served unchanged ([ADR112](ADR112-object-storage.md)). Your objects live in your workspace's `render-<region>` bucket on Wasabi. `put` and `get` upload and download straight to a presigned URL, so the bytes never pass through bex-api.

```sh
bex ea objects put backups/users.ndjson --file ./users.ndjson --region oregon
bex ea objects list --region oregon --limit 200
```

**A failed download can delete an existing file.** `bex ea objects get --file` opens and truncates the destination before fetching the object. If the key is missing or the transfer fails, the CLI removes that file. This also applies to `--local`. Redirecting stdout with `> out.ndjson` also truncates the file before the download starts.

To replace `out.ndjson` only after a successful download, use a temporary file in the same directory.

```sh
(
  tmp=$(mktemp ./out.ndjson.XXXXXXXX) || exit 1
  trap 'rm -f "$tmp"' EXIT
  bex ea objects get backups/users.ndjson --file "$tmp" --region oregon &&
    mv -f "$tmp" ./out.ndjson
)
```

When you no longer need the remote backup, delete it separately.

```sh
bex ea objects delete backups/users.ndjson --region oregon --yes
```

bex serves two regions, `oregon` and `frankfurt`; any other region answers 400. For buckets, listing, `sync` and presigned URLs of your own, use [`bex s3`](#buckets-objects-sync-and-presigned-urls-bex-s3). The limits are 5 GiB per object, 100 GB and 1,000,000 objects per workspace per region, and keys of 1 to 1024 bytes with no `.` or `..` segment. Render has not published its own limits, so these are bex's, listed with their status in the [object storage row of ADR018](ADR018-render-parity.md). A Render API key reaches every object of its workspace, as on Render. These commands need `bex` v0.7.0 or newer; run `bex upgrade` on an older binary. The unmodified `render` CLI works against bex too. If the platform has no Wasabi credential installed, the commands say that object storage is not offered yet. `--local` stays upstream's filesystem mode under `.render/objects/` and never calls bex.

### Buckets, objects, sync and presigned URLs: `bex s3`

`bex s3` is bex's own client of its S3-compatible object storage ([ADR112](ADR112-object-storage.md) D3). It signs and sends its own requests and needs nothing else installed: no AWS CLI, no `rclone`, no config file. Sign in with `bex login`; a key is made for you.

```sh
bex s3 mb s3://photos --region frankfurt     # a bucket in Frankfurt (the default is Oregon)
bex s3 cp cat.jpg s3://photos/cat.jpg
bex s3 ls s3://photos/
bex s3 sync ./site s3://photos/site
bex s3 presign s3://photos/cat.jpg --expires-in 3600
bex s3 cors set photos --file cors.json
bex s3 public photos enable                  # publish the bucket read-only (workspace admin)
```

**The commands.**

| Command | What it does |
| --- | --- |
| `bex s3 ls [s3://bucket[/prefix]]` | No argument: the workspace's buckets, the `render-` system buckets included. With a prefix: one level, a `PRE name/` line per folder and then date, size and name per object. `--recursive` lists every key with its full key; `--human-readable` and `--summarize`. A prefix matches by its characters, as on S3. |
| `bex s3 cp <from> <to>` | A file to a bucket, an object to a file, or an object to an object inside one workspace and region (copied on the server). `-` is standard input or output. `--recursive` copies a directory or a prefix; `--include` and `--exclude` pick paths by glob, the last matching one deciding; `--content-type`, `--metadata key=value` (repeatable), `--dryrun`, `--no-progress`, `--concurrency`. |
| `bex s3 mv <from> <to>` | `cp`, then deletes each source, only after its own copy succeeded. Same flags. |
| `bex s3 rm s3://bucket/key` | Deletes an object (a missing key is not an error, as on S3) and asks first in a terminal (below). `--recursive` deletes everything under the prefix in batches of 1,000; `--include`, `--exclude`, `--dryrun`, `--yes`, `--concurrency`. |
| `bex s3 sync <from> <to>` | Makes the destination hold what the source holds: copies files or objects that are missing, differ in size or are newer in the source (times in whole seconds), between a directory and a prefix in either direction or between two prefixes. Run again it copies nothing. `--delete` also deletes what only the destination has, and asks first in a terminal (below); `--size-only`, `--include`, `--exclude`, `--dryrun`, `--yes`. |
| `bex s3 mb s3://bucket [--region oregon\|frankfurt]` | Makes a bucket. |
| `bex s3 rb s3://bucket [--force]` | Removes a bucket; `--force` deletes its objects first and asks first in a terminal (below). A bucket with unfinished multipart uploads is refused (bex aborts them seven days after they start); a `render-` system bucket cannot be removed. |
| `bex s3 presign s3://bucket/key [--expires-in 3600]` | Prints a URL that reads the object with no key, for at most 604800 seconds. It stops working when the key that signed it expires, twelve hours for the key bex makes; the command says so when `--expires-in` is longer. |
| `bex s3 cors get\|set\|delete <bucket>` | A bucket's CORS rules. `set --file rules.json` reads the S3 API's JSON document (`{"CORSRules": [...]}`) and replaces the rules; `get -o json` prints a document `set` accepts; a bucket with no rules prints `no CORS rules`. |
| `bex s3 lifecycle get\|set\|delete <bucket>` | A bucket's expiry rules, the same way (`{"Rules": [...]}`). |
| `bex s3 info <bucket>` / `s3://bucket/key` | A bucket's region, public host, objects and bytes as of the last hourly count; or an object's size, ETag, time, content type and user metadata. |
| `bex s3 env` | Prints the endpoint and the key as `export` lines for another S3 client (an AWS SDK program, boto3, rclone's `RCLONE_S3_*`, s5cmd's `S3_ENDPOINT_URL`) and the settings no variable carries. `eval "$(bex s3 env)"` loads them; `-o json` prints them as data. |
| `bex s3 keys create [--name N] [--permission read\|readwrite] [--expires-in 12h]` | Creates a key. Without `--expires-in` it never expires (for CI, rclone, Terraform). The secret is printed once, never again; `-o json` prints the API's own answer. |
| `bex s3 keys list` / `revoke <id>…` | Lists the workspace's keys (status, expiry, last use) and revokes some; a revoked key stops working within 30 seconds. |
| `bex s3 public <bucket> enable\|disable\|status` | Publishes a bucket (below). |

A name `bex s3` does not define is an `unknown command`; to run another S3 tool against bex, `bex s3 env` prints what it needs. Output is one line per object, as in `upload: ./cat.jpg to s3://photos/cat.jpg`, `download:`, `copy:`, `move:`, `delete: s3://photos/cat.jpg`, `make_bucket: photos`; `--dryrun` prefixes `(dryrun) ` and changes nothing; `-o json` and `-o yaml` print the same results as data under `results`. Progress goes to stderr, and only to a terminal.

**Asking before a delete.** `rm`, `rb --force` and `sync --delete` ask in a terminal, before any request is made, in the words of `bex ea objects delete`:

```text
$ bex s3 rm s3://photos/cat.jpg
Are you sure you want to delete object 's3://photos/cat.jpg'? This cannot be undone. [y/N]: y
$ bex s3 rm s3://photos/tmp --recursive
Are you sure you want to delete every object under 's3://photos/tmp/'? This cannot be undone. [y/N]: y
```

`ea objects delete` names the object by its key, since it has no buckets; `rm` names it by its `s3://bucket/key`. Only `y` or `yes` goes on; any other answer, or an end of input, prints `Delete canceled.` and exits `0` having deleted nothing. `--yes` (`-y`) and the global `--confirm` ("Skip all confirmation prompts") skip the question. A run that is not a terminal never asks: the root command reads it the way it does for `ea objects delete`, so a pipe on stdin, stdout or stderr, `CI`, `TERM=dumb`, `RENDER_OUTPUT`, or `-o json|yaml|text` means no question, which is how a script runs these commands unchanged. `--dryrun` deletes nothing and is never asked, and `rb` without `--force` removes an empty bucket and does not ask. The source delete of `mv` does not ask, since its bytes survive at the destination. `bex ea objects delete` itself reads `--yes` only and still asks under `--confirm`.

**How it transfers.**

- Files go in 8 MiB parts, grown so an object fits in 10,000 parts, and at most `--concurrency` requests (default 8, at most 10) are in flight at once, whole command included, so a second command in the same workspace is not refused with `SlowDown` (the gateway admits 16 streams per workspace on each replica). The SDK retries a throttled or failed request before a command fails.
- A download is written to a temporary file beside its target and renamed when it is whole, so a failed or interrupted transfer leaves no partial file and does not replace an older one; the file gets the object's modification time, which is what lets a second `sync` copy nothing.
- A recursive command reads `s3://photos/2023` as the folder `2023/`: it never touches `2023-old/`. `ls` is the exception and matches by characters.
- `sync` reads both sides in key order, one page at a time, so a tree of millions of files is not held in memory. Only regular files are copied: a symbolic link, a device or a socket is skipped with one warning each. A directory that cannot be read stops the sync before any delete.
- One file failing is reported and the rest go on, and the command exits `1`; an error every later request would meet (an expired key, a quota, a refused operation) stops it. A command line that is wrong exits `2`, before any key is made.
- A key must be 1 to 1,024 bytes of UTF-8 with no leading or doubled slash, no `.` or `..` segment, and no backslash or control character ([ADR112](ADR112-object-storage.md) D7). `bex s3` refuses an `s3://` argument that breaks the rule before it sends anything, with exit `2` and the rule (`bex s3 cp a.txt s3://photos/x/../y`). Without that check the edge would clean the path and the request would fail its signature check. In a recursive upload or a `sync`, a file whose name holds a backslash or a control character is reported as failed, and the rest go on.

**What `bex s3` sets, and what it keeps out.**

- The endpoint is `https://objects.onbex.co`, path style, signed for the region `oregon` (`--region` overrides it). A control plane that is not the production one names its endpoint in `BEX_S3_ENDPOINT`.
- **A key is made for you.** `bex s3` makes an ephemeral key for the signed-in person in the active workspace (`bex workspace set`), good for twelve hours, keeps it in `~/.bex/state/s3/` with mode 0600 and replaces it when under one hour is left. Many commands started at once on a machine with no key make one. A command that outlives its key fails with a `403` that is not retried, and says so; a URL from `bex s3 presign` dies with its key whatever `--expires-in` says. For a transfer over hours, or a URL that must live longer, use a persistent key.
- **A persistent key from the environment.** With `BEX_S3_ACCESS_KEY_ID` and `BEX_S3_SECRET_ACCESS_KEY` set (both, or neither), `bex s3` uses that key and makes none: it needs no sign-in, no workspace and no `bex-api`, which is how CI, which has only an API key, uses it. Make the key once with `bex s3 keys create`.
- **Nothing of yours is read.** The client's configuration is built in code: your `~/.aws`, `AWS_PROFILE`, `AWS_ENDPOINT_URL` and every other `AWS_` variable change nothing, so your cloud credentials are never sent to bex and bex's key never lands in a file of theirs. A proxy in `HTTPS_PROXY` and a CA bundle in `SSL_CERT_FILE` are the Go runtime's, as for every bex command.
- Creating or revoking a key is a person's act: an API key (`BEX_API_KEY`) cannot do either, so in CI make a persistent key once from a signed-in session.
- This needs `bex` v0.9.0 or newer (`bex upgrade`); an older release lacks most of these commands, and `bex s3api`, which v0.8.0 had, is gone.

**Flags, output and exit codes.** They follow the other bex-native commands (`bex agent`): `-o json|yaml|text` (`bex s3 env` and the object listing print their own structure), exit `2` for a usage error (a malformed bucket name or key id, an object key bex cannot serve, an unknown action or flag, a missing or extra argument, `--concurrency` over 10, `--expires-in` outside its range) and `1` for any other failure. The key and bucket commands use the active workspace (`bex workspace set` or `BEX_WORKSPACE`; there is no per-command `--workspace`). Render has no S3 command and `bex ea objects` is unchanged, so there is no Render convention to match beyond these and the question before a bulk delete (above).

**Keys.** A key acts as the person who made it, in one workspace, with `read` (list and get) or `readwrite` (everything else) as a ceiling, and reaches every bucket of that workspace (per-bucket keys are not offered). It never holds the admin role, so a leaked key cannot publish a bucket. A key is revoked with its person: removing a member or deleting an account deletes the keys they made, and re-adding the person revives nothing. A workspace holds at most 100 live persistent keys and a person at most 20 live ephemeral ones; revoked and expired keys disappear after 7 days.

**Using other tools.** Any S3 client works with the endpoint, a key and path-style addressing; bex serves no virtual-hosted style (`<bucket>.objects.onbex.co`), so a tool that defaults to it must be told. `bex s3 env` has the values, and a persistent key (`bex s3 keys create`) is the one to hand to a tool that runs unattended.

- **An AWS SDK program or the AWS CLI:** `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_REGION`, the endpoint (`AWS_ENDPOINT_URL_S3` or `--endpoint-url`) and path-style addressing (`addressing_style = path` under `s3` in the tool's config).
- **rclone:** `RCLONE_S3_PROVIDER=Other`, the endpoint, the key and `RCLONE_S3_REGION` (rclone uses path style by default); then `rclone sync ./site :s3:photos/site`.
- **boto3:** `boto3.client("s3", endpoint_url="https://objects.onbex.co", config=Config(s3={"addressing_style": "path"}))`.
- **Terraform's AWS provider:** `s3_use_path_style = true`. It is not tested against bex, and attributes it reads on a bucket (versioning, ACLs, tags, encryption) answer `501`.
- **Presigned URLs** made with any SDK work until their key expires (at most 7 days for a persistent key).

**What the S3 API serves** (to `bex s3` and to any other client): bucket create, delete, head, location and listing; `PutObject`, `GetObject` with `Range` and the conditional headers, `HeadObject`, `DeleteObject`, `DeleteObjects`; `CopyObject` and `UploadPartCopy` inside one workspace and region (up to 5 GiB); `ListObjectsV2` and `ListObjects`; the whole multipart family; CORS and lifecycle (below); and `GetObjectTagging`, which is always empty. Objects are never versioned and every object is private. Differences from S3 that you will meet:

- **Two regions.** `mb --region frankfurt` (also `eu-central-1`, `eu-central-2`) or `oregon` (`us-west-1`, `us-west-2`; the default). Any other value answers `InvalidLocationConstraint`; bex does not compare a request's signing region with the bucket's. A bucket name is 3 to 63 lowercase letters, digits and hyphens, unique **within your workspace** (never `BucketAlreadyExists`), cannot start with `render-` and never changes. The workspace's `render-oregon` and `render-frankfurt` buckets, where `bex ea objects` keeps its objects, show up in `ls` and cannot be deleted; an object put either way is read the other way.
- **Not implemented, answered `501`:** versioning, ACLs and `x-amz-acl` other than `private`, bucket policies (publish with `bex s3 public`), tag writes and `x-amz-tagging`, object lock (`x-amz-bucket-object-lock-enabled: false` is accepted), encryption settings, replication, notifications, website hosting, accelerate, S3 Select, storage classes other than `STANDARD`, conditional writes (`If-None-Match` and `If-Match` on a put, which Terraform's state lock uses), signed-chunk payloads and SigV2, copies across workspaces or regions, a multipart listing with a `delimiter`, and a listing delimiter that is not one ASCII character.
- **Keys** are 1 to 1024 bytes and have no `.` or `..` segment, no doubled slash, no leading slash, no backslash and no control character: Traefik cleans such paths before bex sees them, so a client that sends one fails with `SignatureDoesNotMatch`. A put replaces an object; a delete of a missing key succeeds, as on S3.
- **Downloads are served as attachments** (`Content-Disposition: attachment` unless the object stored one, `nosniff`, no script), so a browser that follows a link never runs your HTML on bex's origin.

**Limits.** 5 GiB per object and part-count 10,000 (parts of 5 MiB or more, as Wasabi enforces; `bex s3` refuses a file past 5 GiB before sending anything, and an upload from a stream fails at that mark), 100 open multipart uploads per workspace (abandoned for 7 days: aborted), 1,000 buckets, 100 GB and 1,000,000 objects per workspace per region (a put over a cap is `403 QuotaExceeded`), 16 uploads or downloads at once per workspace on each of the two gateway replicas (`503 SlowDown`, which clients retry), reads paced at 8 MiB/s and uploads at 16 MiB/s per workspace per replica (one upload runs at that pace to `oregon` as to `frankfurt`: a single 2 GiB `PutObject` to `oregon` took 134 s, and 5 GiB takes about 5.5 minutes), 100 requests a second per workspace and 50 per key, and 5 listings a second. Every upload or download is cut off after 30 minutes, so 5 GiB in one request needs your own link to carry about 3 MiB/s; on a slower link, or with several large uploads at once in one workspace (they share the pace), use multipart, as `bex s3 cp`, rclone and boto3 do above 8 MiB, because its parts retry on their own. Reads are also limited to the larger of the bytes you store and 5 GiB a month, counted over both regions together: past it a read answers `403 QuotaExceeded` in every region until the month turns in UTC, and the message names the date reads resume. **A listing counts as egress** (Wasabi counts what a LIST reads), so a loop that lists a bucket of millions of objects spends the shared allowance. An upload URL from `bex ea objects put` counts its size when it is made, used or not. Deletes, overwrites and unused upload URLs free quota at the next count, within an hour or two for a region of up to 2,500 objects near its cap and up to 72 hours later for a large region, so a `sync --delete` that frees space and refills it can be refused meanwhile. Each number is bex's own (Render and Wasabi publish none to match), recorded with its status in [ADR018](ADR018-render-parity.md). Downloads count toward your workspace's outbound bandwidth: your plan includes 5 GB a month on Hobby, 25 GB on Pro and 1,000 GB on Scale and Enterprise, shared with your services, and beyond it a GB costs $0.015. That covers `bex s3` and other S3 clients, public buckets and `bex ea objects get`; uploads, listings and copies are not charged. Objects live on one provider in one region with no replica.

**CORS and lifecycle.** `bex s3 cors set` (S3's `PutBucketCors`) keeps up to 100 rules and 64 KiB per bucket; bex applies them on a public bucket's host and to presigned URLs on `objects.onbex.co` (the preflight names no credential, so the rule is found from the key id inside the presigned URL; a browser SDK that signs with headers cannot be served). `bex s3 lifecycle set` (`PutBucketLifecycleConfiguration`) takes `Filter.Prefix`, `Status`, `Expiration` (`Days` from 1 to 36,500, or a `Date` at midnight UTC, written `2027-01-01` or `2027-01-01T00:00:00Z`) and `AbortIncompleteMultipartUpload`; `Transition`, noncurrent-version and tag or size filters answer `501`. A prefix with a control character, or a file that is not UTF-8, is refused before anything is sent, because the rule stored would not be the one in the file. Rules run in an hourly sweep, at most 10,000 deletions per rule per run (a region with many objects is listed less often, so a rule can run up to 72 hours late). A short expiry saves nothing on storage: Wasabi bills a 90-day minimum per object, and whether it bills the rest for an object deleted sooner is unverified.

#### Public buckets: `bex s3 public`

```sh
bex s3 public photos enable      # prints https://pub-<id>.<hosting domain>/<key>
bex s3 public photos status
bex s3 public photos disable
```

With a bucket public, anyone can read its objects over the web at `https://pub-<id>.<hosting domain>/<key>` with no credential. Publishing is not an S3 call and not something an access key can do: it needs the workspace's admin role, as an admin's login or as an admin's API key with `Read & write` on both Object storage and Workspaces (`status` needs only read access), and `put-bucket-policy` answers `501`. It follows Cloudflare's `r2.dev` public development URL ([ADR112](ADR112-object-storage.md) D4, [ADR018](ADR018-render-parity.md)); Render has no public buckets. A deployment with no hosting domain refuses to publish.

- **What is served.** `GET` and `HEAD` of one object at a time, with `Range` (partial content) and conditional requests (`ETag`, `Last-Modified`), the `Content-Type` and `Cache-Control` the object was stored with, and `X-Content-Type-Options: nosniff`. The root and any path that is not a valid key answer `404`; there is no listing and no directory index. Anything but `GET`, `HEAD` and a CORS preflight answers `405`. A private, deleted or unknown bucket answers `404`, the same answer.
- **CORS.** The rules you stored apply to the public host, including the preflight. A bucket with no rules sends no CORS headers; credentials are never allowed.
- **Turning it off takes up to 30 seconds** to reach every visitor (24.5 seconds measured on production), and a changed object up to 60 seconds, because the host serves from a short cache.
- **Not for production traffic.** Like `r2.dev`, the host is rate-limited and is not a CDN: it caps requests and bandwidth per bucket and per workspace (2 MiB a second per bucket and 4 MiB a second per workspace on each gateway replica, so about twice that in all; a refusal is `429` with `Retry-After`), serves one provider from one region, and offers no custom domain, caching rules or signed URLs.
- **A shared domain.** The host is under the platform's shared hosting domain, as tenant apps and static sites are, so a page served from a public bucket shares a registrable domain with them. Serve only content you would put on a static site, and do not host untrusted uploads from a public bucket.
- **Egress is the exposure, and it is shared.** Bytes read from a public bucket count toward the workspace's outbound bandwidth, whoever reads them: they use the plan's included bandwidth and cost $0.015 per GB beyond it. bex's storage provider asks that egress stay at or below the bytes stored, across all customers, so bex can switch the public hosts off to protect it. Do not rely on a public bucket for anything that must stay up.

bex's S3 surface is tested against the real clients: the AWS SDK for Go v2 suite runs with every build, and every week [`scripts/s3-contract.sh`](../scripts/s3-contract.sh) runs the pinned aws-cli v2, rclone and boto3, and a `bex` built from the tree, with their own defaults against the real gateway (their defaults are recorded in ADR112 § Not verified). `bex ea objects` and the unmodified `render` CLI keep their own routes and are unaffected.

## Compatibility and branding limits

`bex` imports the pinned upstream command package; it does not fork or vendor it. A Layer-1 overlay in `lego/cli/internal/branding` mutates the exported `cmd.RootCmd` after Bex-native commands attach:

- **Help chrome:** `Use` is `bex`, examples/Short/Long get safe string rewrites (backtick-, single-, and double-quoted `render …` command references, line-leading bare commands, and the `on/to/of/with/from/the/your Render` phrases), help prints `bex CLI v…`, and the ungrouped-commands header matches `CommandPath == "bex"`. Hostnames such as `render.com` are never rewritten globally; a help page that cites `render.com/docs` carries a narrow per-command override instead. `jobs create` drops its `render.com/docs/one-off-jobs` comment, which has no Bex page (w7/045). `ssh` links `https://bex.co/docs/platform/ssh#register-a-public-key` and `ea blueprints` links `https://bex.co/docs/platform/blueprints` (`branding.helpDocsLinks`, w32/008). A test walks every help page, so a pin bump that adds such a link to a served command fails CI.
- **`bex docs`:** opens the public Bex docs site, `https://bex.co/docs` (`branding.DocsURL`), as `render docs` opens `render.com/docs`.
- **`bex -v`:** leads with `bex vX.Y.Z`, then a separate `compatible with Render CLI v…` line; update checks still hit this repo's `bex-cli/v*` releases.

Safe rewrites preserve **`render.yaml`** (and the `bex.yml` filename alias).

**Run-time command references name `bex` (user decision 2026-11-07, w2/m263 D4=A).** Upstream output that tells the user to run `render <command>` says `bex <command>` instead. This covers text output, the JSON/YAML `meta.next` field agents follow, and backtick or quoted forms such as ``Use `render workspace set` ``. The rule covers the whole class. It is implemented in `internal/branding/runtime.go` as wrappers around the upstream `RunE`, like `brandLoginOutput`. No upstream `RunE` body is rewritten:

- **Returned errors, every command.** Upstream returns most hints as errors, which cobra prints to stderr. The wrapper rewrites the message, and `errors.Is`/`errors.As` still reach the original, so exit codes and `ErrLogin` handling are unchanged. This covers the resource-not-found, auth and workspace hints below, the `psql` usage line, and the stale manual env var file refusal.
- **Stdout, for the commands listed in `runtimeStdout`:** `blueprints create|plan|approve|update` (and the hidden `ea blueprints …` of the same commands), `logout`, `postgres create` and `keyvalues create`. For the blueprint commands only the next step changes: JSON and YAML `meta.next`, or the line after the text `Next:` title. Blueprint names, repos, paths, notices and the rest of the API data stay byte-exact. `logout` prints only upstream copy, so every reference in it is rewritten. `postgres create` is rewritten like `logout` while its interactive wizard draws, so the success screen says "Run `bex pg get <name>`"; with `--output json|yaml|text` only the next step changes, as for the blueprint commands. The wizard's wrapper passes the terminal through, so bubbletea still sizes the screen from it (w2/073). `keyvalues create` (and `kv create`) changes only the heading that opens its text, `--confirm` and wizard output (below); its wizard's wrapper passes the terminal through the same way. Stdout is not wrapped for every command, for two reasons. A wrapped writer hides the terminal from upstream's `*os.File` checks (table width, color, `ssh`'s TTY). And `logs`, `sandboxes exec` and `ssh` stream user data through stdout, which must never be edited.
- **cobra `Deprecated` notices**, rewritten as command metadata with the help overlay. cobra prints a notice before the launcher's initializer runs, so this reaches only commands that exist when `branding.Apply` runs. The late-added deprecated aliases (`sandbox-groups builds`, the `workflows` shortcuts) keep upstream's notice. Both belong to commands bex does not serve (see below).

A reference is `render`, a space, and a command the root actually has (`ea`, `workspace`, `services`, …). It must sit at the start of a line (after indentation), right after a backtick, a quote or `| `, or be a bare `` `render` ``. URLs (`render.com`), file names (`render.yaml`), `RENDER_*` variables, data such as a service named `render-x`, and the product name in a sentence (for example "Render will start applying your planned changes") never match this rule. Product-name prose and variable names change only under the two exact-phrase rules below.

**Product-name prose reads Bex, in exact phrases only (user decision D2=A 2026-11-11, w2/073, w2/082).** Render's own CLI names Render, so the bex CLI names Bex. `runtimeProse` (`internal/branding/runtime.go`) is a table of whole upstream phrases, applied to the stdout of the `runtimeStdout` commands together with the command-reference rule:

- "Successfully logged out of Render." (`cmd/logout.go:83`)
- "delete the API key from your Render Dashboard." (`cmd/logout.go:36`) and "revoke your token in the Render dashboard:" (`cmd/logout.go:71`)
- "Render will start applying your planned changes." (`pkg/blueprint/output.go:153`)
- "Created Render Key Value" (`cmd/kvcreate.go:142`), the heading of `keyvalues create`'s text, `--confirm` and wizard output, reads "Created Bex Key Value" (w8-routine/419). It sits in `runtimeHeadings`, not `runtimeProse`, and changes only where it opens a write, because the Key Value's details below it in the same write are API data. JSON and YAML never open with it.

Nothing else that mentions Render changes: a service named `Render-x`, a repo URL, a Key Value whose name repeats the heading and any other API data stay byte-exact.

Regenerate the inventory on every pin bump (step 4 of the re-diff) and check that each hit reaches one of the three seams:

```bash
MOD=$(cd lego/cli && go list -m -f '{{.Dir}}' github.com/render-oss/cli)
grep -rnE '"[^"]*\brender [a-z]' "$MOD" --include='*.go' \
  | grep -v '_test.go' | grep -vE 'Example|Short:|Long:|Use:|Deprecated:'
```

At the current pin (**v2.46.1**, `71ea91a5ad94`), the inventory includes the following messages.

**Resource-not-found, one per resource type** (returned errors, rewritten). Each ends "run `bex workspace set <name|ID>`":

- `pkg/service/repo.go:233` — "No service named '\<x>' in workspace tea-…. To search another workspace, run `render workspace set <name|ID>`, or pass the service ID instead."
- `pkg/postgres/resolve.go:186` — same shape, "No Postgres database named …"
- `pkg/keyvalue/resolve.go:187` — same shape, "No Key Value named …"

**Auth / workspace state** (returned errors and `logout` stdout, rewritten):

- `pkg/config/config.go:27` (`ErrLogin`) — "run `render login` to authenticate", and the logout strings (`cmd/logout.go:29,84`)
- `pkg/config/config.go:26` (`ErrNoWorkspace`) — "no workspace set. Use `render workspace set` to set a workspace", on `workspace current` and every list command with no active workspace (`w8-routine/016`)
- `pkg/command/wrapper.go:21` (`ErrTokenExpired`) — "your token is expired; run `render login` to get a new one"
- `pkg/validate/workspace.go:17` — the cross-workspace mismatch, "Run `render workspace set <id>` to change contexts"
- `cmd/blueprintvalidate.go:92` — `no workspace specified and no default workspace set. Use --workspace or run 'render workspace set'`

**Usage / follow-up hints:**

- `cmd/psql.go:96` — `Usage: render psql <postgresID> --command "SELECT ..." -o json` (a returned error, rewritten)
- `cmd/kvcreate.go:51` — the `--workspace` flag help citing `'render workspace set'` (help overlay, rewritten)
- `pkg/tui/views/pgcreate.go:797` — "Run `render pg get <id>` to check if it's ready yet.", on the interactive `pg create` wizard's success screen (`postgres create` stdout, rewritten while the wizard draws)

**`blueprints` next steps (v2.35.0 as `ea blueprints`; at the root since v2.44.0, where the messages name `render blueprints …` with no `ea`)** (stdout `meta.next` and text `Next:`, rewritten):

- `pkg/blueprint/output.go:124,131` — "render blueprints approve \<id>" after a plan, "fix the errors above, then run \"render blueprints plan \<id>\"" after a failed plan
- `pkg/blueprint/output.go:64,114` — the no-changes hints citing `render blueprints plan` / `approve`
- `pkg/blueprint/output.go:153` — after approve: "Render will start applying your planned changes … `render services` and `render deploys` commands". The command references change, and the leading sentence reads "Bex will start applying" (product-name prose, above).
- `pkg/blueprint/manualenvvars.go:71` — the stale manual env var file refusal citing `render blueprints approve` (a returned error)

Tests: `internal/branding/runtime_test.go` (the reference rule, JSON/YAML/text next-step rewrites, error unwrapping, the product-name phrases, the wizard screen, the opening heading) and `runtime_copy_test.go`. The latter drives the built binary against a stub API: `blueprints create` and the hidden `ea blueprints create` in text, JSON and YAML, `keyvalues create` and `kv create` in text, interactive, JSON and YAML, `workspace current` with no workspace, and render-shaped data (`render-x`, `render.yaml`, `render.com`, `RENDER_*`, a Key Value named after the heading) that must survive.

**Run-time copy about a variable names the one the user set (w32/009).** When the upstream variable is unset (or holds a Render-issued key the launcher withheld), the launcher fills `RENDER_API_KEY` from `BEX_API_KEY`, or from `BEX_ACCESS_TOKEN` when that is unset too (w7/m426), and `RENDER_OUTPUT` from `BEX_OUTPUT`. Upstream's messages then name its own variable, which is not in the user's environment. `bridge.FilledFromBex` records what the launcher filled in this process, and `branding.NameBexInputs` renames those variables in upstream's exact phrases:

- **`logout` stdout** (`cmd/logout.go:34,73,79`): "via the RENDER_API_KEY environment variable." and both "Note: RENDER_API_KEY is still set in your environment." notes name the variable the launcher used, `BEX_API_KEY` or `BEX_ACCESS_TOKEN`.
- **The output-format check** (`pkg/command/outputresolver.go:107`): "invalid RENDER_OUTPUT value: …" names `BEX_OUTPUT`. Upstream prints it to stderr from the root `PersistentPreRunE`, before any `RunE`, so neither seam above reaches it. The launcher wraps that hook and rewrites stderr for that call only. It does not validate `BEX_OUTPUT` itself: as with upstream, `--help` still answers when the value is bad.

A `RENDER_*` variable the user set keeps upstream's name, including when the Bex input is set beside it (the upstream variable is the one in force). These are the only upstream messages that name a variable the bridge fills. Check on every pin bump:

```bash
grep -rnE 'RENDER_(API_KEY|WORKSPACE|HOST|OUTPUT)' "$MOD" --include='*.go' | grep -v '_test.go'
```

Tests: `TestNameBexInputsRenamesOnlyFilledVariables` and `TestBrandPreRunOutputNamesBexOutput` (`internal/branding/runtime_test.go`), and `TestLogoutNamesTheVariableTheUserSet` and `TestBadOutputVariableIsNamedAsSet`, which drive the built binary.

**`bex skills` installs bex's own skills (w8-routine/m143).** The launcher replaces upstream's `skills` tree. Upstream clones `render-oss/skills`, whose skills drive the `render` CLI, `mcp.render.com` and `dashboard.render.com`. The bex tree installs a pack embedded in the binary, derived from that MIT-licensed repository at a pinned commit by `lego/cli/internal/skills/packgen` and regenerated with `lego/cli/hack/sync-skills.sh`. The pin is `89b397b` (w6/291; `acc90c0` in w9-routine/150, `11b5a64` in w6/m864, `841f4e3` in w4/m630), and the weekly `render-skills` job of `render-schema-drift.yml` (`scripts/render-skills-drift.sh`) fails while `render-oss/skills` has an unreviewed commit to a skill the pack ships. The pack's 21 `bex-*` skills operate bex (`bex` CLI, `https://api.bex.co/mcp`, `dashboard.bex.co`, `onbex.co`). They keep Render's docs as the behavior reference and drop Render Workflows, a bex non-goal. `bex-sandboxes` (w4/791) runs Render's sandbox SDKs, constructed with `base_url` `https://api.bex.co` and `BEX_API_KEY`, and the CLI's `sandboxes` and `sandbox-groups` commands against bex, and says where bex differs: it captures filesystem snapshots only until w2/m322, and a suspension keeps files but not memory or processes ([ADR104](ADR104-sandbox-render-parity.md)). It teaches exposed public ports (w22/m939, w9-routine/154) and shared-filesystem mounts, up to four per sandbox, with `flock` and `fcntl` locks that reach across sandboxes (w6/m888, w2/m1160, w6/291), as Render's skill does. The subcommands and flags are Render's (`install`, `list`, `update`, `remove`; `--tool`, `--skill`, `--scope`, `--dry-run`, `--all`, `--force`). State is `bex-skills.yaml` in the bex config directory. Selections are always explicit `bex-*` names, so a user's genuine `render-*` skills and `~/.render/skills.yaml` are never touched. In a terminal with no `--output`, `install` prompts for scope, tools and skills, and `remove` prompts for the skills to remove, as Render's commands do; each flag skips its prompt (w8-routine/214). `list` and `update` print text there, and none of the commands panics non-interactively. The previous "accepted branding residual" (w8-routine/m29 t004) was withdrawn because its effect was functional, not copy.

**Without the bex CLI (w4/729).** `npx skills add bex-co/skills` installs the same 21 `bex-*` skills, as `npx skills add render-oss/skills` is the skills fallback on Render's agent pages (`render.com/agents/claude.md`, `codex.md`, `cursor.md`). `bex-co/skills` holds only the pack: `sync-plugins.yml` publishes `lego/cli/internal/skills/pack` there once `cli-test.yml`, which installs it with `skills` 1.5.18 and 1.12.2, passes on `main` (w4/802). The command documented before, `npx skills add bex-co/bex`, keeps working and keeps updating what it installed, but each run clones the whole monorepo. There the skills CLI finds the skills in the plugin below (`.claude-plugin/marketplace.json` lists `plugins/claude-code/bex`, whose `skills/` is the pack). It leaves out the repository's own maintainer skills: those in `skills-lock.json` are vendored, and every other `.claude/skills/*/SKILL.md` declares `metadata: internal: true`, which hides it unless `INSTALL_INTERNAL_SKILLS=1` or `--skill <name>`. The marker is a YAML boolean because on Node below 22.20 npx runs `skills@1.5.18` (every later release needs Node 22.20), which ignores the string `"true"` (w4/794). `scripts/skill-layout-validate.sh` fails a maintainer skill that has neither, or that has the string.

**Claude Code plugin (w4/m631).** For Claude Code, the preferred setup is bex's plugin, as Render's own docs make Render's plugin the preferred setup (`render.com/agents/claude.md`). In Claude Code, run `/plugin marketplace add bex-co/bex-plugin-claude-code`, then `/plugin install bex@bex-plugins`; from a shell, `claude plugin marketplace add` and `claude plugin install` take the same names. A Claude Code that already added `bex-plugins` from `bex-co/bex` keeps updating from there; to switch, run `claude plugin marketplace remove bex-plugins` first, which also uninstalls the plugin, then add and install again. The plugin (`plugins/claude-code/bex`) carries the same 21 skills as `bex skills install`, namespaced `bex:bex-deploy` and so on. It adds the `bex-assistant` agent, the `/deploy-to-bex` and `/check-bex-status` commands, and the MCP server `bex` at `https://api.bex.co/mcp`, which signs in through Claude Code's OAuth with no client ID or API key ([ADR025](ADR025-connect-an-agent.md#claude-code)). A hook runs after Claude edits a `render.yaml`, `render.yml` or `bex.yml`. It suggests running `bex blueprints validate <file>`, as Render's hook suggests `render blueprints validate`. The hook runs nothing but `jq`, never the CLI, and stays silent without `jq`. `packgen.GeneratePlugins` generates the plugin from the pack and the files in `lego/cli/internal/skills/packgen/plugin/` (adapted from `render-oss/render-plugin-claude-code` `2df0bc0`, MIT). Regenerate it, with the other clients' plugins below, by `go run ./hack/plugins` (which `lego/cli/hack/sync-skills.sh` also runs). The plugin's version is a digest of its contents, so every change reaches users at their next update. `TestPluginsMatchPack` fails on a stale copy, and `cli-test.yml` runs `claude plugin validate --strict` on the plugin and the marketplace. `sync-plugins.yml` publishes the plugin and its marketplace, once `cli-test.yml` passes on `main`, to `bex-co/bex-plugin-claude-code`, a repository of its own as Render's is (w4/787): `go run ./hack/plugins -claude-code-marketplace <dir> -claude-code-source <owner>/<repo>` writes that tree, which `cli-test.yml` validates and installs in a pinned Claude Code. Without the plugin, use `bex skills install` for the skills and `claude mcp add` for the MCP server ([ADR025](ADR025-connect-an-agent.md#claude-code)).

**Codex, Cursor and Pi plugins (w4/m745).** Render's agent pages make a plugin each client's preferred setup (`render.com/agents/codex.md`, `cursor.md`, `pi.md`), and bex ships one for each, generated from the same pack by `go run ./hack/plugins` and each named in [ADR025](ADR025-connect-an-agent.md):

- **Codex** (`plugins/codex/bex`, adapted from `render-oss/render-codex-plugin` `a490bc3`): `codex plugin marketplace add bex-co/bex` (or `--sparse .agents/plugins --sparse plugins/codex`), then `codex plugin add bex@bex-plugins` or `/plugins`. Codex reads the repository's `.agents/plugins/marketplace.json` before `.claude-plugin/`. The plugin brings the skills, the MCP server `bex` with `"oauth": {"client_id": "codex"}`, and `scripts/validate-render-yaml.sh`, which runs `bex blueprints validate`. It has no ChatGPT app (`.app.json`), which Render's maps.
- **Cursor** (`plugins/cursor/bex`, adapted from `render-oss/render-cursor-plugin` `a4cad87`, listed by `.cursor-plugin/marketplace.json`): the skills, two rules, the `bex-assistant` agent, the two commands, the MCP server with `"auth": {"CLIENT_ID": "cursor"}`, and a `postToolUse` hook on `Write` that suggests `bex blueprints validate` for a `render.yaml`, `render.yml` or `bex.yml`. It runs nothing but `jq`, as the Claude Code hook. Until bex is in Cursor's marketplace, install it as a local plugin (a copy in `~/.cursor/plugins/local/bex`) or a team marketplace import of `bex-co/bex`.
- **Pi** (`plugins/pi/bex`, adapted from `render-oss/render-pi-plugin` `570cdd6`): `pi install https://github.com/bex-co/bex-pi-plugin`, a repository that holds only the package. For installs made from `bex-co/bex` itself, packgen also writes the root `package.json` from `plugins/pi/bex/package.json` with its `pi` paths pointed into that directory, and nothing else (no `type`, no scripts) so the rest of the repository is untouched. The package loads the skills as `/skill:bex-*` and a lazy `pi-mcp-adapter` server `bex` with client id `pi`, or `BEX_API_KEY` as the bearer. packgen generates only its `skills/` and `LICENSE`; its TypeScript and tests are its own, run by `npm run verify`. `sync-plugins.yml` publishes what `go run ./hack/plugins -pi-package <dir> -pi-source <source>` writes to that repository once `cli-test.yml` passes on `main` (w4/785).

**OpenCode plugin (w4/789).** Render's OpenCode page makes its plugin installer the preferred setup (`render.com/agents/opencode.md`), and bex's is `curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash -s -- --enable-mcp` (`plugins/opencode/bex`, adapted from `render-oss/render-opencode-plugin` `99c82d0`). The installer downloads the tarball of `bex-co/bex-opencode-plugin`, a repository that holds only the plugin, with curl or wget, as Render's does, and copies `plugins/bex.ts` (the `bex_validate_blueprint` tool and a hook that runs `bex blueprints validate` after a write, edit or patch of a `render.yaml`, `render.yml` or `bex.yml`, as Render's runs `render blueprints validate`), the 21 skills, the `@bex` agent and the two commands into OpenCode's config directory. A manifest of hashes lets a rerun upgrade unmodified files and keep edited ones. `--enable-mcp` merges `mcp.bex` (`assets/mcp.json`: `https://api.bex.co/mcp` with `{env:BEX_API_KEY}` as the bearer, OAuth off, as Render's) into `opencode.json` and keeps every other setting and an existing `mcp.bex`. packgen generates only its `assets/opencode/skills/` and `LICENSE`; its installer, plugin and tests are its own. `sync-plugins.yml` publishes what `go run ./hack/plugins -opencode-plugin <dir> -opencode-source <owner>/<repo>` writes to that repository once `cli-test.yml` passes on `main` (w4/797); `cli-test.yml` installs that tree from a local tarball with no git on the `PATH`. `plugins/opencode/bex/install.sh`, from which packgen generates the published installer, still fetches `bex-co/bex` with a sparse `git clone`, so the command documented before keeps working. There is no npm package: Render's README describes `@render/opencode-plugin` on npm, which Render has not published either.

`TestPluginsMatchPack` fails on any stale generated file, and `cli-test.yml` installs the Codex plugin from the checkout in a pinned Codex, runs Cursor's template validator, runs the OpenCode plugin's tests and installs it with `install.sh` into a pinned OpenCode that loads its skills, commands, agent and tool, and runs the Pi package's `npm run verify`, whose install tests put the checkout, and the package of its own packgen writes, in a real Pi and list the commands it loaded.

**Identity, storage and copy that branding deliberately leaves alone:**

- automatic login TUI inside other interactive commands (`views.LoginView`) saying “Render Dashboard”, now drawn only for a stored token that has not expired but the API rejects (a revoked one). A logged-out interactive command (no API key and no stored token, or an expired one with no refresh token left) runs the `bex login` prompt as plain text before its TUI starts (`branding.loginBeforeTUI`): the TUI cut each line at the terminal width, so a terminal narrower than the prompt lost the end of the verification URL and its user code. Explicit `bex login` rewrites only its fixed prompt prefix through Cobra stdout, preserving the device code and verification URL byte-for-byte
- action menus of the interactive `bex services` and `bex deploys list` screens (w32/122): `dashboard` reads "Open the Render Dashboard to the service's page" (`cmd/service.go:206`, `cmd/deploylist.go:95`), `kv-cli` on a Key Value row reads "Connect to Render Key Value using either redis-cli or valkey-cli" (`cmd/service.go:102`), and `psql` / `pgcli` on a Postgres row read "Connect to the Render Postgres database using psql" / "… pgcli" (`cmd/service.go:112,122`). They are `views.PaletteCommand` descriptions built inside upstream's `RunE`, and `cmd/fullscreen.go` starts the screen with `tea.NewProgram(model, tea.WithAltScreen(), …)` and no `tea.WithOutput`, so bubbletea draws straight to `os.Stdout`, where neither `brandRuntimeOutput` nor the help overlay reaches. (The `postgres create` wizard is rewritten only because it passes `tea.WithOutput(cmd.OutOrStdout())`.) Only the wording is Render's: the `dashboard` action opens bex's dashboard (`bridge.EnsureDashboardURL`, and a login-saved `https://oauth.bex.co` origin redirects `/<type>/<id>` and `…/deploys/<dep>` to `dashboard.bex.co`, w8-routine/089). Rewording them needs the fork decision at the end of this section.
- User-Agent `render-cli/<upstream version>` (`cfg.Version` stays the pinned upstream release for the compatibility ledger)
- hard-coded OAuth public client id (Hydra bootstrap contract)
- one-time analytics notice copy (Render-branded disclosure + `render.com/docs` link + an invitation to re-enable Render telemetry — do not follow; see CLI usage telemetry above)

The run-time inventory grep above does not see the action menus, because they name the product, not a command. Run this second inventory grep beside it on every pin bump (step 4 of the re-diff), with `MOD` set as above:

```bash
grep -rnE 'Description: *"[^"]*Render' "$MOD/cmd" "$MOD/pkg/tui" --include='*.go' | grep -v _test.go
```

The menu search still finds the five lines listed above and two Workflows menus in `pkg/tui/flows/workflow.go` (lines 249 and 279), as it did at v2.38.0, v2.40.0 and v2.41.1. Add any new match in a command bex serves to the list above.

**Changes since v2.41.1 (`3b196c743abf`).** The command search finds two additional lines. Upstream now suggests `render skills install` on a noninteractive update (`cmd/skillsupdate.go:46`). It also changed how it prints the same suggestion in `pkg/tui/views/skillslist.go:146`. Bex supplies its own `skills` commands. The other addition is `render login` in the deployment instructions that `workflows init` prints for a signed-out user (`cmd/workflowinit.go:345`). Bex does not support Workflows. The environment variable search has the same results.

**`shared-filesystems delete`, `sandboxes create` without `--region`, and Postgres 19 (v2.45.0 and v2.46.0, w6/m1159)**: no new run-time hit, and the three inventories yield what they did at v2.44.0, a few lines lower in `cmd/root.go`, `cmd/sandboxcreate.go` and `cmd/workflow.go`. The new `render shared-filesystems delete …` lines are help examples, rewritten by the overlay (`TestHelpNamesBexAtNarrowWidths` draws the page under both names). The command's own messages name no command and no product: the preview's `meta.message` "re-run with --confirm to delete", its text "Re-run with --confirm to proceed", "Deleted shared filesystem NAME (ID)", and "shared filesystem not found in the active workspace: NAME". The Postgres detail's new `MinorVersion:` line is API data. `--region` on `sandboxes create` is now cobra's "unknown flag", whose usage the overlay already brands.

**`shared-filesystems create` (v2.41.0, w8-routine/m783)**: no new run-time hit, and the three inventories yield what they did at v2.40.0. The `shared-filesystems` page names the new command mid-sentence ("Create a shared filesystem with render shared-filesystems create --name NAME"), which no earlier rule reached, so the overlay gained one: `with render ` becomes `with bex `. The command's own messages ("--name is required") name no command and no product.

**`sandboxes suspend`, `sandboxes ports` and `shared-filesystems` (v2.39.0 and v2.40.0, w3-routine/m747)**: no new run-time hit. The three new hits of the first grep are help text, rewritten by the overlay: `"render sandboxes exec"` in the `sandboxes suspend` page (`cmd/sandboxsuspend.go`), `"render sandboxes create --expose-ports"` in the `sandboxes ports` page (`cmd/sandboxports.go`) and `"render sandboxes ports"` in the `--expose-ports` flag (`cmd/sandboxcreate.go`). The `shared-filesystems` page says "your Render workspace" and starts a line with `render sandboxes create --shared-filesystem`, both rewritten by rules the overlay already had. The commands' own messages name no command and no product: "invalid port … use a number from 1 to 65535", "Port 8080 on sbx-… is not exposed", "sandbox sbx-… did not suspend within 60s (last status: suspending)", "invalid --shared-filesystem … use NAME:MOUNT_PATH". The second grep and the variable grep yield what they did at v2.38.0. v2.39.0 also wraps flag descriptions to the terminal width; the overlay rewrites the text before upstream wraps it, and `TestHelpNamesBexAtNarrowWidths` draws the new pages at 80 and 40 columns.

**`sandbox-groups environment` (v2.38.0)**: no new run-time hit. The new commands' `render sandbox-groups environment …` lines are help examples, rewritten by the overlay (`TestBexNestedHelp`); their refusals ("no environment found with name …", "multiple environments found with name … please use the environment ID instead") name no command. The two version-check strings changed: `cmd/root.go` now prints `render v…` through a stream (the root `--version` path, which the launcher owns), and the login banner's `render v… is available` is gone. The new post-command release notice (`internal/updatenotice`) is turned off whole, not branded (see `BEX_NO_UPDATE_NOTIFIER` above).

**`sandbox-groups images` (v2.37.0)**: the two new hits, both in `cmd/sandboximageslist.go`, are help text, rewritten by the overlay (`TestBexNestedHelp`). `images delete` prints "Re-run with --confirm to proceed", which names no command. The interactive `sandboxes list` screen shows the workspace name and "Sandboxes" and no product name.

**`sandbox-groups` (v2.36.0)**: `pkg/sandboxgroup/repo.go` returns "make another group the default with `render sandbox-groups default set <sandboxGroupId>` first" (a returned error, rewritten); the other new hits (`cmd/sandboxgroups.go`, `sandboxgroupsdefault.go`, `sandboxgroupsdelete.go`, the `sandboxcredentialscreate.go` example) are help, rewritten by the overlay. bex serves `delete` and `default set` since w2/m359 (the repo error is reachable: a `409 default_sandbox_group_not_deletable` prints it, rewritten) and answers `credentials` with `SANDBOX_CREDENTIALS_UNSUPPORTED` (w3-routine/m303); groups themselves are served since w22/m311.

Strings inside commands Bex does not serve (`render workflows …` deprecation notices and the `render workflows flows list` / `tasks list` slug hints in `cmd/flow.go` and `pkg/tui/views/workflows/loader.go`, the `render sandbox-groups images …` deprecation notices on the hidden `sandbox-groups builds` alias, `render sandboxes snapshots …` help) are in the grep output but are not user-reachable residuals here — the underlying operations are non-goals in [`docs/cli-compatibility-checklist.md`](cli-compatibility-checklist.md).

The server-side compatibility ledger, including known Bex non-goals such as workflows, ephemeral SSH, and `ea` objects, is [`docs/cli-compatibility-checklist.md`](cli-compatibility-checklist.md). The imported command can only work where Bex implements the corresponding API operation; it does not turn an unimplemented Bex feature into a supported one.

If deeper runtime branding or a dedicated OAuth public-client identity becomes a product requirement, make that an explicit fork/extension decision rather than silently changing the imported command surface.
