# w22 · m790 — A sandbox exec costs its sandbox at most half of today's CPU: one static helper runs the command, and the shell wrapper stays for pods without it

**Worker:** worker22 **Goal:** a command run through the exec API costs its sandbox at most half of the CPU it costs today, before the command's own work: 40 ms or less on a throwaway gVisor node (77–84 ms today) and 0.084 s or less on production (0.168 s in rate leg run 47569980105). Today bex's exec wrapper (`homeExecScript`, `lego/backend/internal/sandbox/exec.go`) starts about 14 processes for one command, so a `1c-2g` sandbox runs about 355 short commands a minute and the user pays for the wrapper's CPU (ADR104 D7 § What one command costs the sandbox, D8). **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The shell wrapper starts fewer processes, with the same streams, registry and log copy — **DONE** | 1h15m | — |
| [t002](done/t002.md) | `bex-exec`: a static helper that runs one command as the wrapper does, in one process — **DONE** | 2h30m | — |
| [t003](done/t003.md) | Every new sandbox pod gets the helper beside OpenSandbox's execd, whatever its image — **DONE** | 2h | t002 |
| [t004](done/t004.md) | The wrapper hands the command to the helper when the pod has it, and the wrapper tests run on both paths — **DONE** | 1h | t001, t002 |
| [t005](done/t005.md) | Measured on a throwaway gVisor node: 40 ms or less an exec, and ADR104 D7 and D8 say what a command costs now — **DONE** | 1h | t003, t004 |
| [t006](done/t006.md) | Production: the one-sandbox rate leg reads 0.084 s or less an exec — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 10h**.

## Definition of done

1. **Half the CPU on a gVisor node.** On a throwaway kind node with runsc `release-20260622.0` and production's `overlay2 = "none"`, an exec of `true` through the ordinary wrapper costs the pod's cgroup 40 ms or less, averaged over at least 300 execs at 4 in flight, in a pod that has the helper (t005). The same measurement records what the shell path costs a pod without it.
2. **Half the CPU on production.** `sandbox-measure.yml`'s rate leg with `rate_exec_sandboxes=1`, at a pin that carries the change, prints `MEASURE execCpu` at 0.084 s or less an exec (t006).
3. **Nothing a command or bex reads changes.** stdout and stderr stay byte for byte what the command wrote, with partial lines passed on at once. The exit code and signals (128+n) are the command's. The registry records `commandProbe` and `commandStop` read keep their format. A stop still ends the command's process group and keeps its copy. The Logs tab still gets each line marked and cut into pieces of at most 4000 bytes. What a command writes after its client left still reaches the log. A pod without the helper, and an image without `tee` or `awk`, still runs every command. The existing tests in `exec_logcopy_test.go`, `exec_shell_test.go`, `commands_test.go` and `execution_stop*_test.go` pass unchanged on both paths (t004).
4. **Documented.** ADR104 D7 § What one command costs the sandbox and D8 give the new per-command cost and the sizing (commands a minute per CPU), and no longer say the cut is open.

## What triage found (2026-12-05, `/loopx w22`, at `583fdf23ca`)

The note's premise holds: `homeExecScript` (`exec.go:146`), `logCopyStart` (`exec.go:183`), `commandStart` (`commands.go:65`) and `commandEnd` (`commands.go:79`) are as w22/040 measured them. On a throwaway kind node built as w22/040's was (kindest/node v1.34.8, stock runsc `release-20260622.0` aarch64, `overlay2 = "none"`, the pinned `sandbox-base-ddcfca92d9b8…` image, a pod at 1 CPU), reading the pod cgroup's `cpu.stat` around 200–300 execs of `true` at 4 in flight. The node was deleted afterwards.

| What runs the command | Pod CPU an exec |
| --- | --- |
| `true` alone | 4.3 ms |
| an agent session's wrapper (`sh`, then `bash -c`) | 9.2–9.9 ms |
| today's ordinary wrapper | 72–84 ms (four runs) |
| today's wrapper with its log copy off | 47 ms |
| **every trim the shell allows** (below) | 55–71 ms (four runs) |
| **a static Go helper prototype** (below) | 20–22 ms (three runs) |

- **The shell alone cannot reach 40 ms.** The measured shell variant took every trim the note listed and more: `mkdir -p` only when the registry is missing, the log target tested with a builtin redirection instead of a subshell, no leading `rm -f`, `command -v mawk` instead of `$(awk -W version)`, `setsid` once on the command instead of on each of the four copiers, `trap '' PIPE` once around the copiers, and the exit time from `/proc/stat`'s `btime` plus `/proc/uptime` instead of `date +%s`. It still starts the four copiers (`tee` and `awk` per stream, each a fork and an exec, about 4.3 ms each under gVisor), `mkfifo`, the recording child, `stat` and two `rm`. That is about 20–25% less, not half.
- **Per operation under gVisor** (the pod's CPU per operation in a 200-iteration loop): a subshell 1.9 ms, `/bin/true` 1.5 ms (dash uses vfork), `mkdir -p` 3.0, `rm -f` 1.9, `mkfifo` plus `rm` 4.8, `$(awk -W version)` 3.8, `$(date +%s)` 4.8, `$(stat -c %s)` 4.9, `setsid true` 3.5, `bash -c true` 3.5, a background `tee` and its `wait` 4.3 (5.6 through `setsid`), a dash `read` loop over `/proc/stat` to `btime` 2.7, reading `/proc/uptime` 0.1, bash's `$EPOCHSECONDS` 0.04. In bash an external command is a full fork, 3.6 ms against dash's 1.5.
- **A helper meets the target with room to spare.** The prototype was a 1.9 MB static Go binary (`CGO_ENABLED=0`, `-ldflags='-s -w'`) started by a dash one-liner (`[ -x H ] && exec H "$@"`). It resolved the starting directory, made the registry when missing, opened the log target, started `bash -c "$command"` in a session of its own with its stdout and stderr on two pipes, wrote `<reg>.run`, copied each pipe to its own stream at once and to the log as marked lines in pieces of 4000 bytes, appended the exit with `time.Now()`, rotated `exits` at 1 MiB by `fstat`, removed `<reg>.run`, and exited with the command's code. It is in no commit; t002 writes the real one.
- **Where the helper can come from.** OpenSandbox server 0.2.2's `execd-installer` init container (`_build_execd_init_container`, `opensandbox_server/services/k8s/provider_common.py`) runs a fixed script: copy `./execd` and `./bootstrap.sh` from `execd_image` (`deploy/opensandbox/sandbox-cluster.toml:28`) into the `opensandbox-bin` emptyDir at `/opt/opensandbox`, and `/usr/local/bin/bwrap` when the image has it. The BatchSandbox template (`deploy/opensandbox/batchsandbox-template.yaml`) cannot add an init container of its own: the server's `_deep_merge` (`template_manager.py`) replaces lists, so its `initContainers` would be overwritten by the runtime's. So the helper reaches every pod only through that installer: a bex image built `FROM` the pinned `opensandbox/execd:v1.0.16` that adds the helper, plus a carried patch to the server's installer script that also copies it (`deploy/opensandbox/patches/`, applied in `server.Dockerfile` as the controller's patches are in `controller.Dockerfile`). t003 takes that route unless it finds a better one.
- **Alternative considered.** The default image only (`deploy/sandbox-base`) needs no OpenSandbox change. But an imported image would keep paying the shell's cost, the helper would land in the user's filesystem and in every snapshot of it, and a new helper would need a republish and a pin. Take it only if the installer route fails.

## Decisions this milestone makes (report each in the result block's `decisions:`)

- The command runs in a session and process group of its own (t001, t002). Today it shares the wrapper's group, and the copiers leave it through `setsid`. A stop signals the command's group either way. What a command can see changes: `ps -o pgid,sid` and `kill 0`, which now reaches only the command and its children.
- With the helper, an image without `tee` or `awk` gets its output copied to the Logs tab too. Today such an image's commands run uncopied.
- A file `bex-exec` appears in `/opt/opensandbox` beside OpenSandbox's `execd` and `bootstrap.sh` in every sandbox created after t003.

## Source + Goal linkage

- **Source:** promoted from [w22/048](../048.md) (found by [w22/040](../040.md), 2026-12-05), with the measurements above. ADR104 D7 § What one command costs the sandbox and D8.
- **Goal linkage:** Render parity for sandboxes (ADR104, pillar 5). An exec's CPU is metered to the user (D8, m314), and a sandbox's command rate is bounded by it. Render documents 1,000 execs a minute per user ([render.com/docs/sandboxes-limits](https://render.com/docs/sandboxes-limits)) and no per-sandbox command throughput. Today a `1c-2g` sandbox reaches its CPU at about 355.
- **Expected outcome:** about a quarter of today's CPU per command for every sandbox created after the change, with the prototype's 20–22 ms against 72–84 ms. That is about 1,000 or more short commands a minute on `1c-2g`, and a user pays about a quarter as much for the wrapper. A pod created earlier still gets about a fifth off through the shell trims.
- **Why now:** w22/040 has just measured where the CPU goes, and the rate leg now prints `MEASURE execCpu` with `rate_exec_sandboxes` (`d31edf1536`), so the result is checkable on production. Agent templates that run many short commands, like Render's own, meet the CPU wall before Render's rate limit.
- **Render parity task:** included. An exec's streams, exit code, signals and the Logs tab are tenant-facing on REST, GraphQL, MCP and the CLI, and t007 checks that they read as before.

## Parked (2026-12-05, `/loopx w22`)

t001–t005 are done.

- **Shipped.** `f5d392cb03` shipped the helper, the trimmed shell wrapper, the wrapper's handover and its tests on both paths, the execd image recipe and workflow, and the carried server patch. `19c0022f40` pinned the execd image that carries the helper (`sandbox-execd-f5d392cb0355…@sha256:fd36ca36…`, run [47588347269](https://github.com/bex-co/bex/actions/runs/47588347269)).
- **Definition of done.** Item 1 holds: on a throwaway gVisor node the helper costs 20.2–22.2 ms an exec of `true`, against 69.5–79.2 ms before (t005). Item 4 holds as far as the node goes. Items 2 and 3 need production.
- **What production needs.** Sandboxes created after a deploy that carries `19c0022f40` get `/opt/opensandbox/bex-exec`. A sandbox created earlier keeps its pod template, and so the shell wrapper.
- **Next.** t006 runs the one-sandbox rate leg at such a pin and records `MEASURE execCpu`. Its expected figure is about 0.05 s an exec, against a target of 0.084 s. The production figure then replaces the expectation in ADR104 D7 and D8. t007–t010 follow.

## 解阻记录 2026-12-06（/unblock w22）

- **涉及 ID：** `w22/m790`（剩余 `t006`–`t010`）。
- **来源：** 复核证据（核查 `origin/main` `26f5f4ed24b9`；生产最新 pin 提交 `f8756baf95` 已 pin 至 `3709f51a9c45`，经 `git merge-base --is-ancestor 19c0022f40 3709f51a9c45` 验证已包含 `19c0022f40`）。
- **路径与范围：** 原计划与 DoD 不变；对标 Render 文档 1,000 execs/min，通过减少单次 exec 包装器 CPU 开销使 `1c-2g` 沙箱可达到目标吞吐且降低用户计费开销。
- **剩余条件：** 无人工闸门；已移回 `w22/m790/` 恢复待办。
- **worker 下一步：** 按 `t006` 在生产环境跑 `sandbox-measure.yml` 的 `rate` leg（`rate_exec_sandboxes=1`），验证 `MEASURE execCpu <= 0.084 s`、全部 exec 退出 0 且无限流、沙箱内存在 `/opt/opensandbox/bex-exec`，随后完成 `t007`–`t010`。

## Render parity (2026-12-07, t007)

Verified on production (pin `3709f51a9c45`) in a disposable sandbox in `bex-canary` (created and terminated with 204; zero sandboxes left; temporary API key revoked; QA Kratos session logged out):

- **Helper active:** `/opt/opensandbox/bex-exec` present and executable (1,843,362 bytes), command parent `PPID_COMM=bex-exec`, starting directory `/root`, shell `bash`.
- **REST direct (`POST /v1/sandboxes/{id}/exec`) and connect token (`POST /v1/sandboxes/{id}/runs/stream/token` → redeem):** both streams with unterminated tails, exit 7, `kill -9 $$` (exit 137), and stdin-reading `cat` (immediate EOF, exit 0) matched byte-for-byte.
- **Stop and execution history:** `POST /v1/sandboxes/{id}/execs/{execId}/stop` answered 204, the live stream received `exit_code: 143`, and REST `GET /v1/sandboxes/{id}/execs/{execId}` and GraphQL `sandboxExecution` / `sandboxExecutions` read `exitCode: 143` and `stoppedAt`.
- **MCP (`sandbox_exec`, `list_sandbox_executions`) and CLI (`bex sandboxes exec` v0.9.0):** identical streams, unterminated tails, exit 7, exit 137, stdin EOF and execution records.
- **Mid-command client disconnect:** client killed after receiving the pre-sleep line; 4 s later both post-disconnect stdout and stderr lines arrived in `GET /v1/logs?resource=<group>&sandbox=<sbx>` (`type=sandbox`, Logs tab backend), and the idle sweeper reconciled the registry and closed the execution record with `exitCode: 42`.
- **Shell-path comparison:** no sandbox created before the change existed in `bex-canary`; every wrapper test runs identically on both `shell` and `helper` paths in Linux (`golang:1.26.11`). No drift found.

## Done (2026-12-07, `/loopx w22`)

- **Production measurement (t006):** [sandbox-measure run 47748989519](https://github.com/bex-co/bex/actions/runs/47748989519) (`leg=rate`, `rate_exec_sandboxes=1`, pin `3709f51a9c45`, carrying `19c0022f40`): 600 of 600 `true` execs completed exit 0 in 40 s (0 rate limited), using 39.133 pod CPU-seconds (0.98 core), **`MEASURE execCpu` `perExecCpuSeconds: 0.0652`** (down 61% from 0.168 s in run 47569980105, under the 0.084 s target; ~920 short commands/min per CPU; ~$0.0015 per 1,000 commands).
- **Render parity, simplify, test coverage (t007–t009):** parity verified across REST, GraphQL, MCP, CLI and Logs API in `bex-canary`; simplify audit found no code changes worth diverging source from the pinned execd image; 6 compiled mutations of `cmd/bex-exec/main.go` each failed their helper-path tests in Linux (`golang:1.26.11`).
- **Docs:** `docs/ADR104-sandbox-render-parity.md` D7 and D8 updated with production's 0.0652 s figure and sizing.
