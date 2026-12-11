# w6 · m997 — `ssh -L` forwards a local port into a running service, as Render's CLI documents

**Worker:** worker6 **Goal:** a `direct-tcpip` channel to a paid service's instance opens a TCP connection from inside that instance, so `render ssh srv-… -- -L 5432:localhost:5432`, the example in [render.com/docs/cli-reference § ssh](https://render.com/docs/cli-reference), works against bex with the pinned Render CLI unmodified, and so does plain `ssh -N -L`. **Status:** blocked (t001–t003, t006 and t007 done in `d625c06900`; t004 waits for production to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The gateway accepts `direct-tcpip` on `srv-` targets beside the one session, relayed from inside the instance](done/t001.md) — **DONE** | 2h | w6/m996/t001, w6/m996/t002 |
| t002 | [Forwarded channels are capped, logged with their destination, and end with the session or the instance](done/t002.md) — **DONE** | 1h15m | t001 |
| t003 | [Walk `render ssh … -- -L` and `ssh -N -L` on dev-6](done/t003.md) — **DONE** | 1h15m | t002 |
| t004 | [Production walk, then the CLI checklist and ledgers say what shipped](t004.md) | 45m | t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- On production, with the pinned Render CLI v2.43.0 unmodified and a disposable Starter web service listening on `$PORT` (disposable workspace): `render ssh <srv> -- -L 15432:localhost:$PORT` opens the shell, and in another terminal `curl -s localhost:15432/` returns the app's response. The same holds for `ssh -N -L 15432:localhost:$PORT <srv>@ssh.bex.co`, which opens no shell.
- A forward to a private service in the same workspace, by its internal hostname, connects. A forward to a service in another workspace fails, exactly as `curl` to it fails from the instance's shell.
- `ssh -R`, `ssh -A`, `ssh -X` and a Unix-socket forward (`-L 1234:/tmp/sock`) are refused, and the session keeps working. A second shell on the same connection is still refused.
- Forwarded channels beyond the per-connection cap are refused with `ResourceShortage`, and each forward's destination and byte counts are in the gateway's log. A manual restart or a deploy of the service ends the tunnel.
- The `ssh` row of `docs/cli-compatibility-checklist.md` is re-graded under v2.43.0 with these commands and `--output text -- -o BatchMode=yes 'echo hello'`. The ADR018 SSH row no longer lists `-L` as rejected.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint && make test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 2, filed by the user's `/pm them to w6`. Read against `origin/main` at `db509ed0b4`.
  - **Render:** [render.com/docs/cli-reference § ssh](https://render.com/docs/cli-reference): "Put SSH arguments after --", with the example `render ssh srv-abc123 -- -L 5432:localhost:5432` under "# Pass through ssh arguments". Render does not document which destinations a forward may reach.
  - **bex at `db509ed0b4`:** `lego/backend/internal/sshgateway/nativessh/server.go:667` rejects every channel type but `session` with `unsupported channel type`, and an App target drains and refuses every further channel while its one exec runs (`rejectAdditionalChannels`, `server.go:703-707`). [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) says "Render's CLI documents SSH `-L` pass-through, which bex deliberately rejects at the gateway", with no recorded user sign-off.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). AGENTS.md: a divergence stands only with the user's sign-off, and an older ADR that conflicts with parity is amended.
- **User decision (2026-12-10):** the same decision as [m996](../../done/m996/README.md#source--goal-linkage), and recorded once, in m996 t001.
- **Expected outcome:** a developer reaches a running service's port, or a private service and database only that service can reach, from their own machine with the command Render's docs give, for debugging or a local client.
- **Why now:** w33/m894 pinned Render CLI v2.43.0 on 2026-12-09, and its own documented example fails against bex. m996's helper and mount carry the relay, so this milestone costs no new pod-template change.
- **Recommendation, not a user decision (destinations):** a forward may reach whatever the instance itself reaches. That is what OpenSSH's sshd does by default (`AllowTcpForwarding yes`, `PermitOpen any`), and the relay runs inside the instance's own network namespace, so NetworkPolicy, Cilium identity and the workspace boundary apply unchanged. A forward adds no reach that `curl` in the instance's shell lacks. Restricting it to `localhost` would be a divergence and needs the user's sign-off in the ADR018 row.
- **Not filed:** `-R` (remote forwarding), agent forwarding and X11. Render documents none of them. [w1/145](../../../w1/blocked/145.md), forwarding into agent-session sandboxes, stays the user's own decision with Devin as its reference. t001's handler should not assume an App target, so 145 can reuse it.
- **Render parity task included (t005):** the change is customer-facing on the SSH gateway and the pinned CLI's `ssh` command.
