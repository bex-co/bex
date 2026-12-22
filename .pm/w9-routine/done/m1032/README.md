# w9-routine · m1032 — A cold miss streams to its clients while the cache fills, and the fill does not wait for the slowest client

**Worker:** worker9 **Goal:** a client of an uncached object gets its first byte as soon as the origin sends one, and the fill finishes at the origin's pace. **Status:** done (t001-t006 in `be32ae2dfd`, t008 in `af50a5df40`; t007's live check passed on production pin `8332ebf9be91` on 2026-12-15 for chunked and announced bodies)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce the cold-fill wait and pin it with a failing test — **DONE** | 30m | — |
| [t002](done/t002.md) | The fill runs at origin speed, whatever the first client does — **DONE** | 60m | t001 |
| [t003](done/t003.md) | A client reads the object while it is still being filled — **DONE** | 90m | t002 |
| [t004](done/t004.md) | Failure modes: origin abort, purge and over-cap mid-fill — **DONE** | 60m | t003 |
| [t008](done/t008.md) | An unannounced body fills at the origin's pace too — **DONE** | 2h | t004 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 20m | t005, t006, t008 |

## Definition of done

- On a cold miss the first client's first byte arrives with the origin's first chunk, and a slow client does not lengthen the fill.
- A failed or purged fill stores nothing and ends each reader's response detectably.
- `make test` passes in `lego/operator`, and the production check in t007 is recorded.

## Source + Goal linkage

- **Source:** w9-routine/m851's live check on production (2026-12-11): a cold fill gives no bytes until it ends, and a 34 s fill moved at the first client's download speed. Raised again in the end-of-run report of `/pmx them to w9-routine` (2026-12-12).
- **Goal linkage:** ADR008 Render parity first: Render's CDN streams a cache miss to the client; a cache that holds a response back until it is stored is slower than no cache for a large object.
- **Expected outcome:** large cached downloads start at once on a miss.
- **Why now:** w9-routine/m850 and m851 raised the object cap to 512 MiB, so the wait now grows with the object.
- **Render parity task omitted:** the change is the operator's edge-cache mechanism with no REST, GraphQL, MCP or dashboard surface.

## Unblock (2026-12-14)

- **Affected:** w9-routine/m1032 t007. **Source:** verified evidence, no user decision.
- **Finding:** production's newest pin, `chore(deploy): pin platform images to 1e958ae43ccf` (`857bab2e99`), carries `be32ae2dfd`: `git merge-base --is-ancestor be32ae2dfd 1e958ae43ccf` exits 0. Every `bex-system` Deployment runs `bex-operator@sha256:cdb61679c107…`, the digest that pin names. The gate `pin must carry be32ae2dfd` holds.
- **Next:** t007 measures a cold miss in `bex-canary` as the QA user with `loopx-w9-m1032-web` (disposable): time to first byte against time to last byte for a fast client and for a slow one, and whether the fill is stored at the origin's pace while the slow client still reads. It then deletes the service and closes the milestone if the definition of done holds.

## Production check (t007, 2026-12-14): announced bodies pass, unannounced bodies do not

- **Pin.** `1e958ae43ccf` (`857bab2e99`) carries `be32ae2dfd`. Both tier pods of the fixture ran `bex-operator@sha256:cdb61679c107…`, that pin's digest, with m851's bounds (4 GiB store, 512 MiB objects, 1 GiB fill budget).
- **Fixture.** As the QA user over REST, `loopx-w9-m1032-web` (disposable, `srv-dcg57nrh1jns73f8vfv0`) in `bex-canary`: a starter web service on `docker.io/traefik/whoami:v1.10.1` with `/whoami -verbose`, then `serviceDetails.cache.profile = origin-controlled-all`. whoami's `/data?size=300&unit=MB&attachment=true` sends 314,572,799 bytes with an announced `Content-Length`; without `attachment=true` it sends 314,572,800 bytes chunked. A `k=` query parameter gives each run a cold key. whoami logs each request when it has sent its last byte, so the app's log times when the origin finished. Each client was a Python `http.client` probe on a workstation timing the response header, the first body byte and the last byte; a slow client sleeps to hold 200 KiB/s. A `Range` probe for the last byte (`bytes=314572798-314572798`) is answered only once the fill has written it, so its answer times the fill's end.
- **Reference first-byte times** (workstation to `onbex.co`): a 600 MB announced pass-through (`DYNAMIC`) 0.54-0.58 s, a 1 KB `HIT` 0.53 s.

| run (300 MB, cold) | client | `CF-Cache-Status` | first byte | last byte | app requests |
| --- | --- | --- | --- | --- | --- |
| F, announced | fast leader | `MISS` | 0.53 s | 23.5 s (314,572,799 bytes) | 1, finished 3.6-4 s after the request |
| F | last-byte probe, +0.5 s | `HIT` 206 | 3.4 s | | 0 |
| S, announced | slow leader, 200 KiB/s | `MISS` | 0.63 s | stopped at 60 s with 12.2 MB | 1, finished 3.9 s after the request |
| S | last-byte probe, +1 s | `HIT` 206 | 3.0 s | | 0 |
| S | fast joiner, +2 s | `HIT`, `Age: 2` | 0.62 s | 21.4 s, whole body, same SHA-256 as F | 0 |
| S | fast client, +23.5 s | `HIT`, `Age: 20` | 0.59 s | | 0 |
| C, **chunked** | slow leader, 200 KiB/s | `MISS` | 0.55 s | stopped at 30 s with 6.0 MB | 1, ended when the leader left |
| C | fast joiner, +2 s | `MISS` | **28.2 s** | 54.8 s | 1 more, its own |

- **Announced bodies hold the definition of done.** A cold miss's first byte comes as fast as a pass-through's or a hit's. The fill finishes in about 4 s at the origin's pace whatever its clients do: a client reading 200 KiB/s had 12.2 MB when the fill was stored, a joiner got its first byte in 0.62 s and the whole body from one origin request, and the store held 600.0 MiB for F and S afterwards (kubelet `stats/summary`).
- **Unannounced bodies do not.** In the chunked run the fill moved at the slow leader's 200 KiB/s, the joiner waited 28.2 s for its first byte (until the leader left and its fill was dropped), and then fetched the body itself: two origin requests, nothing stored. This is the case w9-routine/m851 measured, which this milestone came from, and it is unchanged by `be32ae2dfd`: t003 streamed announced bodies only.
- **Cleanup.** `DELETE` 204, then `GET` 404; no pod, Deployment, Service or Ingress of the fixture was left within two minutes. The QA session was logged out (`--logout` ok, then 401), and the jar, state file and kubeconfig were deleted.

## Triage after t007 (2026-12-14)

**Work.** The definition of done ("a slow client does not lengthen the fill") fails on production for an unannounced body, the case this milestone came from, and no gate stands in the way: [t008](done/t008.md) makes an unannounced body fill at the origin's pace too. t007 runs the chunked case again once production carries it.

## t008 (2026-12-14): an unannounced body fills at the origin's pace

- **Leader.** In disk mode a cacheable, unannounced 200 to a plain GET leader is now a live fill (`startLive`): one goroutine writes the file at the origin's pace, and the leader reads it as it grows (`liveStream`), with no `Content-Length`, as the origin sent it. A ranged, HEAD, background or memory-mode leader keeps its old path.
- **Clients that collapse onto it** wait for its end, now at the origin's pace, and get the stored entry. The fill is not published to them while its length is unknown: past the cap they would have to share one origin connection at the slowest client's pace. Cloudflare holds waiters the same way: "The remaining requests wait for the first request to complete, after which the response is streamed to all waiting requests" ([default-cache-behavior](https://developers.cloudflare.com/cache/concepts/default-cache-behavior/), read 2026-12-14).
- **Past the cap or the budget** (`relayLive`): the waiters are released at once to fetch for themselves, as before; the leader reads the rest of the file, then the origin's remaining bytes through a pipe at its own pace, and nothing is stored. The file and its share of the budget go before the leader's response ends. A leader that leaves stops the relay and cancels the origin's request.
- **Tests** (`edgecache_stream_test.go`). The first two failed on `origin/main`, each mutant listed was killed, and the package passes under `-race`:

| case | test | fails without |
| --- | --- | --- |
| stored while the leader reads nothing; a joiner and a ranged joiner answered `HIT` from one origin request | `TestAnUnannouncedFillRunsAtTheOriginsPaceWhateverItsLeaderReads` | the change (the origin cannot send half the body) |
| past the cap, a waiter fetches for itself while the leader reads nothing; the leader gets the whole body | `TestAnUnannouncedBodyPastTheCapReleasesItsWaitersWhileItsLeaderReadsNothing` | the change; no release of waiters at overflow |
| over HTTP, the leader of a body past the cap gets a clean end, twice, two origin requests | `TestAnUnannouncedBodyPastTheCapEndsCleanlyForItsLeader` | ending the tail with an error |
| a leader leaving an endless body past the cap cancels the origin's request and frees file and budget | `TestALeaderLeavingAnUnannouncedFillPastTheCapEndsIt` | a relay that ignores a leader that left |
| an origin cut mid-body, within and past the cap, resets the leader and leaves nothing | `TestAnOriginThatClosesMidUnannouncedFillResetsItsLeader` | (guards the new path) |
| a purge during the fill lets the leader finish and stores nothing | `TestAPurgeDuringAnUnannouncedFillLetsItsLeaderFinishAndStoresNothing` | (guards the new path) |

- **Simplify.** `/simplify` over the diff: `fill.Write` uses the new `fits` (cap and budget), `entryHeader` serves both `writeEntryFrom` and `streamLive`, and the failed-fill branch closes the tail in one call.
- **Docs.** ADR004 § Edge caching, Capacity, gains "Streamed fills (w9-routine/m1032)", with this check's production figures.

## Parked (2026-12-14)

t008 shipped in `af50a5df40`. t007 waits for a production pin carrying it, then repeats run C on a fresh disposable service: a chunked 300 MB cold miss with a 200 KiB/s leader and a joiner 2 s later. It passes when the joiner's first byte comes in seconds, at the fill's end, from one origin request while the leader is still reading, and runs F and S still pass.

## Unblock (2026-12-15, after t008)

- **Affected:** w9-routine/m1032 t007. **Source:** verified evidence, no user decision.
- **Finding:** production's newest pin, `chore(deploy): pin platform images to 8332ebf9be91` (`24477b2f38`), carries `af50a5df40`: `git merge-base --is-ancestor af50a5df40 8332ebf9be91` exits 0. The gate `pin must carry af50a5df40` holds.
- **Next:** t007 repeats run C on a fresh disposable service in `bex-canary` as the QA user: a chunked 300 MB cold miss with a 200 KiB/s leader and a joiner 2 s later, plus the announced (`Content-Length`) case. It passes when the joiner's first byte comes in seconds, at the fill's end, from one origin request while the leader is still reading, and the announced runs F and S still pass. It then deletes the service and closes the milestone if the definition of done holds.

## Production check (t007, 2026-12-15): chunked and announced bodies pass

- **Pin.** `8332ebf9be91` (`24477b2f38`) carries `af50a5df40`. Every `bex-system` Deployment and both tier pods of the fixture ran `bex-operator@sha256:82f2faa1c369…`, that pin's digest, with m851's bounds (4 GiB store, 512 MiB objects, 1 GiB fill budget).
- **Fixture.** As the QA user over REST, `loopx-w9-m1032-web2` (disposable, `srv-dcgbn5oiqnes73dt3v8g`) in `bex-canary`, set up as the first check's (whoami `v1.10.1` with `/whoami -verbose`, `cache.profile = origin-controlled-all`), with the same probes: a Python `http.client` client per row on a workstation, a fresh `k=` per run, a 200 KiB/s slow client that stops at 60 s, and a `Range` probe for the last byte. First byte is the first 16 KiB of body. The app's log line for a request, written when it has sent its last byte, times when the fill ended.

| run (300 MB, cold) | client | `CF-Cache-Status` | first byte | last byte | app requests |
| --- | --- | --- | --- | --- | --- |
| C, **chunked** | slow leader, 200 KiB/s | `MISS`, chunked | 0.78 s | stopped at 60 s with 12.1 MB | 1, finished about 6 s after the request |
| C | last-byte probe, +1 s | `HIT` 206 | 5.0 s | | 0 |
| C | fast joiner, +2 s | `HIT`, `Age: 0`, `Content-Length: 314572800` | **4.24 s** (header 4.04 s) | 26.1 s, whole body | 0 |
| C | `Range` probe, +2.6 min | `HIT`, `Age: 157` | | | 0 |
| F, announced | fast leader | `MISS` | 0.69 s | 20.5 s (314,572,799 bytes) | 1, finished about 4.3 s after the request |
| F | last-byte probe, +0.5 s | `HIT` 206 | 4.33 s | | 0 |
| S, announced | slow leader, 200 KiB/s | `MISS` | 0.73 s | stopped at 60 s with 12.1 MB | 1, finished about 4.4 s after the request |
| S | last-byte probe, +1 s | `HIT` 206 | 4.21 s | | 0 |
| S | fast joiner, +2 s | `HIT`, `Age: 1` | 0.69 s | 20.6 s, whole body, same SHA-256 as F | 0 |

- **Chunked bodies now hold the definition of done.** The leader of run C still read at 200 KiB/s, yet the fill ended about 6 s after its request, at the origin's pace, against 30 s and no stored copy in the first check. Both clients that collapsed onto it were answered `HIT` at that moment, about 6 s after the leader's request: the joiner's first byte came 4.24 s after its own request and it got the whole body from the store. The app saw one request for the run, and the entry was still a `HIT` 2.6 minutes later.
- **Announced bodies still pass.** A cold miss's first body byte (0.69-0.78 s) comes as fast as a hit's (0.69 s) measured the same way, each fill ends about 4.3 s after its request whatever its leader reads, and run S's joiner read the file as it grew (header 0.52 s, `Age: 1`). Each run reached the app once, and no tier pod restarted.
- **Failure modes** (a failed or purged fill stores nothing and ends each reader's response detectably) are held by t004's and t008's tests; `make test` passed for t008.
- **Cleanup.** `DELETE` 204, then `GET` 404; no pod, Deployment, Service or Ingress of the fixture was left. The QA session was logged out (`--logout` ok, then 401), and the jar, state file, kubeconfig and probe were deleted.
