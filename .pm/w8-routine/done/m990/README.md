# w8-routine · m990 — A request to a suspended sandbox's public URL wakes it and is forwarded once the app listens, as on Render since 2026-12-23

**Worker:** worker8 **Goal:** the first request to an exposed port of a `suspended` `/v1/sandboxes` sandbox resumes the sandbox, through the same billing gate, group admission and resume stamps as wake-on-exec. The edge holds that request through `resuming` and forwards it once the sandbox runs and the port accepts a connection, within a bound. A held port, a hidden port, an agent session's sandbox and a terminated sandbox answer as today. A request to a running sandbox still never moves its idle deadline. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The ledgers record Render's 2026-12-23 contract in a changelog row, the re-read `sandboxes-creating` row and ADR104's ports contract — **DONE** | 30m | — |
| [t002](done/t002.md) | bex-api's resolve verb wakes a suspended sandbox's exposed port once, spaced like wake-on-exec, and answers it as resuming — **DONE** | 1h30m | — |
| [t003](done/t003.md) | The edge holds a request through the wake and forwards it once the port accepts a connection, within a bound — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | ADR104, ADR014 and the MCP expose tool say a URL request wakes a suspended sandbox, and that serving the woken request needs D5's checkpoint — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Production walk of the note's repro, a request forwarded once a server starts during the hold, and the controls — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 6h**.

## Definition of done

On production, in `bex-canary` as the QA user, with disposable sandboxes on the default plan only:

1. The note's repro: after `bex sandboxes suspend <sbx> --wait`, the first `curl https://<sbx>--8080.onbex.co/` makes `bex sandboxes list -o json` read `resuming`, then `running`. Today it answers `503 This sandbox is not running.` at once and the sandbox stays `suspended`.
2. A request held through the wake is forwarded: with a `curl` to the suspended sandbox's URL in flight, a `bex sandboxes exec` that starts a server on `0.0.0.0:8080` inside the bound gets that same `curl` a `200` with the server's body. With nothing started, the `curl` gets the no-listener `502` once the bound passes.
3. Controls. A running sandbox's URL, fetched every 10 s, does not keep it awake: it idle-suspends at its idle timeout after its last exec. A `bex sandboxes ports hide` port answers `404` while the sandbox is suspended, and the sandbox stays `suspended`. A terminated sandbox's URL answers `404`.
4. A sandbox woken by its URL restarts its idle window once, at the wake, as every other resume does. It stays `running` for its idle timeout after the wake, then idle-suspends when nothing else touched it.
5. Unit tests cover the rest. A resolve of a suspended sandbox's exposed port issues one resume, not one per concurrent resolve or per re-ask inside `resumeRetryInterval`. A held port, a hidden port, a billing refusal and a full group wake nothing and answer as today. The edge forwards a held request once the target serves and the port accepts a connection, and answers the bound's answer past it. Each of these tests fails with its half of the change reverted.
6. ADR104 § Ports and public URLs, ADR014's wake-on-exec section, the MCP `expose_sandbox_port` description, the `sandboxes-creating` row of `docs/render-artifacts/docs-pages.md` and a 2026-12-23 row of `docs/render-artifacts/render-changelog.md` say a URL request wakes a suspended sandbox. ADR104 also says that serving the woken request needs D5's checkpoint.

## Production walk (t005, 2026-12-24, pin `5582f3d1acad`)

In `bex-canary` as the QA user, with the isolated CLI built from `49b8e30336` (Render CLI v2.46.1). The pin did not move during the walk (18:22–18:31 UTC). The server was a Node script on `0.0.0.0:8080` in `$HOME`, started with `nohup` through `bex sandboxes exec`. Times are UTC.

- **DoD 1 holds.** Sandbox A (idle timeout 300 s) served `200` in 0.72 s, then `suspend --wait` returned `suspended` in 3.3 s. A `curl` at 18:22:48.8 made `bex sandboxes list -o json` read `resuming` at 18:22:50.5 and `running` at 18:22:53.1. The wake recorded `RESUMING` with trigger `CONNECTION` at 18:22:49.4. Nothing restarted the server, because bex keeps files and not processes (ADR104 D5), so that `curl` got the no-listener `502` (`Nothing in the sandbox answered on this port. …`) at 20.65 s, the 20 s bound. Before the change it got `503 This sandbox is not running.` at once, and the sandbox stayed `suspended`.
- **DoD 2 holds.** A `curl` to idle-suspended A at 18:28:42.5 was held. A `bex sandboxes exec` at 18:28:44.5 started the server and returned in 1.9 s, and the same `curl` got `200` with `m990 walk server pid 22 up 1s` at 4.88 s. The events list one `RESUMING` (`CONNECTION`, 18:28:43.1): the exec found the sandbox resuming and issued no second resume. After another `suspend --wait` (2.1 s), a `curl` at 18:28:57.8 with nothing started read `resuming` at 18:28:59.4 and `running` at 18:29:06.0, and got the no-listener `502` at 20.76 s.
- **DoD 3 holds.** Sandbox B (idle timeout 300 s) ran the server, and its last exec returned at 18:23:37.8. 30 `curl`s about 10.5 s apart, from 18:23:41 to 18:28:47, all got `200`, with the server's uptime rising from 2 s to 309 s. `GET /v1/sandboxes/{id}` read `suspending` at 18:28:57.2, so the idle suspend came 309–319 s after the last exec. The loop checked the status before each `curl`, so no request reached the suspended URL. `bex sandboxes ports hide <B> 8080` on suspended B, then a `curl` at 18:29:29, got `404 Not Found` in 0.52 s, and `list` and `GET` still read `suspended` at 18:29:33, 18:29:34 and 18:29:46. After `bex sandboxes stop`, `GET` read `terminated` for A and B, and both URLs got `404 Not Found` (18:31:06–07).
- **DoD 4 holds.** After A's URL wake at 18:22:49.4, with no exec after it, `GET` every 5 s read `running` until 18:27:54 and `suspended` at 18:27:59.6. The sweeper's `SUSPENDING` (`IDLE_TIMEOUT`) came at 18:27:56.2, 306.9 s after the wake, which is inside one 30 s sweep after the idle timeout. The window ran from the wake and not from the last exec: 18:22:24.5 + 300 s would have suspended it at 18:27:24.
- **Lifecycle trigger (step 5).** Each of the three URL wakes recorded `RESUMING`, then `READY` ("Resumed"), both with trigger `CONNECTION`. bex's dashboard labels `CONNECTION` "New command or file transfer" (`docs/render-artifacts/sandbox-groups.md:28`). t006 checks the label against Render.
- **Fixtures.** Both were terminated (`GET` reads `terminated`, and `list` no longer shows them):
  - A, `sbx-dcmm5kkabnpc73btreu0` (disposable), `1c-2g`, 18:22:10–18:30:51, 9 minutes;
  - B, `sbx-dcmm66p03uos73bl9cig` (disposable), `1c-2g`, 18:23:23–18:30:52, 8 minutes.
- **Cost and cleanup.** At bex's list price ($0.084 a vCPU-hour, $0.0133 a GB-hour, so $0.11 an hour for `1c-2g`), the 17 minutes cost at most $0.03, counting suspended time as running. The CLI logged out, and both Kratos cookie jars were logged out and deleted.

## Unblocked (2026-12-24)

- **Finding.** The gate cleared by itself: production's pin `5582f3d1acad` (`a080e26fbd chore(deploy): pin platform images to 5582f3d1acad`, 2026-12-24 17:30 UTC) carries `bb7c9b6e8a` (`git merge-base --is-ancestor bb7c9b6e8a 5582f3d1acad` exits 0). Source: verified evidence, no user decision needed.
- **Next.** t005 walks DoD 1–4 in `bex-canary` as the QA user on disposable default-plan sandboxes, terminating each afterwards. Then t006 to t009, with t008 still owing the real-store idle-window and exec-plus-URL tests.

## Parked (2026-12-24)

- **Shipped.** t001 in `ebb2ac4a24`: the ledger rows and ADR104's quote of Render's new rule. t002–t004 in `bb7c9b6e8a`: bex-api's resolve wakes a suspended sandbox's exposed port when a request's resolve asks with `?wake=1`, the edge holds the request for up to 20 s and forwards it once the port accepts, and ADR104, ADR014, ADR018's ports row, the ledgers and the MCP expose text say so. Each task's `done/` file records its choices and tests.
- **The gate.** The production walk (t005) needs a pin that carries `bb7c9b6e8a`. bex-api and the edge ship in one manager image, so one pin carries both.
- **Next, once it clears.** t005 walks DoD 1–4 in `bex-canary`. t006 checks the surfaces against Render, then t007, t008 and t009 run. `/simplify` already ran over t002–t004's diff, and it replaced a hand-rolled wake memo with `core.TTLCache`. So t007 covers what t006 changes. t008 still owes the real-store tests its file names: the idle window and the sweeper against Postgres, and a resolve and an exec waking one sandbox at once. t002 already added one real-store test, `TestPortWakeIsHeldToTheLimit`.
- **Filed.** [w8-routine/495](../../495.md): Render's lifecycle events split `trigger` from a new `source` field, found while choosing the URL wake's trigger.

## Findings from triage (2026-12-24, `776464b974`)

**The premise holds on `origin/main` and on production's pin `9041f9a5e17a`.**

- `resolvePort` returns a target with no address for every status but `running` (`lego/backend/internal/sandbox/ports.go:112`). Its header comment still quotes Render's old "do not … resume a suspended sandbox" (`ports.go:43-45`).
- The edge answers such a target `503 This sandbox is not running.` (`lego/backend/internal/sandboxports/proxy.go:150`).
- Two tests pin the old rule: `TestResolvePortGivesNoAddressUnlessTheSandboxRuns` (`sandbox/ports_test.go:375`) and `TestProxySuspendedIs503UntilResume` (`sandboxports/proxy_test.go:291`).
- The user-facing text says the same. ADR104 says so at `docs/ADR104-sandbox-render-parity.md:756-757` and `:769-770`, and so does the MCP tool `expose_sandbox_port` ("requests to it never resume the sandbox or reset its idle timeout", `sandbox/exposed_ports_surfaces.go:169`).
- No commit since the note was filed (`23654b1e16`) touches these. `776464b974` changes only `sandbox/graphql.go`'s list limit.

**Render (quoted in [w8-routine/493](../493.md), read 2026-12-24).**

- The changelog of 2026-12-23 says: "Wake a suspended sandbox with a request to its public URL. Render automatically resumes the sandbox and forwards the request once your app is listening on the exposed port."
- render.com/docs/sandboxes-creating adds "Sending a request to one of the sandbox's public URLs" to the three things that resume a suspended sandbox within 30 days, and keeps "Requests to a running sandbox's public URLs do not reset its idle timeout."
- Render does not say how long it holds the request, what a visitor gets when the app never listens, or which lifecycle trigger such a resume records.

**The wake has to restart the idle window, which revises the note's "never records activity".**

- Every resume bex issues today restarts the idle window. The explicit verb touches activity after it resumes ("A resumed sandbox restarts its runtime timeout and its idle window", `sandbox/service.go:2438`). Wake-on-exec touches it before it resumes (`ensureRunning`, `sandbox/idle.go:275`).
- A URL wake that touched nothing would leave an idle-suspended sandbox's `last_activity_at` older than its idle window. The idle sweep runs every 30 s (`IdleSweepInterval`, `idle.go:54`), and `ClaimSandboxIdleSuspend` (`store/sandbox_activity.go:49`) would claim the sandbox again on its next pass, before an app could start listening.
- So t002 touches activity once, at the wake it issues, as the explicit verb does. A request to a running sandbox, forwarded or held, still touches nothing. Render's sentence is about running sandboxes, so the `untouchedActivity` fixture (`ports_test.go:128`) keeps holding for them.

**The resolve is stateless, so the wake needs spacing of its own.**

- The edge re-asks a port every 2 s per replica, with two replicas (`sandboxhost.WatchInterval`, `CacheTTL`). While OpenSandbox still reads `Paused` after a resume call (a lagging controller), each re-ask would issue another resume.
- `ensureRunning` spaces its retries by `resumeRetryInterval`, 10 s (`idle.go:68`), inside one request. The resolve can read the same spacing from `bex.co/resumed-at` (`metadataResumedAt`, `sandbox/lifetime.go:101`), which `beforeResume` stamps ahead of every resume. OpenSandbox's 409 already covers two resumes at once (`resumeForActivity`, `idle.go:364`).
- The resume must outlive the edge's request. A visitor who hangs up must not leave a group slot or a stamp half-applied: `admitResume` undoes its admission on failure, and slot writes already run on `context.WithoutCancel` (`sandbox/admission.go:291`).

**The edge holds, and `Held` is already taken.**

- `Target.Held` and the metric result `held` mean an operator's hold (w22/m938, `sandboxports/metrics.go:45`). The new wait needs another name, for example `waking`.
- The edge's ceiling of open requests (`admit`, `proxy.go:211`) already counts a request from its first byte, so held requests are bounded like open ones.
- bex-api and the edge ship in one manager image, but their replicas roll apart. An edge should wait only for an answer that says a wake is under way (`resuming`), never for a plain `suspended`, so a new edge in front of an old bex-api answers today's 503 at once. An old edge in front of a new bex-api answers 503 while the sandbox wakes, which is harmless.

**Choices the worker makes, and reports under `decisions:`.**

- **The hold's bound, and what answers past it.** bex's MCP exec waits 20 s for a resume (`defaultResumeWait`, `idle.go:76`), and its REST exec waits up to 10 minutes, because a rootfs-snapshot resume can take that long (`LongResumeWait`, `idle.go:81`). Production's exec resumed the note's sandbox in 4.2 s. Render names no bound. Past the bound, a sandbox that runs but has no listener answers the no-listener `502`, and one still not running answers today's `503`.
- **The wake restarts the idle window once** (above). The alternative, waking without a touch, gets the sandbox suspended again within 30 s.
- **The lifecycle trigger of a URL wake.** `resumeForActivity` records `CONNECTION`, which the dashboard shows as "New command or file transfer" (`docs/render-artifacts/sandbox-groups.md:28`). Read Render's current GraphQL `trigger` enum and dashboard label before keeping it or adding a value.
- **Whether `suspending` is held.** A pause in flight cannot be resumed until it settles, and wake-on-exec waits for it. The edge can hold it too, and wake the sandbox on the re-ask that reads `suspended`.

**Not tasked here.**

- Running the app again after the wake. bex's suspend keeps files and not processes ([ADR104 D5](../../../../docs/ADR104-sandbox-render-parity.md#d5--the-main-substrate-divergence-memory-and-processes)), so a woken bex sandbox listens on nothing until something starts its server. A held request then ends at the bound unless an exec starts one in time, which DoD line 2 uses. The wake is still Render's documented behavior and does not wait on D5 ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)).
- Render's answer outside the 30-day window. bex reaps a suspended sandbox at 30 days (`suspendedRetention`, `lifetime.go:106`), and its URL then answers `404`, as for any unknown sandbox.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/493](../493.md) on 2026-12-24 by `/loopx w8-routine`. Routine `cli-qa` sweep 990b filed it that day, on production pin `9041f9a5e17a` in `bex-canary`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for sandbox ports ([ADR104 § Ports and public URLs](../../../../docs/ADR104-sandbox-render-parity.md#ports-and-public-urls-w22m937)), whose resume rules Render rewrote on 2026-12-23.
- **Expected outcome:** a preview server or webhook receiver in a suspended sandbox is woken by its first visitor, as on Render, instead of answering 503 until something runs a command in the sandbox. Once D5's checkpoint keeps processes, the woken request is served.
- **Why now:** Render documents the wake since 2026-12-23, and the Monday `render-changelog` job fails until the entry has a row (t001). Render parity is included because the change alters what every exposed sandbox URL answers, in every workspace, and what the MCP expose tool says.
