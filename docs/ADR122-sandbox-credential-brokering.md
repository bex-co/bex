# ADR122 — Sandbox Group Credential Brokering

**Status:** accepted (2026-11-22, production-verified on pin `de0ed1cbfe7f`; open divergences awaiting user sign-off recorded below) · **Extends:** [ADR008 § Render parity first](ADR008-vision.md#render-parity-first), [ADR013](ADR013-secrets.md), [ADR018](ADR018-render-parity.md), [ADR042](ADR042-sandbox-cluster-substrate.md), [ADR062](ADR062-sandbox-credential-vault.md), [ADR104](ADR104-sandbox-render-parity.md) · **Amends:** [ADR104 § Out of scope](ADR104-sandbox-render-parity.md#out-of-scope), [ADR018 § Render operation omissions](ADR018-render-parity.md#render-operation-omissions) · **Board:** `w2/m532` (control plane, store, OpenBao custody, 7 REST routes), `w2/m533` (GraphQL, MCP, Dashboard), `w2/m534` (Pod-bound HTTPS broker on `ssh-gateway`), `w2/m535` (Pod wiring, Cilium policy, broker CA trust), `w2/m536` (security review [ADR123](ADR123-security-review-sandbox-credentials.md), CLI/SDK compat, production check — done 2026-11-22)

## Context

Render added seven sandbox-group credential operations to its Public OpenAPI specification in round-7 drift (2026-11-13, `w3-routine/m367`) and exposed `render sandbox-groups credentials {list,create,get,update,delete,versions,restore}` in `render-oss/cli` v2.36:

- `GET /v1/sandbox-groups/{sandboxGroupId}/credentials` (`list-sandbox-group-credentials`)
- `POST /v1/sandbox-groups/{sandboxGroupId}/credentials` (`create-sandbox-group-credential`)
- `GET /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}` (`retrieve-sandbox-group-credential`)
- `PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}` (`update-sandbox-group-credential`)
- `DELETE /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}` (`delete-sandbox-group-credential`)
- `GET /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/versions` (`list-sandbox-group-credential-versions`)
- `POST /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/restore` (`restore-sandbox-group-credential`)

Previously, [ADR104 § Out of scope](ADR104-sandbox-render-parity.md#out-of-scope) deferred credential brokering because `render.com/sandboxes` marked it early access, and `lego/backend/internal/sandbox/notoffered.go` answered all seven routes with `404 SANDBOX_CREDENTIALS_UNSUPPORTED`. Under [ADR008 § Render parity first](ADR008-vision.md#render-parity-first), closing these seven operations closes the last non-excluded omitted operation family in Render's 264-operation Public API.

Sandboxes already ship groups (`w22/m311`, `w2/m359`), images (`w2/m358`), snapshots (`w32/m285`), network policies (`w32/m283`), and scoped API key permission mappings (`w9/m496`: `KeySandboxesHistory` and `KeySandboxesCredentials` already map all seven REST routes in `lego/backend/internal/api/key_permission_ops.go`).

## Decision

> **Note on attribution:** Decisions D2 and D6 below carry architectural recommendations from the 2026-11-18 `/pm-brainstorm` resting on [ADR008 § Render parity first](ADR008-vision.md#render-parity-first) and existing bex platform architecture (ADR013, ADR062, ADR098, ADR112). They are **not** explicit user sign-offs; open divergences awaiting user sign-off are explicitly flagged in [§ Open divergences awaiting user sign-off](#open-divergences-awaiting-user-sign-off).

### D1 — Control-plane data model and pinned Render limits

All seven operations match the pinned Render OpenAPI contract (`lego/backend/internal/api/openapi/render-public-api-1.json`) field for field and status code for status code:

| Rule | Contract |
| --- | --- |
| Credential ID (`id`) | Case-sensitive caller-assigned string matching `^[A-Za-z0-9._~-]+$`, minLength 1, unique within `sandbox_group_id`. `.`, `..`, and any ID starting with `rnd-` are reserved and refused (`400`). Immutable after creation. |
| Destination hostname (`domain`) | Public DNS hostname, normalized to lowercase and matched exactly (no wildcard matching). Rejects IP literals (IPv4/IPv6, including legacy non-canonical hex/octal/shorthand IPv4 forms via `sessionegress.IsIPLiteral`), non-public TLDs (`sessionegress.HasPublicDNSTLD`), ports, schemes, paths, wildcards (`*`), single-label hostnames, and local/private/cluster hostnames (reusing `sessionegress.PrivateOrClusterHost`; `w33/m1060`). |
| Secret value (`value`) | Valid UTF-8 string up to **5 KiB (5,120 bytes)**, empty included: Render's `value` sets no `minLength` and its dashboard says "An empty value is allowed.", and a matching request gets the template with `${SECRET}` replaced by nothing (`w6/253`). Write-only: never returned by any endpoint (including to Admins), never stored in Postgres, never written to audit events or logs. |
| Enabled (`enabled`) | Boolean, defaults to `true` on create. |
| HTTP methods (`methods`) | Subset of `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS`, normalized uppercase and deduplicated. Omitted or `[]` matches any method. Always serialized as `[]` (never `null`). |
| Path patterns (`paths`) | Absolute path patterns starting with `/`. `*` matches one nonempty path segment; `**` matches one or more segments. Wildcards must occupy whole segments (e.g., `/a/*` matches `/a/b`, `/a/**` matches `/a/b/c`; neither matches `/a`). Patterns forbid query strings (`?`), fragments (`#`), and escaping (`\`). Omitted or `[]` matches any path. Always serialized as `[]` (never `null`). |
| Injection (`injection`) | Object with required `type` in `header \| basic \| cookie \| query`. `name` is required for `header`, `cookie`, and `query` and **forbidden** for `basic`. `header` rejects routing/connection headers (`Host`, `Connection`, `Keep-Alive`, `Proxy-Authenticate`, `Proxy-Authorization`, `TE`, `Trailer`, `Transfer-Encoding`, `Upgrade`, `Content-Length`, `X-Forwarded-*`, `Forwarded`, and control/non-token header names). `template` is optional (default `${SECRET}` when omitted; omitted on read when default/unset or echoed when set); when provided, must contain **1 to 5** occurrences of `${SECRET}`. For `basic`, the rendered value (applying `template` to `value`) must have the form `username:password` (nonempty username, colon, no CR/LF). |
| Per-group caps | Maximum **25 credentials** per sandbox group. Maximum **200 KiB (204,800 bytes)** combined serialized size of all current credential settings and secret values in the group. Maximum **1 MiB (1,048,576 bytes)** total storage across the group including retained version metadata and retained secret values. Exceeding a cap refuses the write (`400`). |
| PATCH semantics | Omitted top-level fields preserve current values. Providing `injection` replaces the entire `injection` object (`template` defaults to `${SECRET}` when omitted; config-only updates toggling `""` ↔ `"${SECRET}"` with no other change are no-ops, `w33/m1060`). Empty `methods: []` or `paths: []` clears that filter. Setting `value` creates a new version even if the secret value is unchanged. Changes to routing, injection, or `enabled` create a new version. |
| Versioning & retention | Each credential has a monotonic `int64` version ID starting at `1` (`version.id >= 1`), incremented on every create, update, or restore. `restoredFromVersionId` is set only on versions created by `restore` and omitted on create/update versions. Each credential retains its **current configuration** plus the **3 most recently active distinct prior configurations** (identified by fingerprint). When a 4th distinct prior configuration is evicted, **all** version rows referencing that evicted configuration are deleted, and its OpenBao secret entry is purged. |
| List & status codes | `GET .../credentials` returns a bare JSON array sorted lexicographically by `id` (`[]` when empty). `GET .../versions` returns a bare JSON array sorted newest version ID first. `POST .../credentials` answers `201 Created`; `GET`/`PATCH`/`POST .../restore` answer `200 OK`; `DELETE` answers **`202 Accepted`** with an empty body and is idempotent (repeated deletes or absent credentials in an existing group answer `202`). Temporary write contention on the group lock answers `429` with `Retry-After` and `RateLimit-*` headers (`429SandboxCredentialRateLimitOrConflict`). |

**Render's own pages, read 2026-12-10 (`w22/m958`).** Render made brokering generally available on 2026-12-10, with render.com/docs/sandboxes-brokered-credentials and three limits on render.com/docs/sandboxes-limits. Its "25" credentials a group and "4" retained configurations are D1's. Its "5 KB" a secret value is the "5 KiB (5120 UTF-8 bytes)" of the OpenAPI's `value`, which D1 enforces. Its matching rules, injection methods, versions, admin-only writes and per-method API key permissions ("Manage sandbox credentials: Write" for writes, "Sandbox lifecycle and snapshots: Read" for reads, on both SDK reference pages) are D1's and D4's. Render asks a sandbox that predates its group's first credential to suspend and resume before it is injected. bex's sandboxes always carry the proxy, so a new credential applies to them at once (D6, `w2/m535`). Which of several overlapping credentials applies is Render's order too, the earliest-created (D5, w22/065).

**Query injection and path matching on the wire (`w8-routine/m970`, 2026-12-11).** A `query` credential sets only its own pair, as Render's page says it "sets the value of a named URL query parameter" (render.com/docs/sandboxes-brokered-credentials, read 2026-12-11). The pair takes the place of the first pair whose percent-decoded name is the credential's `name`, later ones are dropped, and with none it is appended. Every other pair reaches the destination byte for byte as the sandbox sent it: order, `%20`, a bare `flag`, `,` and `;` included, and a pair that does not decode (`a=%zz`) never fails the request. A request path the broker cannot match safely, one with a `.` or `..` segment (literal or percent-encoded), a backslash or `%5C`, or an empty segment (`//`, as in `/https://example.com/`), is forwarded unchanged. A credential with `paths` never matches such a path, so no normalization can carry its secret onto a path its pattern did not mean (ADR123 F3), and a credential without `paths`, which matches "_all_ paths on the hostname", is injected into it. Until then the broker re-encoded and sorted the whole query (`502` on `;` or a bad escape) and answered every such path with its own `400`, whether or not a credential covered it.

### D2 — Group-salted SHA-256 fingerprint formula

Each sandbox group carries a random 32-byte salt stored in Postgres (`sandbox_groups.credential_fingerprint_salt`, lazily generated inside the group's first credential write transaction under the group write lock and never returned by any API).

For a configuration `(domain, enabled, methods, paths, injection.type, injection.name, injection.template, value)`:

1. Normalize `domain` (lowercase), `methods` (uppercase, deduplicated, sorted), `paths` (deduplicated, preserving canonical order or sorted consistently), `injection.type`, `injection.name` (trimmed/canonical), `injection.template` (empty string normalized to `"${SECRET}"` so omitting `template` and passing `"${SECRET}"` hash identically).
2. Compute `HMAC-SHA256(key = group_salt, message = canonical_payload)` where `canonical_payload` is a length-prefixed / unambiguous canonical JSON encoding of the normalized configuration fields plus the raw UTF-8 `value`.
3. Hex-encode the 32-byte digest as 64 lowercase hexadecimal characters (`^[0-9a-f]{64}$`).

Properties guaranteed:

- Matching configurations (same routing, injection, enabled state, and secret value) within the same sandbox group produce the exact same fingerprint, including across a restore.
- Fingerprints cannot be compared across different sandbox groups because each group has an independent 256-bit random salt.
- Knowledge of a fingerprint does not allow offline brute-forcing of low-entropy secrets without the group salt.

### D3 — OpenBao write-only secret custody and disposal invariants

_Recommendation resting on ADR013, ADR098, and ADR112 (not a user decision)._

Raw secret values are **never** stored in Postgres. Postgres stores only metadata (`sandbox_group_credentials`, `sandbox_group_credential_versions`), per-config serialized byte counts (so the 200 KiB and 1 MiB caps are enforced atomically in Postgres without reading secrets back from OpenBao), and an opaque `secret_ref` (the 64-hex configuration fingerprint).

OpenBao KV v2 path layout (using the shared `core.SecretKV` under the `tenants/` mount via `secrets.WithTenant(ctx, workspaceID)`):

```text
tenants/data/<workspaceID>/sandbox-groups/<sandboxGroupID>/credentials/<sha256(credentialID)>/<secretRef>
```

Each KV entry stores `{"value": "<raw secret>"}`. Hashing `credentialID` to 64 lowercase hex prevents path traversal, case-folding collisions, or special-character issues with `.` / `~` / `_` while staying deterministic.

Write and disposal invariants:

1. **Fail closed when OpenBao is unconfigured or unavailable:** credential writes and internal broker reads return a sanitized `503` (`SANDBOX_CREDENTIALS_UNAVAILABLE`) and never fall back to Postgres plaintext or leak secret material or OpenBao paths in errors or logs.
2. **Write-then-commit with rollback cleanup:** on create or update with a new `secretRef`, `bex-api` writes the OpenBao entry before committing the Postgres transaction. If the Postgres transaction fails or aborts, `bex-api` best-effort deletes the newly written OpenBao entry (unless a pre-existing committed version already referenced that exact `secretRef`).
3. **Version-pruning purge:** when an update or restore evicts one or more prior distinct configurations (past current + 3 prior distinct configs), Postgres returns the evicted `secret_ref`s and `bex-api` deletes those OpenBao paths post-commit.
4. **Credential delete purge:** `DELETE` removes the credential row (cascading all version rows) and deletes all of that credential's OpenBao entries (both DB-returned `secret_ref`s and a KV prefix list under `<sha256(credentialID)>`) idempotently.
5. **Sandbox-group delete purge:** `sandbox.Service.finishGroupDelete` (`lego/backend/internal/sandbox/groups.go`) purges all OpenBao credential secrets for the group before deleting the `sandbox_groups` row; failures keep the group in `deleting_at` so the group-delete sweeper retries until OpenBao is clean.
6. **Workspace teardown purge:** `sandbox.WorkspacePurger.PurgeWorkspace` (`lego/backend/internal/sandbox/purger.go`, pre-cascade) purges all OpenBao sandbox-group credential secrets for the workspace before the `tenants` cascade removes `sandbox_groups`.

### D4 — Split RBAC, scoped API keys, and audit events

Authorization follows Render's exact Admin vs Developer split on a single `s.Authorize` gate per verb (preserving `TestAuthzGuardsEveryVerb`, `TestAuditCoversEveryWriteVerbExactlyOnce`, and `TestRoleLadderDenyMatrix`):

| Operation | Workspace relation (`model.fga`) | Required scoped API key action | OAuth scope class |
| --- | --- | --- | --- |
| `ListGroupCredentials`, `GetGroupCredential`, `ListGroupCredentialVersions` | `can_view` (Viewer+) | `KeySandboxesHistory` (`sandboxes` Read) | `bex.read` |
| `UpdateGroupCredential` touching **only** `injection`, `methods`, `paths`, `enabled` | `can_create` (Developer+) | `KeySandboxesCredentials` (`sandbox_credentials` Write) | `bex.write` |
| `UpdateGroupCredential` touching `domain` or `value` | `can_manage` (Admin only) | `KeySandboxesCredentials` (with Admin creator ceiling) | `bex.write` |
| `CreateGroupCredential`, `DeleteGroupCredential`, `RestoreGroupCredential` | `can_manage` (Admin only) | `KeySandboxesCredentials` (with Admin creator ceiling) | `bex.write` |

Additional security boundaries:

- **Cross-workspace isolation:** every verb resolves the group's workspace via `scopeGroup` (`ScopeByVisibleID`), so a foreign workspace's `sandboxGroupId` answers `404 SANDBOX_GROUP_NOT_FOUND` rather than leaking existence.
- **Audit trail:** every write verb (`CreateGroupCredential`, `UpdateGroupCredential`, `DeleteGroupCredential`, `RestoreGroupCredential`) records a workspace audit event via `core.Base.Authorize` (and every denial records an audit denial). Secret values never enter audit events.
- **Account deletion (`updated_by`):** `sandbox_group_credential_versions.updated_by` stores the raw caller subject so `CleanupAccountSubject` anonymizes deleted accounts; API responses project `updated_by` through `core.PublicUserIDs` (`usr-…` for humans).

### D5 — Overlapping credentials: the earliest-created match

_Render's documented behavior (not a user decision)._

Render's OpenAPI specification states: _"Avoid overlapping credential configurations for the same hostname. Multiple matching credentials are not combined."_ Since 2026-12-10, render.com/docs/sandboxes-brokered-credentials § Credential matching (read 2026-12-10, `w22/m958`) also names the order: "If multiple enabled credentials match a request, Render _currently_ applies whichever matching credential was created earliest. _Render does not guarantee this behavior and might change it without notice._"

bex does the same since [w22/065](../.pm/w22/done/065.md). Of the enabled credentials matching `(domain, method, path)`, the broker injects the earliest-created one, and no second credential is applied to the same request.

- A credential's creation time is `sandbox_group_credentials.created_at`. Update and restore keep it.
- A delete followed by a create of the same id makes a new credential, created then.
- Equal creation times fall back to the smaller `credentialId` (`sandbox.CompareBrokerCredentials`).
- Production-verified 2026-12-13 on pin `19c25c3dff0f`: in a disposable group in `bex-canary`, header credential `zz-first` on `httpbin.org`, then `aa-second` with the same header. A sandbox's `curl https://httpbin.org/headers` carried `zz-first`'s value; once `zz-first` was deleted and created again, it carried `aa-second`'s.

Until w22/065, bex applied the smallest matching `credentialId`, when Render documented no order. `GET .../credentials` still lists by id.

### D6 — Pod-bound outbound HTTPS broker data plane (`w2/m534`–`m535`)

_Recommendation resting on existing `ssh-gateway` proxy architecture (ADR062, `egressproxy`, `modelproxy`; not a user decision)._

Runtime credential injection (implemented in `w2/m534` and wired to sandbox Pods in `w2/m535`) uses a dedicated Pod-bound outbound HTTPS proxy listener on `ssh-gateway` rather than transparent host-level TLS interception:

1. **Pod identity binding:** `ssh-gateway` authenticates every inbound proxy connection by resolving the source Pod IP via the Kubernetes Pod informer to `(namespace, podName, sandboxID, workspaceID, sandboxGroupID)` — never trusting caller-supplied headers or tokens.
2. **Selective MITM:** for `CONNECT host:443`, `ssh-gateway` queries `bex-api`'s internal broker endpoint (HMAC-authenticated on `:8091`) for the group's enabled credentials matching `host`:
   - **No enabled credential for `host`:** pure TCP pass-through TLS tunnel (no TLS termination, no certificate substitution).
   - **At least one enabled credential for `host`:** terminates TLS with a short-lived leaf certificate signed by the cluster's Sandbox Broker CA (mounted into sandbox Pods via `SSL_CERT_FILE` / system trust bundle in `w2/m535`), matches `(method, path)`, injects the winning credential (header, Basic auth, cookie, or query parameter), and forwards to the verified public upstream over TLS 443.
3. **Network-policy intersection & SSRF floor:** the broker enforces the sandbox's `networkPolicy` (`deny-all` / `allow-list` / `allow-all`) and refuses private, loopback, link-local, metadata, and cluster IP ranges at dial time after DNS resolution.
4. **No redirect following:** the broker never follows upstream HTTP redirects automatically, preventing credential leakage to a redirected host.
5. **Egress confinement:** when a sandbox group has credentials (or on credential-capable sandboxes), Cilium egress rules route outbound 443 through the broker while keeping the ADR042/ADR043 platform isolation floor intact.
6. **A credential changes nothing else about its host's traffic (`w8-routine/m970`, 2026-12-11):** Render's egress gateway "injects the credential into any matching request, then forwards the request to its destination", and render.com/docs/sandboxes-limits names no gateway timeout or protocol limit (both read 2026-12-11). The terminated connection offers `h2` and `http/1.1` in ALPN. An h2 connection's streams are forwarded over an h2-capable upstream transport, or HTTP/1.1 when the destination offers no h2, with `te: trailers` and the response trailers, so gRPC clients work; responses are flushed as they arrive. An HTTP/1.1 `Upgrade` handshake (WebSocket) is forwarded with its `Connection: Upgrade` and `Upgrade` headers and the credential when it matches; on `101` the connection becomes a two-way byte stream until either side closes or nothing moves either way for the idle timeout (5 minutes). The wait for response headers is bounded only by the connection's lifetime (1 hour), not by the one minute it had before, and each write to the sandbox rather than the whole response is bounded by the idle timeout, so a response streamed for longer than 5 minutes arrives whole. The passthrough tunnel's own 5-minute idle cut and 1-hour cap are measured in `w8-routine/m970` t001. _Amended 2026-12-11 (`w8-routine/444`):_ the passthrough tunnel is idle only when nothing has moved either way for 5 minutes, so a download whose client sends nothing after its request no longer has its upstream half-closed at 5 minutes and cut short with a clean end of body. The tunnel also has no lifetime of its own, as direct egress has none: it lasts until a side closes it, and when the sandbox ends, its side stops reading, the tunnel goes idle and closes. A terminated connection keeps its 1-hour lifetime, which is the only bound on a request whose sandbox went away while the upstream stays silent (`w8-routine/445`). _Amended 2026-12-11 (`w8-routine/445`):_ a terminated connection has no lifetime of its own either, and neither has a request on it, so a response from a credentialed host that streams for more than an hour arrives whole. A request lives until the sandbox ends it. Over HTTP/1.1 the broker reads ahead on the sandbox's side once the request body is in, as Go's HTTP server does: a failed read (the sandbox closed its side, or TCP keep-alive gave up on a peer that vanished, about 2.5 minutes) cancels the request, and a pipelined request it reads stays buffered for the next one. Over h2 the server cancels the streams of a connection that ends. `BEX_SANDBOX_BROKER_MAX_DURATION` is gone.
7. **A CONNECT's port is part of the sandbox's `networkPolicy` (`w8-routine/449`, 2026-12-11):** Render says a new sandbox "allows outbound network traffic to any destination using any protocol" (render.com/docs/sandboxes-creating, read 2026-12-11), and bex's direct `allow-all` egress admits any public port (`sandbox-egress-allow-all`). The broker refused every port but 443 before it read the policy, so every client that honors `HTTPS_PROXY` (curl, git, wget, pip, npm) failed on `https://host:8443` with `CONNECT tunnel failed, response 403` while the same request without the proxy worked. Under `allow-all` a `CONNECT` to any port from 1 to 65535 now passes through as raw TCP; `allow-list` keeps 443 for a listed domain only, as its direct egress does (`w32/m283`), and `deny-all` refuses every port. Credentials are still injected on 443 only. The SSRF floor holds on every port, and it now includes every address of the cluster's nodes, listed from the API server at most every 30 s (`bex-ssh-gateway-nodes-read`, cluster-wide `list` on Nodes only): a direct sandbox connection to a node is refused by Cilium's `host` and `remote-node` floor, and the gateway's own Pod has no such floor, so without it a sandbox could reach its node's host-network services (the kubelet, the egress meter's metrics) through the broker on their ports. When the list cannot be read the broker answers `503` rather than dial. `Broker.Ports` and `DefaultPorts` are gone. Whether Render's `allow-list` admits HTTPS to a listed domain on a port other than 443 is unverified; its docs say only that it "blocks all traffic using a protocol besides HTTPS".

## Open divergences awaiting user sign-off

1. **Proxy-based interception (`HTTPS_PROXY` + Sandbox Broker CA) vs Render's Firecracker transparent TCP-443 interception (`w2/m534`–`m535`):** clients inside a bex sandbox that ignore standard `HTTPS_PROXY`/`HTTP_PROXY` environment variables or pin specific upstream TLS root certificates will not receive injected credentials. Recorded in [ADR018](ADR018-render-parity.md) as a divergence awaiting user sign-off; closing it without proxy env vars would require transparent TPROXY/eBPF interception on the gVisor node pool. [w4/m1208](../.pm/w4/m1208/README.md) builds it (2026-12-20): production's Cilium already redirects `allow-list` sandboxes' TCP 443 to its Envoy outside the gVisor guest for the `serverNames` check, and a policy `listener` can take the same connection to the broker.
2. **Overlap order (D5), closed by [w22/065](../.pm/w22/done/065.md):** bex selected the lexicographically smallest matching `credentialId` while Render's OpenAPI said only that matching credentials are not combined. Since 2026-12-10 Render's docs say it currently applies the earliest-created match, and bex applies that one too.
3. **Write-only OpenBao secret storage (D3):** secret values live in OpenBao under `tenants/<ws>/sandbox-groups/<sbg>/credentials/<sha256(id)>/<fingerprint>` rather than Postgres; this is an internal custody choice with no customer-visible API divergence, recorded here for transparency.

## Consequences

- `lego/backend/internal/sandbox/notoffered.go` is retired and all seven `*-sandbox-group-credential*` entries leave `renderOperationOmissions` in `w2/m532`.
- `w2/m533` adds GraphQL, MCP, and Dashboard parity on top of the shared `sandbox.Service` verbs.
- GraphQL's `SandboxGroup.credentialCount` (w1/230) counts a group's credentials on the `sandboxGroup` read, so the dashboard's loading frame draws the rules the credentials read will: that many rows, or the empty state. It is GraphQL's alone, since REST and MCP answer Render's public group schema, where a caller lists the credentials instead, and it is null where the deployment keeps no credentials.
- `w6/m865` moves the dashboard's credentials from the group's Settings to Render's own Credentials page, `/sandbox-groups/<sbg-id>/credentials` (Render's `/sandbox-group/<sbg-id>/credentials` redirects there), with Render's New Traffic Rule steps and provider presets, version history and restore, in every workspace ([sandbox-groups.md § Credentials](render-artifacts/sandbox-groups.md#credentials-bundle-read-2026-12-09-w6m865)).
- `w2/m534`–`m535` add runtime injection on `ssh-gateway` and Pod/Cilium wiring.
- `w2/m536` runs the focused security review, CLI/SDK compatibility verification, and live production acceptance walk.
