# w4 · m734 — Native SSH runs the instance user's login shell, not a fixed `/bin/sh`, as Render's sshd does

**Worker:** worker4 **Goal:** an SSH session into a service opens the running user's own login shell (bash on bex's Debian native images), with history and completion, and `ssh … '<command>'` runs the command in that shell, as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Resolve the running user's login shell inside the container, falling back to `/bin/sh` — **DONE** | 1h | — |
| [t002](done/t002.md) | Start sessions as a login shell and run execs as `<shell> -c <command>` — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Live check on dev-4: a Debian native service opens bash, an image without bash opens sh — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Amend ADR035 and the ADR018 SSH row — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 3h45m**.

## Definition of done

1. On dev-4, `ssh srv-…@<gateway>` into a Python native service opens bash: `echo $0` prints `-bash`, the arrow keys recall history and Tab completes.
2. `ssh srv-…@<gateway> 'source .venv/bin/activate && python -V'` (or another bash-only command) succeeds.
3. An image whose running user has no usable shell entry, or no bash, still opens `/bin/sh`.
4. The dashboard Web Shell is unchanged.
5. ADR035 and the ADR018 "SSH into a running instance" row describe the shell bex runs.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: SSH into a running service and the dashboard Shell, checked clause by clause against [render.com/docs/ssh](https://render.com/docs/ssh)), filed by `/pm them to w4` at `origin/main` `e3260bf02d`, item 2.
- **Evidence:**
  - Render ([ssh § Docker-specific configuration](https://render.com/docs/ssh)): "If the running user is not the root user, that user must have shell access", with the fix `RUN usermod -s /bin/bash myuser`; a root account "cannot be locked". These are OpenSSH sshd rules, so Render runs the shell `/etc/passwd` sets for the running user. This is an inference from the documented requirements; Render does not state it directly.
  - bex: a shell request runs `/bin/sh` (`lego/backend/internal/sshgateway/nativessh/session.go:126`) and an exec runs `/bin/sh -lc <cmd>` (`:138`). bex's native images are Debian bookworm or trixie (`lego/operator/internal/build/native.go:189-233`), where `/bin/sh` is dash. So there is no line editing or completion, and bash-only commands fail. w10/027 recorded this dash behavior but fixed only agent sandboxes.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); SSH into running services ([ADR035](../../../../docs/ADR035-ssh.md)).
- **Expected outcome:** interactive SSH on bex's own native images works like Render's: bash, history, completion, and bash commands over `ssh … '<command>'`.
- **Why now:** most services run on bex's Debian native images, so nearly every interactive session today lands in dash. The change is contained in the gateway.
- **Recorded leniency (the proposal's recommendation, not a user decision):** where Render's sshd refuses a user with no shell access, bex falls back to `/bin/sh` so images that work today keep working.
- **Render parity task:** included (t005): the SSH session surface changes.

## Unblock record (2026-12-01, `/loopx w4`)

- **Affected:** t003 (its production check) and t008.
- **Source:** verified evidence; the gate cleared by itself, no user decision.
- **Finding:** production's pin `78f2b678a0b3` (`af993e3081`) carries `362292cbc7` (`git merge-base --is-ancestor 362292cbc7 78f2b678a0b3` succeeds). Read-only `kubectl` on the production app cluster: `bex-ssh-gateway` (two pods, restarted minutes before) and `bex-api` run `ghcr.io/bex-co/bex-operator@sha256:44488008…`, the digest that pin set.
- **Not carried:** w4/768's `afe956d062`, which accepts a 0×0 `pty-req`. So t003's sized-terminal harness still applies to this check.
- **Next:** t003 § Remaining as written, then t008. No gate is left.

## Closeout (2026-12-01, `/loopx w4`)

The definition of done holds. Items 1 and 2: on dev-4 on a stand-in with the native image's shell setup, then on a real native Python service in production on pin `78f2b678a0b3`, where `echo $0` printed `-bash`, Up-arrow and Tab worked, `command -v python` printed the virtualenv's, and `ssh … 'source .venv/bin/activate && python -V'` printed `Python 3.14.10` ([t003](done/t003.md) § Production record). Items 3 and 4: on dev-4 (t003). Item 5: t004.
