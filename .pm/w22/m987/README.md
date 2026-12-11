# w22 · m987 — CI: every REST response bex's Go suites produce parses with Render's Python SDK models

**Worker:** worker22 **Goal:** a REST response that Render's pinned Python SDK cannot parse fails CI unless it is listed with the board item that owns it, so a new client-fatal divergence cannot ship unnoticed. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `rendertest.Wrap` writes each checked `/v1` response to `$BEX_RENDERTEST_CORPUS` when it is set | 45m | — |
| [t002](t002.md) | `scripts/render-sdk-models-check.py` parses each recorded response with the pinned SDK's parser for its operation | 1h30m | t001 |
| [t003](t003.md) | A known-failure list, each line with its owner; anything else fails | 1h | t002 |
| [t004](t004.md) | `backend-test.yml` runs the API and apps suites with the corpus, then the check, at the SDK version the compat harness pins | 1h | t003 |
| [t005](t005.md) | First run: file each new failure and note the check in ADR018 § API contract | 30m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~5h40m**.

## Definition of done

1. `backend-test.yml` on `main` runs the check after the API and apps suites, and it passes.
2. Removing one value from a response enum the suites reach (a mutation, recorded in t007) turns the check red with the operation, the SDK model and the JSON path.
3. Each entry of the known-failure list names an open board item. The list holds no entry for a failure whose owner has closed.
4. The SDK version the check uses is the one `scripts/render-sdk-compat.sh` pins, read from one place.
5. [ADR018 § API contract](../../../docs/ADR018/api-contract.md) says that the rendertest allowlist excuses only schema divergences. A divergence that is also fatal to the SDK needs an owner in the known-failure list.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 4. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **Two checks, two strictnesses.** `internal/rendertest` checks every Render-shaped response in the Go suites against the pinned OpenAPI's JSON Schema (`lego/backend/internal/rendertest/rendertest.go:511`, `Wrap`). Its allowlist excuses divergences (`allowlist.go`). The Python SDK's generated models are stricter in ways the allowlist does not see.
  - **Offline with `render-sdk==1.14.0`, three allowlisted shapes crash the SDK:**
    - a bex-named service event raises `ValueError` (w22/m984);
    - a service with no `runtime`/`env`/`envSpecificDetails` raises `KeyError: 'env'`;
    - a Postgres with no `version` raises `KeyError: 'version'`.
  - **Not every divergence is fatal.** A web service with no `url` parses: the SDK falls through its `serviceDetails` union. So whether a divergence breaks a client is a separate question from the schema check, and nothing answers it today.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). The SDK is part of the contract ([ADR104 D9](../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** CI names the operation and path of any new response that Render's SDK cannot read, before it ships.
- **Why now:**
  - w22/m903 and w22/m984 found such failures only by running the SDK by hand.
  - w22/m904 will flag each SDK release, and this check is what each new release then runs against.
  - Without it, every allowlisted divergence is a client crash nobody has measured.
- **Render parity task omitted:** this milestone adds a test-corpus hook, a check script and a CI step, and no REST, GraphQL, MCP or UI change.
- **Ship gate:** t001 changes `lego/backend`, so `/land` runs the real-DB backend suite. That suite needs at least 6 GiB free on the shared colima VM's `/var/lib/docker`; 2.5 GiB were free on 2026-12-10.
