# w2 · m1206 — A push whose file list GitHub cut, or a force push that drops commits, still deploys and syncs what it changed

**Worker:** worker2 **Goal:** Root Directory, Build Filters and Blueprint auto-sync judge what a push really changed, not only the files its payload lists. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A cut file list never makes a service ignore a push](t001.md) | 10m | — |
| t002 | [A force push also counts the files of the commits it dropped](t002.md) | 15m | — |
| t003 | [A Blueprint syncs when its file changed, even if the push does not list it](t003.md) | 15m | t001, t002 |
| t004 | [The filters artifact and the ledger state both cases](t004.md) | 5m | t001, t002, t003 |
| t005 | [Render parity](t005.md) | 10m | t004 |
| t006 | [Simplify](t006.md) | 10m | t005 |
| t007 | [Test coverage](t007.md) | 15m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

Total: **8 tasks, ~1h30m**. `est` is a `/loopx` worker's own execution time, with focused test runs. It leaves out CI, the production pin and the waits for them.

## Definition of done

1. A push with a commit of 3,000 listed files, or with 2,048 commits, deploys every service whose verdict would have been `root_directory` or `build_filter`, with no GitHub request (tests).
2. A force push whose dropped commits touched the Root Directory deploys the service. An amended docs-only commit is still ignored (tests).
3. In both cases a Blueprint whose file differs between `before` and `after` syncs, and one whose file is the same does not (tests).
4. When GitHub cannot answer, or answers with its 300-file limit, the push deploys and syncs (tests).
5. An ordinary push makes no extra GitHub request, and a skip phrase still skips every push (tests).
6. On production, a force push that drops a Root Directory commit deploys a bex-owned fixture service, and an amended docs-only push does not.
7. `auto-deploy-filters.md` and both ADR018 rows state the two cases and mark Render's part as inferred; `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-24), item 2. Verified against Render and bex by an independent agent on 2026-12-25 and filed by `/pm to w2`.
- **Render, documented:** [monorepo support](https://render.com/docs/monorepo-support): "Render only triggers an autodeploy if your changes affect files anywhere under that directory"; [Blueprints](https://render.com/docs/infrastructure-as-code): each push to the linked branch that modifies the Blueprint file triggers a sync.
- **Render, inferred:** that both rules cover dropped commits and very large pushes. Nothing was found on how Render works out the changed files, on force pushes or on limits.
- **GitHub, documented:** the push schema in [rest-api-description](https://github.com/github/rest-api-description) says "A maximum of 3000 changed files will be reported per commit" and "The array includes a maximum of 2048 commits"; [compare](https://docs.github.com/en/rest/commits/commits) returns "up to 300 changed files for the entire comparison".
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the Build Filters row of [ADR018 services](../../../docs/ADR018/services-lifecycle.md) and the Blueprint row of [ADR018 deployment sources](../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** a wide refactor or a reset of the branch reaches every service it changes, and the Events page stops naming a false reason.
- **Why now:** both cases are reachable today. A 3,000-file commit is about 240 KB of payload, under the webhook's 1 MiB cap, and a force push is any size. Only the 2,048-commit case also needs w2/m1207.
- **Reproduced on 2026-12-25** at `d0e1caa77c`: a 3,000-file commit and a force push were both recorded as `commit_ignored/root_directory`, with no Blueprint sync.
- **Supersedes** the out-of-scope line of w1/m18/t004, which left a compare fallback out on an outdated 20-commit cap.
- **Render parity task included** (t005): a tenant-facing fix, with no new field.
- **Not here:** the empty file lists GitHub's schema allows for very large commits. No GitHub document says when that happens, and an empty push already deploys. Nor bex's `commit_ignored` events for Root Directory and Build Filters, which Render seems to record only for skip phrases (w2/147).
