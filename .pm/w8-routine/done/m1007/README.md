# w8-routine · m1007 — An Elixir service that names its versions no longer compiles Erlang in its first build

**Worker:** worker8 **Goal:** a first build of an Elixir service on any version bex has reviewed reaches the customer's build command in about the time the default version takes, as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Which Erlang tree a service needs, and what each way to get it costs — **DONE** | 45m | — |
| [t002](done/t002.md) | bex publishes a Bookworm Erlang for the versions it has reviewed — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A build takes the published tree, and the log says when it compiles one instead — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Production is walked: three version pairs, first and cleared builds — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

On production, for disposable Free web services created with the bex CLI:

- with `ELIXIR_VERSION=1.19.5` and `ERLANG_VERSION=28.3` (the example values of Render's own [version page](https://render.com/docs/elixir-erlang-versions)), and with `ELIXIR_VERSION=1.20` alone, the first build goes from its version lines to `==> Running build command` in under 60 s;
- a `--clear-cache` build of one of them does too;
- `elixir --version` and `erl` print the versions they print today, and `wx`, `observer`, `ssl` and `crypto` still load;
- with `ELIXIR_VERSION=1.19.5` alone, a first build does too, on that image's own Erlang/OTP 28.5.0.6 ([w8-routine/626](../626.md));
- an exact release that bex has not prepared still builds, and its log says that Erlang is being compiled before the silence starts.

**Met on 2027-01-01** on production pin `88f25c15bf4a`, every line by [t004](done/t004.md#outcome-2027-01-01-1536-to-1555-utc)'s walk: 38 to 39 s for the four builds, where the sweep read 299.

## Unblocked (2027-01-01)

The gate cleared by itself: `88f25c15bf4a`, which `deploy.yml` rolled out by 15:20 UTC, carries `a9d32d5efe` and `7f6454a1f4` (`git merge-base --is-ancestor`). Left were t004's walk with what [w8-routine/626](../626.md) added to it, t005 and t008.

## Repro

Released `bex` v0.12.0 (Render CLI v2.46.1), production pin `6a7307d2dd9f`, workspace `bex-canary`, human device login, 2027-01-01 06:57–07:14 UTC.

```bash
bex services create --type web_service --plan free --runtime elixir --name qa-elixir --repo https://github.com/octocat/Spoon-Knife \
  --env-var ELIXIR_VERSION=1.19.5 --env-var ERLANG_VERSION=28.3 \
  --build-command 'date -u; elixir --version' --start-command 'exec python3 -m http.server $PORT' --confirm -o json
```

```text
07:06:56  ==> Using Elixir 1.19.5 on Erlang/OTP 28.3.3 (from ELIXIR_VERSION=1.19.5, ERLANG_VERSION=28.3)
07:06:56  ==> Using Node.js version 26.15.1 (default)
07:11:55  ==> Running build command 'date -u; elixir --version'...
```

| Build | version lines → build command | created → live |
| --- | --- | --- |
| the command above, first build | **299 s, with no line in the log** | 6 min 2 s |
| a public repository's Phoenix service with the same two values, first build | **297 s** | (its own build step failed later, [below](#not-a-bex-fault)) |
| the command above, a second deploy | 8 s | 65 s |
| the same without the two variables (1.18.4 on 28.0.2, Render's default) | 37 s | 91 s |
| for comparison: a public Rails service on Ruby 3.3.6, first build | 26 s | |

On Render the same stretch takes seconds: a public log of 2024-08-09 reads `Using Erlang version 26.2.2 (default)` at 10:37:01 and `Running build command` at 10:37:13 ([elixirforum.com/t/65411](https://elixirforum.com/t/issues-deploying-elixir-phoenix-app-on-render-com-due-to-missing-dependencies/65411)). No public Render log of a named pair was found.

## Cause

- `pinCommonNativePrimary` (`lego/operator/internal/build/nativecommon_erlang.go`) keeps an Elixir image that is built on Debian 12. Any other goes onto bex's Debian 12 base, and its Erlang with it. Three of the four reviewed lines are on Debian 13 (1.18, 1.19 and 1.20, `debian: "trixie"` in `native.go`), and so is the official `erlang:28.3.3`.
- For those the generated Dockerfile copies hexpm's Debian 12 build of the same release and runs `deploy/native-common/build-otp`, which compares it with the official image's tree, file by file (`otp-features.py`).
- **The comparison can never pass.** hexpm's tree for 28.3.3 has 2,047 entries and the official one 3,532. What is missing is `wx`, and every application's `src/`, C sources, `man` and `doc`. So `build-otp` downloads Erlang's source and compiles it, documentation included, with `make -j2`, inside the customer's build.
- Two of hexpm's trees are on the operator's list of copies for the reviewed lines (`native-images.json`: 28.5.0.11 and 29.2.1). They come from the same provider and would fail the same way; they were not run here.
- The service's own layer cache keeps the result, so later builds skip it. A new service, a `--clear-cache` build, a build that failed before it stored a cache and the next Erlang patch each compile again.
- The step prints nothing that the customer's log shows.

## What it costs a customer

Five silent minutes at the first deploy, and the same five on the workspace's pipeline minutes.

## Not a bex fault

The Phoenix service's `mix assets.deploy` then failed on bex: its pinned `tailwind` 0.5.1 allows a certificate chain of depth 2, and GitHub's is now longer. The official `erlang:28.3.3` and `28.3` images fail the same way on another host, so the same commit most likely no longer builds on Render either.

## Source + Goal linkage

- **Source:** routine `cli-qa` sweep `b5e2`, 2027-01-01. Searched `.pm` (open, blocked and done) and `docs/` for `build-otp`, `Elixir` and `Erlang`: [w8-routine/m91](../m91/README.md) chose the same-release source build as a fallback so that no Erlang application is lost, and no record says that it runs every time or how long it takes. [w8-routine/477](../477.md) is the silence of the other runtimes, and [ADR060's ready copy](../../../../docs/ADR060-build-worker-reliability-and-performance.md) holds no Elixir.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the first deploy of an Elixir service that names its versions takes about a minute and a half, not six.
- **Why now:** Render's page tells people to set exactly these variables, so a team that moves over meets this on its first deploy. Minor, parity.
- **Render parity task:** included for the build log and the two version variables, which REST, GraphQL, MCP, Blueprints and the dashboard all pass through unchanged.
