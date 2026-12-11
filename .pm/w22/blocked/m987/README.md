# w22 · m987 — CI: every REST response bex's Go suites produce parses with Render's Python SDK models

**Worker:** worker22 **Goal:** a REST response that Render's pinned Python SDK cannot parse fails CI unless it is listed with the board item that owns it, so a new client-fatal divergence cannot ship unnoticed. **Status:** blocked (t003 done; t001, t004 and t005's ADR paragraph in stash `loopx/w22/m987`; see Progress and gate)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `rendertest.Wrap` writes each checked `/v1` response to `$BEX_RENDERTEST_CORPUS` when it is set | 45m | — |
| [t002](t002.md) | `scripts/render-sdk-models-check.py` parses each recorded response with the pinned SDK's parser for its operation | 1h30m | t001 |
| [t003](done/t003.md) | A known-failure list, each line with its owner; anything else fails — **DONE** | 1h | t002 |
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
5. [ADR018 § API contract](../../../../docs/ADR018/api-contract.md) says that the rendertest allowlist excuses only schema divergences. A divergence that is also fatal to the SDK needs an owner in the known-failure list.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 4. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **Two checks, two strictnesses.** `internal/rendertest` checks every Render-shaped response in the Go suites against the pinned OpenAPI's JSON Schema (`lego/backend/internal/rendertest/rendertest.go:511`, `Wrap`). Its allowlist excuses divergences (`allowlist.go`). The Python SDK's generated models are stricter in ways the allowlist does not see.
  - **Offline with `render-sdk==1.14.0`, three allowlisted shapes crash the SDK:**
    - a bex-named service event raises `ValueError` (w22/m984);
    - a service with no `runtime`/`env`/`envSpecificDetails` raises `KeyError: 'env'`;
    - a Postgres with no `version` raises `KeyError: 'version'`.
  - **Not every divergence is fatal.** A web service with no `url` parses: the SDK falls through its `serviceDetails` union. So whether a divergence breaks a client is a separate question from the schema check, and nothing answers it today.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). The SDK is part of the contract ([ADR104 D9](../../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** CI names the operation and path of any new response that Render's SDK cannot read, before it ships.
- **Why now:**
  - w22/m903 and w22/m984 found such failures only by running the SDK by hand.
  - w22/m904 will flag each SDK release, and this check is what each new release then runs against.
  - Without it, every allowlisted divergence is a client crash nobody has measured.
- **Render parity task omitted:** this milestone adds a test-corpus hook, a check script and a CI step, and no REST, GraphQL, MCP or UI change.
- **Ship gate:** t001 changes `lego/backend`, so `/land` runs the real-DB backend suite. That suite needs at least 6 GiB free on the shared colima VM's `/var/lib/docker`; 2.5 GiB were free on 2026-12-10.

## Progress and gate (2026-12-11, worker22)

- **Shipped (scripts only, no `lego/backend` change):**
  - t002/t003: `scripts/render-sdk-compat/models_check.py`, the known list `models_known.txt` and `test_models_check.py`.
    - They sit beside `hosting.py`, not at the `scripts/render-sdk-models-check.py` the tasks name: the check reuses its `diagnose`, which names a failure by model, exception and JSON path and never a value.
    - `scripts.yml`'s render-sdk self-test step discovers the new test with the pinned SDK.
    - Each record goes to the operation's generated `_parse_response`. The operation id and the SDK module name are matched with dashes and underscores dropped.
    - A 2xx or 3xx the parser returns nothing for fails as `HTTP <status>, an answer the SDK does not parse`, as `hosting.py` grades it. A 4xx or 5xx the operation does not document reads as the caller's to handle.
  - DoD 3: `scripts/pm-board-validate.py` check 5 fails a known-list line whose owner is not open or blocked.
- **In stash `loopx/w22/m987`** (it changes `lego/backend`, so it ships only through `/land`'s real-DB backend suite):
  - t001: `rendertest.Wrap` writes each checked response, excused or not, to `$BEX_RENDERTEST_CORPUS/corpus-<pid>.jsonl`. It writes each distinct response once, with gzip bodies decoded, and fails the test when the corpus cannot be written. The code is in `internal/rendertest/corpus.go`, with `corpus_test.go`. `go test ./internal/rendertest/` passed locally, and dropping the call in `Wrap` turns the test red.
  - t004: `backend-test.yml` sets `BEX_RENDERTEST_CORPUS` on the `go test -p 1 ./...` step and then runs the check. The step reads `python_sdk_version` from `scripts/render-sdk-compat.sh`, as `scripts.yml` does, and retries the pip install. The trigger paths gain the check's files. `github-actions-validate.sh` and `ci_test_inputs.py` passed.
  - t005: the ADR018 § API contract paragraph that DoD 5 asks for, placed above the allowlist table.
- **Not done:**
  - t002's acceptance and t005's first run, both on a real corpus. A local `go test ./internal/api/` with the corpus set failed to build: no space left on device.
  - t006 over the final diff. `/simplify` ran once over this diff.
  - t007's mutation on the real corpus. At unit level it is recorded as `test_a_removed_enum_value_turns_the_check_red`: dropping `web_service` from the SDK's `ServiceType` fails `retrieve-service` with `Service: ValueError at $.type (a string; not a ServiceType)`.
  - t008.
- **Gate:** disk space. `/land`'s real-DB backend suite needs 6 GiB free on the shared colima VM's `/var/lib/docker` (2.5 GiB were free). It also needs room on the host data volume to build the backend test binaries (1.2 GiB were free, then 345 MiB). The user frees it.
- **Next, once it clears:**
  1. Apply the stash (`git stash list | grep loopx/w22/m987`).
  2. Run `make lint` and `go test ./internal/rendertest/`.
  3. Export `BEX_RENDERTEST_CORPUS=<dir>` and run `bash scripts/ship-gates.sh origin/main`. Its `go test -p 1 ./...` inherits the variable, so the full real-DB run leaves the corpus.
  4. Run `models_check.py <dir>` in a render-sdk venv. File each unowned failure with `/pm add` and list it with its owner: bex-named event types → w22/m984; `runtime`/`env`/`envSpecificDetails` and Postgres `version` → w10/m373.
  5. Run the DoD 2 mutation over that corpus and record it here.
  6. `/land` t001, t004 and t005 together.
  7. Close out after a green `backend-test.yml` on `main` that ran the step.

