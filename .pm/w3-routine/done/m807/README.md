# w3-routine · m807 — Suspending a sandbox with up to 10 GiB written finishes within the 60 seconds `sandboxes suspend --wait` waits

**Worker:** worker3 **Goal:** `bex sandboxes suspend <id> --wait` (Render CLI's and SDKs' 60-second wait) exits 0 on production for sandboxes with up to 10 GiB written (replacing the ~47.6 s at 1 GiB / ~117 s at 4 GiB rootfs-commit bottleneck), while preserving filesystem durability on resume, tenant isolation in `opensandbox-snapshot`, and Render status semantics across REST, GraphQL, MCP and the CLI. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure where sandbox suspend time goes on production (0, 1, 4 GiB; first vs second suspend) and pick the speedup mechanism — **DONE** | 45m | — |
| [t002](done/t002.md) | Implement the chosen suspend speedup in the sandbox controller / image-committer / backend — **DONE** | 90m | t001 |
| [t003](done/t003.md) | Production verification: `sandboxes suspend --wait` exits 0 at 1, 4 and 10 GiB written, with intact resume — **DONE** | 60m | t002 |
| [t004](done/t004.md) | Update `docs/cli-compatibility-checklist.md`, `docs/ADR042-sandbox-cluster-substrate.md` (D5) and `docs/ADR104-sandbox-render-parity.md` — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — sandbox suspend, status transitions and resume across REST, GraphQL, MCP, CLI and SDKs — **DONE** | 25m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~5h05m**.

## Definition of done

1. **Measured root cause:** production breakdown of a 1 GiB and 4 GiB suspend (freeze, containerd commit/diff, compression, Zot push, and whether a second suspend re-commits the first layer) is recorded in ADR042 § D5 and guides the implementation.
2. **Fast, durable suspend implemented and tested:** the chosen mechanism lands with automated tests covering both the happy path and failure/concurrency edges (e.g., failed commit/push, concurrent resume while a push is in flight if freeze-first is chosen, tenant-namespace isolation in `opensandbox-snapshot`, and per-workspace Zot ACL scoping).
3. **Production verification:** after production's pin carries the fix, `bex sandboxes suspend <id> --wait -o text` exits 0 within 60 s in `bex-canary` (plan `1c-2g`, disposable sandboxes terminated afterwards) for sandboxes with 1 GiB, 4 GiB, and 10 GiB of incompressible data written in `/root` (or, if a hard substrate ceiling below 10 GiB remains after exhausting the practical commit/freeze mechanisms, the exact measured ceiling is documented honestly), and resuming each sandbox via `bex sandboxes exec` reads back the written data intact (checksum match).
4. **Docs and parity ledgers in sync:** `docs/cli-compatibility-checklist.md` (the `sandboxes suspend` rows and SDK v1.11.0 `suspend` row) records the measured 1, 4, and 10 GiB timings and clears the `w3-routine/185` limitation (or states the verified ceiling); `docs/ADR042-sandbox-cluster-substrate.md` § D5 and `docs/ADR104-sandbox-render-parity.md` record the mechanism and timings.

## What triage found (2026-12-06, `/loopx w3-routine`, at `c180253391`)

- **Premise holds:** `lego/backend/internal/sandbox/service.go` (`Suspend` → `lifecycle` → `clientSuspend` → `Client.Suspend`) delegates pause directly to OpenSandbox, whose controller (`deploy/opensandbox/controller.Dockerfile`, pinned commit `e95681e791b33b3893033940cbeaa5ab192bf21b`) runs `image-committer:v0.1.0` (`deploy/gitops/base/values/opensandbox-controller.values.yaml`) in `opensandbox-snapshot` to commit and push the rootfs image to Zot before reporting `Paused` (`suspended`).
- **Limitation still open:** `docs/cli-compatibility-checklist.md` (v2.38.0 → v2.40.0 delta, command checklist, and SDK v1.11.0 `suspend` row) still lists `w3-routine/185`: 12.5 s empty, 47.6 s at 1 GiB, 117 s at 4 GiB (exceeding Render CLI's 60 s `--wait` timeout).
- **Distinct from `w2/m322` and `w3-routine/194`:** `w2/m322` (blocked on upstream gVisor `containerd-shim-runsc-v1` checkpoint support, `gvisor#14760`) tracks full memory/process checkpoints; this milestone makes the current rootfs-commit suspend fast enough for Render CLI/SDK `--wait` until runtime snapshots replace it. `w3-routine/194` tracks the separate controller race where a suspend immediately after a resume can be swallowed; keep that race in mind during t001/t003 multi-suspend measurements.
- **Why promoted:** `w3-routine/185` itself estimates ~4h across multiple tasks: production profiling of the commit/compression/push phases, implementing the speedup across controller/committer/backend, production rollout and 1/4/10 GiB verification, Render parity across four surfaces, tests, and ADR/checklist updates (8 tasks, ~5h05m).

## Source + Goal linkage

- **Source:** inbox note [w3-routine/185](../185.md), filed by w3-routine/m747 t003 on 2026-12-03 from the Render CLI v2.40.0 production walk and promoted 2026-12-06 by `/loopx w3-routine`.
- **Goal linkage:** Render Sandboxes parity ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR042 § D5](../../../../docs/ADR042-sandbox-cluster-substrate.md), [ADR104](../../../../docs/ADR104-sandbox-render-parity.md)) and pillar 5 cloud coding-agent sandboxes.
- **Expected outcome:** `bex sandboxes suspend <id> --wait` (and Render CLI/SDK clients waiting up to 60 s) succeeds reliably on sandboxes with gibibytes of workspace/build data written, instead of timing out with exit 1 while the suspension completes a minute later.
- **Why now:** Render CLI v2.39.0+/v2.40.0+ ships `sandboxes suspend --wait` with a fixed 60-second client timeout (`pkg/sandbox/wait.go`), and sandboxes provide a 40 GB writable filesystem; failing at ~2–4 GiB makes `--wait` unusable for realistic coding/build sandboxes.
- **Render parity task included:** tenant-visible sandbox lifecycle (`suspend`, `status`, `resume`) across REST, GraphQL, MCP, Render CLI, and Render SDKs.

## Unblock record (2026-12-06)

- **Affected IDs:** `w3-routine/m807` (`t003`–`t008`)
- **Source:** verified evidence (`git merge-base --is-ancestor 5cef19d592 915739057174` exited 0; `db5646ab09` pinned production platform images to `915739057174`, including `opensandbox-controller` `@sha256:b26bb991…` and `image-committer` `@sha256:df3f2e3f…`).
- **Remaining gates:** none.
- **Next steps:** run `t003` live verification in `bex-canary` (0, 1, 4, 10 GiB suspend `--wait`, second suspend, immediate resume checksum check, clean teardown), then complete `t004`–`t008`.

## Unblock record (2026-12-07)

- **Affected IDs:** `w3-routine/m807` (`t003`–`t008`)
- **Source:** verified evidence (`git merge-base --is-ancestor 592372e8e8 3709f51a9c45` exited 0; `f8756baf95` pinned production platform images to `3709f51a9c45`, including `opensandbox-controller` `@sha256:d0a2f64f…` and `image-committer` `@sha256:9fe58a5b…`, verified live on `opensandbox-system` controller pods with `--freeze-first-pause=true`).
- **Remaining gates:** none.
- **Next steps:** run `t003` live verification in `bex-canary` (0, 1, 4, 10 GiB suspend `--wait`, second suspend, immediate resume checksum check, clean teardown), then complete `t004`–`t008`.

## Unblock record (2026-12-07, Run 3)

- **Affected IDs:** `w3-routine/m807` (`t003`–`t008`)
- **Source:** verified evidence (`git merge-base --is-ancestor 1e82f5b842 ed5c0c6e3a15` exited 0; `0f194fa69a` pinned production platform images to `ed5c0c6e3a15`, including `opensandbox-controller` `@sha256:909e590d…` and `image-committer` `@sha256:3e38f68e…`, verified live on `opensandbox-system` controller pods with `--freeze-first-pause=true`).
- **Remaining gates:** none.
- **Next steps:** run `t003` live verification in `bex-canary` (0, 1, 4, 10 GiB suspend `--wait`, second suspend, immediate resume checksum check, clean teardown), then complete `t004`–`t008`.

## Unblock record (2026-12-07, Run 4)

- **Affected IDs:** `w3-routine/m807` (`t003`–`t008`)
- **Source:** verified evidence (`git merge-base --is-ancestor ef359255ca b8b2db66a2dd` exited 0; `6548c87f09` pinned production platform images to `b8b2db66a2dd`; `bex-controller-manager` updated `zot-config` Secret in `bex-registry` at `2026-12-07T16:10:54Z` to `readTimeout: "10m"`, `writeTimeout: "10m"`, and `kubectl -n bex-registry rollout restart sts/zot` reloaded `zot-0` cleanly).
- **Remaining gates:** none.
- **Next steps:** complete `t003` live 10 GiB `bex sandboxes suspend --wait` + immediate-resume SHA-256 verification in `bex-canary`, then complete `t004`–`t008`.

## Closeout summary (2026-12-07)

- All 8 tasks (`t001`–`t008`) and all 4 Definition of Done items are verified:
  - Freeze-first pause shipped across `deploy/opensandbox/patches/controller-fast-pause.patch`, `deploy/opensandbox/patches/image-committer-freeze-first.patch`, `deploy/opensandbox/image-committer.Dockerfile`, `lego/operator/internal/registry/zotconfig.go` (`10m` Zot HTTP timeouts), and `lego/backend/internal/sandbox/` (`LongResumeWait=10m`, `awaitSnapshotImage`, `isSnapshotPending`).
  - Verified on production in `bex-canary` (`1c-2g` disposable sandboxes, all terminated afterwards, disposable API keys deleted, QA sessions logged out) across pins `ed5c0c6e3a15` and `b8b2db66a2dd`: `bex sandboxes suspend --wait -o text` exited **0** in **6.07 s** (0 GiB), **2.03 s** (1 GiB), **2.13 s** (4 GiB, 1+3 GiB second suspend), and **3.96 s** (10 GiB incompressible), with immediate `bex sandboxes exec` returning exact byte-for-byte SHA-256 matches (`7.65 s`, `52.35 s`, `145.37 s`, `653.26 s`), idempotent CLI/REST/GraphQL/MCP suspend during background commit, `409 sandbox_not_running` parity, zero wedged pods, and zero leaked `opensandbox-snapshot` Jobs.
  - Updated `docs/cli-compatibility-checklist.md`, `docs/ADR042-sandbox-cluster-substrate.md` (§ D5), and `docs/ADR104-sandbox-render-parity.md` (§ D10).
