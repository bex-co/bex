# w6 · m662 — Deploy to bex with values: a template's link reaches live through the dashboard

**Worker:** worker6 **Goal:** five Render templates, from one that asks for no value to one that asks for five or more, are deployed from `https://dashboard.bex.co/deploy?repo=…` by the QA user, through the Blueprint page's prompts, Apply and live. Every step is compared with Render's documented Deploy to Render flow. **Status:** done 2026-11-29

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Choose five templates that cover the prompt cases](done/t001.md) — **DONE** | 30m | w6/m654/t001 |
| t002 | [Deploy each from its Deploy to bex link as the QA user](done/t002.md) — **DONE** | 2h | t001, w6/185 |
| t003 | [Compare each step with Render's documented flow at desktop and 390 px, and file every drift](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Record the results](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

## Definition of done

1. Each of the five templates went from its Deploy link to live in `bex-canary` through the dashboard, on a production pin the result page names.
2. The values asked for are right:
   - The page asked for exactly the plan's `requiredManualEnvVars`: no key from an environment group's `sync: false`, and no `generateValue` key.
   - Each value entered reads back by key on the service it belongs to.
   - A later sync of the same Blueprint asks for nothing.
3. Each step is compared with Render's documented flow ([Deploy to Render](https://render.com/docs/deploy-to-render) and the Blueprint spec's `sync: false`) at desktop width and at 390 px. Every drift is a w6 note or is matched to an open item.
4. [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md) has a section for these runs, and ADR018's Blueprint row cites it. The wizard-form bullet of [w21/009](../../../w21/blocked/009.md) is marked covered, or its finding is linked, without touching that note's new-account steps.
5. After the run, `bex-canary` holds none of the resources the run created, and the QA session is logged out.

## Source + Goal linkage

- **Source:** item 4 of `/pm-brainstorm one aspect of render parity for w6` (the sixth run on 2026-11-26), re-verified against `origin/main` `68561888fd` before filing.
  - `dashboard/src/routes/deploy.tsx` redirects `/deploy?repo=` to the Blueprint page.
  - `dashboard/src/features/blueprints/pages/new-blueprint-page.tsx` builds one field per `plan.syncFalseVars` key (`promptKeys`, lines 259 and 571–598).
  - The only live check of the button so far was [w8/163](../../../w8/done/163.md) with `express-hello-world`, which asks for nothing.
  - [w4/560](../../../w4/done/560.md) found a bug that only the button path had (Branch filled with a hard-coded `main`).
  - w6/m644, w6/m653 and w6/m654 all go through REST.
- **Relation to w21/009:** that note checks that the link survives sign-up and the payment gate for a brand-new account, and it is blocked on a new identity. This milestone covers the signed-in path with real templates. It can take 009's bullet about a 15-variable `sync: false` form, which needs no new account. 009's sign-up steps stay with 009.
- **Render:** Render asks for `sync: false` values only when a Blueprint is first created, and it ignores `sync: false` inside an environment group ([Blueprint spec](https://render.com/docs/blueprint-spec)).
- **Goal linkage:** ADR008 § Render parity first: Render's Deploy to Render button is how a template is meant to be deployed. The ledger row is ADR018 [`deployment-sources-iac.md`](../../../../docs/ADR018/deployment-sources-iac.md), "Blueprint / `render.yaml` IaC".
- **Expected outcome:** the first real run of the dashboard path with prompts, and one board item for each drift.
- **Why now:** w6/m654 will prove the values path through REST. The page that a template's README actually links to has never been driven with a template that asks for values.
- **Render parity task omitted:** this milestone changes no surface; t003 is the comparison with Render. Each drift is filed as its own item, which carries its own parity check.
- **Assumption, not a user decision:** values are placeholders as in w6/m654, and the check is build, deploy and start, not the feature behind a key.

## Closeout (2026-11-29, `/loopx w6`)

- **Live dashboard runs (`bex-canary`):** drove five templates (`express-hello-world` and `flue` on production pin `9444905dee6d` / `d708149620`; `scalekit-render`, `create-context-graph` and `full-stack-fastapi-template` on production pin `2b53f15d5bfa` / `48571bdd9c`) plus companion `git-scm.com` (`9444905dee6d`, proving `envVarGroups` `sync: false` and env-group `generateValue` omission) from `https://dashboard.bex.co/deploy?repo=https://github.com/render-examples/<repo>`. All five main templates reached `live` / `available` on every resource, read back every entered env var with `200` and exact match (`GET /v1/services/{id}/env-vars/{key}`), omitted `generateValue` keys, and asked for 0 prompts on a subsequent **Manual sync** (`Resources already up to date`).
- **Desktop / 390 px & `w21/009` wizard-form check:** verified `full-stack-fastapi-template` (10 vars at 390×844), `DeepTutor-on-Render` (29 vars at 1440×900 and 390×844), and `bex-co/beancount-io/tree/bex-deploy&path=bex.yaml`: zero horizontal overflow, zero clipped labels or lost values on scroll, sticky **Deploy Blueprint** footer reachable, and zero URL/`history.state` leaks. Marked `.pm/w21/blocked/009.md`'s wizard-form bullet covered without touching its new-account steps or gate.
- **Drifts filed & recorded:** filed [w6/194](../../194.md), [w6/195](../../195.md), and [w6/196](../../196.md); matched `git-scm.com` slug display to open [w6/190](../../blocked/190.md) / [w6/193](../../193.md); recorded results in [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md#deploy-to-bex-through-the-dashboard-w6m662) and cited them in [ADR018 deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md).
- **Cleanup:** every created Blueprint, service, Postgres, Key Value, environment group and project was deleted (`204` → `404`), `bex-canary` confirmed clean, the run-minted API key revoked (`revokeApiKey: true`), and the QA session logged out.
