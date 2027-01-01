# w8-routine · m1008 — A native service's home directory is `/opt/render`, and its build cache holds npm's downloads and `/opt/render/project/.render`, as on Render

**Worker:** worker8 **Goal:** a build script written for Render finds the source under `$HOME/project/src`, and the next build finds what this one left in the two places Render keeps. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `HOME` is `/opt/render` in a native build and in the running service — **DONE** | 1h | — |
| [t002](done/t002.md) | npm keeps its downloads in the build cache, not in the image — **DONE** | 30m | t001 |
| [t003](done/t003.md) | `/opt/render/project/.render` stays from one build to the next — **DONE** | 1h | — |
| [t004](done/t004.md) | Production is walked: the Chrome script, a second build, npm's cache — **DONE** | 30m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

On production, for a disposable Free native Node web service created with the bex CLI:

- `echo $HOME` prints `/opt/render` in the build command and in the start command, and a service's own `HOME` variable still wins;
- a build command that runs `set -o errexit` and then `cd $HOME/project/src` goes on in the source directory;
- a second build finds the file the first one left in `/opt/render/project/.render`, and the running service has it too; a `--clear-cache` build does not find it;
- `npm config get cache` prints `/opt/render/.cache`, and the running image holds no npm download cache;
- a static site's build and a native Python, Ruby, Go, Rust and Elixir service still build and start.

## Read on production (2027-01-01)

Pin `10db8e346101`, which carries `14d0ca550b`, 22:39 to 23:03 UTC, workspace `bex-canary`, released `bex` v0.12.0, human device login, all Free, $0, nine builds one after the other. The source was `bex-co/bex` `main` (`04e0ffd73e`, and `c00baa7174` for the last three), root directory `examples/default-env-probe`. Every build went live, and each service answered `200`.

| Definition of done | Read |
| --- | --- |
| `HOME` | `/opt/render` in the build command and in the start command on Node, Python, Elixir, Ruby and Rust, in the static site's build, and in the start command on Go |
| a service's own `HOME` | `/tmp` in the build command and in the start command of a Go service created with `HOME=/tmp`, and in the start command of the Node service after the variable and a deploy without a build. With the variable removed, the Go service's next start read `/opt/render` |
| `set -o errexit`, then `cd $HOME/project/src` | went on in the source directory in all three Node builds |
| `/opt/render/project/.render` | first build `...Downloading Chrome` (150 MB of random bytes), second `...Using Chrome from cache`, and `--clear-cache` `...Downloading Chrome` again. The service had the 144 MB each time |
| npm's cache | `npm config get cache` prints `/opt/render/.cache`. Its `_cacache` was absent at the start of the first build, 144 MB at the start of the second and absent after `--clear-cache`. The running service had no `~/.npm`, and its `~/.cache` held only `_logs`, which the service's own `npm` wrote, and `puppeteer` |
| a static site and the other runtimes | the static site is live and serves its page; Python 3.14.10 imported what pip installed; Elixir 1.18.4 ran with Hex in `~/.mix`; Ruby 3.4.13 loaded a gem the build had installed; Go 1.27.5 and Rust 1.101.0 each ran a program the build had compiled. All are live and answer `200` |

- **What worked through `/root` still does:** `/root` was a link to `/opt/render` in every build and service that printed it, and the start command ran `/root/.local/bin/tool`, with the service's own `HOME` too. `~/.cache/puppeteer` reached the service, which was created before 2027-01-08 ([w8-routine/636](../../blocked/636.md)).
- **Times.** The three Node deploys took 101, 96 and 92 s. The second restored 226 MB in 2 s and unpacked it in 3 s, and `npm install` of 232 packages took 8 s instead of 10 s.
- **Fixtures, each deleted and answering `404` by 23:03:33 UTC:** `qa-20270101-m1008-node` `srv-dcs2m82ufvic73f90d30`, `qa-20270101-m1008-py` `srv-dcs2p3d7ibhc7394vdl0`, `qa-20270101-m1008-static` `srv-dcs2ppaufvic73f90da0`, `qa-20270101-m1008-ex` `srv-dcs2r2t7ibhc7394vds0`, `qa-20270101-m1008-rb` `srv-dcs2uid7ibhc7394vecg`, `qa-20270101-m1008-rs` `srv-dcs2ved7ibhc7394vegg` and `qa-20270101-m1008-go` `srv-dcs30daufvic73f90dug` (all disposable).
- **Not read:** other customers' builds since the pin. This checkout has no cluster access (`HCLOUD_TOKEN is required`), and no service of bex's own was rebuilt on the new recipe from an older image in that time.

## Unblocked (2027-01-01)

`git merge-base --is-ancestor 14d0ca550b 10db8e346101` passes, so the pin gate had cleared, and the walk above ran on that pin. Every line of the definition of done holds.

## Repro

Released `bex` v0.12.0 (Render CLI v2.46.1), production pin `88f25c15bf4a`, workspace `bex-canary`, human device login, 2027-01-01 19:09–19:53 UTC. The fixture was a Free native Node web service on `render-examples/express-hello-world` (disposable, deleted).

Its build log:

```text
19:09:38.412  QAC4D8 home=/root pwd=/opt/render/project/src user=root
```

The steps of the script below, run in the running service:

```text
/tmp/rb.sh: line 7: cd: /root/project/src: No such file or directory
rc=1
```

With `HOME=/opt/render` set as a variable of the service, the next build printed `home=/opt/render` and the same script returned 0. Until this ships, that variable is the workaround.

| What the first build left | In the next build on bex | On Render |
| --- | --- | --- |
| a file in `/opt/render/project/.render` | gone, in the three rebuilds that were read for it | kept |
| npm's downloads (`~/.npm`, 235 MB for 513 packages) | gone, and shipped inside the running image, where they compress to 82 MB beside 63 MB for the whole `node_modules` | in `/opt/render/.cache`, kept between builds and not shipped |

With `NPM_CONFIG_CACHE=/opt/render/.cache` set by hand, the first rebuild installed in 29 s and the next one in 20 s, Puppeteer's own Chrome download included in both. The restored cache was 74 MB.

## What Render does

**`HOME` is `/opt/render`, at build and at runtime.** Render's page of default variables does not list it, so this rests on what its services print:

- **The script many repositories copy** to install Chrome (or their own Hugo) leaves the source directory and returns with `cd $HOME/project/src # Make sure we return to where we were`. GitHub's code search finds that path in 158 files. Of the first 100, 69 are build scripts for Render; 68 run that `cd`, and 56 of those under `errexit`, so on bex the build ends there. 57 install Chrome and 11 install Hugo.
- **Runtime messages.** Puppeteer: `your cache path is incorrectly configured (which is: /opt/render/.cache/puppeteer)` (37 issues). NLTK's list of searched directories starts at `/opt/render/nltk_data` (61 files). libpq: `root certificate file "/opt/render/.postgresql/root.crt" does not exist`. Each of these programs builds that path from `HOME`.
- **A certificate downloaded in the build** to `$HOME/.postgresql/root.crt`, as CockroachDB's instructions say, is read by the service as `/opt/render/.postgresql/root.crt` (18 files). That suggests that what a build leaves in the home directory outside `.cache` reaches the running service.

**npm's cache is `/opt/render/.cache`.** npm writes its debug log under its cache directory. In the issues GitHub finds, 195 name `/opt/render/.cache/_logs/`, dated from 2019-08 to 2026-05, and none names `/opt/render/.npm/_logs/`. Render keeps `/opt/render/.cache` between builds and does not ship it ([ADR060 D3](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w9-routinem493--xdg_cache_home-across-native-builds)).

**`/opt/render/project/.render` is kept between builds.** A Render staff answer on community.render.com lists the directories Render caches by itself: `.gems`, `nodes`, `src/.venv`, `.render`, `rubies` and `src/node_modules` ([w9-routine/127](../../../w9-routine/done/127.md)). bex keeps `.gems` and `.venv`; `node_modules` is [w8-routine/m161](../../blocked/m161/README.md)'s; `nodes` and `rubies` hold Render's own toolchains, which bex has in its images. `.render` was left out without a word. The same Chrome script depends on it: 55 of the 69 scripts name the directory. The script keeps Chrome there (a 152 MB package) and prints `...Using Chrome from cache` when it finds it.

## Cause

- `HOME`: nothing sets it, so a native image has root's `/root`. The recipe is `NativeDockerfile`'s in `lego/operator/internal/build/native.go`; `nativeXDGCacheDir` (line 787) is where its neighbor is set.
- npm: its default cache is `$HOME/.npm`. The other package managers follow `$XDG_CACHE_HOME`; npm does not.
- `.render`: `nativeDependencyDirs` in `lego/operator/internal/build/depscache.go` lists directories by runtime and has no row for it, and none at all for Node.

## Not covered

- Which user a native service runs as on Render: [w32/039](../../../w32/blocked/039.md). `HOME` does not depend on it.
- Whether Render sets npm's cache by a variable or by npm's own configuration file.
- A private service, a worker and a cron job share the recipe and were not run.

## Source + Goal linkage

- **Source:** routine `cli-qa` sweep `c4d8`, 2027-01-01.
- **Goal linkage:** Render parity for native builds ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): a repository that builds on Render builds on bex without a change. Render parity is a task because the native runtimes' environment is a customer-facing surface.
- **Expected outcome:** the Selenium, Puppeteer and Hugo scripts that Render's users share run on bex as they are, and a Node service's image is smaller by npm's cache.
- **Why now:** 56 of 69 public Render build scripts that use this path stop the build on bex, and nothing in the log says that the home directory differs.
