# w27 · m1140 — The finished data migrations are deleted from bex-api and the operator

**Worker:** worker27 **Goal:** code that converted old data and has nothing left to convert is gone, bex-api starts with fewer outside dependencies, and the next one-time migration names the board item that removes it. **Status:** blocked (t001–t006 done; t007 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prove on production that each migration has nothing left to do — **DONE** | 1h | — |
| [t002](done/t002.md) | Delete the finished startup passes from bex-api — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Delete the operator's dual-read, tombstones and registry-migrate — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | A one-time migration is registered with the note that deletes it — **DONE** | 40m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h10m**.

## Definition of done

1. Every pass t001 cleared is gone with the code only it used, and every pass kept has its reason recorded.
2. bex-api no longer lists every App or every Hydra client at startup for a migration.
3. `registry-migrate`, dual-read and tombstones are gone from the operator, and labeled and unlabeled Apps keep the same registry and static identities (tests).
4. After the production deploy, every service that was Running still is, and no Pod fails to pull its image.
5. A new one-time pass without an open board item that deletes it fails a check.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 4.
- **Evidence:** production reads of 2026-12-23 and 2026-12-24 found nothing left for these passes to change (t001 repeats them one by one). The files counted so far are about 1,700 lines with their tests.
- **Goal linkage:** platform reliability ([ADR008](../../../../docs/ADR008-vision.md)). One of these passes stops bex-api from starting when it fails.
- **Expected outcome:** a restart depends on fewer systems, and a reader no longer has to work out whether an old path is live.
- **Why now:** the passes have no removal date and more are added beside them.
- **Risk:** restoring a backup older than a pass's last change would bring back data nothing converts any more. t001 checks the retention first.
- **The proposal's recommendation, not a user decision:** someone who self-hosts bex and upgrades from a release older than these passes must first run a commit that still has them. bex has no upgrade page, so t002 names the last such commit in `docs/runbooks/control-plane-restore.md` instead of keeping the code.
- **Render parity omitted:** no REST, GraphQL, MCP or page behavior changes.

## Definition of done, checked (2026-12-25, `53700fc778`)

1. **Holds.** Eight of the ten passes are gone; the billing trust count and the placement repair stay, with their reasons in [t001](done/t001.md) and in the code.
2. **Holds.** On one stack the build before lists every Hydra client before it serves and the build after never does; the call that listed every App for the deploy-hook index is gone ([t002](done/t002.md)).
3. **Holds.** The names are gone and the identity tests pin both kinds of App ([t003](done/t003.md)).
4. **Open: production (t007).**
5. **Holds.** An entry whose item is closed or missing fails `pm-board-validate.py`, and a pass outside the list fails `TestEveryStartupPassIsListed` ([t004](done/t004.md)).

## What is left (t007)

The code is on `main` since `53700fc778`. Once production's pin carries it:

- Compare the Apps by type and phase with the baseline of 2026-12-25 06:15 UTC: web services 22 Running, 8 Hibernated, 3 Failed; private services 4 Running; Apps with no type 3 Running. A difference counts only when it is not a customer's own suspend, deploy or delete.
- No Pod waits in `ImagePullBackOff` or `ErrImagePull` with an image of bex's registry.
- Both bex-api replicas start without `retrying next start` in their log.

Then close the milestone.
