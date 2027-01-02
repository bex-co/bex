# ADR101 — Agent Automations: scheduled cloud-agent sessions (Devin parity)

**Status:** accepted (w21/m278 t001, 2026-11-07; the four defaults below stand until the user says otherwise) · **Date:** 2026-11-07 · **Extends:** [ADR047](ADR047-cloud-coding-agent-sessions.md) (sessions), [ADR094](ADR094-coding-agent-mcp.md) D4 (idempotent create), [ADR098](ADR098-agent-session-secrets.md) (secrets), [ADR099](ADR099-agent-skills.md) (skills) · **Parity:** Devin Automations (no Render equivalent; see [Parity](#parity)).

![ADR101 agent automations architecture](assets/ADR101-agent-automations.svg)

## Context

Every bex agent session starts because a person pressed a button or called the API. Customers who want "triage new errors every morning", "update dependencies every Monday" or "run a nightly check" must build their own scheduler that calls `create_agent_session`, and that scheduler needs a long-lived API key, its own retry logic and its own idempotency.

**What Devin does (verified live in the Devin dashboard, 2026-11-06; docs: [advanced capabilities](https://docs.devin.ai/work-with-devin/advanced-capabilities)):**

- The feature is named **Automations**, with its own sidebar entry. An automation is **triggers + an agent definition**. One automation can hold several triggers, and any one of them starts a run.
- Trigger types: GitHub, **Schedule**, Webhook, Security scan, Snapshot build.
- Schedule options: every hour, every day, every week, run once, custom schedule. A daily schedule has an hour and minute, a **time zone** (defaults to the viewer's) and an **ends on** date (default Never).
- An optional **preflight check** (an LLM or a script) filters matched events before a session starts.
- The agent definition has an **agent type** (start a new session, message an existing session, auto-triage, code scan), instructions, agent mode, **Run as** (default "Default System User"), MCP connectors, completion notifications, network policy and a virtual environment.
- An **Advanced** switch "Allow auto-start of child sessions" is on by default.
- The list has **Mine / All** tabs. Creation can be manual, from a template, "with Devin", or by asking Devin for suggestions.
- Automations can keep a scratchpad across runs ("persistent memory").

**Naming across the industry** (secondary sources, 2026, to be re-checked against vendor docs before quoting details): Cursor and Codex also say "automations"; only Claude Code says "routines"; Warp says "scheduled agents"; Render says "cron jobs" for a scheduled _service_ and "workflows" for multi-step tasks. Customers arriving from Render already have a meaning for "cron job" (a container on a schedule, which bex ships as a service type), so the new feature must not reuse that word.

**What bex has to build on.** `agentsessions.Service.Create` already does authorization (`can_create`), input validation, egress, secrets, skills, billing admission, spend ceilings and idempotency (`idempotencyKey`, ADR094 D4). The webhook worker (`internal/webhooks/worker.go`) already shows the multi-replica pattern: durable rows, `FOR UPDATE SKIP LOCKED` claims, at-least-once delivery. `robfig/cron/v3` is already a dependency of `internal/apps`.

## Decision

### D1 — Name and model: an Automation is `triggers[]` + a session template

The customer-facing name is **Automations** (dashboard `/automations`, Chinese "自动化"). The word follows the reference product and the most common industry usage, does not collide with Render's "Cron Jobs" or "Workflows", and does not become wrong when more trigger types arrive.

An automation belongs to a workspace and holds:

- `name`, `enabled`;
- `triggers`: an array. **Phase 1 accepts exactly one trigger, of type `schedule`.** The array shape is the public contract from day one, so adding Webhook or GitHub triggers later is additive and needs no API break;
- `template`: the session to start (D5);
- `overlapPolicy`: `skip` in phase 1 (D6). It is writable on create and update like the other fields, as Devin's `concurrency` is, and any other value is `400 AGENT_AUTOMATION_INVALID` on `overlapPolicy`; omitted, a create gets `skip` and an update keeps the stored value. _Before w10/020 (2026-11-19) the API returned it but refused it in a request, so an automation read back could not be written back unchanged._
- `notifications`: `{email: always | on_failure | on_success | never, includeFinalResponse: boolean}`, default `{email: on_failure, includeFinalResponse: false}` (D7, w9-routine/m343; `includeFinalResponse` 2026-12-23);
- read-only: `createdBy`, `nextFireAt`, `lastRun`, `pausedReason`, `createdAt`, `updatedAt`.

Ids are `aut-<20 chars>`, minted with `id.New` in `internal/id` (bex-native; Render has no such resource). The prefix is to be confirmed free against [ADR020](ADR020-identifiers.md) when the Kind is added.

### D2 — The schedule trigger

```json
{
  "type": "schedule",
  "schedule": {
    "frequency": "day",
    "at": "09:00",
    "timezone": "Europe/Berlin",
    "endsAt": null
  }
}
```

| `frequency` | Fields               | Stored as                         |
| ----------- | -------------------- | --------------------------------- |
| `hour`      | `minute`             | cron `M * * * *`                  |
| `day`       | `at`                 | cron `M H * * *`                  |
| `week`      | `at`, `weekdays[]`   | cron `M H * * D,D`                |
| `once`      | `runAt` (RFC 3339)   | `run_at`; disabled after it fires |
| `custom`    | `cron` (five fields) | validated, stored as given        |

- `timezone` is an IANA name and is required. The dashboard defaults it to the browser's zone, and the API never guesses.
- `endsAt` is optional. After it passes, the automation stops firing and shows as `ended`.
- **Minimum interval is 5 minutes.** A cron expression whose next two fires are closer is refused `400 AGENT_AUTOMATION_SCHEDULE_TOO_FREQUENT`. This is a bex limit (cost control), not a Devin one; see [Open decisions](#open-decisions).
- **Daylight saving time.** A local time that does not exist (spring forward) fires once at the next valid instant. A local time that occurs twice (fall back) fires once, at the first occurrence. Tests pin both.
- `nextFireAt` is computed on create, update and resume, and after every fire. It is the only value the scheduler queries.

### D3 — Mechanism: a loop inside bex-api, durable in Postgres

No new service, no Kubernetes `CronJob`, no in-process timers. A scheduler loop starts next to the webhook worker in `cmd/api/main.go` and runs on **every** bex-api replica:

1. **Claim.** Every 15 s: `SELECT … FROM agent_automations WHERE enabled AND next_fire_at <= now() ORDER BY next_fire_at FOR UPDATE SKIP LOCKED LIMIT n`. A partial index on `next_fire_at WHERE enabled` keeps this cheap.
2. **Record and advance, in the same transaction.** Insert `agent_automation_runs(automation_id, fire_at, outcome)`, whose primary key is `(automation_id, fire_at)`, then move `next_fire_at` to the next future tick. If several ticks were missed (bex-api was down), only the **latest** is run and the run row records `missedTicks = k`. A restart after an outage does not start sixty sessions.
3. **Fire, outside the transaction.** Re-authorize (D4), check overlap (D6), then call `agentsessions.Service.Create` with `idempotencyKey = "aut:<id>:<fire_at unix microseconds>"`. If the process dies after step 2 and the run is retried, Create replays the first result instead of starting a second sandbox.
4. **Settle.** Update the run row with the outcome and the `ags-` id.

**Crash recovery.** A crash between 2 and 3 leaves a run row in `claimed`. A recovery pass retries `claimed` rows older than one minute with the same idempotency key. It claims them the same way the main loop does: `SELECT … FROM agent_automation_runs WHERE outcome = 'claimed' AND claimed_until < now() FOR UPDATE SKIP LOCKED`, then extends `claimed_until` (a lease of one minute) in the same transaction. Two replicas therefore never retry the same run at once. The worst case is a late fire, never a double fire and never a lost one.

**Why a fire cannot be duplicated across replicas.** Four independent layers, each enough on its own for the case it covers:

1. **Row lock.** `FOR UPDATE SKIP LOCKED` makes a replica skip a row another replica is holding while its transaction is open.
2. **Advance in the same transaction.** Once the first replica commits, `next_fire_at` is already in the future, so a second replica's `next_fire_at <= now()` no longer matches. This closes the window after commit that `SKIP LOCKED` alone does not cover. It relies on the default READ COMMITTED isolation: the claim query must not run inside a stricter transaction, and a test pins that.
3. **Run-row primary key.** `(automation_id, fire_at)` is unique, so a second insert for the same fire is rejected by the database, not by application logic.
4. **Idempotent create.** `agent_sessions` has a partial unique index on `(workspace_id, idempotency_key)` (migration 0180), and the insert maps the violation to `ErrAgentSessionIdempotencyKey`, which `Create` turns into a replay. Two replicas that reach `Create` together still produce one session.

**Replay semantics.** The idempotency key guarantees at most one session per fire, not a retry of a failed one. If the session row was written and its asynchronous provisioning then fails, a retry returns that same (failed) session and starts nothing new. If `Create` failed before writing the row (for example, GitHub was briefly unreachable), the retry creates it normally. The run row records which of the two happened.

**Test.** Against real Postgres, N concurrent loops claim the same due set for a thousand rounds, and each fire must yield exactly one run row and one session. A second test kills the loop between steps 2 and 3 and asserts that recovery starts exactly one session, including when two recovery passes race.

Why not the alternatives:

- **Kubernetes `CronJob` per automation.** The operator is DB-free by design and owns `App` CRs; sessions, billing and authorization live in the backend. A `CronJob` would need its own credentials to call back into bex-api and would split the audit trail.
- **In-process timers (`cron.Start`).** They are not durable across restarts and would fire once per replica.
- **A workflow engine.** New infrastructure for a single loop, and Workflows are a recorded non-goal in ADR018.

### D4 — Identity: runs as the creator, re-checked on every fire

`Create` authorizes the caller. The scheduler has no caller, so it builds the **creator's** identity with `core.WithIdentity` and goes through exactly the same `can_create` check a manual session would.

- Every fire re-checks. If the creator has left the workspace or lost `can_create`, the run is `denied`, the automation is paused with `pausedReason = creator_lost_access`, and nothing is started. A departed member's schedule cannot keep spending the workspace's money.
- **An app's automation lasts as long as the app's consent** (amended 2026-12-21). A connected app (Claude Code, Codex, Cursor) keeps every automation tool. Creating, changing, resuming or taking over an automation through one records the app, the member who consented to it and the time; the same write by a person directly, an API key or bex's own CLI clears the record. Before each run, scheduled or run-now, a consent that ended after that time makes the run `denied` and pauses the automation with `pausedReason = app_disconnected`. Connecting the app again does not restart it: resuming does. A session already running is left alone. This matches how Devin treats a disconnected integration: it [stops new work and leaves running sessions](https://docs.devin.ai/integrations/jira). Automations last written before migration 0435 have no recorded app, because the audit trail names the app of a write but not the automation, so they are not covered until an app next writes them.
- **The rule covers the runs an automation starts** (clarified 2026-12-30). A run is its creator's turn. What follows in the session is not decided by who created it: each turn works for the member who started it, and its agent acts as that member on child sessions ([ADR102](ADR102-agent-child-sessions.md) D9). The child sessions of a run, and a turn on a failed check of its pull request, are the creator's until a colleague continues the session.
- **Only the creator can change what runs.** Editing the template or trigger of someone else's automation would change what executes under their identity, so it is refused. Workspace admins (`can_manage`) can pause, resume and delete any automation, and can **take over** one: `POST …/take-over` sets `createdBy` to the admin and re-validates the template under the admin's authority.
- Devin's default is "Default System User". bex runs as a real, accountable member instead, which is a recorded difference (see [Parity](#parity)). Service-account runs are a follow-up.
- Authorization stays on workspace relations plus a creator comparison in application code. A first-class OpenFGA object type is not needed in phase 1 and is the first thing to add if per-automation sharing is ever requested.

### D5 — The session template

`template` reuses the create-session request, so an automation is "what you would have typed into `/agents`":

| Field | Notes |
| --- | --- |
| `task`, `repo`, `branch` | `repo` omitted means a session with no repository; a blank one is refused (w34-routine/622). `branch` omitted means a new `bex-agent/<ags-id>` per run (ADR094 D3) |
| `agentConfig` | agent, model, template |
| `maxSpendUSD` | **required** when the model is platform-metered (D7) |
| `secretNames` | names only (ADR098). Values are resolved from the workspace at fire time |
| `skills` | `[{name, arguments}]` (ADR099 D4) |
| `outputSchema` | as ADR094 |
| `egressAllowlist` | as on create |

Not allowed in a template: `resumeSessionId`, attachments (a one-off upload does not belong in a recurring definition) and `idempotencyKey` (the scheduler sets it).

The template is validated on save with the same `validateCreate` a manual create uses, so a bad repo or model fails when the customer saves, not at 03:00. A repository the workspace has not connected is refused there too, with `400 AGENT_SESSION_REPO_NOT_CONNECTED` ([ADR047](ADR047-cloud-coding-agent-sessions.md#a-repository-the-workspace-has-not-connected-amendment-w9-routine175-2026-12-26)). The template is validated again at fire time, because the repo grant or a secret may be gone by then. A failure there is `failed_create` with the real error recorded.

The session row gains a nullable `automation_id`. The session list takes an `automationId` filter, and the session page shows "Started by automation X" with a link back.

### D6 — Overlap: skip

If the previous run's session is still active, the new fire is recorded as `skipped_overlap` and nothing starts. A session is active until it is `succeeded`, `failed` or `canceled`. Cloud sessions run unattended and never pause for a person (`.pm/DO_NOT_DO.md` #APPROVAL-MODE), so an overlap lasts only as long as the run itself and the next fire is skipped rather than piling up. `queue` and `allow` are follow-ups.

### D7 — Cost and failure controls

- Each run is an ordinary session, billed under [ADR091](ADR091-agent-model-pricing.md) (price = upstream cost × 1.30). Automations add no fee of their own.
- A platform-metered template **must** carry `maxSpendUSD`. A recurring run with no ceiling is the one way to turn a typo into a large bill. The workspace's existing live-session limit and trust-tier ceiling (ADR091 D10) apply to each run unchanged.
- **Auto-pause.** Three consecutive `failed_create` runs pause the automation with `pausedReason = repeated_failures`, and a stored definition that no longer decodes pauses it `template_invalid`; a `denied` run pauses it at once, for the reason it was denied (`creator_lost_access`, `app_disconnected`). The creator gets a push notification (`agent_automation_paused`, deep link `/automations/<id>`, on by default, creator only) and an email, whatever the email setting, and the dashboard shows the reason and a Resume button. `skipped_overlap` does not count as a failure. _Built in w9-routine/m343 (2026-11-12): before it, the pause only wrote a log line._
- **Run emails (w9-routine/m343, Devin parity).** `notifications.email` picks which run outcomes email the creator, as Devin's Email notification action does: `always`, `on_failure` (the default, as Devin's scheduled sessions), `on_success`, or `never` (Devin's scheduled-session option). A run succeeds when its session completes and fails when its session fails or no session starts (`failed_create`, `denied`); a canceled session mails only under `always`, and an overlap skip never mails. Failure emails back off as Devin's do: they go out after the 1st, 3rd, 9th, 27th… consecutive failure, and the count restarts on a success or a resume. Each run is claimed for its email once, after its session ends, so no run mails twice across replicas; a send that fails is logged, not retried, as the build-minutes notices are. Emails are English, like every bex email.
- **The final response in run-end emails (2026-12-23, Devin parity).** `notifications.includeFinalResponse` (boolean, default `false`) is Devin's `include_final_response`: Devin's v3 OpenAPI (`https://docs.devin.ai/v3-openapi.yaml`, schema `AutomationEmailNotification`, read 2026-12-23) defines it as "Include the session's agent response in run-end emails", `default: false`, on an email notification whose `recipients` "must be null, which notifies the automation creator". bex matches it: off by default; when on, the email for a run whose session completed or failed quotes the session's final agent response, and no other email does (not a canceled run, a run that started no session, or a pause). The response is the final assistant text of the session's latest completed turn, the text `bex agent get` prints as its summary (ADR094 D7), read by `agentsessions.AutomationFinalResponses` as the automation's creator through the check a session read runs, so a creator who can no longer read the session gets the email without it. Session secrets are already scrubbed from it by the driver (ADR098 D6). The email quotes it as plain-text paragraphs that the HTML body escapes, bounded at 4,000 characters (its first and last 2,000 around the summary's `[bex: N chars clipped]` marker, then a line saying it was shortened and that the session has the rest); a response that is missing or cannot be read is replaced by a line saying so. The field is stored as `agent_automations.notify_include_final_response` (migration 0447) and reads and writes the same on REST, GraphQL (`AgentAutomationNotifications.includeFinalResponse: Boolean!`, input `Boolean`), MCP, the CLI (`--notify-final-response`) and the dashboard (a switch under the email setting). It sits beside `email` because bex's `email` is the setting string, where Devin's `email` is an object; `email` stays required in a `notifications` write, as Devin's `when` is, and an update that omits `includeFinalResponse` keeps the stored value.
- Run outcomes: `claimed`, `started`, `skipped_overlap`, `skipped_missed` (counted inside the run that did fire), `failed_create`, `denied`.
- Create, update, pause, resume, take-over, delete and run-now write the audit log with the actor.

### D8 — API: one core, three thin adapters

| Operation | REST | GraphQL | MCP (`/mcp/cloud-agents`) |
| --- | --- | --- | --- |
| list | `GET /v1/agent-automations?ownerId=&mine=` | `agentAutomations(ownerId, mine)` | `list_agent_automations` |
| get | `GET /v1/agent-automations/{id}` | `agentAutomation` | `get_agent_automation` |
| create | `POST /v1/agent-automations` | `createAgentAutomation` | `create_agent_automation` |
| update | `PATCH /v1/agent-automations/{id}` | `updateAgentAutomation` | `update_agent_automation` |
| delete | `DELETE /v1/agent-automations/{id}` | `deleteAgentAutomation` | `delete_agent_automation` |
| pause | `POST …/{id}/pause` | `pauseAgentAutomation` | `pause_agent_automation` |
| resume | `POST …/{id}/resume` | `resumeAgentAutomation` | `resume_agent_automation` |
| run now | `POST …/{id}/run` | `runAgentAutomation` | `run_agent_automation` |
| take over | `POST …/{id}/take-over` | `takeOverAgentAutomation` | `take_over_agent_automation` |
| list runs | `GET …/{id}/runs` | `agentAutomationRuns` | `list_agent_automation_runs` |

- Lists use the cursor/limit envelope and `StablePage` like every other bex list. `mine=true` is Devin's **Mine** tab.
- `run` is an immediate, idempotent fire for testing. It is a normal run recorded with `fire_at = now()` and obeys D4–D7.
- MCP annotations are set per tool: `list`, `get` and `list_runs` are read-only; `delete` is destructive; `run` is not idempotent.
- Read tools sit in the `bex.cloud_agents` scope. Write tools need the same scope as `create_agent_session`, since they start sessions. What only a workspace admin may do needs `bex.write`: take-over, pausing, resuming or deleting another member's automation, and choosing `githubCli` (w34-routine/235).

### D9 — Dashboard

A new **Automations** entry in the agents nav section (`agent-sessions-nav-section.tsx` already reserves `/automations`):

- **List** with **Mine / All** tabs and, per row, the trigger in words ("Every day at 09:00 Europe/Berlin"), next run, last result and a pause switch.
- **Create and edit** form: name, schedule (frequency, time, time zone, ends on), then the same task, repository, model, spend limit, secrets and skills controls as `/agents`, sharing components with it.
- **Detail** with run history (fire time, outcome, session link, missed ticks) and Run now / Pause / Take over.
- Preloading skeletons match the ready layout at desktop and narrow-mobile widths (AGENTS.md rule). Copy is in the en and zh locale files.

## Consequences

- Recurring agent work needs no customer-side scheduler or long-lived API key. Because runs go through `Create`, they inherit every later change to sessions (secrets, skills, cost) for free.
- bex-api gains a loop and two tables. The hot query is one indexed range scan per replica every 15 s.
- The worst failure modes are bounded: a double fire is prevented by the idempotency key, a lost fire by the recovery pass, a runaway bill by the required ceiling, the live-session limit and auto-pause.
- Runs execute under a member's authority. A departing member silently stops their automations, and admins can take over. The cost is that an automation made by someone who later loses access pauses and needs a human to adopt it.
- Clock behavior (DST, month ends, a bex-api outage) is the main source of subtle bugs, so it is the main thing the tests pin (D2, D3).

## Parity

There is no Render surface for this, and the Render "Cron Jobs" service type is a different feature that stays as it is. The reference is Devin Automations. [ADR018](ADR018-render-parity.md) gets a new row (agents, Devin parity) that links here.

Checked against [Devin's Automations guide](https://docs.devin.ai/product-guides/automations) and its [v3 update-automation API](https://docs.devin.ai/api-reference/v3/automations/patch-organizations-automation) on 2026-11-08, plus the live-dashboard walk of 2026-11-06 recorded in Context. Items marked _live only_ were seen in the dashboard and are not in the public docs.

| Devin behavior | bex (as shipped in m278) |
| --- | --- |
| Named Automations, triggers + agent definition; several triggers act as OR | Same model with a `triggers[]` array, but phase 1 accepts exactly **one** `schedule` trigger (`AGENT_AUTOMATION_INVALID` otherwise) |
| Schedule: every hour, day, week, run once, custom | Same five `frequency` values with a required IANA `timezone` and optional `endsAt` (exclusive). **Difference:** Devin's custom is "every N minutes/hours/days/weeks/months" or a raw iCalendar RRULE; bex's custom is a five-field cron expression |
| Once fires, then disables itself | Same: the automation is disabled after the fire, with no pause reason |
| Time zone defaults to the browser's | Same in the dashboard; the API requires it and never guesses |
| Mine / All tabs, list, detail, activity | Mine / All (`mine=true`), detail and a paged run history (fire time, outcome, session, missed ticks, error). Devin's 30-day sparkline, templates and "create with Devin" are follow-ups |
| Run now (bypasses preflight) | `POST …/run`, answers **201** with the settled run; it obeys authorization, overlap and spend rules, does not move the schedule, and is refused `409 AGENT_AUTOMATION_PAUSED` while the automation is paused for a reason |
| Enable / disable toggle | `pause` / `resume`. A manual pause carries no `pausedReason`; the platform's auto-pauses carry one (`repeated_failures`, `creator_lost_access`, `template_invalid`, `app_disconnected`). Resume re-validates the template and the schedule |
| Run as: `organization` (default "Default System User"), `creator` or a `service_user` | **Difference:** always the creator, re-checked on every fire (D4); no choice and no service user. `take-over` hands an automation to an admin |
| Agent definition: instructions, mode, MCP connectors, network policy, ACU limit | The create-session template (D5): task, repo, branch, agent/model, `secretNames`, `skills`, `outputSchema`, `egressAllowlist`, `maxSpendUSD`. It has **no `approvalMode`**: cloud sessions never wait for a person. MCP connector selection is a follow-up |
| Per-automation ACU limit (optional) | `maxSpendUSD`, **required** when the model is platform-metered (`AGENT_AUTOMATION_SPEND_LIMIT_REQUIRED`) |
| Overlap: "enable queueing", concurrency and queue depth | `skip` only: an overlapping fire is recorded `skipped_overlap` (D6). `queue` and `allow` are follow-ups |
| Invocation limit per time window; default 50 runs/hour | **Minimum interval of 5 minutes** (`AGENT_AUTOMATION_SCHEDULE_TOO_FREQUENT`, one constant) and at most 50 automations per workspace (`AGENT_AUTOMATION_LIMIT`). No per-window cap |
| Missed events while the platform is down | Only the latest missed tick fires; the run records `missedTicks` (D3) |
| Notifications: email and Slack, always / on failure / on success | Email, `notifications.email` = `always`, `on_failure` (default), `on_success` or `never`, with Devin's failure backoff (1st, 3rd, 9th…), sent to the creator (D7, w9-routine/m343). A platform auto-pause also sends the creator a push. **Difference:** no Slack ([DO_NOT_DO.md](../.pm/DO_NOT_DO.md)) and no recipient list: the creator, whom every fire runs as, is the one recipient |
| Email `include_final_response` (v3 OpenAPI, default false): the session's agent response in run-end emails | `notifications.includeFinalResponse`, default `false`, quoted in the email for a run whose session completed or failed, bounded at 4,000 characters (D7, 2026-12-23). **Differences, follow-ups below:** Devin chooses emails by `events` (`start_success`, `end_success`, `failed`), bex by the `email` setting, so bex sends no run-start email; bex's `always` also mails a canceled run, without the response. Not verified: how long a response Devin quotes, and whether it re-checks the creator's access before quoting it |
| Preflight check (LLM filter or script), persistent state (`STATE_FILE`), "message existing session" | Not in phase 1 |
| GitHub, Slack, Linear, Jira, PagerDuty, Webhook triggers | Not in phase 1; the array shape reserves them |
| Advanced child-session toggle (_live only_) | Not on the template. Child sessions (ADR102) exist for sessions; whether an automation's session may spawn them follows the session defaults |
| Public API (v3 `automations`, Terraform provider) | REST, GraphQL and MCP carry the same ten operations and the same fields and error codes; no Terraform resource |
| Errors as RFC 9457 problem+json (404, 409, 422 with field errors) | bex's own error envelope: `AGENT_AUTOMATION_INVALID` (400, with `field`), `…_NOT_FOUND` (404), `…_CONFLICT` (409; a duplicate name or a stale `ifVersion`), `…_LIMIT` (409), `…_NOT_CREATOR` (403), `…_PAUSED` (409), `…_SPEND_LIMIT_REQUIRED` (400), `…_SCHEDULE_INVALID` / `…_SCHEDULE_PAST` / `…_SCHEDULE_TOO_FREQUENT` (400), `AGENT_AUTOMATIONS_UNAVAILABLE` (503). `…_SCHEDULE_INVALID` carries a `reason` when every field is valid and no run is to come: `never_fires`, or `ends_before_first_fire` when a later `endsAt` would allow one (w3-routine/403) |

Not verified: Devin's own minimum interval and its "Ends on" behavior (neither is in the public docs), and whether the dashboard's "Run as" control exists beyond what the v3 API documents.

## Decisions

The four choices below were put to the user on 2026-11-07 with a default each. The user had not answered when work started, so the worker adopted the defaults under the Devin-consistent rule (an optional decision never blocks the reference behavior). Each is one constant or one check, so overriding it later is a small change.

1. **Run as the creator, not a system user** (D4). Adopted: creator. A system-user or service-account option is a follow-up.
2. **Missed ticks run once, the latest** (D3). Adopted: latest only.
3. **Minimum interval 5 minutes** (D2). One secondary source says Claude Code routines allow no more often than hourly during preview; Devin's limit was not found. Adopted: 5 minutes, one constant (`minScheduleInterval`), with the required `maxSpendUSD` as the real spending guard.
4. **`maxSpendUSD` required on platform-metered templates** (D7). Adopted: required.

## Implementation placement (m278 t001)

The service, store, REST, GraphQL and MCP code lives in package `agentsessions` (files `automations*.go`) and `internal/store/agentautomations.go`, not in a new `agentautomations` package. Workspace skills (ADR099) set the precedent: they share the session `Service`, its workspace authorization helpers (`AuthorizeWorkspace`, `AuthorizeWorkspaceTarget`, `ScopeByID`), its audit targets and its MCP/GraphQL registration, and a separate package would only re-export them. Names in this ADR such as `agentautomations.Service` mean the automation methods on `agentsessions.Service`.

## Alternatives rejected

- **Name it "Routines".** One vendor uses it, and it does not say what is running or what starts it.
- **Name it "Scheduled agents".** Accurate for phase 1, wrong as soon as a second trigger type ships.
- **Name it "Cron Jobs".** It is Render's word for a scheduled service, which bex already ships, so customers would confuse the two.
- **Add a `schedule` field to the session create API.** It would make a session a template and a run at once. The automation, its runs and its sessions are three different things with three lifetimes.
- **Kubernetes `CronJob`, in-process timers, a workflow engine** (D3).
- **A system user as the default runner.** It hides who is spending the workspace's money and who lost access.

## Follow-ups, not gates

- Webhook and GitHub triggers, and multiple triggers per automation.
- Preflight checks and a per-automation scratchpad (persistent memory).
- `queue` and `allow` overlap policies; "message an existing session" as an agent type.
- Service-account runs; automation templates; "create an automation with the agent".
- Outbound webhook events for runs (needs a decision on bex-native event names next to the Render vocabulary).
- Per-automation sharing as an OpenFGA object.
- Devin's per-event email selection (`notifications.email.events`: `start_success`, `end_success`, `failed`), which would add a run-start email beside the `email` setting (Devin keeps its legacy `when` for compatibility the same way). Until then a run-start email does not exist and `includeFinalResponse` applies to the run-end emails the `email` setting sends.
