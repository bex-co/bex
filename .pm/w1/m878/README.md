# w1 · m878 — Use tooltip feedback for Render-equivalent copy controls

**Worker:** worker1 **Goal:** Give members consistent clipboard feedback on hosting dashboard surfaces with a verified Render counterpart. **Status:** todo (t001 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [`t001`](done/t001.md) | Map every copy control to its reference — **DONE** | 1h | — |
| [`t002`](t002.md) | Prepare the shared copy tooltip for multiple surfaces | 45m | `t001` |
| [`t003`](t003.md) | Migrate verified service, deploy, and log controls | 1h | `t002` |
| [`t004`](t004.md) | Migrate verified connection, webhook, and workspace controls | 1h | `t002` |
| [`t005`](t005.md) | Migrate verified artifact, build, and sandbox controls | 1h | `t002` |
| [`t006`](t006.md) | Verify Render parity across the copy controls | 45m | `t003`, `t004`, `t005` |
| [`t007`](t007.md) | Simplify | 20m | `t006` |
| [`t008`](t008.md) | Test coverage | 35m | `t006` |
| [`t009`](t009.md) | Closeout | 15m | `t007`, `t008` |

## Definition of done

Every current bex copy control has a documented counterpart or a reason why there is no equivalent. Each verified counterpart copies the expected value and shows confirmation in the tooltip with the reference timing. The tests cover interaction, clipboard failure, permissions where applicable, and compact layouts.

The [copy inventory](copy-inventory.md) records the reference and implementation scope for each surface.

## Source + Goal linkage

- **Source.** [w1/270](../done/270.md), found by [w1/250](../done/250.md) and promoted by `/loopx w1` on 2026-12-09. The Shell evidence is in [the Shell reference](../../../docs/render-artifacts/shell-page.md).
- **Goal linkage.** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) for dashboard feedback. The closing check covers the UI and asks whether the changes reach any public API surface.
- **Expected outcome.** A member who copies a value sees the result beside its control, with the same value selection and permission checks.
- **Why now.** The Shell already uses the shared tooltip. The remaining 38 controls span 27 files and several separate Render surfaces, so each needs reference evidence and verification before migration.
