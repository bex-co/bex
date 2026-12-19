# w2 · m1158 — Render CLI v2.44.0: adopt it, with bex's overlays on the root `blueprints` commands

**Worker:** worker2 **Goal:** `bex` runs Render CLI v2.44.0; `bex blueprints list|create|plan|approve|update`, which Render moved out of `ea` as a public alpha, print bex's next steps, docs links and help and take typed ids as `bex ea blueprints` did; the hidden `ea blueprints` still works; and the checklist grades every new command and flag. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Align the launcher pin to Render CLI v2.44.0](done/t001.md) — **DONE** | 30m | — |
| t002 | [bex's overlays follow `blueprints` out of `ea`](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Drive the new commands against dev-2](done/t003.md) — **DONE** | 1h15m | t002 |
| t004 | [Checklist verdicts and docs](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 40m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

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

## Result (2026-12-15)

- Pin: Render CLI v2.44.0 (`63b32e555741`); `go test ./...` in `lego/cli` and `bash scripts/ops/bex-cli-validate.sh` pass; `scripts/render-schema-drift.sh` says "Render CLI pin v2.44.0 is the latest upstream release" (its REST-operation, SDK and client-artifact findings belong to other items).
- Overlays: `blueprints create|plan|approve|update` join the typed-id list and `runtimeStdout`. Upstream's next steps now name `render blueprints …` with no `ea`, so the hidden `ea blueprints` prints the root path too. Tests drive both paths; reverting the map entries fails them.
- dev-2 walk, Render parity and verdicts: [docs/cli-compatibility-checklist.md](../../../docs/cli-compatibility-checklist.md) § Scoped v2.44.0. Render's own `blueprints` help is shown with bex's branding only; `sandboxes create` with two `--shared-filesystem` answers `400` (one mount: `503`, no store on dev-2), until w2/m1160.
- Not changed: the generated skills packs under `plugins/` still say `bex ea blueprints` (their text follows Render's skills repository, and the hidden path works).
