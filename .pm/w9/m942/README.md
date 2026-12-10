# w9 · m942 — Render CLI v2.43.0 and Render's SDKs drive sandbox ports on bex unmodified

**Worker:** worker9 **Goal:** the unmodified Render clients drive sandbox ports on bex, and the contract tests that assert the refusal today assert the served contract instead:

- the pinned Render CLI v2.43.0: `sandboxes create --expose-ports` and `sandboxes ports expose|hide|list`;
- Render's SDKs at TypeScript v1.15.0 and Python v1.14.0: `exposePorts`, `sandboxes.ports.*` and `SandboxPortLimitExceededError`.

**Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [CLI contract: the pinned v2.43.0 ports commands are served; the refusal tests keep only the shared-filesystem mount](t001.md) | 50m | w9/m941/t001 |
| t002 | [SDK contract: `sdk-v1.15.0-contract.json` serves the port requests, and `scripts/render-sdk-compat/scenario.{mjs,py}` walks them](t002.md) | 1h | w9/m941/t001 |
| t003 | [Production walk with the unmodified CLI and SDKs, recorded in the CLI checklist and ADR104](t003.md) | 1h | t001, t002, w9/m941/t005 |
| t004 | [Simplify](t004.md) | 20m | t003 |
| t005 | [Test coverage](t005.md) | 30m | t003 |
| t006 | [Closeout](t006.md) | 10m | t004, t005 |

## Definition of done

- Against production, with the unmodified Render CLI v2.43.0:
  - `sandboxes create --expose-ports 8080 --wait` prints the sandbox with its port URL;
  - `sandboxes ports list`, `expose` and `hide` succeed;
  - the 11th `expose` prints Render's limit error.
- `bash scripts/render-sdk-compat.sh` passes every port step on TypeScript v1.15.0 and Python v1.14.0, `SandboxPortLimitExceededError` with `limit` and `usage` included.
- No test or fixture still expects `SANDBOX_PORTS_UNSUPPORTED`.
- `docs/cli-compatibility-checklist.md` and ADR104's SDK section record the walk.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-10; aspect: sandbox public ports), item 3, verified against `origin/main@ab40f51738` before filing.
  - The pinned CLI module `github.com/render-oss/cli v1.1.3-0.20261209200100-87602d9d18fc` (v2.43.0) carries `cmd/sandboxports.go`, `sandboxportsexpose.go`, `sandboxportshide.go` and `sandboxportslist.go`.
  - `lego/backend/internal/sandbox/testdata/sdk-v1.15.0-contract.json` lists `ports.expose`, `ports.hide`, `ports.get`, `ports.list` and `create(exposePorts)` under `notOffered`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). Render's own clients working unmodified is how bex has proved parity before: w22/m445 for the SDK, and [w3-routine/m747](../../w3-routine/done/m747/README.md) for CLI v2.40.0.
- **Expected outcome:** a developer or agent who follows Render's docs with Render's CLI or SDK gets the same result on bex.
- **Why now:** once m941 serves ports, the current contract tests (`TestPinnedCLIPortsAndASharedFilesystemMountAreRefusedByName`, `TestSDKPortsAndASharedFilesystemMountAreRefusedByName`, `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals`) assert the wrong thing.
- **Render parity task omitted:** this milestone changes tests, fixtures and docs only. It is itself the client-side parity check of m941's surfaces.
