# What a service update answers for a repo Render does not take, read live (w7/126, 2026-12-29)

**Captured** on 2026-12-29 from 22:12 to 22:13 UTC through Render's public API, on the reference Render account. Two disposable Free services were created for the read, a Node web service and a static site, both from the public `render-examples/express-hello-world` repository with `autoDeploy: no`, then deleted. Both read back as 404, the account's service list matched the one taken before, and it cost $0.

## Results

Each row is `PATCH /v1/services/<service>` with the body shown, on the web service unless said. After each refusal the service kept its name, repo, branch and `autoDeploy`, and no update opened a deploy.

| Body | Answer |
| --- | --- |
| `repo: "https://github.com/render-examples"` (an account's page) | 400, the sentence below; the same on the static site |
| `repo: "https://github.com/render-examples/express-hello-world/tree/main"` (a folder page) | 400, the same; the same on the static site |
| `repo: ""` | 400, the same, with nothing where the URL is |
| `repo: "not-a-url"` | 400, the same, with `https://not-a-url` |
| `repo: "https://example.com/acme/app"` (another host) | 400, the same |
| `repo: "git@github.com:render-examples/express-hello-world.git"` | 400, the same, with `https://` put before it |
| a github.com repository that does not exist | 400, the same |
| the account's page beside a name in use, an empty name, a new name, `autoDeploy: "maybe"` or a branch that does not exist | 400, the same: the repo is judged first |
| the account's page beside `serviceDetails.plan: "nope"` | 400 `invalid plan: nope. valid PaidPlans are [starter, standard, pro, pro_plus, pro_max, pro_ultra, 0.5c-512mb, …]`: the plan is judged first |
| `repo: "github.com/render-examples/express-hello-world"` (no scheme) | 200, stored as its https URL |

The sentence is the create's:

> passed in repository URL is invalid or unfetchable: `<repo>`. Accepted formats are: https://github.com/{namespace}/{repository}, https://gitlab.com/{namespace}/{repository}, https://bitbucket.org/{namespace}/{repository}, or https://cursor.com/codebase/{namespace}/{repository}. You may pass in a branch in the branch field.

**A rename to a name in use** was read on 2026-12-28 ([w6/465](../../.pm/w6/done/465.md)): 409 `name: (<name>) already in use`.

**Not read:** a bad `autoDeploy` alone, a missing repository beside another refusal, the create's answer to a missing repository, a static site's plan, a repo beside an image, a private repository the account cannot reach, and the dashboard's Update Source dialog.

## bex

- `PATCH /v1/services/{id}` answers every row in Render's words, the plan before the repo and the repo before the name and the branch. Its plan list leaves out the plans bex does not sell. The sentence leaves out a URL, since a refusal repeats a value only when it is made of an id's characters ([ADR006](../ADR006-bex-api.md)).
- **A service built from another host** still takes the repo it already has ([w7/125](../../.pm/w7/done/125.md)), so it can be edited. Moving to another host is refused, as on Render.
- **A missing repository** answers the sentence and then says that the workspace's GitHub connection may lack a private one, since GitHub answers both alike ([w7/129](../../.pm/w7/done/129.md)).
- **A bad `autoDeploy` alone** answers the create's `invalid autoDeploy: <v>. Valid values are: [yes, no]`. That is inferred from Render's create, not read on its update.
