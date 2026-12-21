# w41 · m4 — Render docs round 15: re-read the 31 changed pages and give the two new ones a row

**Worker:** worker41 **Goal:** every Render docs page that changed since its row in `docs/render-artifacts/docs-pages.md` was written is re-read and its disposition re-checked, the two pages Render added have rows, and each gap the reading finds has a board owner. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Sandbox pages (6) | 1h | — |
| [t002](t002.md) | Plans, billing and Postgres pages (4) | 1h | — |
| [t003](t003.md) | Deploy, runtime and integration pages (12) | 1h30m | — |
| [t004](t004.md) | The two new pages: Outbound Connection Limits and Deploy a software factory | 45m | — |
| [t005](t005.md) | Workflows pages (9) as non-goal | 15m | — |
| [t006](t006.md) | Simplify | 15m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Test coverage | 20m | t001, t002, t003, t004, t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~5h15m**.

## Definition of done

1. `bash scripts/render-docs-drift.sh` exits 0. Pages Render rewrites while this runs are re-read too.
2. Each changed row has the new hash and a disposition and pointer re-checked against the page as read. Where a `matched` or `partial` claim no longer holds, the ADR018 row says what changed, and the gap has a board owner filed with `/pm add` (not built here).
3. `outbound-connections` has a row, and ADR018 has a row for it in § Services & lifecycle beside Outbound SMTP ports. That row puts Render's limits next to bex's answers and makes each difference an unsigned divergence with an owner. Render's side: 800 outbound connections per Free instance and 3,000 per paid one; 4,096 per sandbox under allow-all, 1,024 under an allow-list, none under deny-all; port 25 blocked for sandboxes too; and the metadata Render collects.
4. `deploy-a-software-factory-on-render` has a row with its disposition.

## Pages (from `render-docs-drift.sh` at `a86545a736`)

- **Sandboxes (t001):** `sandboxes`, `sandboxes-limits`, `sandboxes-creating`, `sandboxes-sdk-typescript`, `sandboxes-sdk-python` (partial), `shared-filesystems` (gap).
- **Plans, billing and Postgres (t002):** `free` (matched), `platform-features-by-plan`, `compute-plans`, `postgresql-creating-connecting` (partial).
- **Deploy, runtime and integrations (t003):** `scaling`, `rollbacks`, `metrics-streams-reference`, `bun-version`, `node-version`, `language-support`, `deploy-astro` (matched); `docker-secrets`, `infrastructure-as-code`, `oidc`, `cli-reference`, `connect-to-mongodb-atlas` (partial).
- **Workflows (t005, non-goal):** `workflows`, `workflows-limits`, `workflows-defining`, `workflows-running`, `workflows-sdk-typescript`, `workflows-sdk-python`, `how-to-retry-a-refund-workflow`, `how-to-run-chat-turns-as-tasks`, `how-to-start-a-workflow-from-an-http-endpoint`.
- **New (t004):** `outbound-connections` (hash `cdad88933890`), `deploy-a-software-factory-on-render` (hash `0a2340e63f95`).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-21), item 4, filed by `/pmx them all to w41`. `bash scripts/render-docs-drift.sh` exits 1 at `origin/main` `83f2c5dd57` (28 changed pages, 2 new) and at `a86545a736` (31 changed, 2 new). The job runs daily in `.github/workflows/render-schema-drift.yml` and "never writes the ledger", so its findings wait for a board item.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018](../../../docs/ADR018-render-parity.md), whose rows are only as good as the pages they were checked against.
- **Expected outcome:** the docs drift job is green; ADR018's `matched` rows hold against Render's pages as they read now; Render's outbound connection limits are in the ledger with bex's answers.
- **Why now:** `matched` rows (`scaling`, `rollbacks`, `free`, the runtime version pages) may no longer be true, and `outbound-connections`, a customer-facing page on limits and blocked ports, is cited nowhere in the repository. The sandbox pages also cover the plans [w41/001](../001.md) refuses.
- **Render parity task omitted:** this milestone changes ledger rows and docs only; each gap it finds is filed as its own item and built there.
- **Tip:** `RENDER_DOCS_CACHE=<dir>` with `scripts/render-docs-drift.sh restore <dir>` (needs a GitHub token for the CI artifact) makes the job quote the paragraphs that changed; without it, read each page against its row's claims.
