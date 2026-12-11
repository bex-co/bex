# 136 — MCP `get_deploy_hook` advertises `readOnlyHint: true` and `idempotentHint: true` despite being `OpClassMint` and lazily minting a durable bearer secret on the App CR

Why: `deploys.Service.RegisterMCP` (`lego/backend/internal/deploys/mcp.go:94-100`) registers `get_deploy_hook` without explicit `Annotations`, so `mcputil.DefaultAnnotations` (`lego/backend/internal/mcputil/mcputil.go:259-263`) classifies it from the `"get"` prefix as `ReadOnlyAnnotations()` (`readOnlyHint: true, idempotentHint: true, destructiveHint: false, openWorldHint: false`) — even though `deploys.Service.GetDeployHook` (`lego/backend/internal/deploys/deployhook.go:121-221`) is `core.OpClassMint` (`scope_matrix_ops.go:570`), lazily mints a 256-bit durable bearer secret (`dhk-…`) and patches the App CR on first call, and reveals an unauthenticated deploy-trigger credential.

### `get_deploy_hook` is the sole `OpClassMint` MCP tool advertising `readOnlyHint: true`, causing MCP hosts to auto-approve a state-mutating secret mint

- **Severity:** major
- **Versions:** deployed pin `918667a83f` (`410850e80281`, active during run; zero diff in `lego/backend/internal/deploys/mcp.go`, `lego/backend/internal/deploys/deployhook.go`, `lego/backend/internal/mcputil/mcputil.go`, and `lego/backend/internal/api/scope_matrix_ops.go` vs `origin/main` `e068a54afa85`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-26, endpoint `/mcp` (`https://api.bex.co/mcp`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), full 294-tool `tools/list` annotation audit cross-referenced against `lego/backend/internal/api/scope_matrix_ops.go` (plus 41-tool `/mcp/cloud-agents` check), run-minted API keys (revoked after run)
- **Repro:**

  ```bash
  # Inspect get_deploy_hook's advertised MCP tool annotations on live /mcp:
  python3 scripts/qa-mcp.py --key-file <key.json> tools-list | python3 -c '
  import json, sys
  raw = sys.stdin.read()
  data, _ = json.JSONDecoder().raw_decode(raw, raw.find("{"))
  for t in data["result"]["tools"]:
      if t["name"] in ("get_deploy_hook", "regenerate_deploy_hook"):
          print(t["name"], json.dumps(t.get("annotations")))
  '
  ```

- **Expected vs actual:**
  - **Expected:** Per `lego/backend/internal/mcputil/mcputil.go:211-243` (where `ReadOnlyAnnotations()` is explicitly reserved for `"a pure read tool: no state changes, idempotent, non-destructive, closed-world"` and `NonDestructiveAnnotations` explicitly documents `"credential/ticket mints"`), `get_deploy_hook` — which is classified `core.OpClassMint` (`scope_matrix_ops.go:570`), mutates Kubernetes state on first call (`s.Client.Patch` writing `bex.co/deploy-hook-token` and `bex.co/deploy-hook-token-digest` at `deployhook.go:184-221`), and returns a durable bearer credential — must NOT advertise `readOnlyHint: true`. Setting `Annotations: mcputil.NonDestructiveAnnotations(true, false)` (non-read-only, non-destructive, idempotent once minted, closed-world) ensures MCP clients that auto-approve `readOnlyHint: true` tools prompt the user before minting/revealing a deploy-hook secret.
  - **Actual:** Live `tools/list` on `/mcp` advertises `get_deploy_hook` with `{"destructiveHint": false, "idempotentHint": true, "openWorldHint": false, "readOnlyHint": true}` — making it the **only** `OpClassMint` or `OpClassWrite` tool out of all 294 `/mcp` tools (and 41 `/mcp/cloud-agents` tools) that advertises `readOnlyHint: true`.
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` `tools/list` (`rndr-id: 7850d6d7-5afb-f8e8`) → `200 OK` (294 tools):
    - `get_deploy_hook`: `annotations: {"destructiveHint": false, "idempotentHint": true, "openWorldHint": false, "readOnlyHint": true}`, description: `"Get (or lazily create) a service's secret deploy-hook URL. Anyone holding the URL can trigger a deploy without an API key; treat it as a credential and do not log it. bex extension: Render exposes this only in its dashboard."`
    - Cross-check across all 294 `/mcp` tools against `scope_matrix_ops.go`: every other `readOnlyHint: true` tool is `OpClassRead` or a pure-read `OpClassSensitive` tool; `get_deploy_hook` is the sole `OpClassMint` (or `OpClassWrite`) tool advertising `readOnlyHint: true`.
- **Attribution:** server (`lego/backend/internal/deploys`, `lego/backend/internal/api`)
- **Root cause:**
  - `deploys.Service.RegisterMCP` (`lego/backend/internal/deploys/mcp.go:94-100`) leaves `mcp.Tool.Annotations` nil on `get_deploy_hook`.
  - `mcputil.AddTool` → `annotate` → `DefaultAnnotations("get_deploy_hook")` (`lego/backend/internal/mcputil/mcputil.go:259-263`) inspects only the `"get"` prefix and assigns `ReadOnlyAnnotations()` (`readOnlyHint: true`).
  - `deploys.Service.GetDeployHook` (`lego/backend/internal/deploys/deployhook.go:121-146,184-221`) explicitly documents `"on a service that never had a hook this read is itself the mint"` and patches `DeployHookTokenAnnotation` + `DeployHookTokenDigestLabel` onto the App CR; `scope_matrix_ops.go:570` already classifies `"MCP get_deploy_hook"` as `core.OpClassMint`.
  - `TestMCPAnnotationsMatchUpstream` (`lego/backend/internal/api/mcp_parity_test.go:583-636`) only checks Render's 28 shared upstream tools and non-nil pointers; no guard test asserts that `OpClassWrite` / `OpClassMint` MCP tools never advertise `ReadOnlyHint: true`.
- **Fix:**
  - In `lego/backend/internal/deploys/mcp.go:94-97`, set explicit `Annotations: mcputil.NonDestructiveAnnotations(true, false)` on `get_deploy_hook` (`ReadOnlyHint: false`, `DestructiveHint: false`, `IdempotentHint: true`, `OpenWorldHint: false`).
  - Add a guard test in `lego/backend/internal/api/` (alongside `TestMCPAnnotationsMatchUpstream` / `scope_matrix_test.go`) asserting that no MCP tool classified `core.OpClassWrite` or `core.OpClassMint` in `classifiedOps` advertises `Annotations.ReadOnlyHint == true` (and that every `core.OpClassRead` tool advertises `ReadOnlyHint == true`), so prefix-inferred annotation drift cannot recur.
  - Surface impact: MCP-only (`tools/list` behavior hints); REST `GET /v1/services/{id}/deploy-hook` and GraphQL `Query.deployHook` are unaffected.
- **Blast radius:** `lego/backend/internal/deploys/mcp.go` and a new guard test in `lego/backend/internal/api/`.
- **Regression checks:**
  - Unit/guard test in `lego/backend/internal/api/` verifying `get_deploy_hook` advertises `readOnlyHint: false` and no `OpClassWrite`/`OpClassMint` MCP tool advertises `readOnlyHint: true`.
  - `cd lego/backend && go test ./internal/deploys/... ./internal/api/...`.
  - Post-deploy live check: query `tools/list` on `https://api.bex.co/mcp` and verify `get_deploy_hook.annotations.readOnlyHint` is `false`.
- **Unverified:** Did not invoke `get_deploy_hook` with a human session (API keys are refused by `AuthorizeMintClass`); lazy CR minting is proved directly from `deployhook.go:121-221` and live `tools/list` proved `readOnlyHint: true`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `get_deploy_hook`, `readOnlyHint`, and `ToolAnnotations` — `w34-routine/043` covers `keyPermissionOps` on `OpClassMint` tools (orthogonal) and `w34-routine/done/012` covered `validate_bex_yml`'s `OpClassWrite` classification; none covers `get_deploy_hook`'s `readOnlyHint: true` annotation. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `410850e80281` and `origin/main` `e068a54afa85`).
- **Estimate:** ~20m
