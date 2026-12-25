# w8-routine · m991 — `ssh <sandbox-id>@ssh.bex.co` opens a shell in the caller's sandbox, and the dashboard's sandbox drawer opens a web shell, as on Render since 2026-12-23

**Worker:** worker8 **Goal:** a user who registered an SSH key logs in to their own `/v1/sandboxes` sandbox with any standard SSH client, using the sandbox's id as the username, as Render's 2026-12-23 changelog says. The login passes the gate `sandboxes exec` passes. It resumes a suspended sandbox, and the sandbox does not idle-suspend while the session is open. The sandbox drawer in the dashboard opens a web shell in the same sandbox. Logins that fail say why in the SSH banner instead of a bare `Permission denied (publickey)`. The `srv-` and `ags-` paths stay byte-identical. **Status:** done (2026-12-25: walked on production pin `4bfa55e7c815`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-read Render's sandbox SSH and its dashboard Shell, and record the contract in the ledgers and ADR104 — **DONE** | 45m | — |
| [t002](done/t002.md) | bex-api's internal verbs resolve an `sbx-` login as the key's owner, through the exec gate and the wake, and hold an open session's sandbox active — **DONE** | 2h | t001 |
| [t003](done/t003.md) | The gateway routes an `sbx-` username to the sandbox resolver: one shell or command, a told refusal, the hold, and the revalidation — **DONE** | 2h | t002 |
| [t004](done/t004.md) | The sandbox drawer's Shell tab opens a web shell in the sandbox, through `createSandboxShellSession` and the web shell's sandbox ticket — **DONE** | 2h30m | t002 |
| [t005](done/t005.md) | bex's docs say how to SSH into a sandbox, with `ssh.bex.co` where Render says `ssh.oregon.render.com` — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Production walk: a login, a resume by login, a session past the idle timeout, the refusals and the dashboard Shell — **DONE** | 1h | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 10h15m**.

## Definition of done

On production, in `bex-canary` as the QA user, with disposable sandboxes on the default plan only and an ed25519 key registered for the walk:

1. The note's repro: `ssh -i ./k -o IdentitiesOnly=yes <sbx>@ssh.bex.co 'echo ok'` prints `ok` and exits 0 on a running sandbox, and `ssh -t <sbx>@ssh.bex.co` opens an interactive shell in the directory where `bex sandboxes exec` commands start. Today both exit 255 with `Permission denied (publickey)`.
2. After `bex sandboxes suspend <sbx> --wait`, the same login resumes the sandbox and prints `ok`. `bex sandboxes list -o json` reads `running` after it, and the sandbox's Events show one resume.
3. With `--idle-timeout 60`, an SSH session left open for 5 minutes keeps the sandbox `running`. The sandbox idle-suspends one idle timeout after the session ends, within one sweep (30 s).
4. Refusals print a banner and exit 255: a terminated sandbox, an id no workspace of the user holds (with the same text another workspace's real id gets), and a member without the exec relations (on production when a throwaway member can be invited and removed within the walk, otherwise in t002's tests). `sbx-…-0` and a malformed `sbx-` username are refused. `-R`, agent and X11 forwarding are refused, and so are a second shell on one connection and anything t001 does not find Render's sandbox SSH taking (`sftp`, `scp` and `-L`).
5. The sandbox drawer's Shell tab opens a terminal in the same sandbox. `echo $HOSTNAME` matches what `bex sandboxes exec` prints, and a suspended sandbox resumes when the Shell opens. A member who may not exec sees Render's "You don't have permission to open a shell in this sandbox.".
6. Unit and real-store tests cover the rest, each failing with its half of the change reverted. `srv-…`, `srv-…-<instance>`, `<shell>.<srv>` and `ags-…` usernames route exactly as before. An `sbx-` login authorizes `can_create` and a fresh `can_view_sensitive` before any read, and applies the agent-session gate to a session's sandbox. A key registered through a bex API key is held to `Sandbox execution`. The hold touches activity while the session lasts and once more at its end.
7. ADR104 has a § SSH into a sandbox. ADR035 and `docs/bex-cli.md` name the `sbx-` username and bex's one host. The 2026-12-23 row of `docs/render-artifacts/render-changelog.md` and the `sandbox_shell`, `CreateSandboxShellSession` and `sandboxGroupShellPermission` rows of `docs/render-artifacts/dashboard-operations.md` read as t001 finds Render, and name this milestone.

## Findings from triage (2026-12-24, `5d1a846241`)

**The premise holds on `origin/main`.**

- `CompositeResolver.ResolveSSHSession` sends only a well-formed `ags-` id to the agent-session resolver. Every other username goes to Apps (`lego/backend/internal/sshgateway/composite.go:39-44`), and `apps.Service.ResolveSSHSession` authorizes it as an App first (`lego/backend/internal/apps/service.go:2359`). An `sbx-` login therefore fails as an App id. The refusal is not one `toldRefusal` names (`sshgateway/nativessh/server.go:1290`), so the key is rejected without a banner (`server.go:398-407`).
- Nothing under `lego/backend/internal/sshgateway/` knows the `sbx` kind (`id.Sandbox`, `lego/backend/internal/id/id.go:138`). No commit since the note's pin touches `composite.go`.

**The gateway cannot resolve a `/v1/sandboxes` sandbox by itself, so bex-api does.**

- An agent session's sandbox is resolved inside the gateway from the session row, which the gateway's database role may read (`agentsessions/ssh.go:63`, `sshgateway/dbrole`). A hosted sandbox's truth is OpenSandbox (ADR042 D4). bex-api is the only caller of its lifecycle API (ADR104 § Implementation at a glance). The id is routed by probing the caller's member workspaces with their tenant keys (`sandboxOwner`, `lego/backend/internal/sandbox/byid.go:49`), and a resume runs billing, group admission and stamps (`resumeForActivity`, `sandbox/idle.go:364`). The gateway has none of this.
- The gateway already asks bex-api to do what its role cannot. An SSH login into a closed agent session is woken by the internal verb `InternalSessionWakePath` (`lego/backend/internal/agentsession/session_wake.go:40`). That verb runs on bex-api's internal `:8091` listener, under the sandbox-exec HMAC with its own MAC domain and a single-use nonce, and acts only as the owner of the key it re-reads by fingerprint. The two-factor and key-grant verbs work the same way (`lego/backend/cmd/ssh-gateway/main.go:91-112`). t002 adds the sandbox's verbs on that pattern, so the gateway's role and `pods/exec` grant stay as they are.
- The gate is `authorizeExecTarget` (`sandbox/exec.go:458`): scope by the visible id, `can_create`, a fresh `can_view_sensitive`, the agent-session rule for a session's sandbox, `endedLive`, then `ensureRunning`'s resume within the resume wait (`sandbox/idle.go:271`). Its pod is `<substrate id>-0` in `<workspace>-sandbox`, container `sandbox` (`sandboxexec/ticket.go:42`, `:150`). A caller addresses it by its public `sbx-` id, which `canonicalID` maps (`sandbox/service.go:878`).

**An open session has to be held, as an exec stream is.**

- `holdActive` keeps a sandbox active while one exec stream or file transfer is open, with a touch every `activityHeartbeat` (20 s) and another touch when the stream ends (`sandbox/idle.go:213-247`). Render counts a sandbox idle only when no command or transfer is in progress. An idle timeout can be as short as 60 s, so the gateway's 60 s revalidation tick (`core.DefaultStreamRevalidateInterval`) is too slow to carry the hold. t002's hold verb is beaten by the gateway at the exec heartbeat's cadence.

**`Sandbox: true` means an agent session's sandbox, so a hosted sandbox needs a target kind of its own.**

- On native SSH, `SSHInstanceTarget.Sandbox` (`apps/service.go:2343-2348`) turns on several things. It allows Zed's many session channels (`nativessh/server.go:689`) and keeps the 4-hour session cap (`server.go:681`). It runs a shell in `/workspace` (`nativessh/session.go:186`), answers `sftp` with the image's sftp-server and refuses `scp` and `-L` (`session.go:203-227`, `server.go:700`). On the web shell it also changes the shell (`webshell/websocket.go:596`). ADR054 and `.pm/DO_NOT_DO.md`'s SSH line grant those channels to agent sessions only. A hosted sandbox gets one shell or command per connection and the exec helper's starting directory. Its file channels depend on t001's reading of Render.

**Scope against `.pm/DO_NOT_DO.md` and token reach.**

- The DO_NOT_DO line on one-off jobs and ephemeral shells bars expanding the service SSH and Web Shell milestones (w2/m39, w2/m55) into "hosted sandboxes beyond their own carve-outs". This milestone is not such an expansion. #18 put hosted sandboxes back on the roadmap on 2026-07-27, and Render documents sandbox SSH and a dashboard sandbox shell since 2026-12-23, so [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) applies. The line's bans still hold for an `sbx-` target: no `-R`, agent, X11 or Unix-socket forwarding, and no second shell on one connection.
- A registered SSH key will reach sandboxes it cannot reach today. Render's changelog settles that widening: "After adding your SSH key to Render, connect using any standard SSH client with your sandbox's ID as the SSH username". The key reaches no more than its owner's `sandboxes exec` already does. A key registered through a bex API key is held to that key's `Sandbox execution` grant (`ExecKeyAction`), as the exec is.

**Choices the worker makes, and reports under `decisions:`.**

- **A login to a suspended sandbox resumes it**, within the resume wait an exec gets, and records the `CONNECTION` trigger as an exec's resume does. Render's changelog does not say. A login is the only way into the sandbox it names, and every other entry point that runs something in a sandbox resumes it.
- **How long a session lasts.** A service shell has no time limit (ADR035 § How long a session lasts), and an agent-session connection and a sandbox exec are capped at 4 hours (`BEX_SSH_SESSION_TIMEOUT`). The sandbox's own `--timeout` ends it anyway. Pick one and report it.
- **The shell.** The login shell runs in the directory `sandboxes exec` commands start in (`homeExecScript`, `helperArgv`, `sandbox/exec.go:318`), as `bash -l` where the image has bash and `sh -l` otherwise, as a service's shell does (ADR035 § The shell a session runs).
- **A session's sandbox reached by its `sbx-` id** passes exec's agent-session gate (`sandbox/exec.go:498-509`) and gets the hosted sandbox's channel rules, not ADR054's. The alternative is to refuse it and name its `ags-` username.

**Not tasked here.**

- `bex ssh sbx-…`. The pinned Render CLI v2.46.1 has no sandbox SSH and answers upstream's `No service found with name or ID 'sbx-…'`, as Render's own CLI does. File it when Render's CLI takes a sandbox id.
- What Render does that its docs do not yet say: `scp`, `sftp` and `-L` into a sandbox, a session's effect on the idle timeout, and the lifecycle trigger of a login's resume. t001 records what it finds, and t007 files what differs.

## Implementation (2026-12-24)

t001 to t005 shipped on `main`: the Render re-read and the ledgers, bex-api's two internal verbs, the gateway's `sbx-` resolver with its hold and told refusals, the web shell's sandbox ticket and the drawer's Shell tab, and the docs ([ADR104 § SSH into a sandbox](../../../../docs/ADR104-sandbox-render-parity.md#ssh-into-a-sandbox-w8-routinem991)). Each task's record says what landed and how it is tested. The § Choices are settled this way:

- **A login to a suspended sandbox resumes it**, with the `CONNECTION` trigger an exec's resume records. A resume past the handshake's 5 s holds the login, up to 10 minutes, with a banner that says so.
- **A session is capped at `BEX_SSH_SESSION_TIMEOUT` (4 h)**, as a sandbox exec is. The web shell is capped the same way. A connection that opens no session channel within 30 s ends, so it holds no sandbox awake.
- **The shell** starts where `sandboxes exec` commands start. It runs `bash -l` on a terminal where the image has bash and `sh -l` otherwise, and `<shell> -c` for a command.
- **A session's sandbox reached by its `sbx-` id** passes exec's agent-session gate and gets the hosted sandbox's rules: one shell, no `sftp`, `scp` or `-L`, `/workspace` as its start, and no hold.
- **The drawer's Shell tab** sits right after Logs, as on Render. bex's tabs keep their order (Events, Details, Snapshots, Logs, Shell), and Render's drawer of 2026-12-24 reads Events, Logs, Shell, Details with no Snapshots tab. t007 files that difference.

## Unblocked (2026-12-25)

- **Affected:** w8-routine/m991/t006 to w8-routine/m991/t010.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `4ba1b7dc61`, pinning `4bfa55e7c815`, and `git merge-base --is-ancestor 260878a96a 4bfa55e7c815` holds, so production runs t002 to t004's bex-api, gateway and dashboard. It also carries w8-routine/m992's `1202a6b6ba`, whose `source` field t007 reads for a login's resume.
- **Next:** t006 walks DoD 1 to 5 as written, then t007 to t010 close the milestone. No gate is left.

## Production walk (2026-12-25, w8-routine/m991/t006)

Production pin `4bfa55e7c815`, 01:56–02:12 UTC, `bex-canary`, the QA user, the CLI built from `main`, the walk key `ssk-dcmsqp9phmpc73d866j0` (disposable). `X` is `qa-20261225-m991-sbx1` (`sbx-dcmsqql9u3os73bt4o2g`, disposable, `1c-2g`, `--idle-timeout 60 --timeout 3600`).

1. `ssh -F /dev/null -i ./k -o IdentitiesOnly=yes -o BatchMode=yes X@ssh.bex.co 'echo ok; pwd'` → `ok`, `/root`, exit 0, 2.7 s. `bex sandboxes exec X -- pwd` → `/root`. `ssh -t` → prompt `root@<pod>:~#`, `$0` = `bash`, and a 132×40 client terminal read `40 132` by `stty size`.
2. `bex sandboxes suspend X --wait` → `suspended`. The same login → `ok`, exit 0, 5.8 s. `list` → `running`. Events: `RESUMING` 01:58:30 and `READY` ("Resumed") 01:58:33, both `CONNECTION`, no source ([w8-routine/505](../../505.md)).
3. `ssh -tt X@ssh.bex.co 'sleep 300'` from 01:58:58 to 02:04:03: `list` read `running` at all 10 reads. After it: `running` at +67 s, `suspended` at +72 s, and the `SUSPENDING` event (`IDLE_TIMEOUT`) at 02:05:10.9, 68 s after the end.
4. Each refusal exits 255. `qa-20261225-m991-sbx2` (`sbx-dcmsvid9u3os73bt4qu0`, disposable, terminated at 02:07:11): `bex: sandbox sbx-dcmsvid9u3os73bt4qu0 was terminated at 2026-12-25T02:07:11Z.` A well-formed id no workspace holds: `bex: sandbox sbx-dcmsvid9u3os73bt4ab0 not found.` `X-0`: `bex: X-0 is not a sandbox ID; use the sandbox's ID, X, as the SSH username.` `sbx-` and `sbx-not_an_id`: the bare `Permission denied (publickey)`. `-R` → `remote port forwarding failed`. `-A` → no `SSH_AUTH_SOCK`. `-X` → `X11 forwarding request failed on channel 0`. `-W` and a connection through `-L` → `open failed: unknown channel type`. A second session through `ControlMaster` → `administratively prohibited: only one session channel is allowed`. `scp` and `sftp` → `subsystem request failed`, `scp -O` → `exec request failed`. Another workspace's real id and a member without the exec relations need a second person, so they stay with t002's and t004's tests. The walk found one wrong banner, fixed in this milestone: an id's shape whose xid does not decode (`sbx-aaaaaaaaaaaaaaaaaaaa`) was told to use itself, and now reads `not found` as an unknown id does.
5. The drawer (`/sandbox-groups/<sbg>?sandbox=X&tab=shell`, 1440×900): tabs Events, Details, Snapshots, Logs, Shell; Connected over `wss://ssh.bex.co/shell`; `echo "$HOSTNAME $(pwd) $0"` → the pod name `exec` printed, `/root`, `bash`. Suspended: "This sandbox is suspended" and "Resume and open shell"; the click resumed it (`RESUMING` 02:11:15, `READY` 02:11:18, `CONNECTION` with `DASHBOARD`) and the shell ran the same line.

The audit log has a `StartShellEvent` and an `EndShellEvent` naming the sandbox for every login and web shell. Both sandboxes read `terminated`, the key's delete answered `204` and a second one `404`, and the walk cost under $0.03 at list price.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/494](../../done/494.md) on 2026-12-24 by `/loopx w8-routine`. Routine `cli-qa` sweep 990b filed it that day, on production pin `9041f9a5e17a` in `bex-canary`. The same changelog entry's URL wake is [w8-routine/m990](../../done/m990/README.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for sandboxes ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md)) and SSH ([ADR035](../../../../docs/ADR035-ssh.md)). It builds the web shell that [w1/m658](../../../w1/done/m658/README.md) left unbuilt behind Render's `sandbox_shell` flag (README § The shell (not built)).
- **Expected outcome:** a user who follows Render's instructions on bex gets a shell in their sandbox, from a terminal or from the dashboard, instead of a key refusal that sends them to check a key that is fine.
- **Why now:** Render documents it since 2026-12-23, and the changelog row names this item as the owner of the gap. Render parity is included because the change adds a way into every workspace's sandboxes on native SSH and the dashboard, and new GraphQL operations.
