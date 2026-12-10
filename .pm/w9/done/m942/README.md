# w9 · m942 — Render CLI v2.43.0 and Render's SDKs drive sandbox ports on bex unmodified

**Worker:** worker9 **Goal:** the unmodified Render clients drive sandbox ports on bex, and the contract tests that assert the refusal today assert the served contract instead:

- the pinned Render CLI v2.43.0: `sandboxes create --expose-ports` and `sandboxes ports expose|hide|list`;
- Render's SDKs at TypeScript v1.15.0 and Python v1.14.0: `exposePorts`, `sandboxes.ports.*` and `SandboxPortLimitExceededError`.

**Status:** done (closed 2026-12-10 as a duplicate of [w22/m939](../../../w22/blocked/m939/README.md), with [w22/058](../../../w22/done/058.md) for the ledgers; nothing shipped here, and what w22 does not cover is [155](../../blocked/155.md) and [156](../../blocked/156.md))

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
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's own clients working unmodified is how bex has proved parity before: w22/m445 for the SDK, and [w3-routine/m747](../../../w3-routine/done/m747/README.md) for CLI v2.40.0.
- **Expected outcome:** a developer or agent who follows Render's docs with Render's CLI or SDK gets the same result on bex.
- **Why now:** once m941 serves ports, the current contract tests (`TestPinnedCLIPortsAndASharedFilesystemMountAreRefusedByName`, `TestSDKPortsAndASharedFilesystemMountAreRefusedByName`, `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals`) assert the wrong thing.
- **Render parity task omitted:** this milestone changes tests, fixtures and docs only. It is itself the client-side parity check of m941's surfaces.

## Closure (2026-12-10, `/loopx w9`): duplicate of w22/m939

- **Verdict: duplicate, closed without shipping.** The same `/pm-brainstorm` aspect, sandbox public ports, was filed into w22 (m937–m939, 058 and 059, committed `500b19b924`) and into w9 (m940–m942 and 150) on 2026-12-10. [m940](../m940/README.md) and [m941](../m941/README.md) already closed as duplicates of [w22/m937](../../../w22/blocked/m937/README.md) and [w22/m939](../../../w22/blocked/m939/README.md). w22/m939's own goal is that the unmodified Render CLI and SDKs drive these verbs, and it owns the SDK half of this milestone task for task. On `origin/main@c8024a6422` nothing has shipped for it yet: `lego/backend/internal/sandbox/notoffered.go:86-91` still mounts the four port routes as `SANDBOX_PORTS_UNSUPPORTED`, and neither `scripts/render-sdk-compat/scenario.mjs` nor `scenario.py` has a port step.

  | m942 part | w22 owner |
  | --- | --- |
  | t002 steps 1–2: the five port requests move from `notOffered` to served in `sdk-v1.15.0-contract.json`, with a served replay | w22/m939 t001 (the four routes, both schemas, the create field and every status in that fixture) and t003 (replays of it through the composed server, `SANDBOX_PORTS_UNSUPPORTED` retired, `port_limit_exceeded` through `renderErrorCodes`) |
  | t002 step 3: both scenarios walk a create with ports, `expose`, `get`, `list`, `hide`, the limit and not-exposed errors, and the URL over HTTP and WebSocket | w22/m939 t006 |
  | t001's backend half: the ports requests of `TestPinnedCLIPortsAndASharedFilesystemMountAreRefusedByName` | w22/m939 t003, whose `go test ./...` in `lego/backend` cannot pass until that test changes: it counts `sandbox.NotOfferedRoutes` and expects each ports refusal |
  | t003: the SDK walk on production and its counts in ADR104 | w22/m939 t006 (ADR104 D9 and the checklist's § Render SDK) |
  | t003: the checklist's ports rows | w22/m939 t005 (`[x]` from its CLI walk on dev-N) and [w22/058](../../../w22/done/058.md) (their reasons until then) |
  | t004–t006: simplify, coverage, closeout | w22/m939 t008–t010 |

- **What w22 does not cover, kept as w9 notes:**
  - **The CLI-side contract.** `lego/cli/testdata/sandbox-not-offered-contract.json` and `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals` (`lego/cli/sandbox_not_offered_contract_test.go`) replay canned refusals from a fake server, so they can stay green after w22/m939 serves ports and keep asserting `SANDBOX_PORTS_UNSUPPORTED`. No w22/m939 task touches `lego/cli`. The two rows of `lego/backend/internal/api/emptylist_test.go` that give the refusal as their reason can outlive it too, since no test fails on them. Filed as [155](../../blocked/155.md).
  - **The CLI on production, and the limit error's values.** w22/m939 walks the pinned CLI on dev-N only (t005), with no 11th `expose`, and its SDK steps (t006) check the limit error's class, not its `limit` and `usage`. Filed as [156](../../blocked/156.md).
- **Checked and left alone:** w22/058 is ledger-only (ADR018's row, ADR104 § Gaps, the docs-pages hashes and the checklist's `[-]` reasons), so it duplicates none of this milestone beyond the checklist rows above. A hidden port's `get` and a second Hide are covered by the not-exposed class in w22/m939 t006, the idempotency tests in its t002, and line 1 of [153](../../blocked/153.md) on production.
