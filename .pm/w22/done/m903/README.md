# w22 · m903 — Render's Python SDK reads a bex audit log: Render's event names for sandbox credentials, and REST lists only Render's vocabulary unless asked

**Worker:** worker22 **Goal:** an unmodified `render-sdk==1.14.0` pages a bex workspace's and an organization's audit log to the end without raising, the four sandbox credential verbs read as Render's events, and bex's own event names stay one opt-in parameter away. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce the Python SDK's `ValueError` on both audit-log lists on `dev-N` with an unmodified `render-sdk==1.14.0` — **DONE** | 30m | — |
| [t002](done/t002.md) | Map the four sandbox credential verbs to Render's `Create/Update/Delete/RestoreSandboxCredentialEvent`, with an SDK-only exception beside `docsOnlyEvents` — **DONE** | 45m | — |
| [t003](done/t003.md) | REST owner and org audit-log lists return only Render's vocabulary by default, filtered in the store query; `includeBexEvents=true` returns today's rows — **DONE** | 2h | t002 |
| [t004](done/t004.md) | The dashboard's two CSV exports send `includeBexEvents=true`, so their files do not change — **DONE** | 30m | t003 |
| [t005](done/t005.md) | `render-sdk-compat.sh` walks both audit-log lists and a credential create, update, delete and restore — **DONE** | 1h | t003, w22/052 |
| [t006](done/t006.md) | `docs/render-artifacts/audit-logs-api.md` and ADR018's Audit logs row describe the default and the opt-in — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t004, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, ~7h**.

## Definition of done

1. On `dev-N`, an unmodified `render-sdk==1.14.0` (Python) calls `list_owner_audit_logs` and `list_organization_audit_logs` and pages each to the end over a log that holds bex-extension rows (for example a resent or revoked workspace invite, which Render has no event for and which keeps bex's name, `service.go:298`) and Render-enum rows, with no exception. The same run with the default changed back (t003 reverted) raises `ValueError`, recorded in t001.
2. A sandbox credential create, update, delete and restore read `CreateSandboxCredentialEvent`, `UpdateSandboxCredentialEvent`, `DeleteSandboxCredentialEvent` and `RestoreSandboxCredentialEvent` on REST and GraphQL.
3. With no `includeBexEvents`, every REST row's `event` is a name bex maps in `renderEvents`; a page asked for `limit=N` holds N rows while more exist, and its cursor continues without skipping or repeating a row. With `includeBexEvents=true` the rows are byte-for-byte today's.
4. The dashboard's workspace and organization CSV exports produce the same file as before for the same window.
5. `scripts/render-sdk-compat.sh` (at the version w22/052 pins) walks both lists and the credential round trip on production and reports each step passed; `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of w22` (2026-12-09, item 1), filed by `/pmx them to w22`. Render's Python SDK reads `event = AuditLogEvent(d.pop("event"))` (`python/render/public_api/models/audit_log.py:80` in `render-oss/sdk`), a strict enum that raises `ValueError` on a value it does not list. bex maps 39+ verbs to Render names (`lego/backend/internal/audit/service.go:213`, `renderEvents`) and passes every other verb through as its own `<feature>.<Verb>` (`renderEvent`, `service.go:371`; REST `rest.go:233`, GraphQL `graphql.go:79`), which `docs/render-artifacts/audit-logs-api.md:33` calls a documented extension of the enum. SDK v1.14.0 (2026-12-08) added `CreateSandboxCredentialEvent`, `UpdateSandboxCredentialEvent`, `DeleteSandboxCredentialEvent` and `RestoreSandboxCredentialEvent` to that enum, one for each of bex's `CreateGroupCredential`, `UpdateGroupCredential`, `DeleteGroupCredential` and `RestoreGroupCredential` (`lego/backend/internal/sandbox/credentials.go:372`, `:447`, `:592`, `:633`); none is in the pinned OpenAPI enum yet.
- **Found at filing (2026-12-09):** the five `docsOnlyEvents` bex already emits (`UpdateAutoDeployEvent`, `UpdateAutoDeployTriggerEvent`, `CreateCustomDomainEvent`, `DeleteCustomDomainEvent`, `UpdateEnvironmentIsolatedEvent`; `service.go:359`) are in neither the pinned OpenAPI nor the SDK's enum at `render-oss/sdk` `ede1be7`, so the SDK raises on them too. render.com/docs/audit-logs documents Render emitting them, so Render's own API would break its own SDK the same way. t003 keeps them in the default (they are Render's events), and t001 records whether the SDK raises on them.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Audit logs](../../../../docs/ADR018/identity-workspaces-account.md) (the REST and GraphQL ✅ cells assume Render's clients read the rows).
- **Expected outcome:** a compliance script that pulls audit logs with Render's SDK runs against bex unchanged.
- **Why now:** SDK v1.14.0 shipped 2026-12-08 with the four credential events, which match bex's verbs exactly. Today, any page that holds an extension row makes both SDK list calls raise.
- **Decision state:** the default of only Render's vocabulary, with an additive `includeBexEvents=true`, is this proposal's recommendation under ADR008 (the parity-sufficient choice). It is not a user decision. The alternative, keeping extension rows in the default, breaks Render's SDK and would be a divergence that needs the user's sign-off in `docs/ADR018/`. The opt-in parameter goes on `docs/ADR018/bex-ahead-of-render.md` as an additive extension.
- **Render parity task:** included (t007). The change touches REST, GraphQL (the four names) and the dashboard's exports.

## Unblock (2026-12-10, `/loopx w22`)

- **Affected:** w22/m903 t005 and t010.
- **Source:** verified evidence. The newest deploy pin on `origin/main` is `58b9a011d998` (`933fe620c7`), and `git merge-base --is-ancestor 71734a6489 58b9a011d998` holds. The running `bex-api` image is that pin's (`ghcr.io/bex-co/bex-operator@sha256:d71ac0fca63a…`, rolled out).
- **Remaining gates:** none. The QA user's credentials are the only input the walk needs.
- **Next:** run `bash scripts/render-sdk-compat.sh` against `https://api.bex.co` as the QA user in `bex-canary`, with an organization audit-log key where the workspace belongs to an organization. Record both audit-log steps and the pin in t005, flip the checklist row, then close out (t010).
- **Closed (2026-12-10):** t005 walked both audit-log lists on production at pin `58b9a011d998`, and every DoD item holds (t010). Render's five docs-only events still make the SDK raise; w22/060 follows that up.
