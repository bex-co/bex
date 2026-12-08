# w33 · m590 — A build that runs out of memory fails fast as a tenant OOM, with Render's `build_ended` reason and accurate SLO and billing

**Worker:** worker33 **Goal:** a build killed for exceeding its 8 GB memory limit fails on its first attempt (no 2× backoff retry), tells the user the build ran out of memory instead of blaming an infrastructure reason, emits Render's `build_ended.reason.failure.oomKilled` across REST, GraphQL and MCP, stops counting as an infrastructure failure in SLO metrics, and bills `build_seconds` as a failed tenant build. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Fail build Jobs fast on OOM (exit 137 after `DisruptionTarget: Ignore`), classify as `FaultTenant`, and surface structured OOM status on `App.Status` — **DONE** | 1h | — |
| [t002](done/t002.md) | Report a memory-limit failure message (both container `OOMKilled` and child exit 137 in BuildKit) and bill `build_seconds` as a tenant failure — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Populate `build_ended.reason.failure.oomKilled` (`memoryLimit`) across REST, GraphQL and MCP — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004 |
| [t007](done/t007.md) | Closeout (live check on production) — **DONE** | 30m | t005, t006 |

Total: **7 tasks, about 4h30m**.

## Definition of done

1. A build whose `buildkit` (or `clone`) phase is `OOMKilled` (exit 137) fails on attempt 1 without spending `backoffLimit` retries, while genuine `DisruptionTarget` node evictions are still ignored and retried.
2. The deploy failure message and final build log state that the build ran out of memory (naming the 8 GB limit and actionable guidance) instead of `"build failed for an infrastructure reason … trigger a new deploy to retry"`. This holds for both container-level `OOMKilled` and a BuildKit `RUN` child killed with exit 137.
3. The operator classifies build OOM as `FaultTenant` (`user_failed`, `ReasonBuildFailedUserError`, `app.bex.co/build-fault=tenant`), so it does not increment `infra_failed` / correlated infra-failure alerts, and `build_seconds` bills the build as a failed tenant build (matching ADR030 §13).
4. `build_ended` carries `reason.failure.oomKilled.memoryLimit` (matching Render's OpenAPI `Build Ended` schema) on REST, GraphQL and MCP.
5. Replayed on production with a disposable `bex-canary` fixture that exceeds 8 GB during its build command (then deleted): 1 attempt, OOM failure message, `build_ended.reason.failure.oomKilled` populated.

## Unblock (2026-12-08)

**Source: verified evidence (loopx w33), no user decision involved. Affects t007.** The release gate cleared: the newest `chore(deploy): pin platform images to <sha>` commit on `origin/main` is `4d19ff048d` (`… to 9ec74c2746af`, 2026-12-08 10:34 UTC), `git merge-base --is-ancestor ef4f6f7cd5 9ec74c2746af` and `git merge-base --is-ancestor 0b945250c1 9ec74c2746af` both exit 0, and production's `bex-controller-manager` and `bex-api` run its pinned digest (`sha256:491ddc993c32d44b5647e65284896edd67dae6abb30cbee5cf27bae69fa52b95`). Next: run t007 on production in `bex-canary` with a disposable fixture whose build command exceeds 8 GB RAM, confirm single-attempt `build_failed`, memory-limit failure wording, `build_ended.reason.failure.oomKilled.memoryLimit` on REST, GraphQL and MCP, delete the fixture (`404`), and close out.

## Production verification (2026-12-08)

Replayed on production pin `9ec74c2746af` (`4d19ff048d`; operator/API `sha256:491ddc993c32d44b5647e65284896edd67dae6abb30cbee5cf27bae69fa52b95`, dashboard `sha256:d78593aa87bf43b6a3925fc845fd001ffc22444fea47ad0a06991e6636990dca`) in `bex-canary` (`tea-daif693dqjvc73e7as3g`) on disposable Free native Node fixture `qa-20261208-m590-oom` (`srv-dcbu5ev9kblc73a8jnlg`, deploy `dep-dcbu5ev9kblc73a8jnm0`, build command allocating 40 × 256 MB `Buffer`s):

- **Single-attempt OOM fail-fast:** Job `bld-tea-daif693dqjvc73e7as3g-qa-20261208-m590-oom-gen-1` failed after 1 pod (`failed: 1`, `podCount: 1`) via `PodFailurePolicy` (`exit code 137 matching FailJob rule at index 2`), with `buildkit` `OOMKilled` (`exitCode: 137`) and `app.bex.co/build-fault: tenant`.
- **Operator status, deploy reason, and build log:** `App.Status` recorded `phase: Failed`, `BuildFailedUserError`, and `buildRun: {generation: 1, oomKilled: true, memoryLimit: "8G"}`. Deploy ended `build_failed` with `Ran out of memory (used over 8GB) while building your code. Reduce the memory your build uses: move work it does not need, such as type-checking, out of the build, or cap a Node.js build's heap with NODE_OPTIONS=--max-old-space-size`, and build logs closed with that line immediately before `==> Build failed 😞`.
- **REST, GraphQL, and MCP parity:** `build_ended` (`evt-q678jf72f8jn33vbaq7l`) returned `reason.failure: {evicted: false, oomKilled: {memoryLimit: "8G"}}` across REST (`list-events`, `retrieve-event`), GraphQL (`serviceEvents`, `serviceEvent`, plus `reasonCode: "oom_killed"` and `memoryLimit: "8G"`), and MCP (`list_service_events`, `get_service_event`).
- **Cleanup:** `DELETE` returned `204`, `GET` returned `404`, and the QA session was revoked (`qa-login.sh --logout`).

## Source + Goal linkage

- **Source:** Diagnosing a failed Vite SSR build in the first-party `bex` workspace (`2026-11-23`), filed via `/pmx them to w33`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and build-plane reliability ([ADR060 D2](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d2--failure-classification-distinct-exit-codes--podfailurepolicy-retry-only-what-retrying-can-fix)).
- **Expected outcome:** Deterministic build OOMs fail in one attempt with an accurate memory-limit diagnosis, clean platform SLOs, and accurate pipeline-minute accounting.
- **Why now:** Today every build OOM contradicts ADR060 D2 by burning 2 extra 8-minute retries, telling users to retry an "infrastructure" fault, paging/polluting infra-failure SLOs, and zeroing `build_seconds` billing.
- **Render parity task included:** Changes tenant-facing build failure wording and the `build_ended` event's `reason.failure.oomKilled` payload across REST, GraphQL and MCP.
