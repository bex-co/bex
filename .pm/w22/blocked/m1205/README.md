# w22 · m1205 — A CloudNativePG operator roll moves a 0.1-CPU instance's manager on the first try: the instance reads the new binary under a deadline of its own, not the status server's 20 s

**Worker:** worker22 **Goal:** bex's CloudNativePG build gives the instance manager's `PUT /update` a read deadline long enough for an instance at 100m CPU, kept busy by its own PostgreSQL, to receive the whole 63 MiB manager. Every later operator roll then moves each `free` and `basic-256mb` instance in place on its first try, where `bex.5`'s roll took up to ten tries and 16 minutes. **Status:** blocked (t001–t005, t007, t008 done; `bex.6` pinned by `c20aaafbc9` and every production instance moved to it on 2026-12-16 with no PostgreSQL restart; t006 waits for the first CloudNativePG image change after `bex.6`, date gate: 2027-01-15)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Patch 0005: `updateInstanceManager` sets its own read deadline once the operator is authenticated, and every other endpoint keeps the server's 20 s; the tests fail against 1.30.1's handler — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A local cluster reproduces the failed move on the release's 20 s, then shows an instance running the patched manager take a new binary on the first try at 100m CPU — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Publish build `bex.6`, qualify it as a candidate on both architectures, and pin it — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Offer the change upstream: its own branch on `bex-co/cloudnative-pg` against upstream `main`, apart from 0004's, and the user's DCO step as its own note — **DONE** | 30m | t001 |
| [t005](done/t005.md) | Production: every instance moves to `bex.6`'s manager with no PostgreSQL restart (the 100m instances still read it under `bex.5`'s 20 s) — **DONE** | 45m | t003 |
| [t006](t006.md) | Production: the next CloudNativePG image change after `bex.6` moves every `free` and `basic-256mb` instance with no `InstanceManagerUpgradeFailed` — **BLOCKED** (no CloudNativePG image change after `bex.6` is planned; date gate: 2027-01-15) | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t004, t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t004, t006 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, ~6h10m**.

## Definition of done

1. `deploy/cnpg-operator/patches/0005-*.patch` applies to v1.30.1 after `0001`–`0004`. The package's tests run the status server over TLS with the operator's client:
   - a `PUT /update` whose body arrives over more than 20 s is read whole, and the binary the handler receives matches what was sent;
   - the same request fails at 20 s with 1.30.1's handler restored;
   - every other endpoint still ends a slow body at 20 s, and so does a `PUT /update` that `withOperatorAuth` refuses.

   The Dockerfile runs that package's tests, and the image build passes.

2. On a local cluster with in-place manager updates on, a one-instance Cluster limited to 100m CPU and kept busy by its own PostgreSQL:
   - logs at least one `InstanceManagerUpgradeFailed` (`i/o timeout`) when it moves between two builds that both carry the release's 20 s;
   - running `bex.6`'s manager, logs `InstanceManagerUpgraded` on the first try, with no `InstanceManagerUpgradeFailed`, when it moves to another build;
   - restarts PostgreSQL in neither move.
3. `cnpg-operator-qualify.yml` passes with `operator=candidate` on `bex.6` on arm64 and amd64. `deploy/gitops/base/cnpg-operator.yaml`, `scripts/gitops-validate.sh`, `qualificationCNPGImage` and ADR092 § The CloudNativePG build name `bex.6` and patch 0005.
4. On production, every instance runs `bex.6`'s manager with no PostgreSQL restart. The first CloudNativePG image change after that moves every `free` and `basic-256mb` instance with no `InstanceManagerUpgradeFailed` event.
5. The upstream branch exists, apart from 0004's, and the user's step to open its issue and DCO-signed pull request is on the board as its own item.

## Decision (2026-12-16, `/loopx w22`, from w22/100's evidence and CloudNativePG v1.30.1 `2a35abb46`)

- **The instance's server deadline is the only limit.** The operator sends the binary with no client timeout: `UpgradeInstanceManager` sets `noRequestTimeout` (`pkg/management/postgres/webserver/client/remote/instance.go:281`). The instance's `http.Server` has `ReadTimeout: DefaultReadTimeout` (`pkg/management/postgres/webserver/remote.go:189`), 20 s (`webserver.go:35`), and it covers the whole body.
  - `upgrade.FromReader` copies the body through a hash into a temp file (`pkg/management/upgrade/upgrade.go:141`). It wraps a failure as `while reading new instance manager binary` (`upgrade.go:79`), production's message.
  - v1.30.3, v1.31.0 and `main` are unchanged (`remote.go:191`, `webserver.go:35`, read 2026-12-16).
- **Set the deadline in the handler.** `http.NewResponseController(w).SetReadDeadline` in `updateInstanceManager` (`remote.go:375`) runs after `withOperatorAuth` accepts the request and after the method and already-upgrading checks. Only an authenticated operator's `PUT` gets the longer deadline, and every other request keeps the 20 s.
  - **A bound, not none:** a stalled operator connection must still end. t001 picks a fixed value in minutes and writes why in the patch body. t002 measures how long the read takes at 100m CPU, and the value must be at least five times that, or t001 changes it before the build (t003).
  - **Make sure the deadline reaches the connection.** `SetReadDeadline` returns `http.ErrNotSupported` when a wrapper hides the writer. Over TLS, Go's server may speak HTTP/2, where the deadline applies per stream. The tests use TLS and the operator's own client, so they run the protocol production uses.
- **The roll to `bex.6` is itself still slow.** The server that reads the new binary is the instance's running manager. During t005 the 100m instances run `bex.5`'s manager, so they read `bex.6` under the 20 s and may retry as they did on 2026-12-15. The patch pays off from the roll after it. So t002 tests the patched server by moving away from `bex.6`, and t006 reads the next roll. Nothing on the operator side can help a manager that is already running: the operator has no timeout to lift, and the instance's CPU is the bottleneck.
- **t006 reads a roll that has its own reason**, such as a version bump, another patch, or 0004 dropped once a release carries it. No such change is on the board on 2026-12-16. t002 already shows the mechanism, and every roll moves every production instance. So if no such roll is due once t005 is done, the milestone parks with that gate instead of building and rolling an image only to test this.
- **Kept apart from 0004.** Patch 0005 gets its own upstream branch and its own note. [w22/099](../099.md)'s branch and the user's DCO step for it stay as they are.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/100](../../done/100.md), found by [w22/m1199](../../done/m1199/README.md) t004 on 2026-12-15. During the `bex.5` roll, production logged 21 `InstanceManagerUpgradeFailed` events from 19:49:30Z to 20:04:00Z, all on the four `basic-256mb` instances (100m CPU limit). They failed 2, 4, 5 and 10 times with `while reading new instance manager binary: … i/o timeout`, and the last moved at 20:04:40Z. The ten larger instances moved within 6 s on the first try. The last instance's `postgres` container used 99m of its 100m at 19:59Z. PostgreSQL did not restart, and bex's Database stayed `Ready`.
- **Goal linkage:** pillars 1, 2 and 4 ([ADR008](../../../../docs/ADR008-vision.md)). Managed Postgres is a Render-compatible resource that agents create and deploy against. Every CloudNativePG change bex ships reaches each database through this in-place move, so the move has to work on the smallest plans too.
- **Expected outcome:** every later roll (a bex build, a version bump) moves each `free` and `basic-256mb` instance on its first try. Today each failed try sends 63 MiB again and spends CPU the instance's own PostgreSQL needs. An instance that kept losing would stay on the old manager, and after a version bump that means an old release's manager under a new operator. Free databases get the same 100m (`lego/types/tiers/tiers.yaml:119-121`), so the number of affected instances grows with sign-ups.
- **Why now:** CloudNativePG rolls keep coming (`bex.1` to `bex.5` since w21/m606, with a version bump ahead). Each one meets the 20 s on every 0.1-CPU instance. The item's own size also makes it a milestone: a patch, a local reproduction, a build and its qualification, a pin, an upstream branch with the user's DCO step, and two production rolls are more than an hour across more than one task.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. Tenants see no restart either way (m1199 t004).
- **Restarts:** the pin rolls the CloudNativePG operator Deployment. With `ENABLE_INSTANCE_MANAGER_INPLACE_UPDATES`, the operator then swaps each instance's manager in place, as `bex.1`, `bex.4` and `bex.5` did with no PostgreSQL restart (ADR092 § The CloudNativePG build, Adoption). The change is in the instance's status server, not the Cluster reconcile, so no failover test is needed. If one is run, it uses a disposable HA database in `bex-canary` only, deleted afterwards with its cost recorded.

## Record (2026-12-16, `/loopx w22`)

- **Definition of done 1 holds:** patch 0005 applies after `0001`–`0004`, its 8 specs run the real mux over TLS against the operator's client, the 22 s body fails at 20 s with 1.30.1's handler, and the Dockerfile tests the package ([t001](done/t001.md), shipped in `f8008b630c`).
- **Point 2 holds at 20m CPU, not 100m.** On this machine's arm64 cores a 100m instance at its limit read the binary in 1.7 s, so the release moved it on the first try. As t002's steps allow, the limit went down to 20m with 40 clients. There the release failed ten tries in a row, and `bex.6`'s manager read the next binary in 20.3 and 22.0 s on the first try, with no PostgreSQL restart ([t002](done/t002.md)).
- **Point 3 holds:** build run 49744630067 and candidate qualification run 49745559835 passed on both architectures, and `c20aaafbc9` pins `bex.6` in all four places ([t003](done/t003.md)).
- **Point 4's first half holds:** every production instance moved to `bex.6`'s manager with no PostgreSQL restart. The four `basic-256mb` instances failed 0, 1, 1 and 12 times under `bex.5`'s 20 s, as the Decision expected ([t005](done/t005.md)). Its second half is t006, parked.
- **Point 5 holds:** `bex-co/cloudnative-pg@bex/read-update-body-under-its-own-deadline` and [w22/103](../103.md) ([t004](done/t004.md)).
- t007 and t008 ran before t006 because t006 changes no code.
