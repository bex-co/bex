# Credential brokering (safe credential injection)

Baseline: Python SDK `1.13.0` (`>=1.9.0`), TypeScript SDK `1.14.0` (`>=1.9.0`), and the bex CLI, SDKs checked 2026-12-08, CLI checked 2026-12-09.

Native credential brokering is **generally available** across all workspaces via `sandboxes.credentials` (SDK `1.9.0+`) and `bex sandbox-groups credentials`. Use it whenever guest code needs to call an outbound HTTPS API without being able to read or exfiltrate the secret.

## Why brokered credentials instead of `env`

- **Guest code can read every `env` variable** (and `env` secrets can also leak into files or snapshots). Passing an API token in `env` is **not** credential brokering.
- With a brokered credential, bex's outbound gateway injects the secret into matching outbound HTTPS requests from sandboxes in that sandbox group. Guest code never sees the secret, and the bex API never returns stored secret values. bex's broker reaches clients that honor the sandbox's `HTTPS_PROXY` (`curl`, `wget`, Python, Node and Go do); a client that ignores it or pins certificates gets no credential.
- Never pass `BEX_API_KEY` into a sandbox; keep it in the caller.
- **Protocol scope:** Brokered credentials apply only to **outbound HTTP/HTTPS requests**, not arbitrary TCP wire protocols such as direct Postgres connections.
- **Egress interaction:** If a sandbox uses an `allow-list` egress policy, the credential's `domain` must also be permitted by the sandbox's [egress policy](networking-and-security.md#egress-policies).

## Scope, matching, injection, and permissions

- **Group scope & limits:** Credentials belong to a sandbox group (up to **25 per group**). `credential_id` / `credentialId` is a case-sensitive, URL-safe name unique within the group (duplicate creation raises/throws `ClientError` HTTP 409). Deleting a sandbox group deletes its credentials shortly after.
- **Matching rules:**
  - Exact public `domain` hostname (for example, `api.openai.com`), plus optional `methods` and `paths`.
  - In `paths`, `*` matches one path segment and `**` matches one or more; omitting `methods` or `paths` matches all.
  - On `update`, omitted fields keep their current values, while passing an empty `methods` or `paths` list clears that filter.
- **Injection (`CredentialInjection` / `SandboxCredentialInjection`):**
  - `type`: `"header"`, `"cookie"`, `"query"`, or `"basic"`.
  - `name`: required for `"header"`, `"cookie"`, and `"query"`; rejected for `"basic"` (which expects `username:password` after template expansion).
  - `template` (optional): wraps the secret using 1–5 `${SECRET}` placeholders (for example, `"Bearer ${SECRET}"`).
- **Workspace roles:** Creating, deleting, restoring, or changing a credential's secret `value` or `domain` requires the workspace **Admin** role. Developers can update injection settings, method/path filters, and `enabled`.

## SDK and CLI usage

### Python (`render>=1.10.0`)

On `render==1.9.0`, use `from render.experimental.sandbox import CredentialInjection`.

```python
from render.sandbox import CredentialInjection

await sandboxes.credentials.create(
    sandbox_group_id=group_id,
    credential_id="inference-key",
    domain="api.example.com",
    value=api_token,
    injection=CredentialInjection(
        type="header", name="Authorization", template="Bearer ${SECRET}",
    ),
    methods=["POST"],
    paths=["/v1/**"],
)
```

### TypeScript (`@renderinc/sdk>=1.9.0`)

```typescript
await sandboxes.credentials.create({
  sandboxGroupId,
  credentialId: "inference-key",
  domain: "api.example.com",
  value: apiToken,
  injection: { type: "header", name: "Authorization", template: "Bearer ${SECRET}" },
  methods: ["POST"],
  paths: ["/v1/**"],
});
```

### bex CLI

Always pass secret values over stdin via `--value-file -` rather than argv so secrets do not appear in shell history or process listings:

```bash
printf '%s' "$API_TOKEN" | bex sandbox-groups credentials create inference-key \
  --group "$GROUP_ID" --domain api.example.com --value-file - \
  --injection-type header --injection-name Authorization \
  --injection-template 'Bearer ${SECRET}'
```

## Lifecycle, versioning, and errors

| Operation | Python | TypeScript | CLI |
| --- | --- | --- | --- |
| Create a new credential | `credentials.create(...)` | `credentials.create(...)` | `credentials create` |
| Read / list | `credentials.from_id(...)`, `credentials.list(...)` | `credentials.get(...)`, `credentials.list(...)` | `credentials get`, `credentials list --output json` |
| Update settings or rotate the secret | `credentials.update(...)` | `credentials.update(...)` | `credentials update` |
| Versions & rollback | `credentials.list_versions(...)`, `credentials.restore(...)` | `credentials.listVersions(...)`, `credentials.restore(...)` | `credentials versions`, `credentials restore` |
| Delete (idempotent) | `credentials.delete(...)` | `credentials.delete(...)` | `credentials delete` |

- `delete` succeeds even if the credential does not exist.
- `from_id` / `get`, `update`, `list_versions` / `listVersions`, and `restore` raise `CredentialNotFoundError` (Python) / `SandboxCredentialNotFoundError` (TypeScript) if the credential, group, or `version_id` / `versionId` does not exist.

## Scoped bex API keys (caller credentials)

Separate from outbound brokered credentials, bex supports **fine-grained scoped API keys** to limit what a caller's `BEX_API_KEY` can access within a single workspace. Users must create and configure scoped API keys **manually in the bex dashboard** (there is no CLI or SDK command to mint API keys); follow the root documentation-retrieval workflow for [bex API Keys](https://render.com/docs/api-keys.md) ([HTML](https://render.com/docs/api-keys)).

Grant only the scopes the caller or agent needs:
- **Sandbox lifecycle and snapshots** (`Read` or `Read & write`) — view/create/terminate sandboxes, groups, and snapshots, and view credential settings.
- **Sandbox execution and file transfer** (`Execute`) — run commands and upload/download files.
- **Manage sandbox credentials** (`Write`) — create, update, and delete brokered credentials.
- **Shared filesystems** (`Read` or `Read & write`) — list, create, and mount shared filesystems.

Sources: [Python credential client](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/client.py), [Python sandbox types](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/types.py), [TypeScript credential client](https://github.com/render-oss/sdk/blob/typescript/v1.14.0/typescript/src/sandboxes/index.ts).
