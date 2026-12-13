# w35 · m1080 — A rollback runs on the current native runtime, as Render's does

**Worker:** worker35 **Goal:** a rollback of a native-runtime service runs the target deploy's app on the native base bex ships today, so a rollback never brings back a runtime bex has since patched **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record each native build's base image and where its app layers start | 60m | — |
| [t002](t002.md) | Put a rollback's app layers on the current base for its runtime version | 90m | t001 |
| [t003](t003.md) | Fall back to today's rollback when the swap can't apply, and say which runtime the log ran | 30m | t002 |
| [t004](t004.md) | ADR rows, and a dev-environment check across a base update | 45m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- On a dev environment, a native web service built on one base, whose runtime base bex then replaces for the same version, rolls back to its first deploy and runs the new base's layers under that deploy's app layers, with its start command, environment and instance count.
- A Docker or image-backed service's rollback runs the target image unchanged.
- When the swap cannot apply, the rollback runs the target image as today and its deploy log says why.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of Render's docs pages (rollbacks, deploys, deploying-an-image), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)), and the platform's runtime patches reaching every running service.
- **Expected outcome:** rolling back fixes your code without re-shipping a runtime bex has since patched.
- **Why now:** a live exposure: bex already ships patched native bases (Node 24.21.0 rebuilt with Node's fix), and any rollback past one brings the old base back.
- **Related:** w1/m188 (blocked) maintains patches for old native runtimes and produces the bases this milestone moves rollbacks onto; w8-routine/m156 (blocked; which builds are kept) is unaffected; w32/127 (blocked) touches the same deploy-log line.
- **Render parity task:** included, because what a rollback runs and its deploy log are customer-visible; REST, GraphQL and MCP shapes are not meant to change.

## Evidence

- Render: render.com/docs/rollbacks § Platform-level config (read 2026-12-10): "Rolling back _does not_ revert any changes that Render has made to the underlying platform since the target deploy. For example, if Render has since updated the native runtime for your service's programming language, the rollback uses the updated runtime."
- bex: `lego/operator/internal/build/native.go:531` (`FROM` the toolchain base), `lego/operator/internal/build/nativebases.go:40-50` (rebuilt bases), `lego/backend/internal/deploys/service.go:1600-1621` (rollback restores the exact stored image); nothing in the operator rebases an image.
