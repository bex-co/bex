# w22 · m1208 — Render's sandbox run `session`: Render's SDK `spawn()` writes a command's stdin, signals it and reads its output and exit over a WebSocket on bex

**Worker:** worker22 **Goal:** a client that follows Render's session flow runs an interactive command in a bex sandbox. `POST /sandboxes/{sandboxId}/runs/session/token` answers `GET` and a `wss` uri, and a WebSocket opened there with the subprotocol `render.sandbox-exec.v1` carries the command's stdin, stdin close and signals in, and its output, exit and errors out, in the frames Render's TypeScript SDK 1.18.0 and Python SDK 1.17.0 `sandboxes.spawn()` send and read. Today bex refuses `session` by name with 400, so `spawn()` fails at its mint. **Status:** blocked (t001–t005 and t007–t009 done in `a3a9eca85f`; t006 passed on production except the execution record, which `aac485b12c` fixes and production does not run yet; t010 closes after it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The mint answers `session` with `GET` and a `wss` uri, and its token opens only the session route — **DONE** | 45m | — |
| [t002](done/t002.md) | The gateway runs a session's command with stdin attached and speaks Render's frames to bex-api — **DONE** | 2h | — |
| [t003](done/t003.md) | bex-api's session redeem route upgrades with `render.sandbox-exec.v1`, starts the command from the `start` frame and relays the frames — **DONE** | 2h | t001, t002 |
| [t004](done/t004.md) | A `signal` frame reaches the command's process group, and a signal death reads `exit_code: -1` with the signal's name — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | ADR104, ADR018 and the SDK contract say `session` ships and `sync` stays refused — **DONE** | 40m | t004 |
| [t006](t006.md) | On production: Render's TypeScript SDK 1.18.0 and Python SDK 1.17.0 `spawn()` run against a bex sandbox | 1h | t005, t009 |
| [t007](done/t007.md) | Render parity — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 1h | t007, t008 |
| [t010](t010.md) | Closeout | 10m | t006, t009 |

Total: **10 tasks, about 10h05m**. t001 to t004 ship together: a mint whose uri nothing serves, or a session whose `kill()` does nothing, must not reach production.

## Definition of done

1. **Mint.** `POST /v1/sandboxes/{id}/runs/session/token` answers 201 with `method: GET`, a `uri` of the form `wss://<public API host>/v1/sandboxes/{id}/runs/{executionId}/session`, the `executionId` and a single-use token that lives at most 60 s. `sync` keeps its named 400 and any other operation its bad request. A stream token presented at the session route, and a session token at the stream route, are refused with 403 before their nonce is spent.
2. **Frames.** On a WebSocket opened at that uri with the subprotocol `render.sandbox-exec.v1` and the token as its Bearer, a `{"type":"start","command":…}` frame starts the command as `stream` starts one (the same wrapper, starting directory, log copy and command registry). The server answers `{"type":"started","execution_id":"exe-…"}`. Binary frames `0x00` + bytes reach the command's stdin byte for byte, and `{"type":"close_stdin"}` closes it. Its stdout and stderr arrive as binary frames `0x01` + bytes and `0x02` + bytes, byte for byte. Its end arrives as `{"type":"exit","exit_code":N}`, and a command that cannot run reads `{"type":"error","message":…}`.
3. **Signals.** A `{"type":"signal","signal":…}` frame naming `SIGHUP`, `SIGINT`, `SIGQUIT`, `SIGKILL`, `SIGTERM`, `SIGUSR1` or `SIGUSR2` reaches the command's process group. A command a signal ended reads `{"type":"exit","exit_code":-1,"signal":"SIGTERM"}` (with that signal's name), and a command that runs `exit 143` reads `exit_code: 143` with no signal.
4. **A dropped connection.** When the client goes before the command ends, the command keeps running, its later output is dropped, and its stdin closes one minute later (choice 1). `stop-sandbox-execution` ends it, and its execution record closes with its exit as a detached stream's does.
5. **Refusals.** Before the upgrade, the session route answers with an HTTP status the SDKs read from the failed upgrade: the stream redeem's 401, 403, 409 and 410 for the token; 501 for a sandbox that cannot hold a session (choice 3), which the TypeScript SDK raises as `SandboxSessionUnsupportedError`; 400 for an upgrade that does not offer `render.sandbox-exec.v1`.
6. **The record.** `GET /v1/sandboxes/{id}/execs/{execId}` reads `operation: session`, the `start` frame's command and, once it ended, its `exitCode`. GraphQL and MCP execution reads show the same.
7. **Ledgers.** `session` is out of `notOfferedRunOperations` and out of the SDK contract's `notOffered` section. ADR104 gap 17 and the ADR018 row "Render sandbox run operations `sync` and `session`" say `session` ships and `sync` stays refused.
8. **Tested.** `go test ./...` in `lego/backend` passes, and each of lines 1 to 5 has a test that fails without its change (each mutation recorded in t009).
9. **Seen on production** (t006): unmodified TypeScript SDK 1.18.0 and Python SDK 1.17.0 `spawn()`, as the QA user in `bex-canary`.

## Source + Goal linkage

- **Source:** promoted from [w22/057](../../done/057.md) (found by [w22/053](../../done/053.md) on 2026-12-10, parked until Render published the frame format, unblocked by `628e4c21f0` on 2026-12-22).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's `connect-sandbox-run` documents `session`, and both hand-written Render SDKs now open one from `sandboxes.spawn()`. That is ADR104 gap 17's trigger ("a first-party Render client sends one").
- **Expected outcome:** code written against Render's SDK `spawn()` runs unchanged on bex: it writes stdin, closes it, signals the command and reads its output and exit. A dropped connection leaves the command running, and `stop-sandbox-execution` ends it.
- **Why now:** both SDKs released `spawn()` on 2026-12-22, so a bex user upgrading the SDK meets a 400 at the first `spawn()`. The Render parity task is included: the change adds a REST mint answer and a redeem route, the execution reads on GraphQL and MCP show the new operation, and the dashboard's execution card reads `operation`.

## What triage found (2026-12-22, `/loopx w22`, at `12871a445a`)

The note's premise holds:

- `checkRunOperation` (`lego/backend/internal/sandbox/notoffered.go:52`) refuses `session` with 400 by name. `ConnectRun` (`connect.go:142`) answers `POST` (`:185`) and a `/stream` uri (`connectStreamURI`, `:191`) for every operation it admits. `verifyConnectToken` admits only `stream` tokens (`:232`).
- The gateway's exec transport runs every command with no stdin: `Executor.Execute(execCtx, target, claims.Command, false, nil, nil, stdout, stderr)` (`lego/backend/internal/sshgateway/sandboxsse/sandboxsse.go:194`).
- Two details of the note are stale. The pinned OpenAPI carries `session` already, since w2/m910 re-pinned, and `renderPathParameterEnumCompatibility` no longer exists, so no gate entry needs removing. The `enum ExecutionOperation session` row of `docs/render-artifacts/render-client-vocabulary.md` is gone too, removed by the same re-pin.

**Render, re-read 2026-12-22:**

- The frame format is the one [w22/057](../../done/057.md) records. It comes from `typescript/src/sandboxes/process.ts` at `render-oss/sdk` tag `typescript/v1.18.0` and `python/render/sandbox/process.py` at `python/v1.17.0` (both tags at `af3a59589fad`, released 2026-12-22 00:54 UTC). `spawn()` mints with no body, so the token is unbound and the command arrives in the `start` frame. Both clients send the token as `Authorization: Bearer`, and the TypeScript client turns the `uri`'s `http` prefix into `ws`, which leaves a `wss` uri as it is.
- Render's live OpenAPI (sha256 `a5782bb1d3b0…`, 279 operations) describes `session` with the text it had on 2026-12-09, including "its stdin closes immediately".
- Render CLI v2.46.0 (2026-12-22) opens no session.

## Choices this milestone makes, for the workers to confirm and report

1. **After a dropped connection, stdin closes one minute later.** Render's two sources disagree. The live OpenAPI says "its stdin closes immediately", in text unchanged since 2026-12-09. Both SDKs' hand-written docstrings of 2026-12-22 say "stdin closes after one minute". w22/057 settled on the newest Render source. The timer lives in the gateway (t002). Report it in `decisions:`.
2. **The uri is on bex's API host**, `wss://<BEX_API_PUBLIC_URL's host>/v1/sandboxes/{id}/runs/{executionId}/session`, as `stream`'s is. Render's example names a per-sandbox host. Clients follow the uri as given.
3. **Which sandboxes answer 501.** Render answers 501 for a sandbox that started before sessions existed. On bex, every ordinary sandbox can hold a session, old or new. pods/exec carries stdin through the shell wrapper, and the exec helper hands `os.Stdin` to the command (`lego/backend/cmd/bex-exec/main.go:114`). The command registry lets a signal reach the command's process group. A sandbox whose commands keep no registry entry, such as an agent session's or one `idleTracked` leaves out, answers 501 instead (`StopExecution` refuses these at `executions.go:398`), because no signal could reach its command. Report it.
4. **A frame bex does not know is ignored, and so is a signal outside the seven.** The SDKs ignore unknown server frames, and both refuse other signals before sending them. Render's server-side handling is unpublished. Report it.
5. **A stdin frame over 1 MiB closes the connection with status 1009.** The SDKs keep each frame at most 256 KiB, "below the sandbox's 1 MiB limit". Report it.
6. **What the execution record's `exitCode` holds after a signal death.** The `exit` frame reads -1 and the signal's name. Render's record for that case is unpublished. The record either keeps what a stream records today (the wrapper's 128+N) or follows the frame. t004 picks one, and the choice is reported.

## What the workers chose (2026-12-22)

- **Choices 1 to 5 as written.** stdin closes one minute after a drop (`sessionStdinGrace`, `sandboxsse/session.go`). The uri is on the API host. A sandbox whose commands keep no registry entry answers 501 (`registersCommands`: an agent session's, or a bex-api with no execution store). Unknown frames and signals are ignored. A stdin frame over 1 MiB closes with 1009 on both hops.
- **Choice 6: the record follows the frame.** A command a signal ended keeps `exitCode: -1`, as its `exit` frame reads, and so does one `stop-sandbox-execution` ended. A stream's records are unchanged.
- **The shell fallback.** A session runs its command under exec helper contract `v2`, which logs the ending signal as a fourth field of its exits line (0 for none). Where the shell wrapper runs it instead (a pod whose helper predates `v2`), 128+N reads as signal N only when the session itself sent N; any other 128+N stays a plain exit code.
- **Signals.** The signal script waits up to 5 s for a command that has not registered yet. Signals go out one at a time beside the relay, those sent just before the client closes included, and pass up to eight stdin frames the command has not read.
- **Errors and keep-alives.** An `error` frame carries bex's `code` beside Render's `message`. A command stopped before its `start` reads `{"type":"exit","exit_code":-1}` with no `started`. bex-api pings the client and the gateway pings bex-api every 15 s, and a failed ping is how either sees its peer go while a stdin write waits.
- **Production needs a new sandbox-execd image** for the helper's `v2` field: until the image is rebuilt from `main` and its digest re-pinned in `deploy/opensandbox/sandbox-cluster.toml`, `sandbox-k8s.toml` and `sandbox.toml`, pods run the old helper, which accepts only `v1`, so sessions take the shell fallback.

## Unblocked (2026-12-22)

**Finding (verified evidence, loopx worker22):** the gate cleared by itself. The newest pin on `origin/main`, `7c3fdbc5b3` (`chore(deploy): pin platform images to d5815b32e711`), carries `a3a9eca85f`: `git merge-base --is-ancestor a3a9eca85f d5815b32e711` succeeds, and production's bex-api and ssh-gateway run that pin's digest. No decision was needed and none was made. Two more facts, checked the same day:

- **The exec helper's image is published but not pinned.** `sandbox-execd-image.yml` run 50966709608 published `913b1e4cc0`'s image, `sandbox-execd-913b1e4cc0b5925405a222eed9eb042a2261eb62@sha256:11adb4d433b4…`, which carries `a3a9eca85f`'s helper, and `execd-check.sh` passed in it on amd64 and arm64. No later commit changes the image's inputs. Production's `opensandbox-config` still names the `6a40f7aa4f80` image, whose helper knows only `v1`. No other item owns the pin, so t006 makes it first.
- **`bex-canary` does not require 2FA now.** w22/m1176 could not use it on 2026-12-22 because it required two-factor authentication. As the QA user, GraphQL now reads `requireTwoFactor: false` for `bex-canary` and `accountTwoFactorRequirements` `{enrolled: false, requiredBy: []}`, and `GET /v1/services?ownerId=<bex-canary>` answers 200. Nothing gates the walk.

**Next:** t006 pins the image in `sandbox-cluster.toml`, the legacy Kubernetes config and the dev-N config, then walks once a new sandbox gets the new helper. t010 closes.

## Production walk, part 1 (2026-12-22, t006)

**The image pin.** `20a61e0cce` pinned `913b1e4cc0`'s execd image in `sandbox-cluster.toml`, `sandbox-k8s.toml`, the dev-N `sandbox-local.toml` and the gitops check. The Docker-runtime `sandbox.toml` keeps its own image, because that runtime still runs execd and the new image's execd exits at once (w22/m957). Argo synced `opensandbox-server` to `20a61e0cce` at 22:46:44Z, and the server restarted on the new `opensandbox-config`. The arm64 helper taken from the published layers logs signal 15 for a command `kill -TERM` ended, 0 for `exit 143`, and v1's three-field line under `v1`.

**The fixture.** One sandbox, `sbx-dclfs8dnglic73a4sda0` (disposable), plan `1c-2g`, in `bex-canary`, created by the TypeScript SDK at 22:48:01Z and terminated at 23:01:35Z, after 13 min 34 s. Its pod's `execd-installer` ran the new image. Afterwards it reads `status: terminated` with its `terminatedAt`, as a terminated sandbox does, and its pod is gone. List price: $0.006 of memory (2 GiB for 814 s) and at most $0.019 of CPU, under $0.03 in all. The walk's API key, `qa-20261222-m1208-walk` (disposable), was revoked and answers 401. The QA user's session was logged out.

**What passed, against `https://api.bex.co` with production's pin `ef22e67e8d9f` (it carries `a3a9eca85f`), as the QA user in `bex-canary`:**

- **TypeScript SDK 1.18.0, unmodified (Node 24):**
  - 1.1: `spawn("cat")`, `sendStdin("hello\n")`, `closeStdin()` and `wait()` give exit 0 and `hello\n`.
  - 1.2: 300 KiB through `wc -c` in two 150 KiB chunks prints `307200`.
  - 1.3: `echo out; echo err >&2` gives `out\n` and `err\n`.
  - 1.4: `kill("SIGTERM")` on `sleep 600` gives `exitCode: -1, signal: "SIGTERM"`, and `exit 143` gives 143 with no signal. `close()` on another `sleep 600` makes `wait()` reject with `RenderError: Sandbox process was closed.`, and no `sleep 600` survives.
  - 1.5: a client killed with SIGKILL right after `spawn("sleep 20; touch /tmp/m1208")` returned leaves the command running: the marker is written at 22:51:24Z, 20 s after the start. A dropped `cat > /tmp/in` ends at 22:52:39.3Z, 60.1 s after it started and was dropped (choice 1).
- **Python SDK 1.17.0, unmodified (Python 3.12):** 1.1, 1.3 and 1.4 the same, `signal` reading `SIGTERM`. Its `close()` ends `sleep 600` too.
- **The exec helper's v2.** The sandbox's `/run/bex-exec/exits` logs each `kill("SIGTERM")` as `143 … 15`, `exit 143` as `143 … 0` and each `close()` as `137 … 9`. So sessions ran under the new helper, not the shell fallback.
- **On the wire (DoD 1 and 5).** The mint answers 201, `method: GET`, `uri` `wss://api.bex.co/v1/sandboxes/<id>/runs/<exe>/session`, its `executionId` and an `expiresAt` 59 s ahead. `sync` answers its named 400, and `bogus` answers 400. At the session route, an upgrade without `render.sandbox-exec.v1` is 400, a bad token 401, a stream token 403, a used token 409, and a token 95 s old 410. A token is refused only after its 60 s life plus `hmacticket.ClockSkew`'s 30 s; at 63 s it still opened, as a stream token does. A session token at `/stream` is 403. Neither refusal spent the token: the stream token then streamed 200 at `/stream`, and the session token opened 101. A raw session negotiated `render.sandbox-exec.v1` and read `started`, `0x01` `raw\n` and `{"type":"exit","exit_code":0}`.

**What failed: the execution record (DoD 4, 6; steps 1.6, 1.7).** Every session's `GET /v1/sandboxes/{id}/execs/{execId}` read 404, the sandbox's `GET …/execs` listed nothing, and `stop-sandbox-execution` with a dropped session's id answered 404. bex-api logged `record execution exe-…: sandbox execution: invalid: sandbox_executions_operation_check` for each one. Migration 0217's check admitted only `sync`, `stream`, `upload` and `download`. The milestone's tests ran on an in-memory execution store, so none of them met the check. `aac485b12c` adds `session` in migration 0437. `TestSandboxExecutionRecordsASessionPG` records a session against Postgres, stops it with -1 and reads it back. Without the migration it fails with production's error. The commands themselves ran: only their records were refused.

**Red main met:** gitops.yml's locale test failed on `c29d28ef3` because `cat … | grep -m1` died of SIGPIPE under pipefail. `12ae5d8f19` fixes it.

## Parked (2026-12-22)

**Gate:** production deploys at most every 6 hours, and the newest pin, `c4a373050d` at 22:33Z, predates `aac485b12c`. Nothing is needed from anyone. Once the pin carries `aac485b12c`, t006 finishes on a new sandbox (disposable) in `bex-canary`, as the QA user:

1. Run `spawn("cat")` with the TypeScript SDK, and `kill("SIGTERM")` a `sleep 600`. `GET /v1/sandboxes/{id}/execs/{execId}` must read `operation: session`, the command and `exitCode` 0, then -1.
2. Drop a `sleep 600` session. `POST …/execs/{id}/stop` must answer 204, the command must end, and the record must read `stoppedAt` (step 1.6).
3. GraphQL's and MCP's execution reads must show the same record (DoD 6).

Then t010 closes. Every other check in t006 passed above and need not run again.
