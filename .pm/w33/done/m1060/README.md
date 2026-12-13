# w33 · m1060 — Enforce Render's brokered-credential template/domain validation, existence-before-validation, and atomic no-op-safe sandbox-group updates

**Worker:** worker33 **Goal:** make config-only brokered-credential updates treat omitted `injection.template` as `"${SECRET}"` (matching Render's OpenAPI and fingerprint rules), reject non-canonical IPv4 literals in credential and sandbox-egress host validators, return `404` before `400` on missing sandbox groups/credentials, and make sandbox-group updates atomic and no-op safe across REST, GraphQL, and MCP. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Canonicalize empty `Injection.Template` to `"${SECRET}"` in `credentialConfigsEqual` and check target existence before payload validation on group/credential mutations — **DONE** | 40m | — |
| [t002](done/t002.md) | Reject non-canonical hex/octal/shorthand IPv4 literals in `NormalizeCredentialDomain` and `sessionegress` host validators — **DONE** | 45m | — |
| [t003](done/t003.md) | Replace two-step `UpdateGroup` with one transactional `FOR UPDATE` no-op-guarded `UpdateSandboxGroup` and suppress no-op group audit rows — **DONE** | 40m | t001 |
| [t004](done/t004.md) | Render parity — verify credential PATCH/restore semantics, domain rejection, `404`-before-`400`, and group updates across REST, GraphQL, and MCP — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — template normalization, IPv4 literal rejection, existence-first ordering, and PG atomic/no-op group updates — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- Config-only `UpdateGroupCredential` (`req.Value == nil`) toggling omitted `injection.template` (`""`) ↔ `"${SECRET}"` with no other change returns `errCredentialNoOp` (no new version minted), while explicit `req.Value != nil` and `RestoreGroupCredential` preserve Render's OpenAPI behavior (*"Providing `value` creates a new version"*, *"Restore a retained credential version ... as a new current version"*).
- `NormalizeCredentialDomain` and `sessionegress` host validators reject non-canonical hex, octal, and shorthand IPv4 literals (`127.0.0.0x1`, `169.254.169.0xfe`, `0177.0.0.0x1`, `127.1`) with `400` across REST, GraphQL, and MCP while keeping valid public DNS hostnames (including `xn--` IDN TLDs).
- `UpdateGroup`, `UpdateGroupCredential`, and `RestoreGroupCredential` on a nonexistent group or credential ID return `404` even when body fields are invalid (`concurrencyLimit: 0`, `versionId: 0`, invalid domain/paths).
- No-op or ceiling-clamped no-op `UpdateGroup` calls leave `updatedAt` unchanged and emit zero `sandbox.UpdateGroup` audit rows (same for no-op `SetDefaultGroup` and `SetGroupEnvironment`); a combined GraphQL rename + limit change fails atomically on `SANDBOX_GROUP_NAME_TAKEN` without mutating `concurrencyLimit`.
- `cd lego/backend && go test ./internal/sandbox/... ./internal/store/... ./internal/sessionegress/... ./internal/api/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, Render Sandboxes, item 2), double-checked against `origin/main` `4e80ab24e5`, `lego/backend/internal/api/openapi/render-public-api-1.json`, and [ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md); absorbs [`w34-routine/387`](../../../w34-routine/done/387.md), [`w34-routine/112`](../../../w34-routine/done/112.md), [`w34-routine/475`](../../../w34-routine/done/475.md), and the group/credential slices of [`w34-routine/238`](../../../w34-routine/done/238.md). Note: `w34-routine/111` was deliberately excluded after double-check confirmed Render's pinned OpenAPI explicitly specifies *"Providing `value` creates a new version"* and *"Restore a retained credential version ... as a new current version"*, and `SandboxCredentialMaxTotalBytes` (1 MiB) already bounds retained version rows.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md) D1/D2, and [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) (*Render sandbox groups and snapshots*).
- **Expected outcome:** Config-only template round-trips no longer mint duplicate credential versions, private/metadata IPv4 bypasses in credential and sandbox-egress validators are closed, missing targets answer `404` before payload validation, and sandbox-group updates are atomic and idempotent across REST, GraphQL, and MCP.
- **Why now:** Brokered credentials (`w6/m865`) and group rename (`w1/m760`) are live on production, so these validation, audit, and atomicity defects affect every workspace today.
- **Render parity task:** included (`t004`) because REST, GraphQL, and MCP credential and sandbox-group endpoints change.
