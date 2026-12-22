# w41 · m5 — Rollback reach follows Render's rewritten retention: the plan's builds plus the live one, a Free web service's builds expire after 7 days, and a target must have the service's runtime

**Worker:** worker41 **Goal:** a service rolls back exactly as far as the same service does on Render. On Hobby that is its five most recent replaced builds besides the live one, 15 on Pro, and 30 on Scale and Enterprise. A Free web service rolls back to any replaced build younger than 7 days, however many deploys sit between. No service rolls back to a deploy built for a runtime other than its current one. REST, GraphQL, MCP and the dashboard's Deploys list agree, and ADR018 and ADR060 say so. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The registry keeps the plan's builds plus the serving one | 45m | — |
| [t002](t002.md) | A Free web service's builds expire 7 days after they are built, replacing the two-deploy cap | 1h | — |
| [t003](t003.md) | The registry drops a Free web service's expired builds | 45m | t001, t002 |
| [t004](t004.md) | A rollback to a deploy built for another runtime is refused | 1h | — |
| [t005](t005.md) | The Deploys list and a deploy's page offer no rollback the API refuses | 45m | t002, t004 |
| [t006](t006.md) | ADR018 § Deploys Rollback, ADR060 D4 and the docs ledger say what bex does | 30m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, about 6h10m**.

## Definition of done

- **Plan retention.** A Hobby service with a linear history of seven deploys that went live (the live one and six replaced) rolls back to its fifth replaced deploy. A rollback to its sixth answers the existing "no longer stored" 409, and that deploy reads `buildAvailable: false`. This holds on REST, GraphQL and MCP. Pro and Scale reach 15 and 30 replaced deploys the same way.
  - The operator renders 6, 16, 31 and 31 `live-` tags for Hobby, Pro, Scale and Enterprise.
  - `python3 scripts/verify-zot-retention.py --kept-builds` passes on the pinned Zot with those counts.
  - The pricing table, the plan comparison and the plan-change effect still say 5, 15 and 30, as render.com/pricing does.
- **Free expiry.** A Free web service rolls back to a replaced deploy whose build is 6 days old, and not to one whose build is 8 days old, however many deploys sit between.
  - The refusal is the "no longer stored" 409, with `buildAvailable: false`, and `deployActions` counts no such deploy as a target.
  - The live build never expires.
  - The rule holds while the saved or the running plan is Free (w5/m930). A paid web service in the same workspace is unaffected.
  - `freeRollbackDepth` and the "Deploy the saved … plan to roll back further" sentence are gone.
  - Either the registry drops a Free web service's non-serving builds once they are 7 days old (t003), or ADR060 D4 records why the pinned Zot cannot do it and a w41 note carries the gap.
- **Runtime.** A rollback to a deploy built for a runtime other than the service's current one is refused with a 4xx that names both runtimes, on REST (`POST /v1/services/{serviceId}/rollback`), GraphQL (`rollbackService`) and MCP (`rollback_deploy`).
  - No deploy row opens, and auto-deploy stays on.
  - `deployActions` counts no such deploy as a target, and the dashboard's Deploys list and the deploy's page offer it no Rollback.
  - A deploy that recorded no runtime is not refused.
- **Docs.** [ADR018 § Deploys](../../../docs/ADR018/deploys.md) Rollback (its rule (4) and its **Build retention**, **Builds kept follow the workspace plan**, **Free instances** and **While a plan change waits for its deploy** notes), [ADR060](../../../docs/ADR060-build-worker-reliability-and-performance.md) D4 and the `free` and `rollbacks` rows of [docs-pages.md](../../../docs/render-artifacts/docs-pages.md) say what bex does now.
- **Suites.** These pass:
  - `go test ./...` in `lego/backend`, `go test ./internal/deploys/... ./internal/core/...` included;
  - `make test` and `make lint` (from `lego/operator/`);
  - `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** [w41/007](../done/007.md), filed by [w41/m4/t002](../done/m4/done/t002.md) and [w41/m4/t003](../done/m4/done/t003.md) on 2026-12-21 and promoted by `/loopx w41` on 2026-12-22 at `origin/main` `e9c8054242`.
  - **Render, render.com/docs/rollbacks** (hash `0619cae32d5e`, read 2026-12-21):
    - § Build retention: "Render retains the most recent build artifacts for each service, up to a maximum number based on your workspace plan": Hobby "5 + current live build", Pro "15 + current live build", Scale "30 + current live build". render.com/pricing still reads "5 builds retained", 15 and 30.
    - Same section: "a build artifact for a free web service expires 7 days after it's created, _unless_ it's the service's current live build artifact. This behavior is independent of the build retention limit."
    - FAQ: "A build artifact does not count toward your service's build retention limit until it is used in at least one successful deploy."
    - § Rollback eligibility: "The service's current runtime (Node.js, Docker, etc.) matches the runtime used by the target deploy."
  - **Render, render.com/docs/free** (hash `f97151ea0ce4`) now lists "Rollbacks" for Free web services with no qualifier. Until this read it said "(only to the two most recent previous deploys)".
  - **bex at `e9c8054242`:**
    - `core.keptBuilds` (`lego/backend/internal/core/plan_gate.go:253`) is 5, 15, 30 and 30, projected onto every App as `app.bex.co/kept-builds` (`lego/backend/internal/store/reconciler.go:3857`).
    - The operator's Zot policy keeps that many of an App's newest `live-` tags, the serving build among them (`lego/operator/internal/registry/kept_builds.go`). So a Hobby service has 4 rollback targets where Render's has 5; w7/m429's production check saw "a rollback to its sixth answered 409".
    - A Free web service rolls back only to its two most recent replaced deploys (`freeRollbackDepth`, `lego/backend/internal/deploys/actioncaps.go:186`; w8/262, w5/m930), and nothing expires its builds by age.
    - No check refuses a target built for another runtime, though bex lets a service change runtime (`applyRuntimeChange`, `lego/backend/internal/apps/runtime_change.go:65`). The deploy row records the runtime it built with (`store.Deploy.Runtime`, `lego/backend/internal/store/store.go:423`).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Rollback reach is customer-facing: it decides which deploys the Deploys list offers and which rollbacks the API accepts. ADR018 § Deploys marks the Rollback row ◐ for these three rules.
- **Expected outcome:** the same service rolls back to the same deploys on bex as on Render. A Hobby service gains one rollback target. A Free web service trades its two-deploy cap for a week of builds. A service that changed runtime can no longer roll back onto a build its current runtime cannot run.
- **Why now:** Render rewrote its rollbacks page on 2026-12-21, and w41/004, w41/005 and w41/006 shipped its other three rules. Retention and runtime are the last of the four still apart, and the Free cap now contradicts render.com/docs/free.
- **Design (the item's open choices, decided for parity):**
  - render.com/pricing still says 5, 15 and 30, so the plan's count stays 5, 15 and 30 on every user-facing surface. Only the registry keeps one more `live-` tag, the serving build.
  - A build's age is counted from its creation, which is the first deploy of the service that ran its digest. A deploy that reused an earlier build, such as a configuration-only deploy, a restart or a rollback, carries that build's age, not its own.
- **Render parity task included (t007):** the milestone changes what REST, GraphQL and MCP accept and what the dashboard's Deploys list offers.
- **Related, not duplicated:** [w41/014](../014.md) (an environment Save and deploy after a rollback pulls the saved tag again) is a separate item from w41/006, and nothing here changes it.
