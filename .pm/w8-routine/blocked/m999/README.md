# w8-routine · m999 — A Blueprint service's deploys show on GitHub as deployments, as Render's do

**Worker:** worker8 **Goal:** each deploy of a Blueprint's service, on a repository connected through bex's GitHub App, is a GitHub deployment named `<branch> - <service>` with its state, the app's URL and a link to bex's deploy page. **Status:** blocked (t001–t004, t007 and t008 done in `0e7ae29f13`; t005 has shown on production that an installation without the App's new permission deploys as before; the rest of its walk needs the permission, and t006's comparison and t009 wait for that walk)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's deployment records are captured: what gets one, its fields, and the states a deploy goes through — **DONE** | 45m | — |
| [t002](done/t002.md) | bex's GitHub client creates a deployment and its statuses with a token that can do nothing else — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A worker writes each deploy's record and keeps it in step, without ever holding a deploy up — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The App's permission: manifest, ADR026, and what an installation that has not granted it sees — **DONE** | 30m | t002 |
| [t005](t005.md) | Production walk in workspace `bex` | 45m | t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

## Definition of done

- In workspace `bex`, a disposable `bex-co` repository whose `render.yaml` declares a Free web service and a static site is deployed by a Blueprint. `gh api repos/bex-co/<repo>/deployments` lists one deployment per deploy, by bex's App: environment `main - <service>`, the deployed commit, `in_progress` and then `success`, `environment_url` the service's URL and `log_url` the deploy's page on `dashboard.bex.co`.
- A deploy whose build fails reads `failure`. The next good one reads `success`, and GitHub shows the older one inactive.
- An installation without the permission deploys exactly as today, with no error on the deploy and no retry storm.
- With GitHub unreachable, a deploy goes live as fast as before.

## Evidence from Render

Read from public repositories with `gh api`, 2026-12-31.

- **Render's GitHub App holds `deployments: write`** (`gh api apps/render --jq .permissions`). bex's production App does not (`gh api apps/bex-co --jq .permissions`: checks read, contents, issues and pull requests write, members, metadata and statuses read), and nothing in `lego/` calls the deployments API.
- **The records.** 107 of 10,059 public repositories with a `render.yaml` hold deployments by `render[bot]`. The first 30 of each of 76 of them, 1,105 deployments, show:
  - `environment` is `<branch> - <resource name>`, `task` `deploy`, `production_environment` true, `transient_environment` false, `description` null, `payload` empty;
  - web, static, private and worker services get one, and so does a database. No Key Value store or cron job among them had one, and `viniciusadrian1/deliveryhub`, whose Blueprint declares a store, has records for its other three resources only;
  - a deploy's statuses are `in_progress` within a second of the record, then `success` or `failure`. An older one turns `inactive`, as GitHub does by default when a newer one succeeds;
  - `environment_url` is the `onrender.com` URL, for web services and static sites only;
  - `log_url` is the deploy's dashboard page (`/web/<srv>/deploys/<dep>`), or `/d/<id>` for a database;
  - another deploy of the same commit can add statuses to the same deployment, each with its own `log_url`.
- **Who gets one: Blueprint resources, as far as the records tell.** Of live `onrender.com` sites linked from their repository, 0 of 197 without a `render.yaml` had such a record, against 3 of 93 with one. In a second sample it was 0 of 64 against 1 of 52. One service in the 107 carries a name its repository's file does not. A search engine's summary of the Render community thread `when-does-render-com-create-an-environment-in-github/9147` says the same: have the service managed by a Blueprint, and its deployments update on GitHub. The thread itself could not be read, because its host did not resolve.
- **Render's docs name only the preview half.** `render.com/docs/service-previews`: "On GitHub, preview instances are represented as deployments associated with your PR". `feedback.render.com/features/p/github-deployments-integration` (222 votes) is still `planned`, so a service outside a Blueprint gets none today.

## Source + Goal linkage

- **Source:** routine `cli-qa`, sweep `d31a`, 2026-12-31. The records were read as evidence for [w8-routine/m998](../../done/m998/README.md); w2/m1205 used them the same way for `checksPass`. Neither the board nor ADR018 says that bex writes none.
- **Severity:** minor. **Attribution:** server (bex-api and the GitHub App). No CLI command shows it.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a team that moves a Blueprint from Render keeps its repository's Environments list and **View deployment** links, and its GitHub Actions workflows on `deployment_status` still run.
- **Why now:** the contract can be read in full from public records, and a new App permission reaches customers only as each one approves it, so it should be asked for early.
- **Not covered by an anti-goal:** [DO_NOT_DO](../../../DO_NOT_DO.md) rejects pull request previews. This is the production deploy only.

## Gate rechecked 2026-12-31

- **The pin part cleared:** production's pin `8f3f6ddb2044` carries `0e7ae29f13` (`git merge-base --is-ancestor 0e7ae29f13 8f3f6ddb2044` exits 0; its `deploy` job ended at 12:19:51Z). The step that needs the permission to be absent was walked: the third point of the definition of done holds as far as a user can see, and [t005](t005.md) says what only production access can read.
- **What is left is the user's:** add `Deployments: Read and write` to the `bex-co` App and approve it on the `bex-co` installation. Neither had it when the walk ended.
