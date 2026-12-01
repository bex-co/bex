# w4 · m733 — `ssh srv-…-<5-character slug>` reaches the instance whose slug logs and metrics show, as on Render

**Worker:** worker4 **Goal:** the 5-character instance slug bex shows in a service's logs and metrics works as an SSH target (`ssh srv-…-<slug>@ssh.bex.co`, `render ssh srv-…-<slug>`), as Render's docs tell users, and every dashboard surface shows the same slug. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The instance resolver accepts a unique prefix (5+ characters) of a running instance's suffix, and refuses an ambiguous or unknown one — **DONE** | 45m | — |
| [t002](done/t002.md) | Logs, metrics and the Shell picker show the same slug the gateway accepts — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Live check on dev-4 with a two-instance service, and the ADR035 amendment — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 3h10m**.

## Definition of done

1. On dev-4, with a paid web service scaled to two instances, `ssh srv-…-<slug>@<gateway>` using the 5 characters a log line shows lands on that instance (its `RENDER_INSTANCE_ID` matches), and so does the pinned Render CLI's `render ssh srv-…-<slug>`.
2. A slug that matches no running instance, or more than one, is refused; it never falls through to another instance.
3. The full instance id, the raw pod name and the legacy id keep working.
4. The log row, the metrics instance menu and selector, and the Shell picker show the same slug for the same instance.
5. ADR035 and the ADR018 "SSH into a running instance" row describe the slug.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: SSH into a running service and the dashboard Shell, checked clause by clause against [render.com/docs/ssh](https://render.com/docs/ssh) and the pinned Render CLI v2.38), filed by `/pm them to w4` at `origin/main` `e3260bf02d`, item 1.
- **Evidence:**
  - Render ([ssh § Connecting to a specific instance](https://render.com/docs/ssh)): "include that instance's 5-character slug in the username of your SSH command … Instance slugs are visible in your service's logs and application metrics." The pinned CLI treats any `^srv-[a-z0-9]{20}-[a-z0-9]+$` argument as an instance id (`pkg/validate/id.go:65`).
  - bex instance ids end in a 20-character suffix (`lego/backend/internal/id/id.go:284-293`). The log rows show its first 5 characters (`shortInstance`, `dashboard/src/features/logs/lib/log-rows.ts:99`), as does the chart instance menu (`dashboard/src/features/metrics/components/chart-instance-menu.tsx`).
  - The resolver matches only the full id, the raw pod name or the legacy UID id (`MatchServiceInstance`, `lego/backend/internal/id/instance.go:55`, used by `lego/backend/internal/apps/service.go` around line 2010). So `ssh srv-…-abcde@ssh.bex.co` fails with a bare `Permission denied (publickey)`.
  - The Shell picker shows the full 20-character suffix (`dashboard/src/features/services/components/web-shell-panel.tsx:153`), so the dashboard disagrees with itself. Done item w4/717 says SSH takes `srv-…-<slug>` hosts, which the code contradicts.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); SSH into running services ([ADR035](../../../../docs/ADR035-ssh.md)).
- **Expected outcome:** a user who follows Render's documented flow with the slug bex displays reaches that instance instead of an unexplained auth failure.
- **Why now:** w1/m691 is reworking the Shell picker, its URL and its `ssh` command (t002, t003, t005). Settling which slug the gateway accepts and the dashboard shows now keeps m691 from building on the 20-character form and redoing it.
- **Coordination:** w1/m691 t002/t005 decide the picker label and the `ssh` command's instance form; agree the slug with whichever lands second.
- **Render parity task:** included (t004): the SSH gateway and the dashboard change.
- **Coordination record (2026-12-01):** w1/m691 is still todo. Its t005 `ssh` command can name the selected instance with `instanceSlugId` (`dashboard/src/common/lib/instance-slug.ts`), the same `srv-…-<slug>` the metrics selector shows. The gateway takes that form as well as the full id (ADR035 step 5).
