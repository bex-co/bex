# w1 · m701 — The Environment page recommends Managed OIDC when it sees long-lived OpenAI, Anthropic, AWS or Google Cloud keys, as Render's does

**Worker:** worker1 **Goal:** a service or environment group holding a long-lived provider key shows Render's dismissible recommendation to switch to Managed OIDC, linking to bex's setup page, for each provider bex's Managed OIDC delivers. **Status:** blocked (t006 needs the user's permission to push `bex-co/eden-cms-v2`, and t007 the cloud accounts w2/m477–m479 wait on. t001–t005 and t009–t011 done; t008's local walk done, and its production check held at pin `818bc30a9576` on 2026-12-03)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's OIDC recommendation in `docs/render-artifacts/service-environment-page.md`; amend ADR116 D8 and ADR018 — **DONE** | 45m | — |
| [t002](done/t002.md) | Port Render's detection, tested with Render's own patterns — **DONE** | 1h | t001 |
| [t003](done/t003.md) | bex-api says which providers the dashboard may recommend — **DONE** | 45m | t001 |
| [t004](done/t004.md) | The banner and its per-provider dismissal in the Environment editor — **DONE** | 1h15m | t002, t003 |
| [t005](done/t005.md) | The banner's copy in eight locales — **DONE** | 30m | t004 |
| [t006](t006.md) | A public OIDC setup page on bex.co/docs with Render's four anchors | 1h | t001 |
| [t007](t007.md) | Turn each provider on once its delivery passes live | 20m | t004, t006 |
| [t008](t008.md) | Walk on dev-1 and production | 45m | t005, t007 |
| [t009](done/t009.md) | Render parity — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Simplify — **DONE** | 15m | t009 |
| [t011](done/t011.md) | Test coverage — **DONE** | 30m | t009 |
| [t012](t012.md) | Closeout | 10m | t010, t011 |

Total: **12 tasks, about 7h35m**.

## Definition of done

1. The detection matches Render's rules. Tests run Render's key-name and value patterns verbatim, including:
   - the exclusions (Azure keys, admin keys, OpenRouter and Groq values);
   - a Google Cloud service-account JSON in a value or a secret file;
   - AWS session credentials suppressing AWS.
2. A service's Environment Variables and Secret Files, and an environment group's page, show Render's banner, with Render's title, text and link labels, for each enabled provider found. Static sites and the build source's tab never show it.
3. Dismissing hides the banner for those providers in that browser, in every tab, until a provider not yet dismissed is found.
4. The banner's link opens bex's public OIDC setup page at the provider's anchor.
5. All four providers are enabled, each only after its delivery passed live with the real provider: AWS (w2/m477), Anthropic and OpenAI (w2/m478), Google Cloud (w2/m479).
6. ADR116 D8 and ADR018's Managed OIDC row say the dashboard recommends OIDC.
7. Walked on production at 1440 and 390 px, in all eight locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w1` (2026-11-26), item 2, verified before filing.
  - Render's public dashboard bundle was read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`, 459 chunks). Chunk hashes change with every Render deploy, so find the code by the names and strings quoted here.
  - **The banner:** the `VariablesActionButtons` chunk's banner (`kn`) and detection (`Sn`).
    - Title "Use OIDC for more secure authentication".
    - Text "You're using long-lived {providers} {API keys|keys}. For better security, we recommend switching to Render-managed OIDC to use short-lived credentials that rotate automatically.", with "API keys" only when every provider found is OpenAI or Anthropic.
    - The link reads "Set up OIDC" for one provider and "Set up {provider}" for each when there are several. It opens `https://render.com/docs/oidc#{aws|gcp|anthropic|openai}-setup`, because Render's docs helper prefixes `https://render.com/docs`. Render's dashboard has no OIDC page of its own.
  - **Dismissal:** remembered per provider in `localStorage` (`render-oidc-recommendation-dismissed`), synced across tabs through the `storage` event. While any provider found is undismissed, the banner lists every provider found.
  - **Gating:** only `isStatic`. No flag, experiment or plan check, so Hobby workspaces see it although Render's Managed OIDC needs Pro or higher.
  - **Where:** a service's Environment Variables and Secret Files, the env group page, and the linked env groups' read-only tables on the service page. ~~bex shows linked groups as key badges, not tables, so that last place does not apply.~~ Linked groups on the service page now render read-only variable and secret-file tables ([w35/m1084](../../../w35/done/m1084/README.md)), each with its own OIDC recommendation banner ([w1/212](../../done/212.md)).
  - **Key names:**
    - `(?:^|_)OPENAI(?:_[A-Z0-9]+)*_(?:KEY|TOKEN|SECRET)$`
    - `(?:^|_)(?:ANTHROPIC|CLAUDE)(?:_[A-Z0-9]+)*_(?:KEY|TOKEN|SECRET)$`
    - `AWS_(?:ACCESS_KEY_ID|SECRET_ACCESS_KEY)$`
    - `GCP`, `GOOGLE` or `GCLOUD` names ending in `CREDENTIALS`, `SERVICE_ACCOUNT`, `SERVICE_ACCOUNT_KEY` or `SA_KEY`, optionally `_JSON`
  - **Values:** `^sk-ant-[a-z]+\d{2}-[\w-]{20,}$` (Anthropic), `^sk-(?:(?:proj|svcacct)-)?[\w-]*T3BlbkFJ[\w-]*$` (OpenAI), `^AKIA[0-9A-Z]{16}$` (AWS), and a JSON with `"type": "service_account"` and `"private_key"` (Google Cloud). A secret file matches by that JSON or by a service-account, `gcp` or `gcloud` `.json` name.
  - **Exclusions:** `AZURE_` keys and `ADMIN` in an OpenAI or Anthropic key name are ignored. Admin keys (`sk-admin-`, `sk-ant-admin`), `sk-or-` and `gsk_` values count as other providers, and a value's class beats its key name. An `AWS_SESSION_TOKEN` key or an `ASIA…` value suppresses AWS.
- **bex today (checked 2026-11-26):**
  - **Managed OIDC status:** the issuer has been on production since 2026-11-18 (w2/m476, done), and build time is done (w2/m480, verified against a MinIO STS).
    - AWS, Anthropic and OpenAI, and Google Cloud delivery are on production, but no real provider has accepted a bex token yet.
    - [w2/m477](../../../w2/blocked/m477/README.md), [w2/m478](../../../w2/blocked/m478/README.md) and [w2/m479](../../../w2/blocked/m479/README.md) wait on accounts the user creates (m477 t006, m478 t004, m479 t003).
  - **The dashboard and the design:** nothing in the dashboard mentions OIDC.
    - [ADR116 D8](../../../../docs/ADR116-managed-oidc.md#d8--no-new-surface) says bex adds no dashboard field for OIDC "as Render has none". A banner is not a field, but D8's "the only tenant-facing surface" sentence needs amending.
    - ADR018's Managed OIDC row ([identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md)) is ✖ in every cell.
  - **No setup page:** bex.co/docs has no OIDC page (`/docs/platform/oidc` and `/docs/oidc` answered 404 on 2026-11-26).
    - That site is built from the private repository `bex-co/eden-cms-v2`, which a worker may push to only with the user's permission. [w4/730](../../../w4/blocked/730.md) and [w21/008](../../../w21/blocked/008.md) wait on the same permission.
    - The only setup text bex has is [`examples/oidc-ai/README.md`](../../../../examples/oidc-ai/README.md), for Anthropic and OpenAI.
  - **The editors:** the service, env group and build source editors share `EnvironmentEditor` (`dashboard/src/features/services/components/service-environment-editor.tsx:367`, `dashboard/src/features/env-groups/components/env-group-editors.tsx:35`, `dashboard/src/features/build-sources/components/build-source-environment-tab.tsx:110`).
  - **The build source:** w2/m480 kept build sources (`bds-…`) out of Managed OIDC, so the build source's tab must not recommend it. Record that exclusion in ADR018.
- **Not a duplicate of:** w2/m476–m480, which deliver OIDC and add no dashboard surface. [w1/154](../../done/154.md), which covers the same chunk's Datastore URL picker. The chunk's External URL warning is w1/m699.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Recommending OIDC also points users at the short-lived credentials bex already issues.
- **Expected outcome:** a user who pastes a long-lived OpenAI, Anthropic, AWS or Google Cloud key is pointed, as on Render, at the short-lived credentials bex issues, and at a page that shows how to set them up.
- **Why now:** the detection, the banner and its copy (t001–t005) do not depend on either gate, so they are built while the provider milestones wait. The banner then turns on provider by provider. It never points at a path no provider has accepted, or at a page that does not exist.
- **Gates:** both need a person, so the milestone parks after t005 with these named.
  - t006 needs the user's permission to push the bex.co docs site's source (`bex-co/eden-cms-v2`).
  - t007 needs w2/m477–m479's live tests, which need the user's cloud accounts.
- **Render parity task:** included (t009). The dashboard gains the banner. REST, GraphQL and MCP gain only the bex-only list of providers t003 serves, which Render has no counterpart for.

## Progress (2026-12-03, `/loopx w1`)

Triage against `main` at `48f0e170a9`: the premise held. Nothing in the dashboard mentioned OIDC, ADR116 D8 still said "no new surface", ADR018's row was ✖, and bex.co/docs had no OIDC page. bex's Managed OIDC is real and named so (ADR116; the issuer `oidc.bex.co`, delivery for all four providers), but no provider has accepted a bex token yet: w2/m477, m478 and m479 are still parked on the user's cloud accounts. A fresh read of Render's public bundle (entry `index-cUtRrPdm.js`, 453 chunks) found `Sn`, `kn` and `On` as filed, with no flag on them ([dashboard-operations.md § Flag gates](../../../../docs/render-artifacts/dashboard-operations.md#flag-gates) has no row for it), so the recommendation is built; only the AWS key pattern differed from the filing (it takes a `(?:^|_)` prefix).

- **Built (t001–t005):** Render's detection, pattern for pattern, in the browser alone; GraphQL `managedOidcRecommendedProviders` (no argument; none without the issuer, else a fixed list in `lego/backend/internal/managedoidc/recommend.go` that starts **empty**); the banner under each card's rows on a service's Environment Variables and Secret Files and an environment group's page, never on a static site or a build source; per-provider dismissal under `bex-oidc-recommendation-dismissed`; the copy in eight languages. Because the list is empty, no workspace sees the banner yet, and its links (`https://bex.co/docs/platform/oidc#<provider>-setup`) point nowhere until t006 publishes the page.
- **Secrets:** the check reads only what the editor holds (names, and values the member typed or revealed). The providers read is asked once with no argument, in the editor's own batched request, whatever the cards hold. `hooks/__tests__/use-oidc-recommendation.test.tsx` records every operation a real Apollo client sends while a credential-shaped value is typed and dismissed, and `components/__tests__/service-environment-oidc.test.tsx` checks that nothing is fetched, beaconed, logged or counted. Test values are made-up and assembled at run time (`lib/__tests__/oidc-fakes.ts`).
- **With m699 and m700:** the banner sits under the whole list, after the row-level External URL warnings, so the two never share a row (a component test pins it); the save bar is untouched.
- **Docs:** [service-environment-page.md § OIDC recommendation](../../../../docs/render-artifacts/service-environment-page.md#oidc-recommendation-read-2026-12-03-w1m701), ADR116 Context and D8, ADR018's Managed OIDC row.
- **Follow-ups filed:** [w1/212](../../done/212.md) (t009: Render also shows it under each linked group and on a static site's read-only cards), and two loading-frame gaps the m700 sweep saw and nobody had filed: [w1/210](../../done/210.md) (the Linked Environment Groups card grows when its groups load) and [w1/211](../../done/211.md) (a service with fewer variables than the frame's two rows ends shorter than its frame). Neither is in this milestone's diff or its Definition of done.

### Local walk (t008, 2026-12-03, simulated)

On a local dashboard dev server against a scratchpad copy of `dashboard/scripts/local-bex.mjs` whose `managedOidcRecommendedProviders` answered all four providers (or none, for the control), with `eden-cms-v2` holding `OPENAI_API_KEY` and `DATABASE_URL` (made-up values) and its `service-account.json`. This is a stub, not bex-api, and not a production result. dev-1 belongs to another session and was not used.

- **The loading frame, 64 runs:** eight languages, 1440 and 390 px, a direct load and a real hover-and-click of the Environment link from Settings, with `EnvVarKeys`, `SecretFileNames` and `ManagedOidcRecommendedProviders` held and the hold confirmed before and after each sample; no run was refused or redone.
  - **Providers enabled (32 runs):** the frame draws no banner, since whether one shows depends on the data and on this browser's dismissals. The finished Environment Variables card is taller than its frame by exactly its banner and its 24 px margin, and the Secret Files card moves down by that and grows by its own: 142 px each at 1440 px (122 px in Chinese and Korean), and 226 to 366 px each at 390 px (the Portuguese files banner 318 px). Nothing moved after mounting (0 px for all three cards, layout shift 0, 0.0001 in Chinese at 1440 px), because the cards wait for the providers read and the banner arrives with the rows. In Chinese at 390 px the banner was 202 px on a direct load and 222 px after the hover.
  - **No provider (32 runs, as production today):** both cards matched the finished page to 0 px, so the extra read changes nothing while the list is empty. The Linked Environment Groups card grew by 104 px at 1440 px and 158 to 278 px at 390 px as its groups loaded, which is [w1/210](../../done/210.md) and predates this milestone.
  - No window scrolled sideways in any run.
- **The banner moves no field (16 runs, eight languages at 1440 and 390 px):** on `email-worker`, a new row's value went from a same-length plain string to an Anthropic-shaped made-up value; every key and value field of the card kept its place to 0 px, measured against the card. The banner sat after the last row, inside the card, 98 to 118 px tall at 1440 px and 202 to 342 px at 390 px, and the window never scrolled sideways.
- **A static site** (`docs-site` holding `OPENAI_API_KEY`) showed no banner at 1440 or 390 px.
- **Two tabs:** dismissing the variables card's banner in one tab hid it in the other at once and after a reload, stored `["openai"]`, and left the Secret Files card's Google Cloud banner; adding an Anthropic-shaped value brought the variables card's banner back, naming OpenAI and Anthropic.
- **Not walked here:** an environment group's page and a build source's tab (the stub serves neither; component tests cover both), bex-api itself, and any production build.

## Production check (t008, held 2026-12-03 at pin `818bc30a9576`)

**Gate (cleared):** pin must carry `c0342d786f`, the commit that shipped t001–t005 and t009–t011. Production's pin was `97dadfd94331` when it landed, which does not carry it; `818bc30a9576` does ([§ Unblock](#unblock-2026-12-03-pin-818bc30a9576-the-pin-gate-only)).

**Before:** check that the newest `chore(deploy): pin platform images to <sha>` on `origin/main` contains the commit, that the `deploy.yml` run which put that pin there ran its `deploy` job and finished, and that the assets `dashboard.bex.co` serves are that image's. Record the pin before and after, tie every result to it, and redo the check if it moves.

**As the QA user in `bex-canary`** (`scripts/qa-login.sh`), loading pages one at a time, stopping at the first `429` or `AUTH_OVERLOADED` for 10 minutes, and redoing any run that met a refusal; no fixture is needed, and no variable value is read:

1. GraphQL `managedOidcRecommendedProviders` answers `[]` (no provider has passed live), so no Environment page shows the banner.
2. On an existing service's Environment page the cards' loading frame still matches the finished page, after a real hover and on a direct load, with `EnvVarKeys` held, at 1440 and 390 px in all eight languages, and the window never scrolls sideways (§ Local walk measured the same on the stub).
3. Log out, and confirm a read answers 401.

Then park again on t006 and t007, which need the user.

### Run (2026-12-03, pin `818bc30a9576`)

**Where:** production, as the QA user in `bex-canary`, in headless Chromium (`playwright-core`), 21:28–21:40Z, on `hello-go` (`srv-dbkq3hdhhjfs73eiahe0`), the workspace's standing Free web service: one variable and no secret file. No fixture was created and nothing was written, so nothing was charged. Every run had its own browser context with its language set there; the account's language was not touched. w1/m700 and w1/m755 are on the same pin; neither was walked or touched here.

**One pin.** The newest pin on `origin/main` was `818bc30a9576` (`d5e9a3e0f3`) at all six reads, from 21:27:52Z to 21:40:15Z: before the login, before the trial runs, before and after the sweep, before the diagnostics, and before the logout. No `deploy.yml` run was in flight at any read. At each read the live sign-in page's 11 script and style files were byte for byte those of the pinned dashboard image (`bex-dashboard@sha256:7047522e…`), and after the sweep so were all 42 files its browsers had loaded, 39 of them not in the previous pin's image. One of them, `index-hee_cxy_.js`, carries m701's code (its `bex-oidc-recommendation-dismissed` key).

**No refusal.** No request met a `429`, an `AUTH_OVERLOADED` or a 5xx (the sweep sent at most 72 bex requests in any minute), so no run was refused or redone. Three trial runs before the sweep and eight diagnostic loads after it are not counted; none of them met a refusal either.

1. **Step 1 holds.** GraphQL `managedOidcRecommendedProviders`, asked from the signed-in page, answered `[]`. The Environment page's own `ManagedOidcRecommendedProviders` read answered `[]` in all 32 sweep runs, and no run drew the banner (a `role=status` holding an `/oidc` link) in the frame, on first draw or on the finished page; the finished page had no `/oidc` link and no "OIDC" anywhere.
2. **Step 2 holds for m701: the providers read changes nothing in the frame, and nothing moved after mounting. The gaps it found are [w1/211](../../done/211.md), [w1/210](../../done/210.md) and [w1/213](../../done/213.md), which predate m701.** 32 runs: eight languages, 1440 and 390 px, a direct load and a real hover-and-click of the Environment link from Settings, with `EnvVarKeys` held and the hold confirmed before and after each sample. The page was measured three times: the frame, the finished page on its first draw (the Edit button drawn, no skeleton left), and the finished page once no bex-api read was in flight (its EventSource ignored).
   - **The providers read rides the variables read.** In all 32 runs the page sent `ManagedOidcRecommendedProviders` once, with no variables, in the same batched request as `EnvVarKeys` and `SecretFileNames`, so holding the variables held it too and the cards wait for nothing new.
   - **Movement after mounting: none.** In all 32 runs the first draw and the finished page agreed to 0 px for all three cards, and layout shift after mounting was 0. The whole frame difference happens at the mount.
   - **Frame difference, Environment Variables and Secret Files ([w1/211](../../done/211.md)):** in every language and both ways in, the variables card ended 61 px (1440) or 105 px (390) shorter than its frame's two rows, and the empty files card was 67 px (1440) or 52 px (390; 28 px in English) taller than its one frame row. These are w1/211's numbers, measured on production at pin `6b838aba67fc`, which does not carry m701, on services with the same counts.
   - **Frame difference, Linked Environment Groups ([w1/210](../../done/210.md)):** the card grew by 126 to 316 px at 1440 and 166 to 356 px at 390 as its groups loaded. The growth followed the clock, not the language or the way in: another session's groups came and went in "Available to link" during the sweep (one more group than later until 21:33:13Z, two more at 21:33:18–21:33:31Z, none from 21:34:03Z), and a later read gave 334 px in Korean and 354 px in English both ways. Each run's frame and finished page were measured in the same minute.
   - **Sideways ([w1/213](../../done/213.md)):** at 390 px in Portuguese, Russian and German, both ways in, the page scrolled sideways once its groups had loaded; no other language or width did. A diagnostic direct load of each, with the variables read held, found the finished page's scroller wider than the window by 10, 22 and 3 px, past its edge the Link split button of a group in "Available to link" (its face Render's "Link, rebuild, and deploy" in the page's language), while the window itself and the frame did not overflow. That is w1/213, with its numbers; the Link control is w4/m740's, and m701 draws nothing on this page while the list is empty.
   - **What the page sent (step 2's network log, all 32 runs):** no `EnvVarValue` or `SecretFileContent` read, so the page held no value to derive anything from. No mutation and no write. No request to any host carried "oidc", "openai", "anthropic", "claude", "aws", "gcp", "gcloud", "google_cloud" or "service_account" in its URL or body beyond the providers read's own operation name, and no console message mentioned OIDC, OpenAI or Anthropic. The only other hosts were the dashboard's analytics (Google, Cloudflare), payment (Stripe), avatar (Gravatar) and IP-lookup scripts.
3. **Step 3 holds.** The QA session was logged out at 21:40:24Z (`qa-login.sh --logout`), and Kratos `whoami`, REST `/v1/owners` and GraphQL then answered 401 to its old cookie. Its cookie jar and session file were deleted.

**Not checked here:** an environment group's page, a static site's or a build source's tab, and anything with a provider enabled (§ Production walk, after t006 and t007). bex-api's issuer setting was not read; the answer `[]` holds either way.

## Production walk (t008, after t006 and t007)

Once t007 has enabled a provider and shipped, a worker parks on `pin must carry` that commit, then, with a disposable Free web service, Free static site and environment group `(disposable)` in `bex-canary` and made-up values that match the patterns (assembled in the script, never printed): checks DoD 2–4 at 1440 and 390 px in all eight languages, the frame against the finished page and any movement after mounting, the link opening bex.co/docs/platform/oidc at the provider's anchor, the dismissal in two tabs, and no banner on the static site or a build source; then deletes each fixture by its recorded id after a name check, confirms each answers 404, and logs out (401).

## Unblock (2026-12-03, pin `818bc30a9576`): the pin gate only

- **Affected:** w1/m701 t008 (§ Production check). t006 and t007 still need the user, and nothing here changes them.
- **Source:** verified evidence for the pin.
  - **The pin carries m701.** Production's newest pin, `chore(deploy): pin platform images to 818bc30a9576` (`d5e9a3e0f3`, 2026-12-03 19:46:37Z), carries `c0342d786f` (`git merge-base --is-ancestor c0342d786f 818bc30a9576` exits 0).
  - **Its `deploy.yml` run (47182854463) deployed it.** The `build` job ran 19:15:38–19:45:13Z and the `deploy` job 19:45:20–19:52:58Z, both successful. The seven `deploy.yml` runs since, up to `37a81eadde`, skipped their `build` and `deploy` jobs.
  - **Production serves this pin's dashboard.** At 21:27Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:7047522e…`, its 297 asset files read from its amd64 layers), 8 of them not in the previous pin's image.
- **Next:** § Production check as the QA user in `bex-canary`, with no fixture and at no cost, every result tied to one pin. Then park again on t006 and t007. A defect of m701's own is fixed and parked on that commit's pin as well.
- **Outcome (2026-12-03):** the production check held at pin `818bc30a9576` ([§ Run](#run-2026-12-03-pin-818bc30a9576)): the providers list is `[]` (it takes no argument, so it is the same for every workspace), `hello-go`'s Environment page drew no banner in any language, width or way in, the providers read rode the variables read with no variables of its own, nothing moved after mounting, and the page read no value and sent nothing about one. It found no defect of m701's own; the frame gaps and the sideways scroll it met are w1/210, w1/211 and w1/213. The pin gate is dropped, and the milestone is parked again on t006 and t007, which need the user. t008's production walk (§ Production walk) and t012 stay open.
