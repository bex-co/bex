# w22 · m1172 — An agent session's sandbox clones without file contents, so its first model request comes about 40 s sooner

**Worker:** worker22 **Goal:** the agent starts working about half a minute sooner on every turn: the driver clones history without file contents and reads the delivery baseline from the clone, and the boot is timed by phase so the next step is chosen from data. **Status:** blocked (t001, t002, t003, t005, t006 done in `9bcfb28684`, which bex-api and the agent image have run on production since 2026-12-15T10:08Z; t004 confirmed that sessions still open pull requests, and its 7-day reading waits until 2026-12-22T10:08Z)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The driver clones with `--filter=blob:none`, falling back to a full clone when the remote refuses a filter — **DONE** | 2h | — |
| [t002](done/t002.md) | The delivery baseline comes from the clone's own refs instead of 2–3 `ls-remote` calls — **DONE** | 1h | t001 |
| [t003](done/t003.md) | `bex_agent_session_boot_seconds{phase}` times the clone, the checkout, setup and the first model request — **DONE** | 1h | — |
| [t004](t004.md) | Production before and after: time to the first model request, and git credential mints per turn | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h50m**.

## Definition of done

1. Driver tests: the first clone passes `--filter=blob:none` and falls back to a full clone when the remote refuses it, and a fresh clone's dispatch runs no `ls-remote`.
2. On production, over the 7 days after the pin and the agent image that carry t001 to t003: sandbox running → first model request has a p50 of at most 30 s and a p90 of at most 40 s on the larger repository sessions use (before: 66 s and 71.2 s), and prompt accepted → first model request has a p50 of at most 35 s (before: 69 s).
3. Over the same 7 days, git credential mints per turn are no higher than before (about 31), and `bex_agent_session_boot_seconds` has a sample for every phase of every turn.

## Progress (2026-12-15)

- **t001, t002, t003, t005, t006 done** (`9bcfb28684`).
  - The first clone is `git clone --filter=blob:none`; a remote that answers `filter '…' not supported` gets a full clone in the same attempt (`cloneWithRetry`).
  - A fresh clone's baseline comes from its own refs: a dispatch makes exactly the requests a bare `git clone --filter=blob:none` makes, where it made two more `ls-remote` calls (four requests) before.
  - A checkout that was already there reads both branches in one `ls-remote` and fetches what it lacks in one fetch from `origin`.
  - `hasCommit` is `git rev-list --no-walk --missing=allow-any`, which never fetches. Found while doing t001: in a blobless clone the old `cat-file -e` fetched a missing commit with its whole history, and the delivery check asks about the live base head after every turn, so every turn whose base moved would have downloaded the repository's history again.
  - The driver times `clone`, `checkout`, `setup` and `first_model_request` in consecutive phases. `first_model_request` ends when the agent is handed the prompt, which the driver can see; the agent sends its model request right after. The status of the turn each sandbox was started for carries them as `boot` (a later turn in the same sandbox has no boot, and a checkout that was already there has no `clone`, so definition of done point 3 counts `clone` against fresh clones), and bex-api exports `bex_agent_session_boot_seconds{phase}` after the turn's terminal CAS, with every series created at startup. [ADR047 § w22/m1172](../../../../docs/ADR047-cloud-coding-agent-sessions.md#w22m1172--a-session-clones-without-file-contents-and-its-boot-is-timed-by-phase-2026-12-15) records the design.
- **t005 and t006.** `/simplify` shared the commit-push test helper and the origin/<branch> read with the delivery check, ran the clone's local reads together, and passes the boot timer explicitly. Tests cover the blobless clone and a remote that refuses the filter, a dispatch's requests, a later turn's clone of an existing session branch, an unnamed and a missing base branch, a checkout that was already there (one `ls-remote`, one fetch), the agent's commit, rebase onto a moved base and push over smart HTTP, a delivery check that fetches nothing, the boot phases of a dispatching, a later and a failed turn, and bex-api's histogram (series at zero before the first boot, unknown phases and impossible values refused, a failed turn's ended phases observed once). Each failed with its change put back.
- **t001 step 2, measured on this repository** (889 MiB pack, served over smart HTTP and with the agent image's git 2.39.5):

  | | full clone | blobless |
  | --- | --- | --- |
  | clone, 2 CPUs, local server | 20.7 s, 822 MiB | 9.5 s, 108 MiB |
  | the dispatch's requests (clone and baseline) | 7 | 6 |
  | `status`, `log --oneline`, `diff origin/main...HEAD`, commit, worktree `grep` | 0 | 0 |
  | `show HEAD~1`, `diff HEAD~5`, `log -p -3` | 0 | 1 fetch each |
  | `log -p -5 -- <file>` | 0 | 3 fetches |
  | `blame` of a file with about 50 revisions | 0 | 47 fetches |
  | `rebase` onto a base 30 commits newer | 0 | 0 |

  Each fetch is two requests and two credential mints. The driver's own `ensureRepo` against `https://github.com/bex-co/bex.git` from a laptop: 27.9 s and 122 MiB, and GitHub served the on-demand fetches. `--filter=blob:limit=100k` is the fallback if t004 finds more mints per turn: 183 MiB and 12.3 s on the same 2 CPUs, with every file under 100 KiB local.
- **Not run:** t001's `dev-N` check that a session clones, commits and opens a pull request from a blobless clone. `dev-10` has no GitHub App credentials staged (`.agent/github-app.env`), and its throwaway identity cannot mint the installation token a clone through the proxy needs. Driver tests over smart HTTP cover the clone, a commit, a rebase onto a base that moved and the push; t004 checks on production that sessions still open pull requests (done 2026-12-15, [Unblock record](#unblock-record-2026-12-15t2155z)).

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 1. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 7 days to 2026-12-15T02:30Z, 259 turns, 233 of them first turns):**
  - Prompt accepted → sandbox running and the turn started: 4.2 s at p50, 6.0 s at p90.
  - Sandbox running → first model request: **64.4 s at p50, 71.2 s at p90**; 66 s for the larger of the two repositories in use, 31 s for the smaller.
  - In one dispatch at 02:00Z, git credential mints show the clone starting about 8 s after the sandbox ran, pod CPU stayed at 2 to 3 cores until about 65 s, and the first model call came at about 70 s.
  - Every turn gets a fresh sandbox, so later turns pay it again (64 to 68 s).
  - 0 of 900 sessions in 30 days booted from a snapshot. ADR111 builds one only for a repository environment with setup steps (D3, `lego/backend/internal/agentsessions/repo_environment_builds.go`), production has none, and a snapshot is refused once the agent image changes, which it does on every deploy.
  - `git-setup.ts` runs a plain `git clone`, then 2 to 3 `ls-remote` calls for the delivery baseline, each a token mint (p50 0.38 s).
- **How Devin does it:** Devin builds a snapshot when a repository is added and only pulls the latest code at session start ([ADR111](../../../../docs/ADR111-agent-repo-environment-snapshots.md) quotes its documentation).
- **Goal linkage:** pillar 5, [ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md). Every turn of every session waits for this before the agent does anything.
- **Expected outcome:** the agent starts about 35 to 40 s sooner on every turn, and the boot is timed by phase.
- **Why now:** it is the largest avoidable wait on the agent path, paid on every turn, and the fix is local to the driver.
- **Follow-up, filed only after t004 measures:** if sandbox running → first model request stays above 15 s at p50, file a clone-only snapshot for every repository a session or automation uses, rebuilt when the agent image changes, as Devin does. That amends ADR111 D3, which refuses Build now with `AGENT_REPO_ENVIRONMENT_NOTHING_TO_BUILD`, and touches REST, GraphQL, MCP and the dashboard, so it is its own milestone with a Devin parity task.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. For agent sessions the reference is Devin, and a user sees only that the agent starts sooner.
- **Not filed (2026-12-14):** reusing one GitHub token for a session's git requests (about 31 mints a turn, 0.38 s each) changes a security mechanism and needs the user's decision first. t002 removes two or three mints per dispatch without one.

## Unblock record (2026-12-15T21:55Z)

- **Finding (verified on production, affects t004):** pin `6891292baf61` (commit `196bbabe0e`) carries `9bcfb28684`, and so did the pin before it, `e65ee82b85b8` (commit `02e4a6c9e7`, 10:00Z). The pin gate is clear.
  - bex-api: both pods have run `bex-operator@sha256:3cd3a891…` since 16:42:56Z and 16:43:09Z with no restart. Deploy run 49583934607 pushed that digest as the image tagged with `6891292baf61`'s full SHA.
  - The agent image: bex-api's `BEX_AGENT_SESSION_IMAGE` is `bex-agent-sandbox@sha256:72496d02…`, which the same run built and pushed as the image tagged with `6891292baf61`'s full SHA.
  - **Both reached production at 2026-12-15T10:08Z.** ReplicaSet `bex-api-7766998446`, created at 10:07:20Z, was the first to run both a bex-api image (`f2672a87…`) and an agent image (`fc7aab23…`) built from `e65ee82b85b8` (deploy run 49507234541). Its two pods were ready at 10:07:28Z and 10:07:41Z, and no older pod was left at 10:10Z. The two ReplicaSets before it (10:01Z and 10:06Z) still started sessions from the older agent image. Nothing between `e65ee82b85b8` and `6891292baf61` changes the driver, the clone or the boot metric (`ba8de330ad` and `57e235f68d` touch image retention and session summaries).
- **Sessions still commit, push and open pull requests (t004 step 2, which also covers t001's `dev-N` check).** From 10:09Z to 21:53Z, 17 sessions were created, all in bex's own workspace `tea-d98210cbbpdc73dcrkvg` and on bex's own repositories, and they ran 18 turns. 13 sessions committed, and each of the 13 opened a pull request through the GitHub App (`app/bex-co`): 9 on the larger repository (this one, `bex-co/bex` #510 to #519 without #516) and 4 on the smaller. 11 are merged and 2 closed. The other 4 made no commit and had nothing to deliver, which is common for these automations (99 of 234 sessions made none in the 7 days before). None failed. In the 7 days before, 135 of 135 sessions that committed opened a pull request. Read from a `bex-db` replica in a read-only transaction; #510 and #519 were read back with `gh pr view`.
- **Early read, not the 7-day figure.** `bex_agent_session_boot_seconds` counted 18 boots for each phase from 10:08Z to 21:55Z, one for each of the 18 turns in the database, each with a fresh clone. Mean seconds: `clone` 33.6, `checkout` 1.46, `setup` 0.04 and `first_model_request` 0.70, about 35.8 s from the driver's start to the agent being handed its prompt (before: 64.4 s p50 from sandbox running to the first model request). On the current pods, 2 of 8 clones took under 30 s and 6 between 30 and 45 s. The buckets around them are 20, 30 and 45 s, too coarse for a p50 against 30 s, so t004 reads p50 and p90 from the same source as the before figures.
- **m1173 shipped in the same pins** (`8035b02327`: the agent image's layers and the pre-pull DaemonSet). It changes prompt accepted → sandbox running, not sandbox running → first model request. t004 credits only the second to this milestone, and its prompt accepted → first model request figure (definition of done point 2) carries both.
- **Remaining gate:** `date gate: 2026-12-22T10:08Z`, 7 days after both reached production. Prometheus keeps 30 days (`--storage.tsdb.retention.time=30d`), so the whole window stays readable.
- **Next (t004, then t007):** at or after 2026-12-22T10:08Z, read over 2026-12-15T10:08Z to 2026-12-22T10:08Z: sandbox running → first model request p50 and p90 by repository size, prompt accepted → first model request p50, git credential mints per turn (turns that ran `git blame` counted apart), and the `bex_agent_session_boot_seconds{phase}` counts against the database's turns. Write them here against definition of done points 2 and 3. Switch `sessionCloneFilter` to `blob:limit=100k` if mints per turn rose, file the clone-only snapshot follow-up if the p50 stays above 15 s, then t007.
