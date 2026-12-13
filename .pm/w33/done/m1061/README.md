# w33 · m1061 — Align sandbox execution, file-transfer, snapshot, stop, and cost authorization with Render's sensitive-access and billing gates

**Worker:** worker33 **Goal:** classify sandbox command execution, file transfer, execution stop, and snapshot capture as `OpClassSensitive` in the OAuth scope matrix (matching shell tickets while preserving Render's `sandboxes: read_write` API-key permission), harden `StopExecution` and `CreateSnapshot` authz/audit/existence ordering, and make `Sandbox.cost` enforce uncached billing verification. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add all 10 sandbox exec, file-transfer, stop-execution, and snapshot-capture ops to `OpClassSensitive` and align `RelCanViewSensitive` without breaking `sandboxes: read_write` keys — **DONE** | 35m | — |
| [t002](done/t002.md) | Harden `StopExecution` (OpenFGA session-object `RelCanViewSensitive`, `!idleTracked` before record mutation on live and ended sandboxes, no-op audit suppression) and check sandbox existence before `snapshotTTL` in `CreateSnapshot` — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Replace cached `CanDecisionOn` in `sandbox.Service.costFor` with uncached `RelCanViewBilling` verification — **DONE** | 25m | — |
| [t004](done/t004.md) | Render parity — verify OAuth scopes, Render scoped API keys (`sandboxes: read_write` / `sandbox_execution: execute`), audit rows, and `404`-before-`400` across REST, GraphQL, and MCP — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — scope-matrix enforcement, `StopExecution` audit/session/ordering, `CreateSnapshot` 404-first, and uncached `costFor` revocation — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- A delegated OAuth token holding `bex.write` (without `bex.sensitive`) is refused with `403 insufficient_scope` on all 10 sandbox exec, file-transfer, stop-execution, and snapshot-capture operations across REST, GraphQL, and MCP; `scope_matrix_guard_test.go` fails if any regresses to `OpClassWrite`.
- A Render-scoped API key holding `sandboxes: read_write` still creates snapshots (matching [render.com/docs/api-keys](https://render.com/docs/api-keys) and `w36/m1044`), and a key holding `sandbox_execution: execute` still passes exec, file-transfer, and stop-execution on non-agent sandboxes.
- `StopExecution` on an agent-session sandbox (live or ended) enforces fresh OpenFGA `RelCanViewSensitive` on the session object, rejects non-`idleTracked` sandboxes with `CodeSandboxExecutionNotStoppable` before reading or mutating execution records, and suppresses allowed-write audit rows on idempotent already-stopped (`StoppedAt != nil`) no-ops (refused calls already drop held writes via `w37/m947` `core.HeldWrites`).
- `CreateSnapshot` on a nonexistent sandbox ID with an invalid TTL answers `404` (not `400`).
- Demoting or removing a workspace member immediately causes GraphQL `Query.sandbox { cost { amountUsd } }` to return `cost: null` without waiting for OpenFGA cache expiry.
- `cd lego/backend && go test ./internal/sandbox/... ./internal/api/... ./internal/core/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, Render Sandboxes, item 3), double-checked against `origin/main` `4e80ab24e5`, `deploy/gitops/authz/model.fga`, and [render.com/docs/api-keys](https://render.com/docs/api-keys); absorbs [`w34-routine/222`](../../../w34-routine/done/222.md), [`w34-routine/341`](../../../w34-routine/done/341.md), [`w34-routine/455`](../../../w34-routine/done/455.md) (refined: `w37/m947` `core.HeldWrites` already drops audit rows on refused calls and `executionsTarget` already passes `KeyAgentsManage` via `agentSessionGate`, while `OpClassSensitive`, OpenFGA session-object `RelCanViewSensitive`, `!idleTracked` ordering on live and ended sandboxes, and already-stopped no-op audit suppression remain open), [`w34-routine/461`](../../../w34-routine/done/461.md), and the `CreateSnapshot` slice of [`w34-routine/238`](../../../w34-routine/done/238.md). Note: `w34-routine/178`'s `RelCanCreate` fresh-authz premise is already satisfied by `core/base.go:1088` (`writeRelations`), and `w34-routine/265` & `431` are already fixed on `main`.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR024](../../../../docs/ADR024-members.md), [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) (*How `exec` runs a command*, *Render sandbox execution stop*, *Snapshot captures*), and [ADR018 § Identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md) (*OAuth / API-key management*).
- **Expected outcome:** Sandbox command/file/snapshot access obeys the same `bex.sensitive` OAuth boundary as service shells while preserving Render's exact API-key permission mapping, `StopExecution` stops writing false-success audit rows, and billed sandbox cost revokes immediately on role change.
- **Why now:** Scoped API keys (`w33/m974`, `w36/m1044`), `StopExecution` (`w3-routine/m749`), and `Sandbox.cost` (`w1/m759`) are live; closing these gaps completes the sandbox permission boundary cleanly beside `w36/m1044`.
- **Render parity task:** included (`t004`) because REST, GraphQL, and MCP authz/scope behavior and error ordering change.
