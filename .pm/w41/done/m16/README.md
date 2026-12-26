# w41 · m16 — A static site's build command can run `poetry` and `uv`, as Render's static image provides them

**Worker:** worker41 **Goal:** a static site whose project asks for Python builds with the Python, Poetry and uv a Python service gets, so a docs site whose command runs `poetry install && poetry run mkdocs build` or `uv sync && uv run mkdocs build` builds on bex as it does on Render. **Status:** done (t001 to t008 in `34dfcd341c`; t009 walked a Poetry, a uv and a command-signal static site on production pin `2cf598e69a2b`, 2026-12-26)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A static site that asks for Python gets it — **DONE** | 45m | — |
| [t002](done/t002.md) | That site gets a Python service's Poetry and uv, and Render's `UV_NO_MANAGED_PYTHON` — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Poetry's and uv's lines follow Python's, and a site with no pip install prints them at its command — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Docker gate: Poetry, uv and a version-only site build on the production common base — **DONE** | 1h | t003 |
| [t005](done/t005.md) | ADR029, ADR018 and the narration record say what a static site's Python carries — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Production walk — **DONE** | 45m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 6h15m**.

## Definition of done

- **Poetry.** A static site whose root directory holds a `pyproject.toml` builds with `poetry install --no-root && poetry run …`, on Poetry 2.1.3, or on the release `POETRY_VERSION` names.
- **uv.** A static site whose root directory holds a `uv.lock` builds with `uv sync && uv run …`, on a Python service's uv (its dated default, or `UV_VERSION`'s), and uv runs the site's own Python, with `UV_NO_MANAGED_PYTHON` set as Render's static image sets it.
- **Python on request.** A static site whose only Python signal is `PYTHON_VERSION` (no Python file at its root) builds with `pip install mkdocs && mkdocs build`.
- **Unchanged.** A static site with no Python signal gets the Dockerfile it gets today: no Python, Poetry or uv. A site publishing its root directory, a compute service and a Python service are unchanged.
- **Log.** Poetry's and uv's version and docs lines follow Python's. A site with a `requirements.txt` prints them after the pip install's line. A site without one prints them after `==> Running build command '…'...`, where Render's wrappers print them at first use.
- **Records.** ADR029 § Automatic dependency installation, the ADR018 static site row, logs.md § Build logs and native-version-narration.md say what a static site's Python carries.
- **Live.** The production walk (t009) passes.
- **Suites.** `make lint` and `make test` pass from `lego/operator/`.

## Source + Goal linkage

- **Source:** [w41/040](../../done/040.md), found by [w41/039](../../done/039.md) (2026-12-26). It was promoted 2026-12-26 by `/loopx w41` at `ffe7a2fc51`.
- **bex:** `ResolveNativeBuildExact` adds Poetry and uv only for a Python service (`runtime == nativePythonRuntime`, `lego/operator/internal/build/nativeresolve.go`). `addNativeStaticCompanions` gives a static site Python and a virtualenv only for a regular root `requirements.txt` (w41/035), and no Poetry or uv.
- **Render:**
  - A static site's build `PATH` holds `/home/render/envwrappers`, `/opt/render/project/poetry/bin`, `/opt/render/project/uv/bin` and `/home/render/.python-poetry/bin` ([w6/187](../../../w6/done/187.md), a live read of 2026-11-29).
  - In 2024 a static site's `poetry install --with docs && poetry run mkdocs build` printed `==> Using Python version 3.12.4 via environment variable PYTHON_VERSION`, its docs line, `==> Using Poetry version 1.8.3 via environment variable POETRY_VERSION`, its docs line, `==> Installing Poetry version 1.8.3` and Poetry's installer output. The wrapper `/home/render/envwrappers/poetry` then failed, and Render's staff fixed "static site builds not including poetry on the $PATH" ([Render community topic 24069](https://web.archive.org/web/20250209105810/https://community.render.com/t/poetry-install-broken-mkdocs-project/24069), 2024-08-16). So `PYTHON_VERSION` and `POETRY_VERSION` apply to a static site, and the lines print when the command first runs the tool.
  - In 2026 the static image's `python3` wrapper installs Python and Poetry 2.1.3 on first use and prints it (`Installing Poetry (2.1.3)`), and the image sets `UV_NO_MANAGED_PYTHON`, which uv refused beside `UV_PYTHON_PREFERENCE` (farevalon/hv_game#25 and #26, 2026-12-21; a static site with a root `uv.lock`).
  - A static site whose root holds no Python file runs `pip install "uv==0.13.10" && uv venv --python "$PYTHON_VERSION" … && uv sync` (mikewcasale/agent-k's `render.yaml`, 2026-11-26).
- **Design:**
  - Render installs on first use. bex cannot install a pinned Python mid-command, and installing Python, Poetry and uv into every static site's build would cost every site's build and its layer cache. So the resolve phase adds them when the project asks for Python: a regular root `requirements.txt`, `pyproject.toml`, `poetry.lock`, `uv.lock` or `.python-version`, or a `PYTHON_VERSION` or `POETRY_VERSION` in the build's environment. `UV_VERSION` alone is not one: as for a Python service, only a `uv.lock` adds uv, and `UV_VERSION` picks its release.
  - Poetry and uv come from the Python service's own path, unchanged: `ResolveNativePoetry`, `ResolveNativeUV` (a `uv.lock`, on `UV_VERSION`'s release or the dated default) and `nativePythonToolInstall`.
  - A site whose only Python signal is its build command (`cd docs && poetry install`, with no root file or version variable) is follow-up work, filed by t005, because the resolve phase does not see the command.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** MkDocs and Sphinx sites managed with Poetry or uv deploy on bex with Render's build command unchanged.
- **Why now:** w41/035 and w41/039 gave a static site Python only for a `requirements.txt`. A Poetry or uv docs site is the next most common Python static site, and it still fails with `poetry: command not found` or `uv: command not found`.
- **Render parity:** included. The build's tools and its build log are customer-facing. No REST, GraphQL or MCP field changes.

## Unblock record

- **2026-12-26, w41/m16/t009 and w41/m16/t010 (verified finding, `/loopx w41`).** The gate (production's pin must carry `34dfcd341c`) cleared by itself: the newest deploy pin on `origin/main`, `2852ac149b` (`chore(deploy): pin platform images to 2cf598e69a2b`, 2026-12-26T22:32Z), carries it (`git merge-base --is-ancestor 34dfcd341c 2cf598e69a2b` succeeds). The pin also carries w41/041's `0c7cb616d5` and w41/042's `276b898dde`, so t009 walks the third, command-signal site and starts each command with the version check at Render's directory, as its Context says. Remaining gates: none. Next: t009 walks a Poetry, a uv and a command-signal static site in `bex-canary` ($0, static sites are free), deletes them and the fixture repository, then t010 closes the milestone.
