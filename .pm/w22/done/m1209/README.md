# w22 · m1209 — Each backend integration package tests against a database of its own, so the gate and CI run them four at a time

**Worker:** worker22 **Goal:** `scripts/ship-gates.sh` and `backend-test.yml` run the 39 service-backed packages with `-p 4` instead of one at a time, with no edit to the roughly 200 test files that read `BEX_TEST_DB_URI`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Remove the two order hazards between packages — **DONE** | 30m | — |
| [t002](done/t002.md) | Give each test binary a database cloned from a migrated template — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Run the ship gate's serial packages four at a time — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Run each CI integration shard four at a time — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Record the packages' current times — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t003, t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t003, t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~3h30m**.

## Definition of done

1. Three `BEX_SHIP_GATES_NO_CACHE=1` gate runs in a row pass all 39 packages at `-p 4`, with the times before and after recorded here.
2. Two packages running at once read different `current_database()` values, and a failed database create fails its package instead of falling back to the shared one.
3. Every CI integration shard passes at `-p 4`, and each `go test` step takes under 280 s, or this file records why not.
4. No test is skipped or dropped: each package reports the test count it did before.

## What verification found (2026-12-21)

- `scripts/backend_gate.py` runs 39 packages serially. They share one Postgres, and several `TRUNCATE tenants CASCADE`. Separate databases also separate sweeps, advisory locks and LISTEN/NOTIFY.
- Measured on a 12-core Mac with an 8-CPU Docker VM and the pinned images: 477 s serial with prebuilt binaries plus 57 s to link, against 211 s for `go test -count=1 -p 4 -exec <wrapper>`, links included. Migrating an empty database takes 1.8 to 4.2 s; cloning it from a template takes 39 to 65 ms. On a loaded machine the gain shrinks (331 s with empty databases).
- `scripts/backend_test_seconds.json` is low: runs 50951103592 and 50949632916 sum to 705 to 710 s, not 488 s (`internal/api` 161 to 166 s, `agentsessions` 131 to 134 s, `store` 123 to 126 s).
- A `testenv.Postgres(t)` helper was the first design. It gives the same isolation for about 200 edited files, so the wrapper replaces it.
- Two order hazards exist today. `logs/textprefilter_test.go` pushes a non-JSON request line that `metrics/requestlog_recorder.go:144` later reads from every namespace. `sshgateway/dbrole/dbrole_integration_test.go:87` closes its admin connection before the cleanup that drops `bex_ssh_gw_test`.
- Not measured: `-p 4` on a CI runner, the peak connection count against `max_connections` 100, and the whole gate with its other suites beside it.

## What the work measured (2026-12-21)

- Locally, on the 12-core Mac with an 8-CPU Docker VM: the 40 integration packages (the 39 and `testdb`'s own) took 475 s and 473 s at `-p 1` on one database, and 191 s and 199 s at `-p 4` through `testdb`, with the same tests, skips and passes in every package ([t003](done/t003.md)). Three uncached gate runs in a row passed in 260 s, 238 s and 232 s.
- Peak client connections: 13 serial, 16 at `-p 4`, so `max_connections` 100 stays as it is.
- In CI, on runners with 4 CPUs: each shard's `go test` step took 234 to 404 s at `-p 1` over three runs, and 164 to 272 s at `-p 4` over four, every one under 280 s ([t004](done/t004.md)). The shard with `internal/api` stays the slowest, near 270 s in three of the four.
- `scripts/backend_test_seconds.json`, recorded from the first `-p 4` run, sums the integration packages to 880 s, and balances the shards to 293, 293 and 294 s ([t005](done/t005.md)).
- A race in four sandbox session tests, likelier with four packages at a time, failed one shard once; `13a6ba8a37` fixed it ([t004](done/t004.md)).

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 4, checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** delivery speed and reliability of the gate every worker's push goes through ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** a backend push spends minutes less in the gate, so it loses fewer races to `origin/main`.
- **Why now:** the median backend push selects 38 of the 39 packages, so nearly every one pays the serial cost. w37/m1120 is done and did not touch `-p 1`, and w35/m1118 set `-count=1`, so Go's test cache cannot help. It goes first because the milestones after it run this gate.
- **Render parity:** omitted; only test scripts and CI change, with no REST, GraphQL, MCP or dashboard surface.
