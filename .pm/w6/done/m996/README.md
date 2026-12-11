# w6 · m996 — A running service takes `scp` and `sftp` over SSH, as Render's disk docs describe

**Worker:** worker6 **Goal:** a paid service's instance accepts the `sftp` subsystem and the legacy SCP protocol over `ssh.bex.co`, so `scp -s`, `scp` and `sftp` move files to and from it, its disk included, as [render.com/docs/disks § Transferring files](https://render.com/docs/disks) shows. **Status:** done 2026-12-11 (t001–t005, t008 and t009 in `196d63cdf8`; verified on production pin `e1dcd4c3be0e`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record the 2026-12-10 reopening in ADR035, ADR054, ADR082 and the ADR018 rows](done/t001.md) — **DONE** | 40m | — |
| t002 | [A static SSH helper in bex's image, mounted read-only into every SSH-eligible service from its next release](done/t002.md) — **DONE** | 1h45m | t001 |
| t003 | [The gateway serves `sftp` on `srv-` targets, and passes the legacy SCP protocol through as sshd does](done/t003.md) — **DONE** | 1h30m | t002 |
| t004 | [SFTP and SCP sessions count against the channel limits, appear in the shell-session audit rows and have gateway metrics](done/t004.md) — **DONE** | 1h | t003 |
| t005 | [Walk `scp -s`, `scp`, `scp -O` and `sftp` on dev-6 against a disk-backed service](done/t005.md) — **DONE** | 1h | t004 |
| t006 | [Production walk in a disposable workspace, then the ledgers say what shipped](done/t006.md) — **DONE** | 1h | t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 30m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](done/t010.md) — **DONE** | 10m | t008, t009 |

## Definition of done

- On production, against a disposable Starter web service with a disk at `/var/data` (disposable workspace), a stock OpenSSH 9.x client's `scp -s` uploads a file to `/var/data` and downloads it again with the same checksum, `sftp` lists, puts, gets, renames and removes a file there, and the file is still there after a manual restart.
- Plain `scp` (SFTP by default since OpenSSH 9.0) does the same. `scp -O` (the legacy protocol) reaches the instance's own `scp`: it copies where the image has `scp`, and prints the image's own error where it does not. The gateway refuses neither.
- A non-root image (uid 65532) reads and writes as its own running user, and a path that user cannot write fails with SFTP's permission error, not a gateway refusal.
- A Free service and a static site are refused exactly as SSH refuses them today. An instance still running a release from before t002 answers with a message that names redeploying the service, not a bare `subsystem request failed`.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint && make test`, and `bash scripts/ship-gates.sh` pass.
- No document under `docs/` still calls SFTP/SCP into a running service a divergence. The ADR018 SSH and Persistent disks rows and the `disks` and `ssh` rows of `docs/render-artifacts/docs-pages.md` cite the production walk.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 1, filed by the user's `/pm them to w6`. Read against `origin/main` at `db509ed0b4`.
  - **Render:** [render.com/docs/disks § Transferring files](https://render.com/docs/disks) says "After you set up SSH for your service, you can transfer files using SCP", shows `scp -s YOUR_SERVICE@ssh.YOUR_REGION.render.com:/path/to/remote/file …` both ways, and says "We recommend using SCP with the `-s` flag to use the more modern SFTP protocol". The recommendation does not forbid the legacy protocol.
  - **bex at `db509ed0b4`:** `lego/backend/internal/sshgateway/nativessh/session.go:172` honors the `sftp` subsystem only when `target.Sandbox` is true (the ADR054 D4 carve-out), and `session.go:156` (`isSCPProtocolCommand`) refuses `scp -t`/`-f` on every target. [ADR035](../../../../docs/ADR035-ssh.md) bans both on `srv-` targets. [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) row "SSH into a running instance" and [ADR082](../../../../docs/ADR082-persistent-disks.md)'s File transfer row call it a divergence with no recorded user sign-off. Today a disk's files move only through Magic-Wormhole in the Shell (w6/m549).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). AGENTS.md: a divergence stands only with the user's sign-off in its ADR018 section file, and an older ADR that conflicts with parity is amended.
- **User decision (2026-12-10):** the user filed this proposal with `/pm them to w6`. The proposal said that filing it is the explicit decision to reopen `.pm/DO_NOT_DO.md`'s ban on SFTP/SCP and forwarding for `srv-` targets, with the alternative (keep the ban as a signed-off divergence) offered beside it. The filing commit amends DO_NOT_DO to match. t001 amends the ADRs.
- **Expected outcome:** the disk workflow Render documents (back up, seed or inspect `/var/data` with `scp` or `sftp`) works on bex unchanged, and the ledger's last unsigned SSH divergence for file transfer is gone.
- **Why now:** since w6/m716, disk-backed templates such as MinIO and WordPress deploy on bex as they do on Render, and the only way to get their files in or out is a Wormhole relay through the Shell. The unsigned divergence breaks the AGENTS.md rule every day it stands. [m997](../../blocked/m997/README.md) (`ssh -L`) reuses t002's helper and mount, so this milestone comes first.
- **Changed at filing:** the proposal kept the legacy SCP protocol refused, on the reading that Render requires `-s`. Render's page only recommends `-s`, and sshd runs `scp -t`/`-f` as an ordinary command. t003 therefore passes it through on `srv-` targets, which is the parity-sufficient choice. The proposal's item 2 (`ssh -L`) is m997, whose decision record shares t001 here.
- **Render parity task included (t007):** the change is customer-facing on the SSH gateway, the dashboard's Connect › SSH panel and the pinned CLI's `ssh` command.

## Closeout (2026-12-11, `/loopx w6`)

- **Production walk (t006, pin `e1dcd4c3be0e`):** in `bex-canary` with disposable fixtures (the QA user's `createWorkspace` answered `PAYMENT_REQUIRED`), OpenSSH 10.2p1 through `ssh.bex.co` moved 5 MiB with `scp -s`, plain `scp` and `scp -O` both ways at `/var/data` with equal checksums, `sftp` listed, put, got, renamed and removed a file, and the file outlived a restart. A uid-65532 worker wrote its disk and got `Permission denied` at `/etc`, and its image's own `scp: not found` answered `scp -O`. A Free service and a static site were refused as `ssh` is, and an instance on the pre-pin helper image named redeploying, which brought the helper back. Everything was deleted afterwards.
- **Ledgers (t006):** ADR035, ADR082's File transfer row, the ADR018 SSH and Persistent disks rows, [disks.md](../../../../docs/render-artifacts/disks.md) and the `disks` and `ssh` rows of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) cite the walk.
- **Render parity (t007):** the CLI skill pack's `bex-disks` keeps upstream's "SCP with SSH or Magic-Wormhole" again, without the rule that said "bex SSH does not support SCP"; dashboard, API and docs needed no change, and nothing was filed.

## Design notes

- **Why a helper, not the image's own `sftp-server`:** a tenant image may lack OpenSSH's `sftp-server` (Alpine, distroless, `scratch`), and the agent-sandbox path's `/usr/lib/openssh/sftp-server` exists only in bex's own sandbox image. A static Go binary in bex's image, mounted the way the health probe is (`lego/operator/internal/controller/health_probe.go`: an image volume where the cluster serves them, otherwise an init container that copies it), works in any image. It needs no shell and runs as the container's own user.
- **No rollout to add it:** the operator adds the mount only to a pod template it is already changing (a deploy, or anything else that changes the template), as `storedHealthProbeImage` keeps a running pod's stored helper. A running instance is not restarted for file transfer.
- **Security:** SFTP and SCP read and write only what the instance's running user can already read and write in a shell (`cat > file`). They add no reach, privilege or egress.

## Unblocked (2026-12-11)

- **Affected IDs:** `w6/m996` (`t006`, `t007`, `t010`).
- **Source:** verified evidence. Production's newest deploy pin `e1dcd4c3be0e` (`609df743a8 chore(deploy): pin platform images to e1dcd4c3be0e`) carries `196d63cdf8` (`git merge-base --is-ancestor 196d63cdf8 e1dcd4c3be0e` exited 0), and `bex-api`, `bex-controller-manager` and `bex-ssh-gateway` ran its operator digest `sha256:e5ded6e4c62f…` when read through the admin kubeconfig at 21:33Z.
- **Remaining gates:** none.
- **Next steps:** t006's production walk through `ssh.bex.co`, then t007's parity pass (the CLI skill pack's "bex SSH does not support SCP" included) and t010.
