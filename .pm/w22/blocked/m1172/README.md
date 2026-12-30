# w22 · m1172 — An agent session's sandbox clones without file contents, so its first model request comes about 40 s sooner

**Worker:** worker22 **Goal:** the agent starts working about half a minute sooner on every turn: the driver clones history without file contents and reads the delivery baseline from the clone, and the boot is timed by phase so the next step is chosen from data. **Status:** blocked (t001 to t006 done, in `9bcfb28684` and `db5fc041e7`; t004 read the 7 days from 2026-12-22T22:40Z on 2026-12-30: definition of done points 1 and 2 hold, but point 3's mints per turn rose with the agent's own Git commands, not the clone, and whether that closes the milestone is the user's call; then t007)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The driver clones with `--filter=blob:none`, falling back to a full clone when the remote refuses a filter — **DONE** | 2h | — |
| [t002](done/t002.md) | The delivery baseline comes from the clone's own refs instead of 2–3 `ls-remote` calls — **DONE** | 1h | t001 |
| [t003](done/t003.md) | `bex_agent_session_boot_seconds{phase}` times the clone, the checkout, setup and the first model request — **DONE** | 1h | — |
| [t004](done/t004.md) | Production before and after: time to the first model request, and git credential mints per turn — **DONE** | 45m | t001, t002, t003 |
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

## Unblock record (2026-12-22T21:05Z)

- **Finding (verified, `/loopx w22`):** at 2026-12-22T21:04Z the date gate 2026-12-22T10:08Z had passed, and production's pin `d5815b32e711` (pin commit `7c3fdbc5b3`) carries `9bcfb28684`. Since `9bcfb28684`, nothing changed the clone, the checkout or the boot metric: `6125b12900` touches the driver's failure messages and `b137f0701e` a README.
- **What of the 7 days can be read.**
  - Production was rebuilt on 2026-12-18. bex-db holds no turn from 2026-12-15T09:00Z to 2026-12-20T07:00Z: it was restored from before the change reached production, and sessions resumed at 07:00Z on 2026-12-20. The 18 turns of 2026-12-15 that the record above read are gone from it.
  - Prometheus holds nothing before 2026-12-18T07:57:57Z.
  - The reading therefore covers 2026-12-20T07:00Z to 2026-12-22T10:08Z: 51 hours, 91 turns of 81 sessions, which both sources hold whole. Every one ran an agent image carrying `9bcfb28684`.
- **Method, the same as the before figures.** From bex-db's replica in a read-only transaction: `agent_session_turns.created_at` (prompt accepted) and `started_at` (sandbox running), and the first `agentsessions.MintModelCredential` audit event of the turn's session at or after `started_at` (the gateway mints once per model exchange). A turn's Git credential mints are its session's `agentsessions.MintCredential` events from `started_at` to the turn's end, and its `gh` mints the `agentsessions.MintGitHubReadCredential` ones. Applied to the 7 days to 2026-12-15T02:30Z, the method gives the before figures back: 259 turns, 64.5 s p50 and 71.2 s p90, 31.5 mints per turn. Repositories are grouped by size; the larger is this one.

| | before: 7 days to 2026-12-15T02:30Z, 259 turns | after: 2026-12-20T07:00Z to 2026-12-22T10:08Z, 91 turns | definition of done |
| --- | --- | --- | --- |
| sandbox running → first model request, larger repository, p50 / p90 | 66.4 s / 71.9 s (200 turns) | 40.2 s / 43.1 s (64 turns) | point 2, at most 30 s / 40 s: **not met** |
| the same, smaller repository, p50 / p90 | 30.9 s / 32.4 s (59 turns) | 26.4 s / 28.6 s (17 turns) | |
| the same, every turn, p50 / p90 | 64.5 s / 71.2 s | 39.6 s / 43.2 s | |
| prompt accepted → first model request, p50 / p90 | 69.2 s / 95.9 s | 43.6 s / 47.2 s | point 2, at most 35 s: **not met** |
| prompt accepted → sandbox running, p50 | 4.0 s | 3.7 s | |
| Git credential mints per turn: before the first model request / after it | 9.2 / 14.6 | 5.9 / 269.0 | |
| mints per turn: Git / `gh` / all | 23.8 / 7.8 / 31.5 | 274.9 / 9.7 / 284.6 | point 3, no more than before: **not met** |

- **The other 10 turns** ran on 8 other repositories: sandbox running → first model request from 14.9 s to 282.1 s, p50 30.3 s.
- **Mints.** The dispatch's own mints fell by 3.3 a turn (t002's `ls-remote` calls are gone). The rise is the agent's history commands, which in a blobless clone fetch one commit's files at a time: `git show --stat`, `git diff --stat`, `git log --stat`, `git log -S` and the rename detection of `git log --since=7.days --name-only --diff-filter=AMCR`, all in these turns' transcripts. The 12 busiest turns minted 716 to 1,959 credentials each, nearly all in one unbroken run of 344 to 624 s. By day: 349.8 a turn on 2026-12-20, 314.0 on 2026-12-21, 147.7 on 2026-12-22 to 10:08Z.
- **Turns that ran `git blame`:** 2 of 91 (1 of 259 before), 1,054.5 Git mints each; the other 89 turns 257.5. `git blame` is not the cause.
- **`bex_agent_session_boot_seconds{phase}`**, 2026-12-18T07:57:57Z to 2026-12-22T10:08Z, from the raw counters of 57 bex-api pods with their resets: `clone` 90 samples (mean 38.0 s; 21 under 30 s and 86 under 45 s), `checkout` 90 (1.8 s), `setup` 91 (0.05 s), `first_model_request` 91 (1.07 s).
  - Matched to the turns by time, 90 of the 91 turns have all four phases. The other is a turn whose sandbox ran out of memory: bex-api failed it as lost, without the final status that carries `boot`.
  - The 91st `setup` and `first_model_request` sample is a session with no repository, so with no clone or checkout, created and deleted at 05:38Z to 05:39Z on 2026-12-22 and so gone from bex-db.
- **Against the definition of done.**
  - Point 1 holds: the driver tests.
  - Point 2 does not: the agent starts 26 s sooner on the larger repository, not the 36 s asked. The clone is 38 s of a 41 s boot. The same blobless clone takes 10.4 s on 2 CPUs from a local server, so most of it is GitHub and the proxy, which no clone filter removes. The follow-up this README names for a p50 above 15 s is filed as [w22/116](../../done/116.md), promoted to [w22/m1216](../m1216/README.md): a clone-only snapshot for every repository, as Devin boots from.
  - Point 3 does not: mints per turn rose ninefold.
- **t004 step 3, the switch: `db5fc041e7`.** The driver clones with `--filter=blob:limit=1m`, not the `blob:limit=100k` this README and ADR047 named. Counted on this repository with the agent image's git 2.39.5 over a set of those commands (ten `show --stat`, the 7-day `log --name-only --diff-filter=AMCR`, `log --stat -50`, a `log -S` and a `blame`), a blobless clone made 452 on-demand fetches, `blob:limit=100k` 35 and `blob:limit=1m` none. 100k still fetched for 26 of the last 50 commits, because this repository's board files, locales and largest sources are 100 KiB to 1 MiB. The clone grows from 110 MiB to 257 MiB, 10.4 s to 17.4 s on 2 CPUs (full: 831 MiB, 21.4 s), so the next read also says what it added to the boot. [ADR047 § w22/m1172](../../../../docs/ADR047-cloud-coding-agent-sessions.md#w22m1172--a-session-clones-without-file-contents-and-its-boot-is-timed-by-phase-2026-12-15) records it.
- **Remaining gate:** ``pin must carry `db5fc041e7` `` and `date gate: 2026-12-30T12:00Z`, 7 days after the earliest the pin can reach production. The 7 days start when bex-api first runs a pin carrying `db5fc041e7` and the agent image built with it; park again if fewer have passed.
- **Next (t004, then t007):** read over those 7 days, as above, Git credential mints per turn (turns that ran `git blame` apart) against point 3, `bex_agent_session_boot_seconds{phase}` against the turns, and sandbox running → first model request. Point 2 also needs w22/116, or the user's acceptance of the clone alone's ~40 s through `/unblock w22`.

## Unblock record (2026-12-30T12:25Z)

- **Finding (verified, `/loopx w22`):** the gate cleared. Production's pin `d0abfb805cce` (pin commit `91ce38c120`) carries `db5fc041e7`, and the date gate 2026-12-30T12:00Z has passed.
  - The first pin carrying it is `ef22e67e8d9f` (pin commit `c4a373050d`, 2026-12-22T22:33Z). bex-api first ran its image (`bex-operator@sha256:52555a41…`) at 22:40Z, and the first sandbox on its agent image (`bex-agent-sandbox@sha256:0a2f2cd8…`) ran at 23:01Z. Read from Prometheus's `kube_pod_container_info`: GitHub holds no deploy run from before 2026-12-23T12:05Z.
  - So t004's 7 days are 2026-12-22T22:40Z to 2026-12-29T22:40Z, complete at 2026-12-30T12:00Z, and whole in bex-db and Prometheus: 290 turns of 240 sessions.
- **[w22/m1216](../m1216/README.md)'s snapshot boot ran for nearly all of them.** Its pin `93e023a28f2b`, carrying `ed4eeb79af`, reached bex-api and the sandboxes at 2026-12-23T05:41Z. From then 275 of the 290 turns booted from a repository snapshot, whose clone-only build has the same `blob:limit=1m` filter, and 5 cloned a repository with no build yet. Only the first 7 hours booted from the 1 MiB clone itself: 10 turns.
- **Method, the same as on 2026-12-22.** Run again over the 7 days to 2026-12-15T02:30Z, it gives every before figure back to the decimal. A second reading covers the 7 days from 2026-12-23T05:41Z, the whole week the snapshot boot ran.

| | before: 7 days to 2026-12-15T02:30Z, 259 turns | blobless: 2026-12-20T07:00Z to 2026-12-22T10:08Z, 91 turns | 1 MiB clone: 2026-12-22T22:40Z to 2026-12-23T05:41Z, 10 turns | t004's 7 days from 2026-12-22T22:40Z, 290 turns | 7 days from 2026-12-23T05:41Z, 290 turns | definition of done |
| --- | --- | --- | --- | --- | --- | --- |
| sandbox running → first model request, larger repository, p50 / p90 | 66.4 s / 71.9 s (200 turns) | 40.2 s / 43.1 s (64) | 49.8 s / 52.1 s (8) | 27.3 s / 40.7 s (223) | 26.9 s / 36.5 s (223) | point 2, at most 30 s / 40 s: **met** over the snapshot boot's 7 days |
| the same, smaller repository, p50 / p90 | 30.9 s / 32.4 s (59) | 26.4 s / 28.6 s (17) | 24.6 s / 24.8 s (2) | 17.4 s / 22.8 s (56) | 16.7 s / 21.2 s (56) | |
| the same, every turn, p50 / p90 | 64.5 s / 71.2 s | 39.6 s / 43.2 s | 48.8 s / 51.7 s | 20.7 s / 37.7 s | 20.5 s / 34.6 s | |
| prompt accepted → first model request, p50 / p90 | 69.2 s / 95.9 s | 43.6 s / 47.2 s | 53.2 s / 55.5 s | 26.5 s / 45.0 s | 26.2 s / 42.4 s | point 2, at most 35 s: **met** |
| prompt accepted → sandbox running, p50 | 4.0 s | 3.7 s | 3.8 s | 3.3 s | 3.3 s | |
| Git credential mints per turn: before the first model request / after it | 9.2 / 14.6 | 5.9 / 269.0 | 3.0 / 17.7 | 3.9 / 22.5 | 4.0 / 22.7 | |
| mints per turn: Git / `gh` / all | 23.8 / 7.8 / 31.5 | 274.9 / 9.7 / 284.6 | 20.7 / 5.3 / 26.0 | 26.5 / 11.2 / 37.7 | 26.7 / 11.3 / 38.0 | point 3, no more than before: **not met** |

- **Other repositories:** 11 turns on two other repositories in bex's fixture workspaces, 8.5 s p50.
- **What the 1 MiB clone added:** about 5 s to a boot that clones. `clone` averaged 43.0 s over the 10 clone boots before the snapshot boot arrived, where the blobless clone averaged 38.0 s; 2 were under 30 s and all 10 under 60 s. On the larger repository, sandbox running → first model request was 49.8 s p50 over 8 turns, where it was 40.2 s. The 2-CPU measure on 2026-12-22 predicted this: 10.4 s to 17.4 s.
- **`bex_agent_session_boot_seconds{phase,source}`**, from the raw counters of 172 bex-api pods, with their resets:

  | boots | `clone` | `checkout` | `setup` | `first_model_request` |
  | --- | --- | --- | --- | --- |
  | 10 with no `source` (before `ed4eeb79af`) | 43.0 s | 1.6 s | 0.04 s | 0.66 s |
  | 7 `clone` | 10.1 s | 0.51 s | 0.03 s | 2.5 s |
  | 283 `snapshot` | — | 23.0 s | 0.04 s | 0.65 s |
  | 54 `none` (no repository) | — | — | 0.84 s | 2.7 s |

  - Matched to the turns by time, each of the 290 turns has its sample: 10 with no `source`, 275 `snapshot` and 5 `clone`. Point 3's second half holds.
  - The other 64 samples are turns of sessions no longer in bex-db, 54 of them with no repository. The QA user's `bex-canary` created 37 sessions in the window, and none of them is left.
  - A snapshot boot has no `clone` phase by design: its `checkout` includes the driver starting and the fetch of the latest code. That 23 s is now the boot, and it is w22/m1216's to read.
- **No on-demand fetches.** No turn minted more than 137 Git credentials; under the blobless clone, the 12 busiest minted 716 to 1,959 each. The snapshot boot was replayed against GitHub: a day-old `--filter=blob:limit=1m` clone of the default branch at `b22bb08fac`, then the session's fetch of the current base by its id, then a checkout. The 7-day `git log --name-only --diff-filter=AMCR`, `git log --stat -50` and `git show --stat` made 0 on-demand fetches with git 2.39.5, the agent image's (Debian bookworm), and 0 with git 2.54, which also ran a 7-day `git log -S`. A blobless clone of the same history made 1,609 for that `log --diff-filter` command.
- **Where the rise comes from: the agent's own commands.**
  - Git mints before the first model request fell from 9.2 to 3.9 a turn: a snapshot boot makes one `ls-remote` and one fetch.
  - After it, they rose from 14.6 to 22.5. Count the runs of 10 or more mints less than 8 s apart. During the agent's own loops over `git ls-remote`, `git fetch` or `git push`, those runs held 9.1 mints a turn (2,627), against 2.6 before (680). One such loop is `for b in $(git ls-remote origin 'refs/heads/bex-agent/*' …); do git ls-remote --heads origin $b; done`. During its other fetches and pushes they held 2.7 a turn (786), against 0.3 before (84).
  - `gh` read mints rose from 7.8 to 11.2 a turn, as the agent ran `gh` 5.3 times a turn where it ran it 3.0 times.
  - 6 runs, 152 mints (0.5 a turn), came while no network command of the agent's ran. Two of them came during a checkout and the 7-day rename log, which the replay does not make fetch, so they stay unexplained.
- **Turns that ran `git blame`:** 1 of 290, with 54 Git mints. The other 289 averaged 26.4.
- **Against the definition of done.**
  - Point 1 holds: the driver tests.
  - Point 2 holds over the 7 days w22/m1216's snapshot boot has run: 26.9 s p50 and 36.5 s p90 on the larger repository, and 26.2 s p50 from prompt accepted to the first model request. Over t004's own 7 days from 2026-12-22T22:40Z, the p90 is 40.7 s, 0.7 s over. That comes from the 8 turns that booted from the 1 MiB clone before the snapshot boot arrived: the clone alone does not reach point 2 (49.8 s p50).
  - Point 3 does not hold as written: a turn mints 26.5 Git credentials where it minted 23.8, and 37.7 in all where it minted 31.5. The cause it guards against, on-demand fetches of file contents, adds no measurable mints. The rise is the agent's own network commands and `gh` calls, which no clone filter changes. Its second half, a boot sample for every turn, holds.
- **Remaining gate (the user, through `/unblock w22`):** how to read point 3. Either it asks that the clone add no mints, which the evidence above shows, and the milestone closes. Or it asks for no more mints a turn than before, whatever the agent runs. Then the milestone waits for an item that lowers the mints of the agent's own requests. The one mechanism named so far is reusing one GitHub token for a session's Git requests (§ Source + Goal linkage, "Not filed (2026-12-14)"). That changes a security mechanism, so only the user can ask for it. Nothing else in this milestone is left to implement.
- **Next:** t007 on the first answer, or the item the user names on the second.
