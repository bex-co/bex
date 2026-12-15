# w2 · m1158 — Render CLI v2.44.0: adopt it, with bex's overlays on the root `blueprints` commands

**Worker:** worker2 **Goal:** `bex` runs Render CLI v2.44.0; `bex blueprints list|create|plan|approve|update`, which Render moved out of `ea` as a public alpha, print bex's next steps, docs links and help and take typed ids as `bex ea blueprints` did; the hidden `ea blueprints` still works; and the checklist grades every new command and flag. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Align the launcher pin to Render CLI v2.44.0](t001.md) | 30m | — |
| t002 | [bex's overlays follow `blueprints` out of `ea`](t002.md) | 1h | t001 |
| t003 | [Drive the new commands against dev-2](t003.md) | 1h15m | t002 |
| t004 | [Checklist verdicts and docs](t004.md) | 30m | t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 40m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

Total: **8 tasks, ~4h55m**.

## Definition of done

1. `lego/cli` imports Render CLI v2.44.0, `go test ./...` in `lego/cli` passes, and `bash scripts/render-schema-drift.sh` reports no CLI release drift.
2. `bex blueprints create|plan|approve|update` print bex's next steps and help with no Render URL or `render` command in them, and take typed ids as `bex ea blueprints` did (tests).
3. `bex ea blueprints …` still works.
4. `docs/cli-compatibility-checklist.md` grades every v2.44.0 command and flag with the dev-2 results.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-14), item 3, filed by `/pm them for w2`. render-oss/cli v2.44.0 release notes and `v2.43.0...v2.44.0` compare (2026-12-14). The previous adoption is [w33/m894](../../w33/done/m894/README.md).
- **Goal linkage:** the fifth surface: Render's own CLI driven against bex ([ADR018 index](../../../docs/ADR018-render-parity.md), "A fifth surface"; [docs/cli-compatibility-checklist.md](../../../docs/cli-compatibility-checklist.md)). bex imports Render's CLI rather than writing its own (`.pm/DO_NOT_DO.md`).
- **Expected outcome:** Render's docs now say `render blueprints create`; the same command on `bex` behaves and reads as bex's.
- **Why now:** the drift script fails on a CLI release past the pin; and bex's overlays key on `ea blueprints` paths, so `bex blueprints create` would print upstream's next steps and links.
- **Render parity task included** (t005): the CLI surface changes.
- **Not here:** several shared filesystems per sandbox (w2/m1160).
