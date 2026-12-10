# w6 · m959 — Render's releases of 2026-12-09 are in bex's pins and ledgers: OpenAPI round 11, the webhook vocabulary, the docs pages and Node.js 24.24.0's dated default

**Worker:** worker6 **Goal:** the `render-schema`, `render-docs` and `render-version-drift` jobs pass on `main` again. Every operation, enum value, docs page and runtime default Render changed on 2026-12-09 has a disposition, and each one bex does not serve yet has an owner. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Disposition the eight operations Render added: seven `GET /metrics/postgres-*` and `POST /build-sources/{buildSourceId}/services` | 1h | — |
| [t002](t002.md) | Disposition the seven operations bex serves that changed inside their schemas | 1h15m | — |
| [t003](t003.md) | Capture the 2026-12-09 webhook vocabulary and disposition `workflow_version_ended` | 45m | — |
| [t004](t004.md) | Re-pin Render's OpenAPI (`renderOpenAPISHA256`) and record round 11 | 1h | t001, t002, t003 |
| [t005](t005.md) | Re-read the 24 changed, 1 new and 3 gone docs pages and fix their rows | 1h30m | — |
| [t006](t006.md) | Node.js 24.24.0 is the dated default for services created from 2026-12-09 | 1h | — |
| [t007](t007.md) | Dispatch the drift jobs on `main` and record them green | 20m | t004, t005, t006 |
| [t008](t008.md) | Render parity | 30m | t007 |
| [t009](t009.md) | Simplify | 20m | t008 |
| [t010](t010.md) | Test coverage | 45m | t008 |
| [t011](t011.md) | Closeout | 10m | t009, t010 |

Total: **11 tasks, ~8h35m**.

## Definition of done

1. `scripts/render-schema-drift.sh`, `scripts/render-docs-drift.sh check` and `scripts/render-version-drift.sh` exit 0 against upstream. A `workflow_dispatch` of `.github/workflows/render-schema-drift.yml` (`render-schema`, `render-docs`) and of `.github/workflows/render-version-drift.yml` on `main` is green, with the run ids recorded here. Drift Render publishes after 2026-12-09 gets its own item, named here.
2. Each of the eight operations Render added is mounted, refused by name, or in `renderOperationOmissions` with an owner board item. Each change inside the seven changed operations has its answer in `docs/render-artifacts/openapi-rebaseline-round11.md`, linked from round 11 in `docs/ADR018/surface-pins-and-corrections.md`.
3. REST `POST /v1/sandboxes` with `idleTimeoutSeconds: 30` answers 400 with `code: invalid_idle_timeout_seconds`, as GraphQL and MCP already do.
4. A dev-6 build of a Node service created on 2026-12-09 or later with no version pin logs Node 24.24.0. A service created before that date still resolves 24.22.1.
5. These pass: `go test ./...` in `lego/backend` and `make lint && make test` in `lego/operator`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-09, item 1 (Render Sandboxes' contract of 2026-12-09). It was re-verified against `origin/main` at `b1ad143f65` and filed by the user's "pm them to w6". Local runs on that revision:
  - `render-schema-drift.sh` exited 1. Render added eight operations and changed seven inside their schemas, the webhook enum gained `workflow_version_ended`, and the live spec has 275 operations against the pin's 267.
  - `render-docs-drift.sh check` exited 1: 24 pages changed, 1 is new and 3 are gone.
  - `render-version-drift.sh` exited 1. Render's Node.js default is 24.24.0 from 2026-12-09, while `nativeversion.go`'s newest step is 24.22.1 from 2026-10-21.
- **Narrowed at filing:** w22 filed four related items the same day in `b1ad143f65`, and this milestone only records them:
  - the SDK harness pins (w22/052)
  - the `sync` and `session` refusal (w22/053)
  - the four `*SandboxCredentialEvent` audit names (w22/m903)
  - the SDK and Terraform release watch (w22/m904)

  The proposal's SDK-pin and run-operation tasks were dropped. w22/053 read the live spec as "267 operations, same as the pin" earlier on 2026-12-09; Render published the eight additions later that day.
- **Added at filing:** t006. Re-running the jobs also failed `render-version-drift`, and no board item owned it (`pm-search 24.24.0`: none). It is the same class of upstream change as the rest, with the same fix: a dated step.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § surface pins](../../../docs/ADR018/surface-pins-and-corrections.md); [ADR104](../../../docs/ADR104-sandbox-render-parity.md) gap 15 (drift watch).
- **Expected outcome:**
  - The drift jobs are green again, so the next Render change turns them red.
  - REST carries `invalid_idle_timeout_seconds`.
  - New Node services build on Render's current default.
  - Every new Render operation has an owner.
- **Why now:** `render-schema` runs weekly (`17 6 * * 1`) and fails at its next run, on 2026-12-14. While a job is already red, a further Render change hides inside it. w6/m960 and m961 point at the sandbox docs rows this milestone re-reads, so it runs first.
- **Render parity task:** included (t008). The re-pin changes the REST error vocabulary bex answers (`invalid_idle_timeout_seconds`), and any operation t001 mounts or refuses by name is a REST change.
