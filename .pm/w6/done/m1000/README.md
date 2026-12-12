# w6 · m1000 — `render ssh <srv> --ephemeral` opens a temporary instance of the service, as on Render

**Worker:** worker6 **Goal:** `POST /v1/services/{id}/ephemeral-shell` (optionally with a `plan`) starts a temporary instance of a paid service's latest build. The instance gets no traffic and does not run the start command. The pinned CLI then reaches it over SSH as `<shellId>.<srv-id>@ssh.bex.co`, it is deleted the moment the session ends (or after 24 hours), and the connection time is billed at its plan's rate, as [render.com/docs/ssh § Ephemeral shell instances](https://render.com/docs/ssh) describes. **Status:** done (production walk 2026-12-12, pin `09b9f37289bc`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A `shell` kind of `AppJob`, an idle instance of the service's last successful release](done/t001.md) — **DONE** | 1h30m | w6/m998/t002, w6/m996/t002 |
| t002 | [`POST /v1/services/{id}/ephemeral-shell` answers `{id}` instead of 410](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [The gateway routes `<shellId>.<srv-id>` to that instance, and deletes it when the session ends](done/t003.md) — **DONE** | 2h | t002 |
| t004 | [An ephemeral shell is billed for its connection time at its plan's rate](done/t004.md) — **DONE** | 45m | t003, w6/m998/t005 |
| t005 | [Walk on dev-6 and production with the pinned CLI, then the ledgers say what shipped](done/t005.md) — **DONE** | 1h15m | t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

## Definition of done

- On production, in a disposable workspace with a Starter web service, the pinned CLI's `bex ssh <srv> --ephemeral` opens a shell on a new instance.
  - In it, `ps` shows no start command and the service's env vars are set.
  - The service's URL never routes to it.
  - When the session ends, its pod is gone within a minute.
- `bex ssh <srv> --ephemeral --plan standard` gets Standard's CPU and memory. A plan bex has no nodes for is refused with the same sentence as a plan change.
- A service with no successful deploy, a Free service, a cron job and a static site are refused as Render refuses them (a Free service stops in the client, as today).
- A shell left open past 24 hours is ended and its instance deleted.
- The session's duration appears in the workspace's usage at the plan's rate.
- The CLI checklist's `--ephemeral` and `--plan` rows, ADR035 and ADR018's SSH row cite the production walk.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 3, filed by the user's `/pm them to w6`.
  - **Render ([ssh § Ephemeral shell instances](https://render.com/docs/ssh)):**
    - "Ephemeral shell instances require a compatible service running on a paid compute plan with at least one successful deploy";
    - `render ssh srv-abc123 --ephemeral` "spins up a new ephemeral instance with your service's latest build";
    - it "does not receive any traffic" and does not "run your service's start command";
    - `--plan` picks the plan;
    - "After you disconnect from the SSH session, Render immediately deletes the ephemeral instance", with a 24-hour cleanup;
    - "You are billed for the duration of your SSH connection at the instance's rate".
  - **The CLI's contract (`render-oss/cli` `pkg/tui/views/ssh.go`):**
    - `POST {host}services/{id}/ephemeral-shell` with an optional body `{"plan": …}`;
    - it reads `{"id": …}` from the answer;
    - it then runs `ssh <id>.<serviceId>@<host of sshAddress>`.
  - **bex at `a2b515b56a`:** `lego/backend/internal/jobs/service.go:226` (`CreateEphemeralShell`) answers `410 EPHEMERAL_SHELLS_UNSUPPORTED` (w8-routine/304).
- **User decision:** w1/204 B (2026-12-10). See [m998](../m998/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a developer debugs, runs a migration by hand or inspects the environment without touching the live instances, as on Render.
- **Why now:** the pinned CLI's `--ephemeral` and `--plan` answer 410 today. m998's `AppJob` and [m996](../m996/README.md)'s `/bex-ssh` helper make it a small step, and [m1001](../../blocked/m1001/README.md) needs it.
- **Assumption (no disk):** Render's pages do not say whether an ephemeral instance mounts the disk. They do say "A persistent disk is accessible by only a single service instance", and an ephemeral instance is another instance, so it gets no disk. t006 reports it if Render's behavior turns out otherwise.
- **Not filed:** the older CLI's fallback user `ephemeral.<srv-id>` and its shared 0.25 CPU / 256 MB instance. The pinned CLI uses the new form.
- **Render parity task included (t006):** the change is customer-facing on the API, the SSH gateway and the CLI.

## Unblock record (2026-12-12)

- **Source:** verified evidence. `git merge-base --is-ancestor 86df83b0ae 09b9f37289bc` holds, and `09b9f37289bc` is the newest `chore(deploy): pin platform images` on `origin/main`.
- **Next:** t005's production walk with the pinned Render CLI v2.43.0 (as in w6/m998 t006, in `bex-canary` if `createWorkspace` still answers `PAYMENT_REQUIRED`), then t009.
