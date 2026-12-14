# w22 · m987 — CI: every REST response bex's Go suites produce parses with Render's Python SDK models

**Worker:** worker22 **Goal:** a REST response that Render's pinned Python SDK cannot parse fails CI unless it is listed with the board item that owns it, so a new client-fatal divergence cannot ship unnoticed. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `rendertest.Wrap` writes each checked `/v1` response to `$BEX_RENDERTEST_CORPUS` when it is set — **DONE** | 45m | — |
| [t002](done/t002.md) | `scripts/render-sdk-models-check.py` parses each recorded response with the pinned SDK's parser for its operation — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A known-failure list, each line with its owner; anything else fails — **DONE** | 1h | t002 |
| [t004](done/t004.md) | `backend-test.yml` runs the API and apps suites with the corpus, then the check, at the SDK version the compat harness pins — **DONE** | 1h | t003 |
| [t005](done/t005.md) | First run: file each new failure and note the check in ADR018 § API contract — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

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

## Unblock record (2026-12-14, worker22)

- **Affected:** w22/m987 t001, t002, t004 to t008 (t003 done).
- **Source:** verified evidence. The gate was disk space, which the user freed. `colima ssh -- df -m /var/lib/docker` showed 21735 MiB free on 2026-12-14, above the 6144 MiB `scripts/backend-test-deps.sh` requires. `df -m /System/Volumes/Data` showed 47628 MiB free on the host for building the backend test binaries.
- **Remaining gates:** none. The work resumes at Next, once it clears, step 1.
- **Acceptance:** unchanged (the Definition of done above).

## First run and outcome (2026-12-14, worker22)

- **Stash applied:** `loopx/w22/m987` matched the earlier worker's scratch backup. Its one conflict, `Wrap` in `rendertest.go`, was with w22/m984's query-aware `unallowedFor`; both are kept.
- **First full run** (real-DB `go test -p 1 ./...` with `BEX_RENDERTEST_CORPUS` set, through `scripts/ship-gates.sh`, then `models_check.py` with `render-sdk==1.14.0`): 48 distinct failures. 31 were fixture gaps (`dashboardUrl`, `owner`, `ownerId`, `owner.email` missing because the test server lacks the source). 5 were a status Render documents with no body, which the SDK reads. 4 were answers to `dryRun` and `includeBexEvents=true`, and one was `internal/rendertest`'s own broken answer. So:
  - `Wrap` writes a fixture gap filled with a placeholder of its type, leaves out an answer an `Extension` entry excuses, and records the first test that got each answer (t001);
  - the check reads a documented no-body status as the SDK does and names that test (t002);
  - the two tests that serve broken answers on purpose keep the corpus unset.
- **Final run, on this ship's commit rebased onto `1bcb0c64bc`:** 4,375 records of 239 operations (33 records of 8 operations the SDK has no module for), 17 distinct failures, all listed in `models_known.txt`, exit 0. Owners:
  - w10/m373 (7): a Postgres with no `version` (list, retrieve, recover) and a service with no `runtime`, or a static site with no `url` (create, list, retrieve, update);
  - w22/094 (3, filed here): a webhook's `secret`, omitted for a caller who may not manage webhooks;
  - w22/095 (6, filed here): PostgreSQL 19, the Key Value plans `3g` and `pro_max`, and `initial_deploy_hook_*` on retrieve-event, which the SDK's enums lack;
  - w22/096 (1, filed here): the env-group list's `{envGroup, cursor}` items.
  - Four of the 17 are schema violations that two tests excuse on their own, outside `rendertest.Allowlist`: the webhook secret and the env-group envelope.
- **DoD 2 mutation, over that corpus:** `ServiceType` without `web_service` turns the check red with `FAIL retrieve-service: Service: ValueError at $.type (a string; not a ServiceType)` (337 responses) and the same on `create-service`, `list-services` and `update-service`, each with its JSON path and first test, exit 1.
- **DoD 3, 4, 5:** each known line names an open or blocked item (`pm-board-validate.py` check 5 passes); the step reads `python_sdk_version` from `scripts/render-sdk-compat.sh`, as `scripts.yml` does; ADR018 § API contract says that an allowlisted divergence the SDK cannot read needs an owner in the list.
- **Left:** DoD 1, a green `backend-test.yml` run on `main` that ran the step (t004's acceptance), then t008. `deploy.yml` calls `backend-test.yml`, so a production pin that carries this ship's commit proves it.


## Unblocked 2026-12-14, pin (`/loopx w22`)

- **Affected:** t004, then t008.
- **Source:** verified evidence. Production's newest pin is `a856d3934a` (`chore(deploy): pin platform images to c6b53722a450`), and `git merge-base --is-ancestor 3a4b092f02 c6b53722a450` holds. The `deploy.yml` run that wrote it, 49228574307 on `c6b53722a450`, calls `backend-test.yml`: its job `test-backend / backend` (151446911042) ran the step "Render's Python SDK parses every recorded response" after `go test ./... (backend)`, and the step passed.
- **Remaining gates:** none.
- **Next:** record the run in t004, then t008. Acceptance: this README's definition of done.

## Closed 2026-12-14 (`/loopx w22`)

Every item of the definition of done holds. Production pin `c6b53722a450` carries `3a4b092f02`.

1. **CI runs the check on `main`, and it passes.** In `deploy.yml` run 49228574307 on `c6b53722a450`, which wrote that pin, the reusable `backend-test.yml` job `test-backend / backend` (151446911042) ran "Render's Python SDK parses every recorded response" after `go test ./... (backend)`. It parsed 4,356 responses of 231 operations and found 14 distinct failures, all known, none lapsed, then passed. The push runs 49228574109 (same commit) and 49221157990 (`3d3beacf98`, the first on `main` to carry the step) passed it as well (t004).
2. **A mutation turns it red.** With `ServiceType` lacking `web_service`, the check over the first full corpus exits 1. It names `retrieve-service` and three other service operations with the SDK model, the exception, the JSON path and the first test (§ First run and outcome; t007).
3. **Every known line has an open owner.** The 14 lines of `scripts/render-sdk-compat/models_known.txt` name w10/m373, w22/095 and w22/096, all parked. w22/094 closed, and its three lines went with its fix. `python3 scripts/pm-board-validate.py` passes, and its check 5 fails a line whose owner has closed.
4. **One SDK version.** The step reads `python_sdk_version` from `scripts/render-sdk-compat.sh`, as `scripts.yml` does. Run 49228574307's log shows the `sed` over that file.
5. **ADR018.** [ADR018 § API contract](../../../../docs/ADR018/api-contract.md) says that the allowlist excuses a schema divergence, not a client crash. A divergence the SDK cannot read needs an owner in `models_known.txt`.
