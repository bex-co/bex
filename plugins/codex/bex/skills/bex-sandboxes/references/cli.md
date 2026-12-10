# CLI operations

These examples target the bex CLI, which runs the Render CLI's `sandboxes` and `sandbox-groups` commands unchanged (`bex --version` names the Render CLI release). Check `--help` before adapting them; newer or older releases can differ, and published CLI docs may lag recent subcommands such as `suspend`, `ports`, `credentials`, and `sandbox-groups environment`. For current documentation, follow the root skill's retrieval workflow: [Markdown](https://render.com/docs/sandboxes-cli-reference.md), [HTML](https://render.com/docs/sandboxes-cli-reference). Installed help is authoritative for available flags.

## Establish access

Use the existing CLI login or `BEX_API_KEY`, and check `bex whoami --output json` and `bex workspace current --output json`. The CLI's workspace is set separately from the SDK's `RENDER_WORKSPACE_ID`; automation can use `BEX_WORKSPACE`. Don't switch workspaces silently. For setup, see [CLI docs](https://bex.co/docs/cli) ([HTML](https://bex.co/docs/cli)).

`bex sandbox-groups list --output json` lists groups. The CLI has no sandbox `get` subcommand; find the sandbox in `bex sandboxes list --output json`, or use the SDK. `bex sandboxes list` opens an interactive TUI in a terminal—pass `--output text` for a plain table or `--output json` for scripts.

## Create, execute, retrieve, suspend, stop

Run these one at a time, not as an unattended script. Use `--wait` to wait for `running` before `exec`, and retain the created ID even if waiting fails. In automation, bound both polling and individual CLI calls. If a supported `--wait` fails, retain any printed resource ID and inspect its state before retrying creation.

```bash
bex sandboxes create --name my-job --timeout 600 --network-policy deny-all --wait --output json
bex sandboxes list --name my-job --output json
bex sandboxes exec "$SANDBOX_ID" -- bash -c 'printf "hello\n" > /tmp/result.txt'
bex sandboxes copy "$SANDBOX_ID:/tmp/result.txt" ./result.txt
bex sandboxes suspend "$SANDBOX_ID" --wait
bex sandboxes stop "$SANDBOX_ID" --confirm
```

Download and check the output before `stop`. In scripts, use a cleanup trap that keeps the original exit status and reports any failed cleanup with the sandbox ID. Stop only sandboxes the task says to dispose of. `stop` without `--confirm` only previews; `--confirm` terminates.

`bex sandboxes suspend "$SANDBOX_ID" [--wait]` suspends a running sandbox (`--wait` waits up to 60 seconds for `suspended`). Open commands and connections end; suspending a sandbox that is already `suspending` or `suspended` succeeds. There is still no explicit `resume` subcommand—`exec` or `copy` resumes a sandbox suspended within the last 30 days.

`exec ID -- COMMAND` passes argv, so pipes, redirects, `&&`, variables, and `cd` need an explicit `bash -c '...'`. Single-quote it so the host shell doesn't expand it. Plain commands work directly: `exec "$SANDBOX_ID" -- python /tmp/job.py`.

`copy` (alias `cp`) takes local paths and `ID:/absolute/remote/path`, including directories. A successful copy doesn't mean the workload succeeded.

## Creation options, snapshots, images, ports, and groups

Run `bex sandboxes create --help` for the complete flag list and supported values, then follow the root creation checklist. Use `--group "$GROUP_ID"` (`--sandbox-group` remains as an alias), an explicit `--timeout` (`0` disables the lifetime limit; omit for the 24-hour default), `--idle-timeout` (`60`–`86400` seconds, or `0` to disable), and `--network-policy`. `--wait` controls startup readiness, not sandbox lifetime; check its bound in installed help.

**Snapshots:** bex captures filesystem snapshots only for now (a runtime capture, the CLI's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`), so capture with `bex sandboxes snapshots create "$SANDBOX_ID" --kind filesystem --name NAME --wait`. An offline restore, on the source's plan unless `--plan` names another, uses:

```bash
bex sandboxes create --from NAME --group "$GROUP_ID" --timeout 600 --network-policy deny-all --wait
```

Restore only after capture is available. See [snapshots](snapshots.md).

**Custom images:** Use `bex sandbox-groups images` and `--image` (the older `builds` subcommand and `--build` flag are deprecated; see [custom images](custom-images.md) for image requirements and limits):

```bash
bex sandbox-groups images import python:3.13 --name python --group "$GROUP_ID" --wait --output json
bex sandbox-groups images list --group "$GROUP_ID" --output json
bex sandboxes create --image python --group "$GROUP_ID" --timeout 600 --network-policy deny-all --wait --output json
bex sandbox-groups images delete "$IMAGE_ID" --group "$GROUP_ID" --confirm
```

For private registries, pass `--registry-username USER --registry-password-stdin` and pipe the token over stdin. `images delete` previews without `--confirm` and refuses images still referenced by sandboxes or snapshots.

**Exposed public ports:** bex does not offer exposed public ports yet: a create that exposes one (`expose_ports`, `exposePorts`, `--expose-ports`) is refused with a 400 saying sandbox ports at a public URL are not available on bex yet, and the `ports` calls (`expose`, `list`, `get`, `hide`; `bex sandboxes ports`) answer `404 SANDBOX_PORTS_UNSUPPORTED`. Create sandboxes without exposed ports.

**Brokered credentials:** Manage group-level outbound gateway credentials with `bex sandbox-groups credentials create|list|get|update|delete|restore|versions` (Admin required for create/delete/restore/secret or domain changes; see [credential brokering](credential-brokering.md)). Pass secrets via `--value-file -` on stdin rather than argv:

```bash
printf '%s' "$API_TOKEN" | bex sandbox-groups credentials create inference-key \
  --group "$GROUP_ID" --domain api.example.com --value-file - \
  --injection-type header --injection-name Authorization \
  --injection-template 'Bearer ${SECRET}'
```

**Sandbox groups:** Create a group with `bex sandbox-groups create --name NAME [--environment ENV]` (confirm workspace and region first). Manage groups with `bex sandbox-groups default set "$GROUP_ID"`, `bex sandbox-groups environment set "$GROUP_ID" "$ENV"` / `remove "$GROUP_ID"`, and `bex sandbox-groups delete "$GROUP_ID" --confirm` (previews without `--confirm`; cannot delete the workspace's default group).

**Shared filesystems (public alpha).** List the workspace's filesystems with `bex sfs list --output json` and create one with `bex sfs create --name agent-data` (`sfs` is an alias for `shared-filesystems`). bex lists and creates shared filesystems but does not mount one in a sandbox yet: a create that mounts one (`shared_filesystems`, `sharedFilesystems`, `--shared-filesystem`) is refused with a 400 saying shared filesystems are not available on bex yet. Create the sandbox without a mount. See [shared filesystems](shared-filesystems.md).

Sources: the installed `bex sandboxes --help`, `bex sandbox-groups --help` and `bex shared-filesystems --help`, which list the commands and flags the bex CLI runs.
