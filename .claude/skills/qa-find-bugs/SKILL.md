---
name: qa-find-bugs
metadata:
  internal: true
description: "Hunt live bugs on https://dashboard.bex.co as the QA user, research each fix to file:line, file them to w6 through /pm and /land the filing. Use when asked to QA the dashboard or run a live bug hunt."
---

# Task: live QA hunt of bex hosting → researched fixes → `/pm` filing → `/land`

Use the product the way a paying customer would, on **production** (`https://dashboard.bex.co`), find bugs in the **hosting features**, work out the actual fix in this repo, file only what is not already filed, and land the board entry.

Parse `$ARGUMENTS`:

- `wN` — target workstream for the filing. **Default `w6`.**
- surface names (`services`, `deploys`, `env`, `domains`, `scaling`, `logs`, `metrics`, `shell`, `static`, `cron`, `databases`, `keyvalue`, `blueprints`, `projects`) — restrict the sweep. Default: the whole hosting sweep in Phase 2.
- `DRY_RUN=1` — run Phases 0–5 and report; write nothing to `.pm/`, do not `/land`.

## Phase 0 — Preflight

1. `git rev-parse --abbrev-ref HEAD` must be `main`; if not, STOP and ask (Phase 7 ships).
2. `git status --porcelain` — record what was already dirty. Phase 7 must **not** sweep it in.
3. Confirm the Playwright MCP browser tools are available. Pass every screenshot the path **`.playwright-mcp/qa-<yyyymmdd>-<run>-<surface>-<n>.png`**, where `<run>` is the hex id in this run's logout jar name (Phase 1). Never pass a bare filename: `@playwright/mcp` resolves a name you give against the repo root, and only its unnamed defaults go to the `--output-dir`, so `qa-metrics-1.png` lands at `./qa-metrics-1.png` while an older run's `.playwright-mcp/qa-metrics-1.png` waits at the path you would cite (w3-routine/238). The tool's result links the file it wrote: that is the path you cite.
4. **Check the browser against a deadline** (w3-routine/242): `browser_navigate` to `about:blank`. A hung Chrome holds every browser call. `browser_navigate` gives up after its 60 s navigation timeout, but `browser_tabs`, `browser_run_code_unsafe` and `browser_close` never do: only the playwright entry's `"timeout": 120000` in `.mcp.json` ends them, where Claude Code's idle limit would wait 1800 s. On an error or a timeout, run `python3 scripts/mcp-browser.py restart`, then navigate to `about:blank` once more. It kills only the Chrome this session's own Playwright MCP server started, never the server or another session's browser, and the server starts a fresh browser on the next call. If the second try fails too, STOP: report the run as `failed`, with both errors and what `restart` printed, and file nothing. A browser call that times out later in the run gets the same restart and one retry. When the error says the browser "is not installed", run `PLAYWRIGHT_SKIP_BROWSER_GC=1 bash scripts/npx.sh @playwright/mcp@0.0.79 install-browser chromium --no-shell` once instead of the restart: the command in the error names no version, so it installs another build, and without the variable the install can delete builds other projects use.
5. **Never read `.env` or `muse.env` yourself** (nothing blocks it: this rule is the guard), and the QA password must never reach the transcript, a scratch file, a screenshot, a `.pm` note, or a commit.

## Phase 1 — Sign in without ever seeing the password

`scripts/qa-login.sh` does the whole login. It reads `QA_EMAIL`/`QA_PASSWORD` from the environment, then `.env`, then `muse.env` (first non-empty pair wins) inside its own process, completes the Kratos password flow, and hands back only cookies — the password never reaches your context, a file, or a tool call. **Never** read `.env` or `muse.env` yourself, and never type a password into `browser_type`.

1. Get a session, preferring the one-shot loopback form:

   ```bash
   bash scripts/qa-login.sh --serve   # prints: ok http://127.0.0.1:<port>/<token>.json
                                      #         logout /abs/.playwright-mcp/qa-session-<run>.jar
   ```

   It keeps the session state in memory and serves it **once**, on loopback, at an unguessable path, then exits. The only file it leaves is this run's logout jar, named on the second line.

2. Inject it into the browser with `browser_run_code_unsafe`, naming only the loopback URL:

   ```js
   async (page) => {
     const res = await page.request.get("http://127.0.0.1:<port>/<token>.json");
     if (!res.ok()) return "FETCH_FAILED " + res.status();
     const state = await res.json();
     await page.context().addCookies(state.cookies);
     await page.goto("https://dashboard.bex.co/");
     return page.url();
   };
   ```

   `browser_run_code_unsafe` **echoes its own code back in the tool result**, so nothing secret may appear in the snippet — that is exactly why the cookies arrive over a URL instead of as a literal. Its code also runs in a bare `vm` context whose only globals are `page` and `__end__`: there is no `require`, no `process`, no `import`, so a snippet cannot read `.env` itself. Do not try.

3. Alternative when the MCP server was started with `--caps=storage` (adds `browser_storage_state` / `browser_set_storage_state`): run `bash scripts/qa-login.sh` with no flag to write a 0600 state file under `.playwright-mcp/`, then `browser_set_storage_state` with its absolute path. Check whether those tools exist before planning around them; they are opt-in and a `.mcp.json` change only takes effect in a new session.

4. Verify the session: the URL is no longer `/auth/login` and the workspace switcher renders. The script's exit 2 that says `QA_EMAIL/QA_PASSWORD are unset or empty` (a wrong flag exits 2 too) is the one case to hand back to the user — tell them to fill `.env` or `muse.env`; never ask them for the password in chat.

5. Note which workspace and plan you landed in, and its pre-existing resources. Everything you create in Phase 2 lives in **this** workspace only.

Both login modes also install this run's own 0600 Netscape cookie jar at `.playwright-mcp/qa-session-<run>.jar` (gitignored) and print its absolute path on the second stdout line, `logout <path>`. Keep that path: it is the Phase 8 logout handle, and a path is not a secret, but never put the jar's contents in the transcript. The paths are per run because other sessions may be hunting in the same checkout. A shared jar let one run's logout revoke another run's session (w4/343). So never logout, delete or reuse a jar or state file another run created. The login script's EXIT trap only removes its temp dir; it does **not** revoke the Kratos session (the browser still needs it).

### Approving a CLI device login without a browser

A hunt that needs a human OAuth token for `bex login` (the CLI skill) approves its device request headlessly instead of clicking through the dashboard. After the login above, with a private copy of this run's jar (`JAR`; the walk adds Hydra's cookies to it):

1. `bex login` prints `https://oauth.bex.co/oauth2/device/verify?user_code=…`. Follow it one redirect at a time with `curl -b JAR -c JAR` and no `-L`: it leads to `https://dashboard.bex.co/auth/device?device_challenge=…&user_code=…`. Pair the code as that page does by itself: `POST https://dashboard.bex.co/auth/device` with `Origin: https://dashboard.bex.co` and a form body of those two values. Follow its redirects (Hydra's `/oauth2/device/verify?…device_verifier=…`) until `Location` is `https://dashboard.bex.co/auth/login?login_challenge=<raw>`.
2. `bash scripts/qa-login.sh --login-challenge '<raw>' --cookie-jar JAR` approves on the consent page, as its Approve button does, and prints the same two `ok` / `logout` lines. Pass `<raw>` exactly as the redirect carries it. The challenge is base64url, so its `=` padding arrives as `%3D`; the script decodes it before encoding it into the Kratos request (and leaves an already decoded value alone), so there is no decode step for you. Do not decode it with anything that maps `+` to a space.
3. `bex login` then completes by polling. Log this run's sessions out as in Phase 8, and revoke the token if you do not need it.

## Phase 2 — Sweep the hosting features like a real user

Production rules — read them before you click anything destructive:

- Prefix everything you create with `qa-<yyyymmdd>-` and **delete it before you finish**. Anything you could not delete goes in the Phase 8 report, loudly.
- Never delete, suspend, rotate, downgrade, or reconfigure a resource you did not create, and never touch another workspace.
- Never save a workspace, organization, member or billing setting, a probe you expect to be refused included: it can succeed (`bex-canary` is in an organization, so its privacy switch works). [`../qa-find-bugs-cli/SKILL.md`](../qa-find-bugs-cli/SKILL.md) § 2 names the local test servers to use instead. Two exceptions: a workspace that journey 1 created, which is yours to change and delete, and the workspace notification setting, as below.
- Never buy anything: no paid plan upgrades, no paid add-ons, no card changes. Read those screens, don't submit them. The one exception is a disposable paid fixture under the paid-fixture rule in [`../loopx/worker.md`](../loopx/worker.md) § 2: in `bex-canary` only, $1 at list price per walk, deleted within 2 hours and checked `404`, no plan or card change. A paid-gated journey that fits it runs on such a fixture instead of being skipped.
- Anything irreversible outside your own `qa-` resources: stop and ask first.
- Create Postgres and Key Value fixtures with external access off, as [`../qa-find-bugs-cli/SKILL.md`](../qa-find-bugs-cli/SKILL.md) § 2 says: turn **Public Access** off on New Postgres, where it starts on, and leave it off on New Key Value. Journeys 11 and 12 test the external URL on one public fixture of each per run, under that section's limits.
- `bex-canary`'s workspace notification setting is **None** on purpose (w10/m1182): the failures QA runs cause email no one. Leave it as it is. A `qa-` service on "Use workspace default (None)" sends no email, which is not a finding; journey 14 opts its own service in to see one. A journey that must save the workspace setting itself saves and restores it with the shared step in [`../qa-find-bugs-mcp/SKILL.md`](../qa-find-bugs-mcp/SKILL.md) § 2.
- Only attach custom domains you actually control; if you test the add-domain flow with a throwaway hostname, remove it in the same visit.

Run **whole journeys**, not page loads — do the thing, wait for the async state, then check that the UI's promise is true:

| # | Journey | The promise to verify |
| --- | --- | --- |
| 1 | Project / environment / workspace create + switch | resources land in the right project+env everywhere they are listed |
| 2 | Create a web service from a public repo (e.g. `examples/hello-go`) | build log streams, deploy reaches Live, the `.onbex.co` URL actually serves — `curl -sSI` it outside the browser too |
| 3 | Deploys tab: manual deploy, redeploy, cancel, rollback, deploy hook | each action's terminal state matches what the list, the detail page and Events all say |
| 4 | Env vars, secret files, env groups | a saved value survives reload, triggers a redeploy, and reaches the running process |
| 5 | Custom domain add + verification + cert status | instructions are correct and the state machine never sticks |
| 6 | Scaling: instance count, plan view, autoscaling | the applied number is the number that runs; zero-downtime claim holds |
| 7 | Logs (live tail, filters, search, time range) and Metrics | filters narrow, ranges shift, empty states are honest |
| 8 | Shell / SSH into a running instance | attaches, or fails with a real reason |
| 9 | Static site: create, redirects, header rules | rules take effect on the served response |
| 10 | Cron job, background worker, private service | schedule/run/logs behave; private service is not publicly reachable |
| 11 | Postgres: create, connection info reveal + copy, backups, delete | copied URL connects; backup list is real |
| 12 | Key Value: create, connection info, delete | same |
| 13 | Blueprints (`render.yaml`) sync | plan diff matches what apply does |
| 14 | Set a running `qa-` service's **Service Notifications** to **All notifications** (Settings tab), then deliberately break its build (bad start command) | failure UX, events, notifications/webhooks tell the truth |
| 15 | Free-tier sleep → wake on first request | the activator wakes it inside the advertised window |
| 16 | Delete every `qa-` resource | it disappears from every list, project page, and usage view |

Capture as you go: `browser_console_messages` and `browser_network_requests` after each journey (note every 4xx/5xx and every call that hangs), plus a screenshot at each surprising state.

What counts as a bug: the UI lying (status disagreeing between list, detail and events), a promise not kept (Live badge over a 404 URL), states that never resolve, mutations that report success and did nothing (or the reverse), lost form input, dishonest empty states, search/pagination that does not narrow, uncaught console errors, failed background requests, wrong English, i18n gaps, missing accessible names on primary controls, and Render-parity divergences. When a field looks wrong in the UI, check whether REST/GraphQL/MCP agree — a disagreement is the more valuable finding.

What is **not** a bug: upstream Ory Elements cosmetics, anything in `.pm/DO_NOT_DO.md`, the deliberate `—` non-goals in the parity ledger (`docs/ADR018/`, indexed by `docs/ADR018-render-parity.md`), plan-gated features, your own bad input, and anything already fixed on `main` but not yet deployed (Phase 5 catches these).

## Phase 3 — Triage

Reproduce every candidate at least once from a fresh page load before believing it. Six traps produce false findings — check each before you write a finding down:

- **Your own sweep rate is not a user's.** Navigating dozens of pages back to back drains the `BEX_RATE_LIMIT` bucket (500/min, keyed on the caller identity) and every later page starts returning `429 RATE_LIMITED`. Before blaming the product for throttling, idle 30–60s and redo the journey at human pace with pauses. Only a 429 that survives that is real.
- **Accessibility heuristics lie.** A DOM scan for "button with no innerText and no aria-label" flags every control labelled by a sibling `<label for>`. Re-check with the real accessibility tree — `await page.locator('main').ariaSnapshot()` — and keep only controls that come back genuinely unnamed.
- **A tab that redirects is not a broken tab.** `/services/<id>/headers` and `/redirects` land on `/settings` because those are static-site surfaces; identical page sizes across URLs usually means a deliberate redirect, so check `location.pathname` before calling it a rendering bug.
- **Non-browser clients hit different infrastructure.** `api.bex.co` sits behind Cloudflare, which answers a `Python-urllib/*` User-Agent with `403 error code 1010`. Probe the API from inside the page (`page.evaluate` + `fetch(..., {credentials:'include'})`), not from a bare script, or you will file a bot-protection response as an API bug.
- **A request that gets no answer at all may be this host's network.** One QA host's internet connection loses what any site answers to local ports 49152 and 51001–51020, so about 1 new connection in 1,300 hangs in its TLS handshake (w34-routine/656). Send the request again (after a write, read the state first). Then compare `curl -m 6 --local-port 51001-51020 https://cp.cloudflare.com/generate_204`, which is not bex's, with the same call from `51021-51040`: when only the first hangs, this host has that fault, and a call that hung once and works on repeat is not a finding. One that hangs again, or that the edge's request log lists, still is a candidate.
- **The Shell tab draws tiny under a Playwright-set viewport on a Retina Mac.** The page reports `devicePixelRatio` 1 while xterm's WebGL canvas is drawn at 2x, so the text is tiny and sits in the lower half. Before filing a Shell rendering bug, repeat it at `deviceScaleFactor: 2` (CDP `Emulation.setDeviceMetricsOverride`) and file only what is still wrong there.

When the UI looks wrong, query the API directly from the page before concluding where the bug lives — the raw GraphQL response shows whether the backend returned bad data or the UI mishandled good data. For each: exact steps, expected vs actual, evidence paths, and severity — **blocker** (a core hosting journey cannot be completed), **major** (completes but the product misleads or loses data), **minor** (cosmetic / copy / polish). Drop what you cannot reproduce; note it as unreproduced rather than filing it.

## Phase 4 — Research the fix

For every surviving bug, find the root cause in this repo and cite `file:line`. Research map:

- UI: `dashboard/src/routes/<route>.tsx`, `dashboard/src/features/<area>/` (`services`, `deploys`, `env-groups`, `databases`, `keyvalue`, `logs`, `metrics`, `projects`, `blueprints`, `usage`)
- API: `lego/backend/internal/<area>/` — REST + GraphQL + MCP live together, so a fix in one is a fix in three ([docs/ADR006-bex-api.md](../../../docs/ADR006-bex-api.md))
- Runtime/reconcile: `lego/operator/` (Deployment/Service/Ingress, build pipeline, activator)
- Read the governing ADR before proposing anything — find it with `grep -l '<term>' docs/ADR*.md`; most relevant here are ADR004 (deploys), ADR005 (custom domains), ADR009 (Postgres), ADR021 (Key Value), ADR029 (static sites), ADR049 (`render.yaml` parity), ADR018 (parity ledger; its rows live in `docs/ADR018/`).
- Compare against render.com's behavior for the same surface; record deliberate divergence as divergence, not as a bug.

### Before you call a root cause found

Evidence is the easy half; a finding that pins a line but underspecifies the fix — or explains it with a mechanism you never opened — still fails review. Run this list against every root cause before it goes on the board:

- **Name the target behavior — "make them consistent" is not a spec.** When the defect is that several surfaces disagree, say which one is correct and why. Otherwise the fix can satisfy the wording by normalizing everything onto the broken variant.
- **Check the consumer, not just the producer.** Trace who reads the value you propose to change and confirm your new shape actually clears their predicate. A response that changes form but still trips the caller's condition leaves the bug exactly where it was.
- **Confirm the layer can express the fix.** A type declaration, non-null wrapper, schema constraint, or serializer can turn the value you intend into an error or a default. Read the declaration; do not assume the field can hold what you want to put in it.
- **Read the framework, not just your code.** When the behavior runs through a library, generated layer, or serializer, open that dependency's actual code path at the version the lockfile pins. A mechanism inferred from the symptom aims the fix and its tests at the wrong thing even when the proposed change happens to work — and once you know the real mechanism, re-check severity: a defect at that level usually reaches further than the symptom that led you to it.
- **Re-read your own capture against your explanation.** Write down what the artifact shows that your theory does not predict — fields nobody asked for, an absent key, an impossible ordering, a response richer than the request. Those anomalies usually _are_ the mechanism, and spotting them is the cheapest review you will ever get.
- **A probe that contradicts the code is a fork, not a footnote.** Either the deployed build is not HEAD — in which case part of the fix may be "redeploy" — or the capture is mis-recorded. Say which, and re-probe before anyone builds on it. Corollary: two callers of identical code cannot behave differently, so an unexplained divergence between them means the observation is wrong, not the code.
- **Verify the control case as hard as the failing one.** "These are broken, those are fine" is a causal claim. Open the fine ones and confirm they are fine _for the reason you are claiming_ — a route-level or caller-level workaround is indistinguishable from a correct backend when you are looking through a browser, so the strongest counter-example to your theory can arrive dressed as its best support.
- **No "the only" / "all" / "every" without an exhaustive grep.** Universal claims are load-bearing in a filing and cheap to check: run the search, paste the count, and enumerate the whole resource-type family (web · static · cron · worker · private · Postgres · key-value) so a per-type route family cannot hide a sibling.
- **Count the blast radius of shared code.** If the cause sits in a shared helper, grep every caller and give the number — never estimate. Then say whether the fix is global or allowlisted. Callers that behave correctly today may be correct _because_ of current behavior, so they need regression tests too, not just the broken ones.
- **Place the adjacent classes.** A fix to any taxonomy (not-found vs failure vs forbidden vs unauthenticated vs timeout) must state where each neighbour lands. Ask what the distinction discloses: answering "no such resource" to a caller who merely lacks access turns the fix into an existence oracle.
- **Trace look-alike symptoms separately.** A second surface with a similar symptom is a separate claim until you have its own `file:line`. Untraced, it is its own finding marked _cause unverified_ — folding it into this one's root cause is speculation wearing a citation.
- **Enumerate aliases.** The same handler is usually reachable under more than one name, route, or legacy shim. List them, or the fix lands on one entrypoint while the others keep the bug.
- **Specify the pre-settle state.** If the fix fires when a query settles, say what renders before it does. Cache-first and polling clients paint stale state first, so a correct redirect can still flash the broken UI.

Write one record per bug:

```
### <n>. <one-line symptom>
- Severity: blocker | major | minor
- Repro: 1… 2… 3… (on <url>)
- Expected / Actual:
- Evidence: .playwright-mcp/qa-<yyyymmdd>-<run>-<surface>-<n>.png · <console/network excerpt>
- Root cause: <path/file.tsx:120> — <why>
- Fix: <the target behavior, named; which of REST/GraphQL/MCP/UI must move together>
- Blast radius: <callers of the shared code being changed; aliases and sibling entrypoints>
- Adjacent classes: <where forbidden / unauthenticated / timeout land under this fix>
- Unverified: <surfaces or causes reasoned about but never probed this run>
- Render: <what render.com does, or n/a>
- Estimate: <tens of minutes>
```

**Evidence has to survive the handoff.** `ls -l` every path before you cite it: a screenshot must carry this run's `<run>` id and a modification time from this run, or it is another run's image. Match each artifact to the claim it supports — an artifact from a different finding in the same hunt is not support. Screenshots under `.playwright-mcp/` are gitignored: they are yours for this session, not something a board item can rest on. For anything about an API or a contract the durable artifact is the probe itself — the exact request you sent and the complete response you got back, pasted into the record where the next person can re-run it.

**The board is public** ([rule](../../../AGENTS.md)). A record names only bex's own fixture workspaces and services: the QA workspace, and the `qa-<date>-…` fixtures this run creates. Mark a workspace this run creates `(disposable)` on the line that names it. Another tenant's ids that a probe shows you are hashed with `scripts/ops/lib/public_log.py`, and a service or app name, domain, email or metering value with `python3 scripts/ops/lib/public_log.py tag <kind> <value>`, or they are left out of the record.

## Phase 5 — Dedupe before filing anything

Do this for every finding, and record the outcome in its record:

1. `grep -ril "<distinctive term>" .pm --include="*.md"` — search **open and `done/`** items. An already-fixed bug that is live again is a **regression**: file it as one, citing the old `wN/mN`, and walk that milestone's entire definition of done item by item — a survey that covers part of the original guarantee yields a fix that restores part of it. An open item that covers it: do not file a duplicate — extend it with `/pm add-task <wN/mN> <title>`.
2. Re-read `.pm/DO_NOT_DO.md`. A finding that matches an anti-goal is not filed; say so in the report with the item it matches.
3. Scan open milestones everywhere, not just the target workstream: `find .pm -path '*/done' -prune -o -name README.md -print`.
4. Check whether the fix already landed but is not deployed: `git log --oneline -40 -- dashboard lego` plus a targeted `git log -S"<symbol>"`. If it is on `main`, it is a deploy-lag note in the report, not a bug to file.
5. Prior live hunts and their residuals are precedent — `w9-routine/m89`, `w9-routine/m92` (under `.pm/w9-routine/done/`). Match their shape, don't re-file their contents.

## Phase 6 — Hand over to `/pm` (target `<wN>`, default `w6`)

File through `/pm`, the repository's [`.claude/skills/pm/SKILL.md`](../pm/SKILL.md): read that file and run its subcommands, instead of loading a skill named `pm` (which can resolve to a user-level skill of the same name), and do not hand-edit the board.

- **> ~1h across more than one task** → `/pm new milestone <wN> <title>`. Supply: the title, one task per bug with estimate and `depends_on`, a Definition of done written as observable live-verifiable states (one bullet per bug, in the shape `w9-routine/m92`'s DoD uses), and Source + Goal linkage naming this hunt's date, evidence paths, the ADR the surface belongs to, expected outcome, why now, and whether the Render-parity closing task applies (it does whenever a REST/GraphQL/MCP/UI surface changes).
- **≤ ~1h** → `/pm add <wN> <note>` as an inbox note. Do not inflate small findings into a milestone.
- **Write the DoD out of probes you actually ran.** Every bullet should be a command or a click the next person can repeat and watch succeed or fail. A surface you reasoned about but never exercised is not a DoD assertion — it belongs in a task as work to verify. Carry each record's _Unverified_ line across so nothing you inferred arrives on the board dressed as something you saw.
- **State the target behavior in the DoD, not the symptom's absence.** "All surfaces agree" and "the page no longer breaks" are both satisfiable by the wrong fix; name the shape the surfaces must agree _on_.
- **Give the blast radius its own task** whenever the cause lives in shared code: enumerate the callers, decide global-vs-allowlisted, and require regression tests on the callers that already behave correctly.
- Let `/pm` own numbering and the standing closing tasks (Render parity → Simplify → Test coverage → Closeout). Never hand-roll them.
- Confirm afterwards that `.pm/<wN>/README.md`, the milestone `README.md`, and each task's frontmatter agree, and that `bash scripts/prettier-md.sh` has run.

## Phase 7 — `/land` the scheduled milestone

Invoke `/land` so the newly scheduled work lands on `main` and is visible to whoever picks it up. Invoking `/qa-find-bugs` is the user's explicit request to ship this filing, and only this filing (`AGENTS.md` Rules).

- Scope the commit to the `.pm/` files this run created. Anything that was already dirty in Phase 0 stays out — surface it to the user instead of sweeping it in.
- `.playwright-mcp/` is gitignored: evidence stays local and is referenced by path from the milestone, exactly as `w9-routine/m89` does.
- Never commit `.env` or `*.kubeconfig`.
- This ships the **filing**, not the fixes. Implementing the tasks is `/loopx <wN>` or ordinary work afterwards — say so in the report.
- `DRY_RUN=1` skips this phase entirely.

## Phase 8 — Report

Before writing the report, **revoke this run's Kratos session** (and only this run's). The Active Sessions card is useless when hunts leave dozens of `curl/…` rows behind (`w4/085`).

```bash
bash scripts/qa-login.sh --logout <the path from your login's logout line>
rm -f <that jar> <your state file, if you wrote one>
```

`--logout` first names the `qa-` fixtures over 2 hours old, while the session can still read them: if one is yours, sign in again and delete it; report the others, with the board items it says keep or name them. It ends by naming session files that runs left over a day ago. Then it completes Kratos's self-service browser logout against the same `$KRATOS_PUB` the login used. Do **not** use the dashboard's bulk "Sign out other sessions" control — that would also drop the operator's real browser sessions. Do not bulk-revoke historical `curl/…` rows from prior hunts; that is the operator's call. If `--logout` fails, say so loudly in the cleanup section (the session stays a live credential until Kratos's 168h idle window expires).

Then report:

- Journeys exercised, and which were skipped and why (plan-gated, unsafe on prod, out of scope).
- Findings by severity, each with root cause `file:line` and the proposed fix.
- What was filed and where (`<wN>/mNN` or `<wN>/NNN.md`), what was deduped away and against what, and what was rejected as an anti-goal / non-goal / deploy lag.
- Cleanup status: every `qa-` resource deleted (or exactly what is still live), **and** whether this run's Kratos session was revoked.
- The shipped HEAD.

## Non-negotiables

- The QA password never enters the transcript, a file, a screenshot, a `.pm` note, or a commit.
- Production is real: create only in the QA workspace, prefixed, and clean up.
- File only through `/pm`; commit only through `/land`.
- Screenshots are saved as `.playwright-mcp/qa-<yyyymmdd>-<run>-<surface>-<n>.png`, never under a bare filename (that lands in the repo root).
- Prettier every touched markdown file before finishing.
