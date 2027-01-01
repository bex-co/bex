# Render: the GitHub deployment it writes for each deploy of a Blueprint's service

Captured 2026-12-31 for `w8-routine/m999` from public GitHub records, read with `GET` requests alone. No Render account was used, and nothing was written to any repository.

## How to read one

Render's GitHub App holds `deployments: write` (`gh api apps/render --jq .permissions`) and writes as `render[bot]`. Two reads show a repository's records and what each went through:

```bash
gh api 'repos/<owner>/<repo>/deployments?per_page=100' \
  --jq '.[] | select(.creator.login == "render[bot]") | [.id, .environment, .ref, .sha[0:7], .created_at] | @tsv'
gh api 'repos/<owner>/<repo>/deployments/<id>/statuses' \
  --jq 'sort_by(.id)[] | [.created_at, .state, .log_url, .environment_url] | @tsv'
```

- Every record made before 2026-10-03 has one status left, its newest, and the later ones have all of theirs. So GitHub seems to drop the older ones after about 90 days, and a sequence of states is read from recent records.
- A Render id holds the second it was made in ([ADR020](../ADR020-identifiers.md)), so a record's `log_url` also says when its deploy was created.
- The sample: the 107 repositories of the first survey, which have a `render.yaml` and records by `render[bot]`, and 13 more that code search found for other repositories, images and branches. The lists of 49 were read again, with the statuses of 261 records.

## Who gets a record

| What | Record | Where it shows |
| --- | --- | --- |
| Web service, static site, private service, background worker of a Blueprint | yes | `automatisch/automatisch`, `dittofeed/dittofeed`, `render-oss/render-mcp-server` |
| Database of a Blueprint | yes, one when it is created | `render-examples/postgrest`, `render-examples/blitzjs` |
| Key Value of a Blueprint | none in 15 repositories whose records were all read | `Be3pReDeL/AppsFlyer-Event-Sender-Service` |
| Cron job of a Blueprint | none, while a service of the same file has some | `agile-explorations/democracy-monitor` (4 cron jobs), `nkcuongdev/BookShop` |
| Service that runs a prebuilt image | none, while services the same file builds have some | `dittofeed/dittofeed` at 4 commits, `0xIntuition/intuition-backend-template` |
| Service whose file names another repository (`repo:`) | yes, **in the Blueprint's repository** | `haojiwu/line-bot-nodejs-on-render` (6 records), `Atharane/posthog.render` |
| Service outside a Blueprint | none found | below |

**A service outside a Blueprint.** Of 240 environments, 31 carry a name today's file does not have. Read at the commit the record names, 23 of them were declared there. Of the other 8, in 5 repositories, one is a rename (below), four come from one template that Deploy to Render creates under a new name each time, and three could not be told from a rename. So no record was found that has to come from a service outside a Blueprint, and [Render's request for one](https://feedback.render.com/features/p/github-deployments-integration) is still `planned`.

**Whose connection writes it.** `linzhi-524/linjian-peek-public` is a template: new services keep appearing in it at an unchanged commit, each with an id of its own. So the App's installation on the repository writes the record, whichever workspace runs the service.

## The record

Read over 1,153 records of 23 repositories:

| Field | Value |
| --- | --- |
| `environment` | `<branch> - <service>`, the name the dashboard shows |
| `ref` | the branch, in all 1,153 |
| `sha` | the head of the branch **when the record is made**, not always the deploy's own commit |
| `task` | `deploy` |
| `description`, `payload` | `null`, `{}` |
| `production_environment`, `transient_environment` | `true`, `false` (the reverse for a service preview, whose name ends in `PR #<n>`) |

- **`sha` follows the branch.** In `liuantum/eduantumxtutehop` a deploy was created at 20:32:11, two seconds after one commit and 17 seconds before the next. Its record, `8868759539`, was made at 20:32:38 and names the later commit. `8874079937` there did the same, and [the checks capture](auto-deploy-checks-pass.md) saw it for deploys behind the head. GitHub resolves a branch given as `ref` when the record is made, which explains all of them. No record older than its branch's head was found, so what a rollback writes is not established.
- **One record per deploy.** Another deploy of the same commit gets a record of its own: `render-oss/render-mcp-server` has 33 at one commit. In `liuantum/eduantumxtutehop` the end of a few deploys landed on the record before theirs, and their own stayed `in_progress`. Those are Render's slips, 3 in 170.
- **When it is made.** One to two seconds after the deploy is created. A deploy that waits behind another gets its record when it starts, up to 40 seconds later in the sample, in the second the one ahead ends. A deploy replaced while it still waited has none: `49f8a67` in `liuantum/eduantumxtutehop` has no record.

## Its states

Of the 170 records since 2026-10-05 whose statuses were read:

| Deploy | Statuses | Shown by |
| --- | --- | --- |
| goes live | `in_progress` within a second of the record, then `success` | 151 records |
| fails | `in_progress`, `failure` | `yahya-mohamoud/hms` `6895412180`, `karasungurhuseyinardil/SpaceLink` `8541552473` |
| is canceled, or replaced by a newer one while it builds | `in_progress`, `inactive`, both with the deploy's `log_url` and the service's `environment_url` | `SantoshKumarRavi/Ops-Bridge` `8718270577` (the next record is of the same second), `yahya-mohamoud/hms` `6896067710`; `viniciusadrian1/deliveryhub` `5976457616` |
| was live, and its service is deleted | a last `inactive` with no `log_url` and no `environment_url` | `karasungurhuseyinardil/SpaceLink` `8541481479`, `yahya-mohamoud/hms` `6896473869`, `CopilotKit/openfuse` `8064978833`; each service's address now answers `404` with `x-render-routing: no-server` |

- `error`, `queued` and `pending` were not seen.
- **A newer deploy going live** adds nothing to the older record on most days. On some, every earlier `success` of the environment gets an `inactive` in one second, with its own `log_url` and no `environment_url`. It reads as GitHub's own `auto_inactive` rather than a status of Render's. GitHub's GraphQL `state` calls an older record inactive either way, as routine `cli-qa`'s sweep `d31a` read it.
- **The environment outlives its service.** `karasungurhuseyinardil/SpaceLink` still lists the environments of its deleted services.
- `environment_url` is the `onrender.com` address, from `in_progress` on, for web services and static sites. A private service, a worker and a database have none.
- `log_url` is the deploy's dashboard page, `/<type>/<srv>/deploys/<dep>` with Render's short type (`web`, `static`, `pserv`, `worker`), and `/d/<id>` for a database.

## A renamed service

Its next deploy uses an environment of the new name, and the old environment keeps its records. In `hikmahealth/hikma-health-platform` the statuses of `3328941993` and `3333173838` name one service under two environments, and so do those of `3727491949` and `3727598878`.

## How many deploys one Blueprint sync opens

Read 2026-12-31 for `w33/m804`, from the records of the commits that changed a `render.yaml`. A sync opens **one deploy for each service it changes**, however many of the service's variables changed.

| Commit | What its `render.yaml` changed | Records, seconds after the commit |
| --- | --- | --- |
| `50afc334` in `SantoshKumarRavi/Ops-Bridge`, that file alone | one variable of `opsbridge-portfolio` and one of `opsbridge-intake`, whose build filters leave `render.yaml` out | one each, at 19 (`8753177597`, `8753177548`), live |
| `c8657aaf` there, that file alone | one variable of `opsbridge-portfolio` | one, at 18 (`8753210713`), live |
| `27c3ba9d` there, with code of both services | `opsbridge-portfolio`: two literals, a new `sync: false`. `opsbridge-intake`: a literal, and a variable that became a `fromService.envVarKey` copy of that new one | two each: at 8, replaced while it built, and at 17 (`8753230091`, `8753230112`), live |
| `332407a2` there, with code of the service | a new `fromService.envVarKey` copy for `opsbridge-labs` | two: at 9, replaced while it built, and at 20 (`8789388902`), live |
| `e46d0fc7` in `viniciusadrian1/deliveryhub`, that file alone | the build command of two services with no build filter | two each: at 2, now `inactive`, and at 6, live |

- **The sync's deploy is the later one.** In the first two rows Auto-Deploy skips the commit, because no build filter names `render.yaml`, so the one deploy is the sync's. In the others Auto-Deploy takes the commit too, so the first deploy reads as its own and the second, which replaces it, as the sync's. No record says what started a deploy.
- **What the records cannot show.** A deploy replaced while it still waited has no record. In the first two rows the only deploy went live, so none came after it. In the others one more could have waited between the two.

## Not established

- What a restart and a rollback write. No public record says what started its deploy. Every id in a `log_url` is a deploy's.
- Which branch the name takes when a service in the Blueprint's repository builds another branch than the Blueprint's file is on. 28 services name a `branch:` that is the record's, and none is known to differ from the Blueprint's.
- What a service that leaves its Blueprint writes after that.

## What bex does

[ADR026 § 9](../ADR026-github-integration.md#9-a-blueprint-services-deploys-are-github-deployments-w8-routinem999) has the design. It follows the tables above and differs in three places:

- **The commit.** The record names the deployed commit. While that is the branch's head, `ref` is the branch, as Render's is. A rollback or a deploy of an older commit has the commit as its `ref`, because a workflow that runs on `deployment_status` checks out what the record names.
- **The connection.** The record is written through the workspace's own GitHub connection. A repository the workspace reads as a public URL gets none.
- **Render's slips** (an end written on another deploy's record) are not copied.
