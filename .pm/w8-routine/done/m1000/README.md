# w8-routine · m1000 — A Blueprint with a Free background worker creates the file's other resources and fails at the worker, as on Render

**Worker:** worker8 **Goal:** a `render.yaml` whose new worker says `plan: free` plans and applies on bex; its other resources are created, and the sync fails at the worker and names the refusal. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR049 and ADR018 state what Render does with a Free worker, and what no record shows — **DONE** | 30m | — |
| [t002](done/t002.md) | Validate and plan take a new Free worker, and the plan warns at its `plan` — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The apply creates what waits for no other new service, fails at the worker, and keeps what it wrote under the Blueprint — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Every verb that applies a file answers the partial apply the same way, and the next sync finishes it — **DONE** | 1h | t003 |
| [t005](done/t005.md) | The dashboard and the CLI show which resources were created and why the worker was not — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity, with a production walk — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 6h40m**.

## Definition of done

1. On production, in `bex-canary`, a file with a Free web service and a new Free worker validates and plans. Its sync creates the web service and ends `error`: the web service's action reads `success`, and the worker's reads `error` with today's words, "a background_worker requires a paid plan; plan must be one of …". REST, GraphQL, MCP, the CLI and the dashboard each name that refusal, and no worker exists.
2. A sync of the same file without the worker, or with a paid plan on it, succeeds and creates what is missing. The web service made by the first sync belongs to the Blueprint, so no plan offers to associate it.
3. A file refused for anything else still writes nothing. A file with only valid resources plans and applies as before.
4. ADR049 states what Render does, from the records below. ADR018's Blueprint row (`docs/ADR018/deployment-sources-iac.md`) lists whatever still differs, for the user's sign-off.

## Evidence from Render

Read 2026-12-31 with `GET` requests alone, every Render deployment record of the four repositories, oldest included. [ADR049](../../../../docs/ADR049-render-yaml-parity.md#four-shapes-renders-schema-refuses-and-its-server-syncs-w8-routinem998-2026-12-31) says how to read them. Each row is that repository's first Render record of any kind, at a commit whose file has a new worker on `plan: free`.

| Repository and commit | Other resources in the file | What Render deployed there | The worker |
| --- | --- | --- | --- |
| `dant30/super_legit_advance@fc343cf1` | web service, static site, Key Value, Postgres | the database at 2026-03-05 20:50:41Z, the static site a second later, the web service at 20:52:27Z | never deployed. The next version of the file kept it on Free, and the one after dropped it |
| `moon-chm/GreenXchange@6e890726` | two web services, one of which takes the other's `host`, Key Value, Postgres | the database at 2026-08-16 17:17:12Z, the referenced web service at 17:18:49Z. **The web service that references it: nothing** | never deployed. `4e790c43` (17:20:42Z) took it out of the file and changed no other entry, and the missing web service was deployed at 17:20:49Z |
| `Be3pReDeL/AppsFlyer-Event-Sender-Service@db10e237` | web service, Key Value | the web service at 2026-02-18 11:02:10Z | `4afcc903` (11:04:28Z) changed only its plan in the file, to `starter`, and it was deployed at 11:04:33Z |
| `isaac-ndungu/e-store-server@b0029ae4` | web service, Key Value | the web service at 2026-09-13 15:43:09Z | never deployed; the file still has it on Free |

**What they prove.** Render does not refuse the file. It starts to apply it, and creates resources of it before the worker fails.

- The first two rows rest on a database, which only a Blueprint ties to a repository, and Render had deployed nothing from either repository before that commit. So no service of it existed already, and no auto-deploy wrote the record.
- In the third, a push that changed only the worker's plan deployed the worker five seconds later. So a Blueprint was already attached, and it had been applied with the worker on Free.
- The fourth is one lone service, which could have been made by hand. It proves nothing alone.

**What they do not prove: that Render creates everything else.** In the second row it did not. The service left out is the one that references another service of the same sync, and it came as soon as the worker was gone. Two other explanations fail:

- Render waiting for the referenced service, whose first build failed at 17:19:14Z: `pramod213/pramod-portfolio@a37f7ada` ([w8-routine/m998](../../done/m998/README.md#evidence-from-render)) has two services that reference each other's `host`, and Render deployed them a second apart, twice.
- A fault in the entry itself: the next commit left it as it was.

**The rule bex takes, which fits all four files:** the sync writes every service that references no service still to be created, the worker's own create fails among them, and the sync ends there. The part about what comes after rests on one repository.

**No record shows:**

- the words Render uses. A search result quotes a community thread about a Blueprint's worker refused on the Free plan, but the forum's host did not resolve and its archive refused the read;
- whether Render's validate reports the plan;
- a new private service on Free. Its plan has the same enum in Render's published schema (`serverPlan`, which lists `free`), so the file check cannot tell the two apart;
- an existing paid worker whose entry turns to Free.

A cron job stays refused with the whole file: its enum (`cronPlan`) has no `free` ([w8-routine/048](../../done/048.md)).

## Source + Goal linkage

- **Source:** promoted from [w8-routine/600](../../done/600.md) on 2026-12-31 by `/loopx w8-routine`, itself a follow-up from routine `cli-qa`, sweep `d31a`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); a `render.yaml` that works on Render works on bex.
- **Expected outcome:** a customer whose file holds one Free worker gets the rest of the application and a sync that says what to change, where bex creates nothing today.
- **Why now:** w8-routine/m998 took the four other shapes these records answer, and this whole-file refusal is what is left of what they show.
- **Severity:** minor. The refusal names its cause and its line, and one edit gets past it.
- **Render parity is included**, because every surface that validates, plans or applies a Blueprint changes.
- **Not in this milestone:** the dashboard showing a plan's warnings ([w8-routine/601](../../done/601.md)), and a database's deployment on GitHub ([w8-routine/602](../../blocked/602.md)).

## Findings from triage (2026-12-31, `7e423a1a29`)

- **The refusal:** `validateBlueprintService` (`lego/backend/internal/apps/deploy.go`) rewords `freePlanForTypeError` with `blueprintFreePlanMessage`. Validate, the plan, the one-step create and `deployParsedStackPreflight` all run it.
- **A second one behind it:** `previewStackCreates` (`blueprint_preview_creates.go`) plans each create, so it refuses the same worker once the first check lets it through.
- **The apply already stops at a failed service** and records each action's state (`applyStackServices`, `blueprintSyncActionTracker`). Three things are missing:
  - the order. `referencedFirst` keeps the file's order, so a static site listed after the worker would not be created, where Render created it;
  - the claim. `stampBlueprintOwnership` runs only after a complete apply, so what a failed one wrote does not belong to the Blueprint;
  - the tail. The groups' moves and links, the held environment settings and the recorded ports also run only after a complete apply.
- **Text to amend in ADR049:** "What validate refuses, the apply refuses before it writes". Both quotes from Render there still hold, because to Render a Free worker is not an error in the file.

## Unblocked and closed 2026-12-31

- **Unblocked (`/pm unblock`, verified evidence):** production's pin `8f3f6ddb2044` (`chore(deploy)` `54ed4263ed`) carries `8f3f6ddb20`: `git merge-base --is-ancestor 8f3f6ddb20 8f3f6ddb2044` exits 0, and the `deploy` job that rolled it succeeded at 12:19:51Z (run `52959951408`). No other gate was left.
- **Definition of done, on that pin:** all four points hold. Of the second point's two ways, the file without the worker was walked, by an approval in `bex-canary` and by a push in workspace `bex`. The worker on a paid plan rests on a test of the deployed commit, because the walk was to cost $0. [t006](done/t006.md) has the answers of each surface and the cleanup.
- **What still differs, or may:** no Render record answers it. ADR018's Blueprint row lists it as an unsigned divergence, and [w8-routine/604](../../blocked/604.md) owns it.
