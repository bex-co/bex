# w8-routine · m1004 — A native build no longer fails because Docker Hub refuses the platform's own base images

**Worker:** worker8 **Goal:** a customer's native build asks Docker Hub only for a version bex has not reviewed, and waits when Docker Hub refuses that. **Status:** done (2026-12-31)

## Rules for whoever works on this

- **Start no build on production for this milestone.** Our own test builds most likely used up Docker Hub's anonymous quota for production's addresses on 2026-12-31, and every workspace shares it. Test with the resolver's fake registry (`internal/build/dockerhub_test.go`) and with BuildKit on this host. The definition of done needs no production walk.
- **t001 ships first and alone.** It is the piece that protects customers soonest: the read that failed a build three times in a row is then never made for a default runtime.
- **On a host that is not ours, send only `GET`, `HEAD` and `OPTIONS`,** few of them, and none twice: keep each answer in a file of your own.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The resolver knows what every reviewed image holds and asks Docker Hub nothing about it (ships alone) — **DONE** | 1h | — |
| [t002](done/t002.md) | The resolver waits out a `429`, as an image deploy does, before it gives up or takes another version — **DONE** | 1h | t001 |
| [t003](done/t003.md) | BuildKit pulls the platform's own images from `ghcr.io/bex-co`, under the same digests — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | A service with no version setting asks Docker Hub nothing, whatever its creation date — **DONE** | 1h | t001, t003 |
| [t005](done/t005.md) | A native build's BuildKit waits out a `429` for what is still on Docker Hub, in place of failing at once — **DONE** | 45m | t002, t003 |
| [t006](done/t006.md) | A new build node starts a build pod without Docker Hub — **DONE** | 45m | t003 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 7h45m**.

## Definition of done

Read with a fake registry that answers `429` to every request, and with BuildKit on this host. No production build.

1. The resolve phase of a service with no version setting succeeds with no request at all: Node.js, Python, Ruby, Elixir, Go, Rust and a static site, for a service created on any date since 2026-06-05. The Dockerfile it writes is the one it writes when the registry answers.
2. The same holds for a version on a reviewed line (`NODE_VERSION=22`, `PYTHON_VERSION=3.13`).
3. A version bex has not reviewed waits as the `Retry-After` says, for at most 15 minutes in the whole build, and the build log says so when the wait begins. When the registry answers meanwhile, the build goes on with that version. Until the wait is over, no build takes another patch of the line.
4. A build that has waited to the end fails, or falls back as ADR060 D7 says, with a reason that names Docker Hub's limit and does not blame the customer's code.
5. The Dockerfile of a service with no version setting names no image on Docker Hub, and neither does its build pod. BuildKit builds it on this host with Docker Hub unreachable.
6. ADR060 says where each of these images comes from and how a moved pin brings its copy along. ADR004 and the Docker Hub entry of `FUTURE-MAYBE.md` agree with it.

## Findings from triage (2026-12-31, `42269c18fd`)

- **The premise holds.** `pinCommonNativePrimary` (`internal/build/nativecommon_erlang.go`) reads every selected runtime's environment and history through `ImageMetadata`, and `cmd/native-resolve` makes a new resolver in each process, so nothing is remembered between builds. The build nodes' ready copy does not help: this phase runs before BuildKit.
- **What each default asks,** read with the resolver's fake for a service created today:

  | Service | Reads by digest | Looks up |
  | --- | --- | --- |
  | Node.js, static site | the Node.js image | — |
  | Ruby, Go, Rust | its image and the Node.js companion's | — |
  | Python | both | the tag of 3.14.10, Render's default, as the line's image is 3.14.11 |
  | Elixir | both | the tag of 1.18.4 and two tag listings of hexpm's images |

  A read by digest fetches two manifests and the config. Docker Hub counts a manifest's `GET` and not its `HEAD` ([ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) D7).

- **Against a registry that answers `429` to everything, every one of them failed** after three or four requests with the message production showed.
- **A refusal can also change a customer's version, which the note did not say.** A tag lookup (`ResolveTag`) is asked once, with no retry. When it fails, `pinExactVersion` keeps the line's reviewed patch, says so in the log, and the build goes on. So a service on Render's default of its day (Node.js 24.22.1 for one created on 2026-10-25), or one that pins `PYTHON_VERSION=3.11.9`, goes live on another patch.
- **BuildKit's `429` is not retried at all.** `transientLogPattern` does not know it, so the phase exits as a customer's error and the Job fails at its first attempt. That is the 15-second failure. The deploy's reason is the platform's ("bex could not download its node toolchain (HTTP 429 from docker.io)") and tells the customer to deploy again, which asks Docker Hub again.
- **What BuildKit takes from Docker Hub in a default build:** the runtime's image, the Node.js companion's, `node:24-bookworm` for Yarn, and `mwader/static-ffmpeg`. The common base, Hugo and the Node.js releases in `nativeRuntimeArtifacts` come from `ghcr.io/bex-co` already.
- **Public mirrors serve the same bytes.** `mirror.gcr.io` and `public.ecr.aws/docker/library` each answered `node:26-bookworm`'s reviewed digest with a manifest of that very digest. The first also gave its amd64 manifest and config, each matching its digest, and has `mwader/static-ffmpeg`'s. So t001 can read what it stores without Docker Hub, and check it. That image's environment and history are 3.2 KB.

## Not read

- Why the first failed build's BuildKit asked at all, when the build nodes' ready copy holds a static site's toolchain. The operator gives a build the copy only while every build node holds it. This host has no cluster access to see which it was.
- Whether other workspaces' builds failed in the same minutes, and when the quota came back.
- Whether Docker Hub also refuses a `HEAD` or a token once the quota is used up. t002 treats both as able to answer `429`.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/610](../610.md) on 2026-12-31 by `/loopx w8-routine`, itself from the production walk of [w8-routine/m1002](../m1002/README.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's build host holds its runtimes, so no registry's limit fails a native build there.
- **Expected outcome:** one workspace's builds can no longer fail another's, and a deploy never moves to another runtime patch because a registry was busy.
- **Why now:** it happened on 2026-12-31 after 24 builds in 18 minutes, which one busy customer can repeat.
- **Severity:** major when it hits.
- **Render parity is included:** the wait's line and the failure's reason reach the build log and the deploy on REST, GraphQL, MCP, the CLI and the dashboard.
- **Not in this milestone:** an image the customer names, in an image deploy ([w4/429](../../../w4/blocked/429.md)) or in a Dockerfile's `FROM`. A Docker Hub account for every anonymous read stays in `FUTURE-MAYBE.md` (user decision D4, 2026-11-05). Nothing here needs a credential.
