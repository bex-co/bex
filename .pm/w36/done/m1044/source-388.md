# 388 — `core.KeyPermissionCatalog` advertises `sandbox_credentials: write` (`sandboxes.credentials`) with `requiredRole: "developer"` (`RelCanCreate`) despite Admin-only (`RelCanManage`) enforcement on `Create`, `Delete`, `Restore`, and `domain`/`value` updates

Why: `core.KeyPermissionCatalog` ([lego/backend/internal/core/keygrant.go:276-281,302-304](../../../../lego/backend/internal/core/keygrant.go#L276-L304)) specifies that each permission level's `Relations` must be *"the relation bex's own verbs decide its actions with, the strongest where a level bundles several"*, yet declares `sandbox_credentials` level `write` (`sandboxes.credentials`, `"Create, update, and delete credentials"`) with `rels(RelCanCreate)` (`requiredRole: "developer"`). In reality, [lego/backend/internal/sandbox/credentials.go:289,361-365,503,544](../../../../lego/backend/internal/sandbox/credentials.go#L289-L544) enforces Admin-only `core.RelCanManage` on `CreateGroupCredential`, `DeleteGroupCredential`, `RestoreGroupCredential`, and `domain`/`value` edits in `UpdateGroupCredential` (allowing `RelCanCreate` only for routing-only updates). Consequently, MCP `list_api_key_permissions`, REST `GET /v1/api-keys/permissions`, and GraphQL `apiKeyPermissionCatalog` all advertise `sandbox_credentials: write` as Developer-grantable (`requiredRole: "developer"`, `grantable: true`), misleading Developers into minting keys whose advertised create/delete/restore verbs unconditionally fail `403 FORBIDDEN` and misleading Admins into granting full secret-custody power under a `"developer"` label.

### `list_api_key_permissions` / `GET /v1/api-keys/permissions` / `apiKeyPermissionCatalog` advertise `sandbox_credentials: write` as `requiredRole: "developer"` while 3 of its 4 verbs require Admin

- **Severity:** major
- **Versions:** deployed pin `40c90a6318` (`0b7a51ed161d`, active on production during run; zero diff in `core/keygrant.go` or `sandbox/credentials.go` vs `origin/main` `7d5c1f03e5`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-02, endpoints `POST /mcp` (`list_api_key_permissions`), REST `GET /v1/api-keys/permissions`, and GraphQL `Query.apiKeyPermissionCatalog` in workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run). 100% read-only reproduction.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 1. MCP:
  python3 scripts/qa-mcp.py --key-file <key.json> call list_api_key_permissions "{\"workspaceId\":\"${WS}\"}"

  # 2. REST control:
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET "/v1/api-keys/permissions?ownerId=${WS}"

  # 3. GraphQL control:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($o: String) { apiKeyPermissionCatalog(ownerId: $o) { id permissions { id levels { level requiredRole grantable actions { id } } } } }' \
    "{\"o\":\"${WS}\"}"
  ```
- **Expected / actual:**
  - **Expected:** Matching `core/keygrant.go:276-281` (*"the strongest where a level bundles several"*) and sibling Admin-only secret-custody grants (such as `agent_secrets: write` tracked in `w34-routine/109`), either:
    1. `sandbox_credentials` level `write` requires `rels(RelCanManage)` (`requiredRole: "admin"`), OR
    2. Developer-allowed routing updates (`injection`/`methods`/`paths`/`enabled`) and Admin-only secret custody (`create`/`delete`/`restore`/`domain`/`value`) are separated into distinct actions/levels with accurate `requiredRole`s (`developer` vs `admin`).
  - **Actual:** All three surfaces (`MCP list_api_key_permissions`, `REST GET /v1/api-keys/permissions`, and `GraphQL apiKeyPermissionCatalog`) return:
    ```json
    {
      "id": "sandbox_credentials",
      "name": "Manage sandbox credentials",
      "levels": [
        {
          "level": "write",
          "name": "Write",
          "actions": [{ "id": "sandboxes.credentials", "name": "Create, update, and delete credentials", "bex": false }],
          "grantable": true,
          "requiredRole": "developer"
        }
      ]
    }
    ```
- **Wire evidence:**
  - `POST /mcp` `list_api_key_permissions` (`rndr-id: f937bea5-c87f-2a6e`) → `200`, `areas[id="sandboxes"].permissions[id="sandbox_credentials"].levels[0]`: `level: "write"`, `requiredRole: "developer"`, `grantable: true`, `actions: [{"id":"sandboxes.credentials","name":"Create, update, and delete credentials"}]`.
  - `GET /v1/api-keys/permissions?ownerId=tea-daif693dqjvc73e7as3g` (`rndr-id: f2a3e311-84cd-c02c`) → `200`, identical `requiredRole: "developer"`.
  - `POST /graphql` `apiKeyPermissionCatalog` (`rndr-id: 777c695e-471b-a7f9`) → `200`, identical `requiredRole: "developer"`.
- **Attribution:** server (`lego/backend/internal/core`, `lego/backend/internal/sandbox`)
- **Root cause:**
  - [lego/backend/internal/core/keygrant.go:302-304](../../../../lego/backend/internal/core/keygrant.go#L302-L304) registers `sandbox_credentials` `write` (`KeySandboxesCredentials`) with `rels(RelCanCreate)` (mapping to `requiredRole: "developer"`).
  - [lego/backend/internal/sandbox/credentials.go:289](../../../../lego/backend/internal/sandbox/credentials.go#L289) (`CreateGroupCredential`), [:503](../../../../lego/backend/internal/sandbox/credentials.go#L503) (`DeleteGroupCredential`), [:544](../../../../lego/backend/internal/sandbox/credentials.go#L544) (`RestoreGroupCredential`), and [:361-365](../../../../lego/backend/internal/sandbox/credentials.go#L361-L365) (`UpdateGroupCredential` when `Domain != nil || Value != nil`) all require `core.RelCanManage` (Admin).
- **Fix:**
  - Update `sandbox_credentials` level `write` in [lego/backend/internal/core/keygrant.go:302-304](../../../../lego/backend/internal/core/keygrant.go#L302-L304) to `rels(RelCanManage)` (`requiredRole: "admin"`) — or, if Developers must still be able to mint scoped keys for routing-only credential edits per ADR122 D4, split routing updates into a separate `developer` level/action and keep `Create`/`Delete`/`Restore`/`domain`/`value` behind `RelCanManage` (`admin`).
  - Surface impact: fixes MCP `list_api_key_permissions`, REST `GET /v1/api-keys/permissions`, GraphQL `apiKeyPermissionCatalog`, dashboard API-key permission picker, and `RequireGrantableKeyGrant` enforcement on `create_api_key` / `update_api_key_permissions`.
- **Blast radius:** `lego/backend/internal/core/keygrant.go`, `lego/backend/internal/apikeys/` tests, `lego/backend/internal/sandbox/credentials_test.go`, and `lego/backend/internal/api/` permission-catalog / grantability tests. Coordinate with sibling `w34-routine/109` (`agent_secrets: write`) and `w34-routine/228` (`agents: read`, `git: read`).
- **Regression checks:**
  - Unit test: `PermissionCatalog` reports `requiredRole: "admin"` for `sandbox_credentials: write` (or distinct `developer` routing vs `admin` custody levels), and a Developer attempting to mint a key with Admin-only `sandbox_credentials: write` is refused by `RequireGrantableKeyGrant`.
  - Cross-check test asserting every catalog level's `Relations` is at least as strong as the OpenFGA relation enforced by the verbs wired to its actions (except explicitly documented carveouts like `projects: read_write`).
- **Unverified:** Live Developer-role mint rejection (QA account is Admin in `bex-canary`; verified from `core/keygrant.go:302-304` and `sandbox/credentials.go:289-544`).
- **Dedupe / non-goals / deploy lag:** Distinct from `w34-routine/109` (`agent_secrets: write`) and `w34-routine/228` (`agents: read`, `git: read`). Zero `.pm/` hits for `sandbox_credentials` `requiredRole`. Not deploy lag.
- **Estimate:** 20m
