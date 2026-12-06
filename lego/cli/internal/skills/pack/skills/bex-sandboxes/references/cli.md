# CLI operations

These examples target the bex CLI, which runs the Render CLI's `sandboxes` and `sandbox-groups` commands unchanged (`bex --version` names the Render CLI release). Check `--help` before adapting them; newer documentation can describe commands or flags absent from that release. For current documentation, follow the root skill's retrieval workflow: [Markdown](https://render.com/docs/sandboxes-cli-reference.md), [HTML](https://render.com/docs/sandboxes-cli-reference). Installed help is authoritative for available flags when published docs lag.

## Establish access

Use the existing CLI login or `BEX_API_KEY`, and check `bex whoami --output json` and `bex workspace current --output json`. The CLI's workspace is set separately from the SDK's `RENDER_WORKSPACE_ID`; automation can use `BEX_WORKSPACE`. Don't switch workspaces silently. For setup, see [CLI docs](https://bex.co/docs/cli) ([HTML](https://bex.co/docs/cli)).

`bex sandbox-groups list --output json` lists groups. The CLI has no sandbox `get` subcommand; find the sandbox in `list` output, or use the SDK.

## Create, execute, retrieve, stop

Run these one at a time, not as an unattended script. Use `--wait` to wait for `running` before `exec`, and retain the created ID even if waiting fails. In automation, bound both polling and individual CLI calls. If a supported `--wait` fails, retain any printed resource ID and inspect its state before retrying creation.

```bash
bex sandboxes create --timeout 600 --network-policy deny-all --wait --output json
bex sandboxes list --output json
bex sandboxes exec "$SANDBOX_ID" -- bash -c 'printf "hello\n" > /tmp/result.txt'
bex sandboxes copy "$SANDBOX_ID:/tmp/result.txt" ./result.txt
bex sandboxes stop "$SANDBOX_ID" --confirm
```

Download and check the output before `stop`. In scripts, use a cleanup trap that keeps the original exit status and reports any failed cleanup with the sandbox ID. Stop only sandboxes the task says to dispose of. `stop` without `--confirm` only previews; `--confirm` terminates.

`exec ID -- COMMAND` passes argv, so pipes, redirects, `&&`, variables, and `cd` need an explicit `bash -c '...'`. Single-quote it so the host shell doesn't expand it. Plain commands work directly: `exec "$SANDBOX_ID" -- python /tmp/job.py`.

`copy` (alias `cp`) takes local paths and `ID:/absolute/remote/path`, including directories. A successful copy doesn't mean the workload succeeded.

## Creation options

Run `bex sandboxes create --help` for the complete flag list and supported values, then follow [creation decisions](creation-options.md). Use an explicit timeout and network policy. `--wait` controls startup readiness, not sandbox lifetime; check its bound in installed help.

bex captures filesystem snapshots only for now (a runtime capture, the CLI's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`), so capture with `bex sandboxes snapshots create "$SANDBOX_ID" --kind filesystem --name NAME --wait`. An offline restore, on the source's plan unless `--plan` names another, uses:

```bash
bex sandboxes create --from NAME --sandbox-group "$GROUP_ID" --timeout 600 --network-policy deny-all --wait
```

Restore only after capture is available. See [snapshots](snapshots.md). `bex sandboxes suspend "$SANDBOX_ID" --wait` suspends a running sandbox; there is no resume subcommand (the next `exec` or `copy` resumes it), and brokered credentials are under `bex sandbox-groups credentials`.

Import an image with `bex sandbox-groups images import python:3.13 --name python --group "$GROUP_ID" --output json` (`builds create`, its older name, prints a deprecation notice). Record the returned ID and poll `bex sandbox-groups images get "$IMAGE_ID" --group "$GROUP_ID" --output json` with a deadline until `succeeded`, stopping on `failed`. Only then use `bex sandboxes create --image "$IMAGE_ID" --sandbox-group "$GROUP_ID" --timeout 600 --network-policy deny-all --wait --output json`. Group creation is available through `bex sandbox-groups create --name NAME`; confirm the intended workspace and region first.

Sources: the installed `bex sandboxes --help` and `bex sandbox-groups --help`, which list the commands and flags the bex CLI runs.
