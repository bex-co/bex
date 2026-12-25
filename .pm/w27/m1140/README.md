# w27 · m1140 — The finished data migrations are deleted from bex-api and the operator

**Worker:** worker27 **Goal:** code that converted old data and has nothing left to convert is gone, bex-api starts with fewer outside dependencies, and the next one-time migration names the board item that removes it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Prove on production that each migration has nothing left to do | 1h | — |
| [t002](t002.md) | Delete the finished startup passes from bex-api | 1h15m | t001 |
| [t003](t003.md) | Delete the operator's dual-read, tombstones and registry-migrate | 1h15m | t001 |
| [t004](t004.md) | A one-time migration is registered with the note that deletes it | 40m | t002 |
| [t005](t005.md) | Simplify | 20m | t003, t004 |
| [t006](t006.md) | Test coverage | 30m | t005 |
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
- **Goal linkage:** platform reliability ([ADR008](../../../docs/ADR008-vision.md)). One of these passes stops bex-api from starting when it fails.
- **Expected outcome:** a restart depends on fewer systems, and a reader no longer has to work out whether an old path is live.
- **Why now:** the passes have no removal date and more are added beside them.
- **Risk:** restoring a backup older than a pass's last change would bring back data nothing converts any more. t001 checks the retention first.
- **The proposal's recommendation, not a user decision:** someone who self-hosts bex and upgrades from a release older than these passes must first run a commit that still has them. bex has no upgrade page, so t002 names the last such commit in `docs/runbooks/control-plane-restore.md` instead of keeping the code.
- **Render parity omitted:** no REST, GraphQL, MCP or page behavior changes.
