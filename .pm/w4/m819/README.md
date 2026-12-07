# w4 · m819 — A sandbox's `/tmp` survives a filesystem snapshot and a suspension, as Render's local filesystem does

**Worker:** worker4 **Goal:** a file a command writes to `/tmp` in a bex sandbox is still there in a sandbox restored from a filesystem snapshot of it, and after the sandbox suspends and resumes, as Render's docs say of the sandbox's local filesystem. Tenant isolation is unchanged: `/tmp` becomes one more directory of the gofer-backed root filesystem every other path already uses. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Prove under the pinned runsc that a placeholder mount under `/tmp` keeps `/tmp` on the root filesystem, and pick its shape | 45m | — |
| [t002](t002.md) | Every new, resumed and restored sandbox has `/tmp` on its root filesystem | 45m | t001 |
| [t003](t003.md) | The bex-sandboxes skill and the ADRs stop saying `/tmp` is lost | 40m | t002 |
| [t004](t004.md) | Live: on production a restored sandbox and a resumed one keep `/tmp/a.txt` | 45m | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~4h10m**.

## Definition of done

1. On production, once its pin carries t002, in `bex-canary` with a temporary API key (revoked afterwards): in a new sandbox `mount` shows no `tmpfs` on `/tmp`; after `bex sandboxes snapshots create <sbx> --kind filesystem --wait` and `bex sandboxes create --from <name>`, `/tmp/a.txt`, `/root/b.txt` and `/opt/c.txt` are all in the restored sandbox; after `bex sandboxes suspend <sbx> --wait` and the next `exec`, `/tmp/a.txt` is still there. Every disposable sandbox and snapshot is deleted.
2. A sandbox on an image whose `/tmp` is missing still gets a `/tmp` that a non-root process can write (mode `1777`), as gVisor's tmpfs gave it.
3. `scripts/gitops-validate.sh` fails when the template loses the mount that keeps `/tmp` on the root filesystem, and a runsc check in CI fails when that mount stops keeping gVisor's tmpfs off `/tmp`.
4. `lego/cli/internal/skills/packgen/sandboxes.go` no longer tells agents that a snapshot or a suspension loses `/tmp`, the generated pack is regenerated, and ADR104 (D2, D4), ADR014, ADR042 D5, ADR105 and ADR018's "What a suspended sandbox keeps" row describe the new behavior.

## What triage found (2026-12-06, `/loopx w4`, at `4a75b95624`)

- **Why `/tmp` is lost.** gVisor's `mountTmp` (`runsc/boot/vfs.go:1148` in the bex fork's `release-20260622.0` tree; the same function at `:1270` on upstream master, 2026-11-22, with no flag to turn it off) mounts an internal tmpfs (`mode=01777`) on `/tmp` unless the OCI spec has an explicit `/tmp` mount or `/tmp` is not empty after the submounts are mounted. Its own comment: "when there are submounts inside of '/tmp', directories for the mount points must be present, making '/tmp' not empty anymore". The tmpfs lives in the sentry's memory, so the commit Job (`nerdctl commit` of the container's rw layer, ADR042 D5) never sees it. Every other path is on the root filesystem, which the sandbox pool's runsc writes through the gofer to that rw layer (`overlay2 = "none"`, `infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml:283-289`).
- **What can change it from this repository.** An explicit `/tmp` volume would keep the files in the volume, outside the commit. A placeholder mount _under_ `/tmp` (for example a read-only empty `emptyDir` at `/tmp/.<name>`) makes `/tmp` non-empty, so gVisor leaves `/tmp` to the root filesystem. The OpenSandbox server 0.2.2 adds a BatchSandbox template's `volumes` and its first container's `volumeMounts` to the sandbox container (`_extract_template_pod_extras` and `_merge_pod_spec_extras` in `opensandbox_server/services/k8s/batchsandbox_provider.py`), so `deploy/opensandbox/batchsandbox-template.yaml` can carry it with no server patch. The `bex-sandbox-pods` admission policy has no volume rule, and PSS baseline allows `emptyDir`.
- **The other way, not taken.** A bex-co/gvisor change that skips the tmpfs on a runsc config key would leave no placeholder in `/tmp`, but needs a fork release, new pinned digests and a sandbox pool roll, and workers push only to bex-co/bex. File it as its own note if the placeholder proves unworkable or the user prefers it.
- **Isolation.** Unchanged in kind: `/tmp` becomes one more gofer-backed directory, as `/root` and `/opt` already are. What changes for the tenant: `/tmp` writes count against the sandbox's ephemeral-storage limit (the namespace's LimitRange default) instead of its memory limit, go through the gofer (slower than the tmpfs), and are part of each suspend commit (w3-routine/m807 measures suspend time with data in `/root`, so its numbers hold for the same bytes in `/tmp`). The agent image already moves `TMPDIR` off `/tmp` for the memory reason (`lego/agent-image/Dockerfile:400-404`).
- **Render's answer, without a write on the reference account** (the read-only rule forbids creating a sandbox there):
  - render.com/docs/sandboxes-files.md (read 2026-12-06): "Absolute paths resolve from the sandbox's filesystem root. For example, `/tmp/output.json` refers to a file in `/tmp`." and "A sandbox preserves its local filesystem between commands and while suspended."
  - render.com/docs/sandboxes-creating.md: a suspension takes "an _internal_ runtime snapshot of the sandbox's state, including memory, CPU state, and local filesystem", so `/tmp` survives a Render suspension whatever backs it.
  - render.com/docs/sandboxes-snapshots.md: "Filesystem snapshot: Captures the sandbox's local filesystem only."
  - Whether Render's guest mounts a tmpfs at `/tmp` is not documented. If a live check on Render ever shows its filesystem snapshot dropping `/tmp`, bex keeping it is a superset to record in ADR104 D4, not a reason to lose files.
- **Sandboxes created before t002 ships** keep gVisor's tmpfs across their own resumes: the controller recreates the pod from the BatchSandbox spec, which lacks the mount. A snapshot of one restores into a new sandbox that has it.

## Source + Goal linkage

- **Source:** inbox note [w4/798](../done/798.md), filed by the w4/791 worker on 2026-12-06 from its production walk of the bex-sandboxes skill (`bex-canary`: `none on /tmp type tmpfs`; `/tmp/a.txt` missing from a sandbox restored from a filesystem snapshot while `/root/b.txt` and `/opt/c.txt` were there), promoted 2026-12-06 by `/loopx w4`.
- **Goal linkage:** Render Sandboxes parity ([ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR104](../../../docs/ADR104-sandbox-render-parity.md) D2 and D4) and the cloud coding-agent sandboxes that share the template ([ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md)).
- **Expected outcome:** work an agent leaves in `/tmp`, which Render's own skill and docs use for results, survives a snapshot restore and an idle suspension, and the bex-sandboxes skill drops its three warnings about it.
- **Why now:** w4/791 shipped the bex-sandboxes skill on 2026-12-06 with those warnings, and Render's skill writes its results to `/tmp`. It also narrows ADR104 D5's suspend divergence to memory and processes, which w2/m322's checkpoint owns.
- **Render parity task included:** the change is visible through the sandbox snapshot and suspend surfaces (REST, GraphQL, MCP, CLI, SDKs). The dashboard shows no file contents, so it has nothing to change.
