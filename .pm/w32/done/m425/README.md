# w32 · m425 — A production capture of Render's default environment variables, by service type, runtime and phase

**Worker:** worker32 **Goal:** ADR018's ✅ for default environment variables rests on a committed production capture of every variable Render documents, and the acceptance checks still owed for w8-routine/272 and w8-routine/202 are closed. **Status:** done — t001–t007 done. The capture is [default-env-live.md](../../../../docs/render-artifacts/default-env-live.md): every cell matches Render except `NODE_MODULES_CACHE` (w8-routine/m161), the three cells w32/m424 changed read on pin `6984548a30f8` ([t007](done/t007.md), § Closeout).

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Probe fixtures and capture plan — **DONE** | 30m | — |
| [t002](done/t002.md) | Deploy and capture on production — **DONE** | 75m | t001 |
| [t003](done/t003.md) | Record the capture as `docs/render-artifacts/default-env-live.md` — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Fix the small mismatches, file the rest — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 20m | t005, t006 |

## Definition of done

1. `docs/render-artifacts/default-env-live.md` records, for every variable render.com/docs/environment-variables lists, its observed presence and value at build and at runtime for each service type (web, private, worker, cron, static build) and source (native Node, Python, Ruby, Go, Rust, Elixir; Dockerfile build args; prebuilt image), with the production pin, the capture date and Render's fetch date. Each cell is ✅, ✖ with a fix commit or filed id, or — with a reason.
2. w8-routine/272's owed acceptance (a Phoenix release with no clustering configuration boots with a long `node()`; `RELEASE_DISTRIBUTION=sname` set by the service keeps a short name) and w8-routine/202's pending hosted acceptance are walked on production and recorded in ADR018.
3. Rows already proven on production reuse that evidence (w8-routine/273, w8-routine/274).
4. The ADR018 default-variables row links the capture.
5. Fixtures are deleted (by-id `GET` 404).

## Source + Goal linkage

- **Source:** `/pm-brainstorm` for Render parity of render.com/docs/environment-variables, 2026-11-16, item 3; re-verified before filing. Correction from the proposal: w8-routine/273 and w8-routine/274 already passed on production, so this milestone reuses them.
- **Evidence:** no `docs/render-artifacts` capture exists for the default-variables row, while the env-var, secret-file and env-group rows each have one; w8-routine/272 moved to `done/` with its production acceptance "Still owed" (`.pm/w8-routine/done/272.md:48`); ADR018's `PORT` row says of w8-routine/202 "Operator deployment and hosted acceptance remain pending".
- **Goal linkage:** ADR008 Render parity first; ADR018's ✅ backed by evidence rather than by unit, kind and local-build checks alone.
- **Expected outcome:** a committed matrix that any later default-variable change can be checked against, and two owed acceptance checks closed.
- **Why now:** default-variable changes shipped between 2026-11-11 and 2026-11-14 (w8-routine/256, w8-routine/272, w8-routine/273, w8-routine/274, w4/386, w21/076), and w32/m424 adds three more. Run it after w32/m424's code is on production so the capture sees those three; if m424 is still waiting on its production pin, mark those cells pending rather than waiting.
- **Render parity:** omitted: a verification milestone whose fixes are runtime-environment only. If t004 changes a REST, GraphQL, MCP or dashboard surface, add the Render parity task with `/pm add-task`.

## Triage (2026-11-17, `/loopx w32`)

**Work now; the m424 cells wait.** The production pin is `55c120858af0` (`9c79201b4`), which does not contain w32/m424's `f1cdd052b`. The next batched deploy builds main only once that pin is 6 h old (`deploy.yml`, ~13:47Z), or on a dispatch. Between `55c120858af0` and `main` only `f1cdd052b` touches `lego/types/renderenv`, `lego/operator/internal/build` or `lego/operator/internal/controller`, so the capture differs only in the cells m424 changes: Python's `GUNICORN_CMD_ARGS` and Ruby's `PASSENGER_PORT` and `GEM_PATH`. As this README's Why-now says, those cells are captured as the current pin has them and marked pending. Every other cell, w8-routine/272's owed acceptance and w8-routine/202's are not gated, so t001–t006 run now. The pending cells are filled from m424's own production walk (t007 there checks exactly those three on production), and this milestone's closeout waits for it.

## Capture plan (t001)

**Probe.** [`examples/default-env-probe`](../../../../examples/default-env-probe/README.md): `probe.sh` prints, by name only, the 43 variables render.com/docs/environment-variables lists (15 for every runtime; Elixir 2, Go 2, Node 2, Python 5, Ruby 13, Rust 4) plus `PORT`, as `DEFAULT_ENV <phase> NAME=value` or `… NAME unset`. It runs first in each build command and each start command, so a fixture prints the whole list in both phases, and a runtime's variables showing up on another runtime would show too. None of the names is a secret, and the fixtures set no variables of their own (the Elixir one's throwaway `SECRET_KEY_BASE` is never printed).

**Fixtures** (`bex-canary`, prefix `qa-20261117-m425-`, Auto-Deploy off, free where the type allows):

| Fixture | Source | Type | Captures |
| --- | --- | --- | --- |
| `node` | native Node | web (free) | every-runtime and Node cells, build and runtime; w8-routine/202 (listens on 3000, `PORT` stays 10000) |
| `py` | native Python | web (free) | Python cells (`GUNICORN_CMD_ARGS` pending m424) |
| `rb` | native Ruby | web (free) | Ruby cells (`PASSENGER_PORT`, `GEM_PATH` pending m424) |
| `go` | native Go | web (free) | Go cells |
| `rs` | native Rust | web (free) | Rust cells (w8-routine/273 reused for a service's own `ROCKET_PORT`) |
| `ex` | native Elixir, `render-examples/phoenix_hello` | web (free) | Elixir cells; w8-routine/272: `node()` long by default, short with the service's `RELEASE_DISTRIBUTION=sname` |
| `dk` | Dockerfile | web (free) | which defaults reach a Docker build as build args, and the container's runtime set |
| `img` | prebuilt `busybox:1.37.0` | web (free) | runtime set of an image service (no build) |
| `ps` | native Node | private (starter) | the type cells for `pserv` |
| `wk` | native Node | worker (starter) | the type cells for `worker` |
| `cr` | native Node | cron (starter, one triggered run) | the type cells for `cron` |
| `st` | native static build | static (free) | the type cells for `static` (build only) |

**Cells.** Each variable × phase (build, runtime) for every fixture. The every-runtime set is compared on all twelve; a runtime's own defaults on its web fixture and, for Node, on the private, worker, cron and static fixtures too. A type-dependent variable (`RENDER_SERVICE_TYPE`, `RENDER_EXTERNAL_HOSTNAME`/`_URL`, `RENDER_DISCOVERY_SERVICE`, `RENDER_WEB_CONCURRENCY`, `WEB_CONCURRENCY`, `PORT`) is compared across the five types. Reused rather than redone: w8-routine/273 (a service's own `ROCKET_PORT` wins, sweep `81af`) and w8-routine/274 (Python's virtualenv, sweep `11ae`).

**Read back** with `GET /v1/logs?resource=<id>&type=build|app&text=DEFAULT_ENV` as the QA user; Elixir's `node()` with `bin/phoenix_hello rpc` in the instance (`kubectl exec` on the control plane). Every fixture is deleted afterwards with a by-id `GET` 404.

## Capture (t002–t004, 2026-11-17)

Recorded in [default-env-live.md](../../../../docs/render-artifacts/default-env-live.md): pin `55c120858af0`, 09:23–09:42 UTC, twelve fixtures, all deleted with by-id `GET` 404.

- **DoD 1:** every cell is ✅, — with a reason, ✖ `NODE_MODULES_CACHE` (w8-routine/m161), or ⏳ for the three cells w32/m424 changes: Python's `GUNICORN_CMD_ARGS` read `--preload --access-logfile -`, and Ruby's `PASSENGER_PORT` and `GEM_PATH` were unset on this pin. No runtime's defaults reached another runtime, and the Docker build saw every declared default as a build arg.
- **DoD 2:** w8-routine/272 passes (long `node()` by default, `phoenix_hello@<pod>` with the service's `RELEASE_DISTRIBUTION=sname`). w8-routine/202 passes again (a Node process on 3000 went live on 3000 with `PORT=10000`). Both are recorded in ADR018.
- **DoD 3:** Rust's own `ROCKET_PORT` (w8-routine/273) and the Python virtualenv (w8-routine/274) cite their production checks.
- **DoD 4:** ADR018's default-variables row links the capture.
- **DoD 5:** every fixture is deleted (`GET` 404).
- **Found on the way:** port detection adopts a Phoenix release's `epmd` (4369) on the Free plan, so the service answers 502: w32/037.

## Blocked (2026-11-17)

**Release gate (clears by itself; no decision needed).** Only the three ⏳ cells remain, and they wait for the pin that carries w32/m424's `f1cdd052b`. Production runs the operator image of the newest `chore(deploy): pin platform images to <sha>` commit on `main`; that was `55c120858af0` here, which does not contain it. Check:

```bash
git fetch origin main
pin=$(git log origin/main --grep='^chore(deploy): pin platform images to' -1 --format=%s | sed -E 's/.*images to ([0-9a-f]+).*/\1/')
git merge-base --is-ancestor f1cdd052b "$pin" && echo "pinned: fill the three cells"
```

Then [t007](done/t007.md) reads the three variables on production: reuse w32/m424 t007's walk if it already recorded them, or recreate the `py` and `rb` fixtures from [`examples/default-env-probe`](../../../../examples/default-env-probe/README.md) as the QA user and read `GUNICORN_CMD_ARGS`, `PASSENGER_PORT` and `GEM_PATH` at build and runtime (expected: Render's values, with `--bind=0.0.0.0:10000`). It replaces the ⏳ cells in `default-env-live.md` and the sentence about them in ADR018's default-variables row, deletes the fixtures (by-id `GET` 404) and closes the milestone.

## Unblocked (2026-11-17)

**Source:** verified evidence (`/pm unblock`, `/loopx w32` worker). **Affected:** t007. **Finding:** the release gate cleared. The newest pin commit on `main` is `336b647b1 chore(deploy): pin platform images to 6984548a30f8` (10:34 UTC), and `git merge-base --is-ancestor f1cdd052b 6984548a30f8` succeeds. w32/m424's worker recorded that from 10:38:43 UTC production's `bex-controller-manager` (the build Job's native resolver) and `bex-api` ran that pin's `ghcr.io/bex-co/bex-operator@sha256:4b03796361d1…`, and its walk read the three variables this milestone left ⏳ on its own `py` and `rb` probe fixtures, at build and at runtime (w32/m424 README § Walk). That is what t007 asks for: the same probe, both phases, Render's values, fixtures deleted with by-id `GET` 404. w32/m424 itself stays parked on w32/038 (Passenger Standalone cannot start on native Ruby), which does not touch these environment values. **Remaining gates:** none. **Next:** t007 fills the three cells from that walk, updates ADR018's sentence about them, and closes the milestone.

## Closeout (t007, 2026-11-17)

Production pin `6984548a30f8` (`336b647b1`), which contains `f1cdd052b`. From 10:38:43 UTC `bex-controller-manager` and `bex-api` ran `ghcr.io/bex-co/bex-operator@sha256:4b03796361d1…`, and the build Jobs resolved their native runtime on that digest (w32/m424 § Unblocked).

- **DoD 1 holds.** The three ⏳ cells come from w32/m424's production walk on that pin (w32/m424 README § Walk), read 10:45–10:47 UTC in `bex-canary` as the QA user from two fresh fixtures of this milestone's probe: `py` (`srv-dbu2uug4f0dc73876r30`, native Python) and `rb` (`srv-dbu2uuo4f0dc73876r50`, native Ruby 3.4.12), both free web services building `bex-co/bex` `main`, root directory `examples/default-env-probe` (unchanged since `c0cb02045`), start command `sh probe.sh runtime && exec perl serve.pl`. Python's `GUNICORN_CMD_ARGS` read `--preload --access-logfile - --bind=0.0.0.0:10000`, and Ruby's `PASSENGER_PORT` and `GEM_PATH` read `10000` and `/opt/render/project/.gems`, each at build and at runtime, as Render's page says. `py` read `PASSENGER_PORT` and `GEM_PATH` unset, and `rb` read `GUNICORN_CMD_ARGS` unset. The cells in [default-env-live.md](../../../../docs/render-artifacts/default-env-live.md) now read ✅ ✅, with that pin and the fixture ids in its header, and its legend has no ⏳ left. Every other cell stands from the capture on `55c120858af0`: only `f1cdd052b` touched the default variables between the two pins (§ Triage), and it scopes the three to native Python and Ruby (`NativeServingPortEnv`, `lego/operator/internal/build/native.go`).
- **DoD 2–4** hold as recorded in § Capture. ADR018's default-variables row now says the three were read on `6984548a30f8`, with their values, instead of "filled in from w32/m424's production walk".
- **DoD 5 holds.** This milestone's twelve fixtures were deleted at 09:42 UTC, and w32/m424's `py` and `rb` at 11:00 UTC, each with by-id `GET` `404`.
- No fixture was recreated for t007: w32/m424's walk already read exactly these three variables with this probe, in both phases, on the pin that carries the change.
