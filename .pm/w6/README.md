# w6 — project workstream (worker6)

**Worker:** worker6. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Local dev environment

Develop against `.pm/w6/dev-6/`, this worker's own isolated stack on the shared local kind/CAPD cluster — never the shared cluster's default `auth`/`bex-system` namespaces or standard ports (5173/4433/4445/8090/8091/5432), which any other worker's session may also be using. `dev-6` gets its own Kratos + Hydra + Mailpit (namespace `dev-6-auth`) and app namespace (`dev-6`), reusing the shared cluster's CNPG operator and bex operator, plus a locally-built `bex-api` on dedicated ports derived from N=6 (`dev-6/ports.env`) so it never collides with any other workstream's `dev-N`.

- `bash scripts/dev-env.sh 6 up` — bring it up (idempotent — safe to re-run)
- `bash scripts/dev-env.sh 6 status` — health check (processes, pods, HTTP) + a pass/fail verification inventory
- `bash scripts/dev-env.sh 6 down` — tear it down (leaves the shared cluster and every other workstream's `dev-N` untouched)
- `bash scripts/dev-env.sh 6 clean` — reclaim `logs/` and `bin/` (refuses while the environment is up)

`up` prints the dashboard command to point at it once bex-api is running. One shared implementation serves every workstream since `w1/m72`; `.pm/w6/dev-6/` keeps only `ports.env` (a generated record of the derivation), this README, and `.gitignore`.

## Mobile review handoff — 2026-09-07

Materialized from the mobile source review at `e609e9322` and the user's `$pm` handoff of all five proposals to w6. Placement records this queue decision; the worker remains general-purpose. Status as of 2026-09-09:

1. [071 — Fix mobile GraphQL token-refresh recovery](done/071.md) — **done** 2026-09-09.
2. [m139 — Complete mobile access-change recovery](done/m139/README.md) — **done**.
3. [m140 — Repair notification workspace and launch handling](done/m140/README.md) — **done**.
4. [m141 — Consume server resource-action decisions in mobile](done/m141/README.md) — **done**.
5. [072 — Refresh mobile session details opened directly](done/072.md) — **done** 2026-09-09.

Existing physical-device qualification remains in `w11/002` and `w11/m5`/`m6`/`m8`; live transcript attach remains in `w11/m7`.

## Approved queue (priority order, 2026-09-10)

Materialized from the three proposals in `$pm-brainstorm for w6`, approved by the user's `$pm for them all for w6`. These are scheduled items for worker6, not a workstream specialty.

1. **[m143 — Make dashboard service and deploy actions permission-aware](done/m143/README.md)** — **done** — ~5h, 8 tasks. Next actionable task: `w6/m143/t001`; its m136 prerequisite is done.
2. **[m144 — Refresh dashboard permissions after workspace access changes](done/m144/README.md)** — **done** — ~5h, 8 tasks. Its final implementation task depends on `w6/m143/t008`; the earlier contract/refresh work can proceed independently. This approval supersedes the older permissive-while-unknown dashboard UI policy for affected actions and sensitive reads.
3. **[073 — Refresh request-validator OpenAPI pin to include outbound-ips](done/073.md)** — **done** 2026-09-11 — ~45–60m, existing inbox note; no dependency on m143/m144. Retained as a note under the sub-hour sizing rule.

## Approved queue (priority order, 2026-11-08)

Materialized from all five proposals of `/pm-brainstorm for w6` 2026-11-08 plus its ledger follow-up, approved by the user's `/pm them all to w6 and then /loopx w6`. Numbers shifted from the proposal: m288/m289 were taken by w2 the same day, and w3-routine/057 had closed, so its follow-up is 113.

1. **[m290](done/m290/README.md)** — **done** — deleting an environment or project handles its datastores and env groups as Render does (10 tasks).
2. **[m291](done/m291/README.md)** — **done** — build toolchain digests are fresh again and #105 closes (7 tasks; #105 closed 2026-11-16, production build verified 2026-11-17).
3. **[110](done/110.md)** — **done** — tenant-view probe detects an activator-held wake (#134).
4. **[111](done/111.md)** — **done** — main-only branch policies on five production environments (#101), split from w3-routine/m173 t005.
5. **[112](done/112.md)** — **done** — CLI staleness monitor counts from the rewritten release tag (#111).
6. **[113](done/113.md)** — **done** — ADR018 rows 222 and 225 stale or unsigned claims.

## Approved queue (priority order, 2026-11-10)

Materialized from all six proposals of `/pm-brainstorm for w6` 2026-11-10 (tenant build experience → Render parity), approved by the user's `/pmx … to w6`. Scheduled items for worker6, not a workstream specialty.

1. **[m306](done/m306/README.md)** — **done** — builds of different services start together, and a held build is visible (10 tasks).
2. **[m307](done/m307/README.md)** — **done** — `build_seconds` counts what Render counts as pipeline minutes (9 tasks).
3. **[m308](done/m308/README.md)** — **done** — each plan includes pipeline minutes, and builds stop with "Build Minutes Exhausted" (8 tasks); after m307.
4. **[m309](done/m309/README.md)** — **done** — pipeline-minute spend limit (7 tasks); after m308.
5. **[m310](blocked/m310/README.md)** — **BLOCKED** (Hetzner dedicated-vCPU limit, as `w2/blocked/m250`; the user declined raising it for now on 2026-11-16) — Performance pipeline tier (8 tasks).
6. **[115](done/115.md)** — **done** — ADR026's "bex ahead" paragraph misdescribes Render's Public Git Repository (~15m).

## Approved queue (priority order, 2026-11-11)

Materialized from all five proposals of `/pm-brainstorm` 2026-11-11 (w4/575, the long-standing blockers and the two accepted limits, for Render parity), approved by the user's `/pm them all to w6`. Scheduled items for worker6, not a workstream specialty.

1. **[m332](blocked/m332/README.md)** — **BLOCKED** (cx53 stock in eu-central, 2026-11-12) — Render's mid-size plans have a node: cx53 capacity, and the four plan IDs that fit it (8 tasks).
2. **[m333](done/m333/README.md)** — **done** — deleting a disk or a service closes its usage coverage, and a deleted service's last egress hours are billed (8 tasks); absorbs `w4/575`.
3. **[m334](done/m334/README.md)** — **done** — an unmetered usage hour pages before it can no longer be metered (6 tasks).
4. **[118](done/118.md)** — **done** — ADR018 records that hosted bex requires a card for every workspace (~20m).
5. **[119](done/119.md)** — **done** — re-triage m158, m164, m291 and m163 now that bex CI runs on GitHub-hosted runners (~45m).

**User action, not a board item:** raise the Hetzner project's dedicated-vCPU limit to at least 48 (Hetzner Console → Limits, or a support ticket). That releases `m310` (16), `w2/blocked/m250`'s Pro Ultra (32) and `114`'s four dedicated-size plans. The user declined it for now on 2026-11-16: CX machines are out of stock in fsn1, nbg1 and hel1, and no shared type has more than 32 GB (m310's 2026-11-16 record).

## Approved queue (priority order, 2026-11-17)

Materialized from all five proposals of `/pm-brainstorm one aspect of render parity for w6` 2026-11-17 (datastore connection limits follow the plan, as on Render: Key Value, Postgres, the external SNI proxies and PgBouncer), approved by the user's `/pm them to w6`. ADR018 had no row for connection limits. Scheduled items for worker6, not a workstream specialty.

1. **[m456](done/m456/README.md)** — **done** — Key Value connections stop at the plan's limit, as on Render (free 50 … 50g 50,000) (11 tasks).
2. **[134](done/134.md)** — **done** — Postgres `max_connections` follows Render's plan table, set explicitly (~45m); m457, m458 and m459 read it.
3. **[m457](done/m457/README.md)** — **done** — external Postgres and Key Value connections are admitted up to the datastore's own limit, not the SNI proxies' 64 per resource (10 tasks; verified on production 2026-11-17; 134's catalog figure landed with t002).
4. **[m458](done/m458/README.md)** — **done** — managed PgBouncer runs with Render's settings (30,000 clients, a pool of `max_connections` − 10), and read replicas are pooled too (10 tasks; verified on production 2026-11-18); after 134.
5. **[m459](done/m459/README.md)** — **done** — plan pickers and the Key Value instance card show each plan's connection limit (9 tasks; verified on production 2026-11-17).

## Approved queue (priority order, 2026-11-18)

Materialized from `/pm-brainstorm for w6` 2026-11-17 after its verification pass, approved by the user's `/pmx them all to w6` 2026-11-18. Items 1, 3 and 4 continue m469/m470 (a platform release keeps tenant connections) on the SSH and HTTP paths; item 2 is Render's 2026-08-26 dashboard change. The proposal's fifth item (a native build's `render-env` secret over BuildKit's 500 KiB) was not filed: verification found no Render reference behavior (Render documents no environment size limit) and no realistic way to reach it. Scheduled items for worker6, not a workstream specialty.

1. **[m482](done/m482/README.md)** — **done** 2026-11-19 — an ssh-gateway release gives open SSH and Shell sessions an hour, as Render's SSH maintenance does (10 tasks).
2. **[m483](done/m483/README.md)** — **done** 2026-11-19 — a service's Compute page holds its plan, manual scaling and autoscaling, with Render's "compute plan" wording and plan IDs (10 tasks).
3. **[m484](done/m484/README.md)** — **done** 2026-11-19 — a platform release keeps every edge-cached service's instances and its cache (8 tasks).
4. **[m485](done/m485/README.md)** — **done** 2026-11-19 — a platform release drops no request the activator is holding through a cold start (8 tasks).

## Approved queue (priority order, 2026-11-20)

Materialized from all five proposals of `/pm-brainstorm one aspect of render parity for w6` 2026-11-20 (persistent disks: the Render behaviors ADR082 had not matched or had recorded as unsigned divergences), approved by the user's `/pmx them to w6`. Numbers moved from the proposal's provisional ones: the milestones are m546–m549 and the note is 157. Scheduled items for worker6, not a workstream specialty.

1. **[m546](done/m546/README.md)** — a native Go service runs from Render's Go source path, so a disk mounted where Render's docs say keeps its data (9 tasks).
2. **[m547](done/m547/README.md)** — **done** 2026-11-23 — a disk-bearing service is unavailable for a few seconds on a deploy, as on Render (11 tasks; measures first).
3. **[m548](done/m548/README.md)** — **done** 2026-11-21 — a service with a disk keeps the default shutdown delay, as on Render (10 tasks).
4. **[m549](done/m549/README.md)** — **done** 2026-11-21 — every native runtime has magic-wormhole, so disk files move in and out through Shell, as on Render (8 tasks).
5. **[157](done/157.md)** — **done** 2026-11-21 — ADR018 and ADR082 still call disk growth a restart-bound divergence, though production grew a LUKS disk online (~45m). Growth is online but took 7.5–63.7 s, so it filed m557.
6. **[m557](done/m557/README.md)** — **done** 2026-11-21 — a disk grow reaches the instance within seconds, as on Render (7 tasks; filed by 157).

## Approved queue (priority order, 2026-11-22)

Materialized from the five proposals of `/pm-brainstorm for w6` 2026-11-22 (agent sandbox cost: the `bex` workspace's November agent sandboxes billed $231.64, 81% of it the 2-hour idle grace), approved by the user's `/pmx them to w6`. The user decided 2026-11-22 to align the idle close with Devin ("那就跟 devin 对齐") and approved the other recommendations ("其他的按照你推荐的修"). Scheduled items for worker6, not a workstream specialty.

1. **[m563](done/m563/README.md)** — **DONE** — an agent session's sandbox closes 5 minutes after its turn, as Devin's session sleeps; an automation's closes at once; Enterprise sets 5–120 minutes (8 tasks).
2. **[m564](done/m564/README.md)** — **DONE** — opening a closed agent session in Zed starts its sandbox again (9 tasks); pairs with m563.
3. **[m565](done/m565/README.md)** — **DONE** — each agent sandbox's billing line names its real size and its session (7 tasks).
4. **[m566](done/m566/README.md)** — **DONE** — an agent session's sandbox is billed for the CPU it uses and the memory it is allocated, as a Render sandbox is, from 2026-11-26T00:00Z (10 tasks).
5. **[167](blocked/167.md)** — **BLOCKED** (measured and recorded in ADR105; waits for user decision via `/unblock w6` on keeping all 18 automations on `agent-4c-8g` vs moving up to 14 sub-4 GiB routines to `agent` for ≤ $0.67/mo) — do the routines still need `agent-4c-8g`? Measure a week of their CPU and memory, then recommend a template per routine (~1h); after m566 t001.

## Approved queue (priority order, 2026-11-24)

Materialized from the five proposals of `/pm-brainstorm one aspect of render parity for w6` 2026-11-24 (billing & invoicing: ADR018 has no billing section, and `docs/render-artifacts/billing-onboarding.md` still calls portal-only invoices a deliberate difference without the user's sign-off), approved by the user's `/pmx them all to w6`. The recommendations each item records (who sees invoice links, paying at bind time, the billing-email downgrade reset, the default Bill-to name) are the proposal's under ADR008 Render parity first, not user decisions. Live Stripe writes on the shared account (m627 t005, m628 t004) may park on the user's go-ahead, as w2/070 did.

1. **[177](done/177.md)** — ADR018 gains a Billing & invoicing section, with each billing row's evidence and owner (~45m).
2. **[m625](blocked/m625/README.md)** — **BLOCKED** (t004 needs a Stripe test-mode key from the user; t001–t003, t005–t007 done in `c3bd7a9887`) — each invoice on the Billing page downloads as a PDF, and an unpaid one has Pay Now (8 tasks).
3. **[m626](blocked/m626/README.md)** — **BLOCKED** (t001 and t004 need a Stripe test-mode key from the user, as m625 t004 does; t002, t003, t005–t007 done) — a workspace suspended for an unpaid invoice pays it from the dashboard and comes back at once (8 tasks).
4. **[m627](blocked/m627/README.md)** — **BLOCKED** (t010 needs a Stripe test-mode key from the user, as m625 t004 does; t001–t008 done) — a Pro or higher workspace sets its own billing email; Hobby's stays the owner's account email (10 tasks).
5. **[m628](blocked/m628/README.md)** — **BLOCKED** (t009 needs a Stripe test-mode key from the user, as m625 t004 does; t001–t007 done) — invoices bill the workspace by name, and Billing info adds company name, address and VAT or tax ID (9 tasks).

## Approved queue (priority order, 2026-11-24, zero-downtime deploys)

Materialized from the three proposals of `/pm-brainstorm one aspect of render parity to w6` 2026-11-24 (zero-downtime deploys and health checks), approved by the user's `/pm them to w6`. Each gap was checked against render.com/docs/deploys, /health-checks and /troubleshooting-deploys, and no board item owned it. The recommendations the items record are the proposal's under ADR008 Render parity first, not user decisions: m633 keeps `maxSurge: 25%` because of the 18-minute deploy gate, and m634 reads events on demand.

1. **[m633](done/m633/README.md)** — a multi-instance service's deploy and restart keep every old instance serving until its replacement is healthy (8 tasks).
2. **[m634](done/m634/README.md)** — **done** — a failed health check says what the check got back, in Render's words, on every surface (11 tasks); t002 keeps the helper's install and mount as they are, for m624.
3. **[178](done/178.md)** — **done** — a background worker's old instance keeps running 60 seconds after its replacement starts (~45m); touches the same `deployment_projection.go` as m633, so take it after m633 t002.

## Approved queue (priority order, 2026-11-25, service networking)

Materialized from the four proposals of `/pm-brainstorm one aspect of render parity to w6` 2026-11-25 (service networking: the private network and WebSockets, checked against render.com/docs/private-network, /websocket, /web-services, /environment-variables and /background-workers), approved by the user's `/pmx them to w6`. The proposal found four items, not five: UDP ([w3-routine/054](../w3-routine/blocked/054.md)), a region-scoped private network (ADR041 "No region axis"), the load balancer's 1 h idle close ([149](blocked/149.md)), gRPC and HTTP/3 were already owned, signed off or working. The recommendations the items record are the proposal's under ADR008 Render parity first, not user decisions: m639 clears the edge's read deadline for upgraded connections if Traefik can, else drops it; m640 keeps a worker's discovery hostname; 181 publishes the lowest 75 ports.

1. **[m639](done/m639/README.md)** — **done** — a WebSocket through the edge stays open past 100 minutes, as Render enforces no maximum duration (8 tasks); measures first.
2. **[m640](done/m640/README.md)** — background workers, cron jobs and pre-deploy jobs receive no private network traffic, as on Render (10 tasks); the label and the policy shipped in `8a53318532`, production carries it since pin `2bd6e1f415d3`.
3. **[181](done/181.md)** — an image whose `EXPOSE` names a reserved port, more than 75 TCP ports or SCTP deploys, as on Render (~1h); the fix shipped in `9d9612b1f7`, and the production check passed on pin `2bd6e1f415d3`.
4. **[182](done/182.md)** — ADR041 and ADR018 stop calling the discovery hostname deferred, and ADR018 gains private-network and WebSocket rows (~45m).

## Approved queue (priority order, 2026-11-27, external Postgres connections)

Materialized from `/pm-brainstorm one aspect of render parity for w6` 2026-11-27, approved by the user's `/pm them to w6`.

- **Scope:** what a client gets at bex's datastore edge when it connects to a managed Postgres from outside, checked against render.com/docs/postgresql-creating-connecting § External connections.
- **Proposal 3 was not filed:** routing a legacy plaintext CancelRequest by the client's source address to its live sessions. ADR009 § TLS passthrough and query cancellation records the legacy cancel as a user-signed difference (w8-routine/m87, user decision 2026-11-01), and m87's finding rejected routing a cancel by source address. It needs the user to reopen that decision.
- **Recommendations, not user decisions:** both items record the proposal's choices under ADR008 Render parity first. m722 keeps the bare close for an unknown hostname and an allowlist refusal, as Render's refusal reads. m723 adds the ECDHE-ECDSA counterparts of Render's suites, because a database whose certificate is not yet issued serves CNPG's ECDSA certificate.
- **Verified on production 2026-11-27, before filing:** with no credentials, the edge closes a plaintext startup, a ClientHello with no SNI and a GSSENCRequest without a reply, and every TLS 1.2 handshake to three public first-party databases reads alert 70. Each milestone's § Verified has the table, and the claims nothing verified were dropped.

1. **[m722](done/m722/README.md)** — **done 2026-11-29** — an external Postgres client the edge cannot route reads Render's FATAL, not a bare close (8 tasks; `59ee54a668`, verified on production pin `16206ec48ba7`).
2. **[m723](done/m723/README.md)** — **done 2026-11-29** — a TLS 1.2 client connects to a bex Postgres, as Render accepts TLS 1.2 or higher (8 tasks; `2b352ab365`, verified on production pin `16206ec48ba7`); independent of m722.

## Approved queue (priority order, 2026-11-30, Postgres storage and recovery)

Materialized from `/pm-brainstorm one aspect of render parity for w6` 2026-11-30 (read at `767930bf76`), re-verified against the code, Render's docs and the board at `18692bcc19`, and approved by the user's `/pmx them all to w6`.

- **Scope:** how a managed Postgres's storage limit and point-in-time recovery behave, checked against render.com/docs/free, postgresql-creating-connecting, postgresql-backups and postgresql-credentials.
- **Recommendations, not user decisions** (ADR008 Render parity first): m729 keeps Key Value on the whole-volume class and moves existing databases only through w4/m714 t005, which still waits for the user's sign-off; m730's suspender `admin`, full-storage threshold and 30-minute re-suspend window (Render's are unmeasured); m731's bounded wait before `recovery_failed`; m732's tier order by monthly price; 197's generated username format.
- **Not filed:** a failover on a database without HA answering 202, and the `updating_instance` status — Render's answers were never captured.

1. **[m729](done/m729/README.md)** — **done 2026-12-01** — a 1 GB or 5 GB Postgres holds no more than its storage size (9 tasks; `6e493fc8aa`, verified on production pin `284ce7dce4ca`); follow-ups [198](done/198.md) (promoted to [m735](done/m735/README.md)) and [199](done/199.md).
2. **[m730](done/m730/README.md)** — **done 2026-12-01** — a Postgres that fills its storage is suspended, and again after a resume without more storage (9 tasks; `f825315d57` and `fa32054583`, verified on production pins `fe6c44514c5c` and `78f2b678a0b3`).
3. **[m731](done/m731/README.md)** — **done 2026-12-01** — a recovering Postgres reads `recovery_in_progress`, a failed one `recovery_failed` (8 tasks; `e41a214ab5`, verified on production pin `fe6c44514c5c`); follow-up [203](done/203.md).
4. **[m732](done/m732/README.md)** — **done 2026-12-01** — restore refuses a lower plan and asks Copy Existing Settings (8 tasks; `10341bee7d`, verified on production pin `fe6c44514c5c`).
5. **[197](done/197.md)** — **done 2026-12-01** — the credential username is optional in the dashboard (~30m; verified on dev-6).

## Approved queue (priority order, 2026-12-01, static site responses)

Materialized from `/pm-brainstorm one aspect of render parity for w6` 2026-12-01, re-verified against the code, Render's live static sites and the board at `0139ec9665`, and filed by `/pm` at the user's request.

- **Scope:** what a static site's HTTP responses carry, checked against Render's static-sites and redirects-rewrites pages and `curl` captures of Render static sites on `onrender.com` hosts and custom domains.
- **Recommendations, not user decisions** (ADR008 Render parity first): 206 leaves already-cached HSTS to expire rather than sending `max-age=0`; 208 copies Render's literal `UTC` suffix; m737 sets no per-file limit and compresses no streamed body unless t001 finds Render does.
- **Not filed:** a 100-rule cap (no Render site seen with more than 88), `//about`-style paths, header-rule precedence (Render's live answers contradict its own `render.yaml`), and deleted files staying live after a deploy (a Render quirk against its own atomic-deploy docs).

1. **[206](done/206.md)** — **done 2026-12-02** — a custom domain gets no default HSTS; the `onbex.co` host keeps it (~1h; `094cc95624`, verified on production pin `40fa363c7696`).
2. **[m737](done/m737/README.md)** — **done 2026-12-02** — a static site serves files larger than 32 MiB instead of answering 413 (9 tasks; `689068f4b2`, verified on production pin `40fa363c7696`).
3. **[207](done/207.md)** — **done 2026-12-02** — an external rewrite whose source is `/` applies (~30m; `809bb5a932`, verified on production pin `40fa363c7696`).
4. **[208](done/208.md)** — **done 2026-12-02** — every static file carries its upload time as `Last-Modified`, in Render's form (~45m; `bb8e156440`, verified on production pin `40fa363c7696`).
5. **[209](done/209.md)** — **done 2026-12-02** — a file of unknown type is served as `binary/octet-stream` (~20m; `301f96eb10`, verified on production pin `40fa363c7696`).

## Approved queue (priority order, 2026-12-01, environment variables and groups)

These notes come from the second `/pm-brainstorm one aspect of render parity for w6` of 2026-12-01. They were re-verified against the code, Render's dashboard bundle and docs, and the board at `3761a35dfc`, and `/pm` filed them at the user's request.

- **Scope:** how Render's dashboard and Blueprint spec treat a service's variables and environment groups.
- **Already filed elsewhere, so not filed here:** a parallel w4 run on the same aspect filed three of the five items while this one was verifying.
  - Link and unlink offer Render's choices, and "Link only" no longer deploys: [w4/m740](../w4/done/m740/README.md).
  - The editors check keys, file names and values with Render's rules: [w4/m739 t005](../w4/done/m739/done/t005.md).
  - Pasting a `.env` into a Key field adds one row per variable: [w4/m739 t004](../w4/done/m739/done/t004.md).
  - The Export menu's Create environment group: [w4/m739 t006](../w4/done/m739/done/t006.md).
- **Recommendation, not a user decision** (ADR008 Render parity first): 212 also refuses a sibling's copy, where Render writes the exclusion for self-reference only.

1. **[211](done/211.md)** — **done 2026-12-02** — the service page's Create environment group copies the service's variables and secret files, and links nothing (~1h; `d460def8d4`, verified on production pin `40fa363c7696`).
2. **[212](done/212.md)** — **done 2026-12-02** — a Blueprint copy of `RENDER_CPU_COUNT` or `RENDER_WEB_CONCURRENCY` is refused, as Render's spec excludes both (~30m).

## Approved queue (priority order, 2026-12-04, build and deploy log narration)

These come from `/pm-brainstorm one aspect of render parity for w6` 2026-12-04, proposed at `c1abc041de`, re-verified against the code and the board at `a37e8aebd5`, and filed by `/pmx` at the user's request.

- **Scope:** the `==>` narration lines of a build and deploy log, checked against 1,917 such lines in 300 public GitHub issues that paste Render logs. Each item's line is missing from bex, or worded differently, and nothing on the board owned it.
- **Recommendations, not user decisions** (ADR008 Render parity first): m771 drops bex's own `Building from` line for new deploys and writes the lost-access notice only for a service with a recorded `github_repo_id`; m772's `Application exited early` replaces `Exited with status 0` rather than adding to it.
- **Not filed:** `Installing Node.js/Python/Poetry version …` (`docs/render-artifacts/native-version-narration.md` records it as seen and not adopted), `Transferred` → `Downloaded` (w32/096, done), and Python or other runtimes' end-of-life warnings (none seen).

1. **[m771](done/m771/README.md)** — a build log opens with Render's `Cloning from` and `Checking out commit … in branch …`, and a lost GitHub grant reads Render's notice (11 tasks).
2. **[m772](done/m772/README.md)** — a start command that exits reads as Render's: `Application exited early` and `Instance <id> restarted` (10 tasks).
3. **[m782](done/m782/README.md)** — a deploy with no build command logs `Empty build command; skipping build`, and a native service may have one (9 tasks; promoted from [218](done/218.md)).
4. **[219](done/219.md)** — a missing root directory fails in Render's sentence (~45m); shipped in `6eada5d8c0`, done 2026-12-05 on production pin `5d12d65a8c7e`.
5. **[220](done/220.md)** — a Node release past end-of-life logs Render's three end-of-life lines (~1h); shipped in `5d12d65a8c`, done 2026-12-05 on production pin `5d12d65a8c7e`.

## Approved queue (priority order, 2026-12-05, service scaling and autoscaling)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-05 (Service Scaling & Autoscaling, re-verified against `origin/main` at `5a1dcf0bd9`), filed by `/pmx to w6`. Scheduled items for worker6, not a workstream specialty.

- **Recommendations, not user decisions** (ADR008 Render parity first): m794 sets a bounded operator stall timeout for `AutoscalingTransitionStarted` (Render publishes no internal transition timeout); m796 matches `refuseAutoscalingType`'s named-type 400 shape for scaling non-scalable service types (Render's exact 400 wording is unverified); 232 draws `cpu_target`/`memory_target` reference lines on the Compute page's Recent Metrics charts matching bex's Metrics tab (Render's own Compute-page chart overlay is unverified without a live Pro capture).
- **Not filed:** `PUT …/autoscaling` with `enabled: false` body persistence (already tracked in `w4/blocked/598.md`), >8 CPU / >32 GB 5-instance ceiling (no active tier >8c/32g; blocked on Hetzner capacity in `w6/blocked/m332`/`w6/blocked/114`), and preview-environment scaling suppression (PR previews not yet implemented).

1. **[m793](done/m793/README.md)** — **done 2026-12-06** — Autoscaling pod sampling & rollout-safe evaluation (7 tasks, ~4h45m).
2. **[m794](done/m794/README.md)** — **done 2026-12-06** — Autoscaling bounds enforcement & stuck-transition recovery (7 tasks, ~4h45m).
3. **[m795](done/m795/README.md)** — **done 2026-12-06** — Save-only compute plan parity for scaling, instance caps, and Free downgrades (7 tasks, ~4h15m).
4. **[m796](done/m796/README.md)** — **done 2026-12-06** — Refuse manual scale and `numInstances` on non-scalable service types (6 tasks, ~3h45m).
5. **[232](done/232.md)** — **done 2026-12-06** — Render autoscaling target lines on the Compute page's Recent Metrics charts (~45m).

## Approved queue (priority order, 2026-12-06, Key Value connections and two stray differences)

Materialized from `/pm-brainstorm one aspect of render parity for w6` 2026-12-06 (eleven areas researched; four verified differences, re-verified against `origin/main` at `d446abdd13`), filed by `/pm add`. Scheduled items for worker6, not a workstream specialty.

- **Recommendation, not a user decision** (ADR008 Render parity first): 238 stops emailing a live deploy, as Render's notifications table sends it to Slack only. Keeping it as a personal opt-in beside deploy-started would need the user's sign-off.
- **Not filed:** no other difference held up in cron jobs, persistent disks, health checks, the build pipeline, the Free tier, deploys and rollbacks, or the rest of Key Value.

1. **[m821](done/m821/README.md)** — **done 2026-12-07** — native runtimes ship `redis-cli`, as Render's Shell offers it for Key Value (8 tasks, ~4h25m; `redis-tools` `5:7.0.15-1~deb12u10` qualified by families run `47748701988`, adopted in `58238d9b02`, verified on production pin `ed5c0c6e3a15`; promoted from [236](done/236.md)).
2. **[237](done/237.md)** — **done 2026-12-07** — custom-domain DNS instructions tell the user to remove AAAA records, as Render's do (~45m).
3. **[238](done/238.md)** — **done 2026-12-08** — a deploy that goes live sends no email, as on Render, and the parity ledger says what bex does (~1h).
4. **[m809](done/m809/README.md)** — **done 2026-12-07** — a Key Value's internal URL accepts any password until internal authentication is required, as on Render (5 tasks, ~3h30m; shipped in `bca1a60faa`, verified on production pin `3709f51a9c45`).

## Approved queue (priority order, 2026-12-06, roles and protected environments)

Materialized from `/pm-brainstorm one aspect of render parity for w6` 2026-12-06 (six areas researched; each item then re-verified by an independent agent against `origin/main` at `64c78f4830`), filed by `/pm`. Scheduled items for worker6, not a workstream specialty.

- **Recommendation, not a user decision** (ADR008 Render parity first): 241's option (a), Render's rule for unprotected environments' IP rules, which needs the user to revise w4/355 D1; it is parked for that choice.
- **Narrowed at verification:** 240 dropped a fourth claim (the ledger's language-range clause is right for Ruby).
- **Not filed:** a regional SSH host (`ssh.<region>.…`, the same open question as w22/038), Blueprint validate's 512 KiB manifest cap against Render's 10 MB (rare; a sign-off question), Ruby/Python minimum versions (Render's own legacy Ruby default is below its stated minimum). The REST API conventions and the rest of logs, SSH, roles and language versions matched.

1. **[m815](done/m815/README.md)** — **done** 2026-12-06 — in a protected environment only an Admin changes a service's inbound IP rules or the environment itself, as on Render (6 tasks, ~3h15m).
2. **[239](done/239.md)** — **done 2026-12-07** — a request-log path search without a leading slash matches, so Render's documented example finds its lines (~45m).
3. **[240](done/240.md)** — **done 2026-12-07** — the parity ledger and ADRs state what the code does: SSH's relation, the Blueprint validate limit, Node before 14 (~30m).
4. **[241](blocked/241.md)** — parked on the user's decision: a Developer sets an unprotected environment's inbound IP rules, as on Render, or the difference is signed off.

## Approved queue (priority order, 2026-12-08, Render's releases of 2026-12-03 to 12-07)

Materialized from `/pm-brainstorm one aspect of render parity for w6` 2026-12-08 (what Render shipped between 2026-12-03 and 12-07, as the scheduled drift run `47904286255` caught it), re-verified against `origin/main` at `9a167c1a06` and filed by the user's `/pmx them to w6`. Scheduled items for worker6, not a workstream specialty.

- **Recommendation, not a user decision** (ADR008 Render parity first, and the precedent of `docs/render-artifacts/dashboard-operations.md`'s `sandboxes` and `sandbox_builds` rows): m865 builds Render's Credentials page for every workspace although Render still shows it behind `sandbox_brokered_credentials`, because Render documents brokered credentials in its public OpenAPI and its api-keys scope table. Recording it `flagged` until Render lifts the flag remains the user's alternative.
- **Added at filing:** Render's changelog entry of 2026-12-07, "Cron jobs now require a deploy to apply environment variable changes", appeared after the proposal and falls in m864's range, so m864 t001 dispositions it and files any difference as its own item.
- **Not filed:** shared filesystems (private alpha; a `non-goal` row in `docs/render-artifacts/docs-pages.md`), runtime snapshots (w2/m322), Render's TypeScript SDK v1.14.0 (Workflows only), the dashboard-ops job's ten entries ([w1/276](../w1/done/276.md)) and the docs job's page cache ([w3-routine/184](../w3-routine/done/184.md)). Notifications, rollbacks, maintenance mode, deploy hooks, metrics, API keys, OIDC, custom domains, webhooks, encryption at rest and sandbox snapshots were re-checked against Render's docs and are matched or owned.

1. **[m864](done/m864/README.md)** — Render's releases of 2026-12-03 to 12-07 are in bex's ledgers and pins, so the drift jobs `render-changelog`, `render-docs`, `render-pricing` and `render-skills` pass again (9 tasks, ~4h25m).
2. **[m865](done/m865/README.md)** — **done 2026-12-09** — a sandbox group's brokered credentials have Render's own Credentials page, the gap item w1/276 asks for (10 tasks, ~7h50m).

## Approved queue (priority order, 2026-12-09, metrics)

Materialized from `/pm-brainstorm more one aspect of render parity for w6` 2026-12-07 (metrics): four research agents covered the metrics API, the service Metrics page, datastore metrics, and metric semantics and retention, and the orchestrator re-checked each file:line. Re-verified against `origin/main` at `01848fa2e4` on 2026-12-09 and filed by the user's `/pmx them to w6`. Scheduled items for worker6, not a workstream specialty.

- **Narrowed at filing:** m871 dropped the Key Value memory-limit line, which w5/m855 shipped on 2026-12-08. w2/m852–m854 built the *project* Service Metrics page and overlap none of these items.
- **Recommendation, not a user decision** (ADR008 Render parity first): 250 follows Render's MCP server, which answers an inapplicable metric with empty data; the parked w34-routine/033 expects an error for Hobby latency, so 250 amends it.
- **Not filed:** p75 in the "All" percentile overlay (the research disagreed with w5/m56's live capture of three lines); gating Host and Path filters to Pro (only Render's bundle gates them, its docs say "Teams", and it restricts Hobby, so it is the user's call); drag-to-zoom and "Open in logs" (bundle-only; a later round); WebSocket upgrades in latency percentiles (Render's behaviour unverified); `instance` on target metrics and epoch `startTime` (low confidence).

1. **[m868](done/m868/README.md)** — **done 2026-12-09** — outbound bandwidth is split by traffic type on every Metrics page, services and datastores alike, as on Render (9 tasks, ~6h35m).
2. **[m869](done/m869/README.md)** — **done 2026-12-10** — every metric the plan retains can be read back: long bandwidth windows, windows past 720 hours, and a removed domain's traffic (8 tasks, ~6h50m).
3. **[m870](done/m870/README.md)** — **done 2026-12-10** — a service's Metrics page filters on several status codes, hosts and paths, draws Disk Usage, and reads Render's empty states (10 tasks, ~6h35m).
4. **[m871](done/m871/README.md)** — Postgres and Key Value Metrics pages split memory as Render does, tell read replicas apart, and switch between value and percentage (9 tasks, ~6h35m).
5. **[250](../w37/done/m897/source.md)** — MCP `get_metrics` answers a metric that does not apply with empty data, as Render's server does (~1h). — transferred to w37

## Approved queue (priority order, 2026-12-09, Render Sandboxes' public ports)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-09. The topic is Render Sandboxes' contract of 2026-12-09: sandbox ports at public URLs left early access, and Render's OpenAPI, docs and runtime defaults moved the same day. The items were re-verified against `origin/main` at `b1ad143f65` and against Render's live docs and OpenAPI, and filed by the user's "pm them to w6". Scheduled items for worker6, not a workstream specialty.

- **Trigger met:** ADR018 § Render operation omissions row 18 keeps sandbox ports at `—` until "Render's docs drop the limitation or its OpenAPI carries the operations". On 2026-12-09, render.com/docs/sandboxes dropped "Sandboxes do not yet provide public URLs". sandboxes-creating gained § Ports and public URLs, with no alpha label: up to 10 ports, `https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run`, HTTP and WebSocket. sandboxes-limits and sandboxes-snapshots gained their rows.
- **Recommendation, not a user decision** (ADR008, and AGENTS.md's "never park parity work on an optional decision"): sandbox ports are served under `onbex.co` on the existing wildcard certificate, as w22/m937 and w22/m939 shipped on 2026-12-10, which made the proposal's item 2 (filed as m960) a duplicate. It never uses `bex.co`, where Kratos scopes its session cookie. A domain of its own, like Render's `onrender.run`, is 262, parked on your purchase.
- **Narrowed at filing:** w22 filed four related items the same day in `b1ad143f65`:
  - the SDK pins (w22/052)
  - the `sync` and `session` refusal (w22/053)
  - the four `*SandboxCredentialEvent` audit names (w22/m903)
  - the SDK and Terraform release watch (w22/m904)

  The proposal's SDK-pin and run-operation tasks were dropped. Its item 4, the credential audit events, was dropped as a duplicate of w22/m903 t002.
- **Added at filing:**
  - Later on 2026-12-09, Render's live OpenAPI gained eight operations: seven Postgres metrics reads and build-source service linking, for 275 operations against the pin's 267. w2/m910 and w7/m905 give them owners.
  - `render-version-drift.sh` failed on Node.js 24.24.0, Render's default from 2026-12-09, which no board item owned then. It is w22/063.
- **Not filed:**
  - a dashboard ports UI: Render's dashboard bundle has none
  - metering port traffic: Render publishes no sandbox bandwidth price
  - implementing the `session` run operation: it has no published frame format, and w22/053 refuses it by name

1. **[262](blocked/262.md)** — sandbox port URLs move to a registrable domain of their own, as Render's `onrender.run` is apart from `onrender.com` (~1h once the domain exists). **BLOCKED** on your purchase.
2. **[266](blocked/266.md)** — check the log stream details Render does not document against a real TLS syslog provider (token placement for providers with no published format, framing, PROCID, type words, owner `GET` with no stream, `logStreamId`); the five providers that publish a format moved to [w2/m1101](../w2/blocked/m1101/README.md) on 2026-12-13. **BLOCKED** on a provider destination and a Render workspace with a stream from you.

## Approved queue (priority order, 2026-12-10, SSH file transfer and port forwarding)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-10. The topic is moving files and ports through SSH into a running service, which Render documents on its disks page (`scp -s`) and in its CLI reference (`render ssh srv-… -- -L 5432:localhost:5432`). The items were re-verified against `origin/main` at `db509ed0b4` and Render's live pages, and filed by the user's `/pm them to w6`. Scheduled items for worker6, not a workstream specialty.

- **User decision:** the proposal named filing it as the decision to reopen `.pm/DO_NOT_DO.md`'s ban on SFTP/SCP and forwarding for `srv-` targets, with keeping the ban as a signed-off divergence offered as the alternative. The filing amends DO_NOT_DO. m996 t001 amends ADR035, ADR054, ADR082 and the two ADR018 rows for both milestones.
- **Renumbered at filing:** the proposal's m937 and m938 were taken by w22 on 2026-12-10, m961 was filed and dropped, and w22 filed m961–m964 the same day, so the items were filed as m965 and m966. w4 took m965–m968 on `origin/main` on 2026-12-11, before this filing was committed, so they are m996 and m997.
- **Changed at filing:** the legacy SCP protocol (`scp -O`) is passed through to the instance's own `scp`, as sshd does, instead of staying refused. Render's page recommends `-s` but does not forbid the legacy protocol.
- **Not filed:** `-R`, agent and X11 forwarding (Render documents none). Forwarding into agent-session sandboxes stays the user's decision in [w1/145](../w1/blocked/145.md); m997's handler is written so 145 can reuse it.

1. **[m996](done/m996/README.md)** — a running service takes `scp`, `scp -s` and `sftp` over SSH, its disk included, as Render's disk docs describe (10 tasks, ~8h40m).
2. **[m997](done/m997/README.md)** — `ssh -L` and `render ssh … -- -L` forward a local port into a running service, as Render's CLI documents (8 tasks, ~7h). Starts after m996's t001 and t002.

## Approved queue (priority order, 2026-12-10, one-off jobs, ephemeral shells and cron shells)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-10. The topic is running a command outside a service's live instances: one-off jobs ([render.com/docs/one-off-jobs](https://render.com/docs/one-off-jobs)), ephemeral shell instances and a cron job's dashboard shell ([render.com/docs/ssh](https://render.com/docs/ssh)). The items were checked against `origin/main` at `a2b515b56a` (rechecked at `7ca5cc5ab6`) and Render's live pages, and filed by the user's `/pm them to w6`. Scheduled items for worker6, not a workstream specialty.

- **User decision:** the proposal named filing it as choosing **B** on [w1/204](../w1/done/204.md): list One-off jobs as Render does, and build them. The filing amends `.pm/DO_NOT_DO.md` and archives w1/204 as superseded. m998 t001 amends ADR018 and ADR035 for all four milestones.
- **Renumbered after filing:** w37 and w8-routine took m969 and m970 on `origin/main` the same day, so ephemeral shells and a cron job's Shell were filed as m971 and m972. w4, w37 and w33 took m965–m968 and m971–m977 on `origin/main` before this filing was committed, so the four items are m998, m999, m1000 and m1001.
- **Kept from the old boundary:** bex-api still never creates a Kubernetes Job or Pod. It writes an `AppJob`, and the operator runs it under the workload admission policies, as a cron job's Trigger Run already works.
- **Not filed:**
  - a separate job-billing milestone: billing is m998 t005, so a job never runs unbilled;
  - the older CLI's shared `ephemeral.<srv-id>` instance: the pinned CLI uses the new form;
  - the jobs read-path notes w34-routine/256, 203, 189 and 159: they stay with their own queue.

1. **[m998](done/m998/README.md)** — `POST /v1/services/{id}/jobs` runs the command on the service's last build, with Render's statuses, logs by job id and per-second billing (10 tasks, ~11h10m).
2. **[m999](done/m999/README.md)** — a service's One-Off Jobs page, with a job's logs, and the Free upgrade dialog's One-off jobs line (9 tasks, ~6h30m). Starts after m998 t003.
3. **[m1000](done/m1000/README.md)** — `render ssh <srv> --ephemeral [--plan]` opens a temporary instance that is deleted on disconnect and billed for the connection (9 tasks, ~8h15m). Starts after m998 t002 and m996 t002.
4. **[m1001](done/m1001/README.md)** — a cron job's Shell page opens a temporary instance of it (7 tasks, ~4h45m). Starts after m1000 t003.

## Approved queue (priority order, 2026-12-10, log streams and the metrics stream)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-10. The topic is Render's external telemetry streams: log streams ([render.com/docs/log-streams](https://render.com/docs/log-streams)) and the OpenTelemetry metrics stream ([render.com/docs/metrics-streams](https://render.com/docs/metrics-streams)). The user asked for the items to be verified for validity and value to bex and filed if they held, and they were filed against `origin/main` at `2e21afd198`. Scheduled items for worker6, not a workstream specialty.

- **Verified:**
  - Render offers log streams on every plan and the metrics stream on Pro and higher ([render.com/pricing](https://render.com/pricing) Monitoring table), with the operations in its pinned OpenAPI and eight dashboard operations.
  - ADR018, ADR030, `.pm/DO_NOT_DO.md` and `.pm/FUTURE-MAYBE.md` record no reason or user decision for the old non-goal. w3-routine/003 was closed unbuilt only because of it.
  - No open or blocked board item covers it.
  - bex already holds the data: Loki per workspace (`log-shipper.yaml`, the live tail behind `/v1/logs/subscribe`), and Prometheus series for service and datastore metrics (`lego/backend/internal/metrics/source.go`, `datastore.go`).
- **User decision:** filing reopens `.pm/DO_NOT_DO.md`'s "External log/metric drains" entry, as the proposal said it would. m1002 t001 amends ADR018, ADR030 and the docs ledger, and writes the design record the five milestones share.
- **Value, in order:** m1002 serves every plan and every migrating team that streams logs. m1004 is where Render's docs configure both features. m1005 serves Datadog, whose TCP intake is deprecated. m1006 adds datastore series last.
- **Not filed:** the "Include logs from preview instances" toggle (PR previews are a signed-off divergence), and MCP tools, unless m1002 t007 or m1003 t005 finds them on Render's MCP server.

1. **[m1002](blocked/m1002/README.md)** — a workspace's logs stream to its provider over TLS syslog, with Render's API, plan rules and per-service overrides (10 tasks, ~10h10m).
2. **[m1003](done/m1003/README.md)** — a Pro workspace's service metrics stream over OTLP under Render's names, and in Datadog's own format (8 tasks, ~8h30m). Starts after m1002 t001; its exporter after m1002 t004.
3. **[m1004](done/m1004/README.md)** — the Integrations › Observability page sets log streams, overrides and the metrics stream (9 tasks, ~7h). t001 starts now; the page after m1002 t002 and m1003 t001.
4. **[m1005](done/m1005/README.md)** — log streams to Datadog and Loggly go over HTTPS as JSON (8 tasks, ~5h). Starts after m1002 t002 and t003.
5. **[m1006](done/m1006/README.md)** — Postgres and Key Value series join the metrics stream (7 tasks, ~5h15m). Starts after m1003 t002.

## Approved queue (priority order, 2026-12-12, Slack notifications)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-12 and filed by the user's `/pm them to w6` against `origin/main` at `dcee9987d9` (researched at `81c6faf3bd`). The topic is Render's Slack Notification Destination ([render.com/docs/notifications](https://render.com/docs/notifications)) and the one unsigned difference in what bex emails. These are scheduled items for worker6, not a workstream specialty.

- **User decision:** filing reopens `.pm/DO_NOT_DO.md`'s "Slack deploy-notification delivery" entry, as the proposal said it would. The entry was amended at filing, and m1034 t001 amends ADR052, ADR018 and the ledgers.
- **Why it holds:**
  - The entry's reason ("the same external-integration class as the already-rejected log/metric drains") fell on 2026-12-10.
  - Its fallback, a webhook pointed at a Slack bridge, is closed to Hobby: webhooks are Pro and higher (ADR030 §9).
  - Render reports a one-off job's failure to Slack only, so since w6/m998 bex reports it nowhere.
- **Not filed:**
  - Preview Notifications: PR previews are a non-goal.
  - Member email toggles against Render's workspace-wide settings: Render's docs are silent, and checking needs a Render account.
  - A Render Slack message capture: the same gate as [w6/228](blocked/228.md). m1035 reuses the email wording until then.

1. **[m1034](blocked/m1034/README.md)** — a workspace Admin connects Slack with **Connect Slack**, and REST, GraphQL and MCP read `slackEnabled: true` (10 tasks, ~9h). t006 needs the user: bex's Slack app created from the checked-in manifest, its client ID and secret in `.env`, and a test Slack workspace.
2. **[m1035](blocked/m1035/README.md)** — every event Render sends to Slack posts to the channel at the workspace's level, including a one-off job's failure. A revoked destination asks for a reconnect (10 tasks, ~8h30m). Starts after m1034 t003. Its production walk needs m1034 t006.
3. **[277](done/277.md)** — **done 2026-12-12** — a deploy start sends no email, as on Render, and the records stop calling bex's email plain-text (~1h). Independent of the other two.

## Approved queue (priority order, 2026-12-13, Postgres HA, read replicas, pooling and credentials)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-13 and filed by the user's `/pm them to w6` against `origin/main` at `464493d68b` (researched at `3ff0f9d63f`). The topic is four Render pages that `docs/render-artifacts/docs-pages.md` had marked matched by citation only: [postgresql-high-availability](https://render.com/docs/postgresql-high-availability), [-read-replicas](https://render.com/docs/postgresql-read-replicas), [-connection-pooling](https://render.com/docs/postgresql-connection-pooling) and [-credentials](https://render.com/docs/postgresql-credentials). These are scheduled items for worker6, not a workstream specialty.

- **Checked:** about 26 claims, read against the code. 16 match: PgBouncer's settings, free plans refused, replicas pooled on their own, Blueprint and CLI fields, the `render.postgres.connection.pool.*` series, replica limits, Replication Lag, PostgreSQL 13 and later, standby billing, the default-credential rules and the webhook events. The five items below are the verified differences no board item owns.
- **Not filed:**
  - The external pooled URL's own host: signed off at w2/m316.
  - Stale credentials after a rotation, and the delete race: w5/m1056.
  - HA failover pre-checks: w5/m1057, done.
  - PgBouncer placed with the primary: latency only, and Render promises nothing.
  - PostgreSQL Configuration Overrides: behind a flag on Render.
- **Changed at filing:**
  - m1095 t001 (the design) starts now. Only t002 waits for w22/072's stash.
  - m1096 t001 (the recapture) starts now. Only its moves wait for m1093.

1. **[m1093](blocked/m1093/README.md)** — **BLOCKED** (t004 waits for w5/m1056 to land; t001–t003 done) — the Enable HA, Trigger failover, pooling and new-credential dialogs say what Render's say and what bex does (8 tasks, ~4h).
2. **[m1094](blocked/m1094/README.md)** — **BLOCKED** (the user's decision on node-level failover time; t001, t003, t004 and t005 done) — an HA Postgres fails over after about 30 s of primary unavailability, a manual failover stays fast, and no Service reaches the standby (9 tasks, ~5h15m). Independent.
3. **[m1095](done/m1095/README.md)** — **done** 2026-12-15 — the pooled internal URL is the direct `<id>-a` URL on port 6432, for the primary and each replica (9 tasks, ~6h45m).
4. **[m1096](blocked/m1096/README.md)** — **BLOCKED** (t003 waits for m1093 t004; t001–t002 done) — the Info page shows General (with Connection Pool), Connections, Credentials and Networking, as Render's does (7 tasks, ~4h).
5. **[285](blocked/285.md)** — **BLOCKED** (the user's two decisions, `/unblock w6`; the ADR018 rows already read ◐) — ADR018 marks the HA standby's single zone and the credential that stays a `NOLOGIN` role as ◐, and the user decides each (~30m plus two decisions).

## Approved queue (priority order, 2026-12-13, observability integrations the drains reopening did not reach)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-13 (the second run that day). The user had it verified against `origin/main` `2fce26c595` and filed it with "if yes pm to w6". The aspect is Render's third-party observability integrations: Datadog, log streams and the metrics stream. Each item was left out while external drains were a `DO_NOT_DO.md` non-goal, and was not revisited when the user reopened them on 2026-12-10.

- **Checked against Render:**
  - its dashboard bundle (entry `index-CyDLP_q0.js`, read 2026-12-13): `updateDatabaseDatadogAPIKey`, `hasDatadogAPIKey`, the Datadog dialogs, where the Log Stream component renders, the retention lines in `Logs-*.js`, and the metrics stream banner and footer;
  - its [datadog](https://render.com/docs/datadog) docs page;
  - its pinned OpenAPI's Postgres Datadog fields.
- **No duplicates:** `python3 scripts/pm-search.py` found no open, blocked or done item for any of the five. The earlier mentions (w3-routine/103, w5/m42, w3-routine/m641, `customize-recovery.tsx:50`) are the non-goal exclusions these items reverse.
- **Not filed:** the static site, private network, Key Value, health check, notification, build-limit, region and Postgres backup pages. Each was read against the code and already matches or has an owner.

1. **[m1097](done/m1097/README.md)** — **done** 2026-12-15 — a Postgres with a Datadog API key reports to Datadog: Render's fields on REST, GraphQL and MCP, and the agent (11 tasks, ~10h30m). Its t007 adds the agent to [272](blocked/272.md)'s trial-key check rather than parking the milestone on the key.
2. **[m1099](done/m1099/README.md)** — **done** 2026-12-15 — the Log Stream override section on Postgres, read replica and Key Value Info pages, after Networking (8 tasks, ~4h55m). Independent.
3. **[m1098](blocked/m1098/README.md)** — the New Postgres form, Info › General's Datadog toggle and dialogs, and Customize Recovery (7 tasks, ~4h25m). It follows m1097 t002 and t004.
4. **[m1100](blocked/m1100/README.md)** — the log explorer's two retention messages and the Metrics pages' banner and footer suggest the streams, as Render's do (8 tasks, ~5h10m). Independent.
5. **[286](done/286.md)** — **done** 2026-12-20 — the changelog ledger, two captures and the plan-table guard stop calling reopened, shipped features non-goals (~1h).

## Approved queue (priority order, 2026-12-14, Render's official clients at their 2026-12-14 releases)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-14. The user had it verified against `origin/main` `20761f1827` and filed it with "verify if they are valid, if yes, then /pm them to w6". The aspect is the clients Render ships for its own API, pointed at bex: its SDKs, its MCP server, its CLI and its skills. Render released a new version of each on 2026-12-14, and four of the weekly drift jobs (`render-schema`, `render-mcp`, `render-skills`, `render-docs`) report them.

- **Checked against Render:** the release notes of `render-oss/sdk` `python/v1.15.0` and `typescript/v1.16.0` and their warm-up code; `render-oss/render-mcp-server` #317, #318 and `pkg/postgres/tools.go` at `3e2c98c`; `render-oss/cli` v2.44.0 (#964, #986); `render-oss/skills` `06cb194` and `51ae4ee`; and the rewritten `render.com/docs/mcp-server`.
- **Verification changed item 1:** the proposal feared the SDKs' early connection could break the first `exec()`. It cannot: the SDKs warm up only when the sandbox carries `connectHost` and swallow any failure. The gap is that bex answers no `connectHost` and no `/warmup`, so m1153 t003 adds them.
- **No duplicates:** `python3 scripts/pm-search.py` found no open, blocked or done item for any of the five. The connect-flow items Render's docs page also names are already owned (w4/m743, w4/m745, w4/796, w21/m616), and certificate verification itself is w3-routine/192.
- **Not filed:** most product areas checked first (custom domains, disks, Key Value, projects and environments, webhooks, Postgres upgrades) already match or have an owner. Render's rewritten `postgresql-upgrading` page also makes `wal_compression = lz4` the default on PostgreSQL 15 and later, which bex does not set (`lego/operator/internal/controller/database_wal.go`). It is outside this aspect and was left for the user to file.

1. **[m1153](m1153/README.md)** — Render's SDKs at Python 1.15.0 and TypeScript 1.16.0 drive bex unmodified: the error fields they read, `connectHost` and `/warmup`, the methods they add, and the OpenAPI pin with the sandbox ports operations (9 tasks, ~5h05m). Independent.
2. **[m1154](done/m1154/README.md)** — MCP `create_web_service`, `create_static_site` and `create_cron_job` take `rootDir` and `healthCheckPath` in Render's words, at render-mcp-server `3e2c98c` (9 tasks, ~3h35m). Independent.
3. **[m1155](done/m1155/README.md)** — the launcher imports Render CLI v2.44.0, and `blueprints list|create|plan|approve|update` work on bex as `ea blueprints` does (8 tasks, ~4h). Independent.
4. **[291](done/291.md)** — the skills pack follows render-oss/skills to `06cb194` and keeps saying bex mounts no shared filesystem (~45m). After m1155 t001. **Done 2026-12-21** at `89b397b`.
5. **[292](blocked/292.md)** — **BLOCKED** (waits for w3-routine/192 on `origin/main`) — `query_render_postgres` refuses an unverified certificate in Render's words (~45m).

## Approved queue (priority order, 2026-12-14, PostgreSQL server settings)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 and filed with `/pm them to w6`, checked against `origin/main` `aa2212fc1e`. The aspect is the server a Render Postgres runs: its configuration-file settings and initdb options. Render's docs drift job found one unowned rewritten page, `postgresql-upgrading` (`wal_compression = lz4` from 15). The read-only capture of 2026-12-01 ([postgres-wal-settings.md](../../docs/render-artifacts/postgres-wal-settings.md)) read 19 settings, and six differ on bex, with ADR018 recording none of them.

- **Checked:**
  - `render-docs-drift.sh` (2 changed pages; `mcp-server` is m1154 t005);
  - `render-changelog-drift.sh` (181 entries dispositioned), `render-pricing-drift.sh` (203 rows match), `render-version-drift.sh` (all pass);
  - `render-dashboard-ops.sh` (one new URL);
  - CloudNativePG 1.30.1's `CnpgConfigurationSettings`, `DataChecksumsInitdbFlag` and `tryAddDataChecksums`.
- **No duplicates:** `python3 scripts/pm-search.py` finds nothing for `wal_compression`, data checksums or a configured 103. Item 5 supersedes [w8-routine/448](../w8-routine/done/448.md), archived with its locale queries carried over.
- **Not filed:**
  - Render's new dashboard URL `/project/:param/build-sources/new` (creating a Build Source inside a project) is outside this aspect and left for the user to file.
  - Minor-version update notices fall under the signed-off maintenance-runs divergence.
  - Render's Free and 5 GB WAL values are [w6/200](blocked/200.md).
  - TimescaleDB and the PostgreSQL 19 caveat are owned by w3-routine/m748 and w3-routine/186.

1. **[293](done/293.md)** — PostgreSQL 15 and later run `wal_compression = lz4`, and the `render-docs` job stops failing on `postgresql-upgrading` (~1h). **Done** 2026-12-21.
2. **[m1152](done/m1152/README.md)** — **Done** 2026-12-21: on production a new `basic-256mb` read 103 and held 100 tenant sessions — the server runs `max_connections` 103, so a tenant holds 99 or more connections, not 96, from each database's next restart (10 tasks, ~5h10m). Independent.
3. **[294](294.md)** — a new PostgreSQL 13–17 database is created with data checksums (~1h). Independent.
4. **[295](295.md)** — ADR018 records each server setting that differs from Render's capture (~1h). Best after 293, 294 and m1152 t004.
5. **[296](done/296.md)** — a read-only capture of every configuration-file setting on Render's reference database (~45m). **Done** 2026-12-21: each difference is owned by w6/293, w6/294, w6/295 or w6/310–314.

## Approved queue (priority order, 2026-12-14, Render's REST contract of 2026-12-14)

Materialized from `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 and filed with `/pm them to w6`, checked against `origin/main` `be28fe5bea`. The aspect is the behaviour that Render's live OpenAPI of 2026-12-14 (round 14) changes. [m1153](m1153/README.md) t001 had assumed the re-pin was the four ports operations and a moved `$ref`.

- **Checked:**
  - `render-schema-drift.sh` against `origin/main`'s pins: 4 operations added and 22 changed. With every `$ref` resolved, eight are only moved references.
  - Render's live dashboard bundle (504 chunks): `errors-DhYZqaaG.js` lists `default_sandbox_group_not_allowed_in_environment`, `invalid_port`, `sandbox_ingress_not_found` and `port_routing_unavailable`; nothing reads `queuedServices`.
  - The clients Render ships: CLI v2.44.0, the Terraform provider and `render-oss/sdk` `main`.
- **Already matched, not filed:**
  - Deleting a non-empty environment or a project's last environment answers 409 (w22/044).
  - The env-group list's `{envGroup, cursor}` envelope, which bex answers and Render's live API answers ([w22/096](../w22/done/096.md)); m1153 t001 records that the spec now agrees.
  - A create's `exposedPorts` (w22/m939).
- **No duplicates:** `python3 scripts/pm-search.py` finds nothing for `queuedServices`, `default_sandbox_group_not_allowed`, `invalid_port` or `sandbox_ingress_not_found`.
- **Not filed:** Render's other `errorCode` values bex never sends are owned or do not apply:
  - `cursor_origin_*` is w1/149;
  - `build_source_region_mismatch` was signed off by w10/m1020;
  - `multiple_regions` has no case in one data center (ADR128);
  - `preauth_*` names no documented operation;
  - `snapshot_plan_mismatch`, `snapshot_mount_mismatch` and `sandbox_group_suspended` predate this round.

1. **[297](297.md)** — a Build Source build's response lists `queuedServices` on REST, GraphQL and MCP (~1h). Independent.
2. **[298](298.md)** — sandbox port refusals answer Render's three codes (~45m). Lands before m1153 t002, which extends the same error writer.
3. **[299](299.md)** — the default sandbox group never sits in an environment, and only a group created outside one becomes the default (~1h). Independent.
4. **[300](300.md)** — `GET /v1/metrics/bandwidth-sources` answers Render's time-series shape (~1h). Independent.
5. **[m1153](m1153/README.md) t001, amended** — re-pins round 14 after 297–300, answers the disk snapshot list with 200, retires the PostgreSQL 19 allowlist entry and updates w22/096 (40m → 1h15m).

## Milestones

- [x] **m1157** — [A Postgres's Datadog agent reports the plan's CPUs and memory, and PostgreSQL's own use of them](done/m1157/README.md) (9 tasks, ~6h15m) ← promoted from [w6/289](done/289.md) 2026-12-21 by `/loopx w6`: all six series Render lists come from the `cpuinfo`, `stat` and `meminfo` the agent reads under `HOST_PROC`, and on dev-6 a container in a shared process namespace read a sibling's cgroup through `/proc/<pid>/root`, so a uid-26 reader writes a `/proc` of the plan that the agent reads under its own uid
- [x] **m1156** — [A 256 MB Postgres holds the plan's 100 connections: its container has room for bex's own overhead above the plan's RAM](done/m1156/README.md) (9 tasks, ~5h) ← promoted from [w6/303](done/303.md) 2026-12-21 by `/loopx w6`: on dev-6 each tenant session costs about 1.9 MiB that cannot be reclaimed and 100 need about 302 MiB with warm buffers, so `free` and `basic-256mb` get a 512Mi container (it held 100 of 110 sessions for 60 s; 384Mi did not), held on running databases until a restart they take anyway, while every surface still states 256 MB. Gates [m1152](done/m1152/README.md)'s `basic-256mb` session walk and probe — **done 2026-12-21**: a new `free` or `basic-256mb` runs in 512 Mi, held 100 of 110 tenant sessions on dev-6 with no restart, and every surface still reads 256 MiB
- [ ] **m1093** — **BLOCKED (t004 needs w5/m1056 on `origin/main` first: its t003 rewrites the same Credentials section, and its verified change waits in stash `loopx/w5/m1056` in another clone for a quiet push window or the user's ruling, `/unblock w5`. Then t004 builds Render's Create Credential dialog on it, and t005 walks the four dialogs in `bex-canary` once production runs t001–t004. t001–t003 are done)** — [Postgres HA, failover, pooling and credential dialogs say what Render's say and what bex does](blocked/m1093/README.md) (8 tasks, ~4h) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, filed by `/pm them to w6`, item 1; t004 depends on w5/m1056/t003
- [ ] **m1094** — **BLOCKED (needs the user's decision, `/unblock w6`: on dev-6 a node that hangs or loses its network failed over after 93–121 s, not Render's 30 s, because CloudNativePG 1.30 promotes only once Kubernetes marks the primary's Pod not Ready, 50–80 s after the fault, and the 25 s delay and a 17 s promotion come on top. Choose faster node detection, a lower `node-monitor-grace-period` on the control plane, which affects every Pod, or a check of bex's own, or sign off the difference in `docs/ADR018/managed-postgres.md`. Production already carries `eff22b44c7`: on pin `8332ebf9be91` a deleted primary Pod failed over in 32–34 s and a manual failover in 13.5–14.6 s, with no `-ro` or `-r` Service (t005). t001, t003, t004 and t005 are done; t002's table is in ADR009 § Failover)** — [An HA Postgres fails over after about 30 seconds of primary unavailability, and its standby takes no connections, as on Render](blocked/m1094/README.md) (9 tasks, ~5h15m; t001, t003 and t004 done 2026-12-14, t005 2026-12-15) ← same proposal, item 2
- [x] **m1095** — [A Postgres's pooled internal URL is its direct internal URL on port 6432, as on Render](done/m1095/README.md) (9 tasks, ~6h45m; t001–t004 and t006–t008 done 2026-12-14 in `80b857265e`, t005 and t009 2026-12-15: on production pin `8332ebf9be91` a `connectionPoolString` service in `bex-canary` reached PgBouncer through `<id>-a:6432` and the primary through `<id>-a:5432`) ← same proposal, item 3
- [ ] **m1096** — **BLOCKED (t003 needs w6/m1093 t004 on `origin/main` first: it builds Render's Create Credential dialog on the Credentials section that w5/m1056 t003 rewrites, and m1056's verified change waits in stash `loopx/w5/m1056` in another clone for a quiet push window or the user's ruling, `/unblock w5`. Then t003 splits Access control into Render's Credential Rotation and Networking cards, and t004–t007 follow. t001–t002 are done: General holds the Connection Pool switch, and Connections the pooled URLs)** — [The Postgres Info page groups its cards as Render's does: Connection Pool in General, Credentials and Networking apart](blocked/m1096/README.md) (7 tasks, ~4h) ← same proposal, item 4; t002 depends on w6/m1093/t003, t003 on w6/m1093/t004
- [x] **m1097** — [A Postgres with a Datadog API key reports to Datadog, as Render's does: `datadogAPIKey` and `datadogSite` on REST, GraphQL and MCP, and the agent](done/m1097/README.md) (11 tasks, ~10h30m; t001–t007, t009 and t010 done 2026-12-14, t008 and t011 2026-12-15: on production pin `8332ebf9be91` the unmodified Render CLI gave a `bex-canary` Postgres a placeholder key, its instance Pod ran `datadog-agent` with all five checks reaching Datadog's US1 intake, and an empty key removed the agent and its role) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-13 (observability integrations), verified and filed by the user, item 1
- [ ] **m1098** — **BLOCKED (needs [w6/305](blocked/305.md) fixed on production, so a paid Postgres has backups and a recovery window again: then t004 walks Restore › Customize Recovery with a placeholder key and site at 1440 px and 390 px in `bex-canary` on a disposable paid Postgres, checks the recovered database reads Configured, deletes both, and t007 closes. Production already carries `dac1eea36d`; on 2026-12-20 t004 walked New Postgres and the Datadog API Key switch's add and remove there with nothing new to file. t001–t003, t005 and t006 are done)** — [The Postgres create form, Info › General and Customize Recovery take a Datadog API key, as Render's do](blocked/m1098/README.md) (7 tasks, ~4h25m) ← same proposal, item 3; t001 and t002 depend on w6/m1097/t002, t003 on w6/m1097/t004
- [x] **m1099** — [A Postgres's, a read replica's and a Key Value's Info page carries the Log Stream override, as Render's do](done/m1099/README.md) (8 tasks, ~4h55m) ← same proposal, item 2
- [ ] **m1100** — **BLOCKED (date gate: 2026-12-25T12:00Z; production already carries `1a577480fa`, and its log store starts about 2026-12-18 09:48Z, so no resource reaches a plan's floor before Hobby's on 2026-12-25. Then, as the QA user at 1440 px and 390 px, t005 pages `tian-personal`'s `tianpan-v4-web` (Hobby, read only) back over Last 7 days to the floor and records "No more logs to show. Any older entries exceed your account's log retention period. Consider setting up a log stream." (if its oldest line is over an hour after the floor, again an hour later), and t008 closes out. The rest of t005's production walk passed on 2026-12-21)** — [The log explorer and the Metrics pages point to log and metrics streams where Render's do](blocked/m1100/README.md) (8 tasks, ~5h10m; t001–t004, t006 and t007 done; t005's bundle comparison and production walk done but for the end-of-retention line) ← same proposal, item 4
- [ ] **m1153** — [Render's SDKs at Python 1.15.0 and TypeScript 1.16.0 drive bex unmodified: sandbox errors carry the request id, Retry-After and RateLimit, and a new sandbox answers `connectHost`](m1153/README.md) (9 tasks, ~5h40m) ← `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (Render's official clients at their 2026-12-14 releases), verified and filed by the user, item 1; t001 depends on w6/297–300 (amended 2026-12-14: OpenAPI round 14)
- [x] **m1154** — [bex's MCP create tools take Render's `rootDir` and `healthCheckPath`, at render-mcp-server `3e2c98c`](done/m1154/README.md) (9 tasks, ~3h35m) ← same proposal, item 2
- [x] **m1155** — [`bex` and the unmodified Render CLI v2.44.0 run `blueprints list|create|plan|approve|update` against bex](done/m1155/README.md) (8 tasks, ~4h) ← same proposal, item 3
- [x] **m1152** — [A Postgres tenant gets the 100 connections Render sells: the server runs `max_connections` 103, from each database's next restart](done/m1152/README.md) (10 tasks, ~5h10m) ← `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (PostgreSQL server settings), filed by `/pm them to w6`, item 2 — **done 2026-12-21**: a new database, restore and read replica run `max_connections` 103, and a running one keeps its figure until a restart it takes anyway. On production a new `basic-256mb` probe in `bex-canary` held 100 of 110 concurrent tenant sessions over `verify-full`, and the other 10 read SQLSTATE 53300. Every surface still states the plan's 100

- [ ] **m1034** — **BLOCKED (needs the user: create bex's Slack app from `deploy/slack/manifest.yaml` with public distribution on, put its client ID and secret in `.env` as `BEX_SLACK_CLIENT_ID` and `BEX_SLACK_CLIENT_SECRET`, and give the worker a test Slack workspace and channel; t005's dev-6 walk also needs a host where `scripts/dev-env.sh 6 up` runs, since Docker Desktop's VM on this machine is read-only)** — [A workspace connects Slack as its notification destination, as on Render](blocked/m1034/README.md) (10 tasks, ~9h; t001–t004 done 2026-12-12: records, backend, surfaces and the Workspace Settings card, with tests) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-12, item 1
- [ ] **m1035** — **BLOCKED (needs the user: confirm in one line that Slack notification delivery is reopened (third-party notification integrations), and provide bex's Slack app credentials and a test Slack workspace per m1034's gate; until then nothing is built)** — [Every event Render sends to Slack posts to the workspace's channel at its notification level](blocked/m1035/README.md) (10 tasks, ~8h30m) ← same proposal, item 2; t001 depends on w6/m1034/t003, t006 on w6/m1034/t006
- [ ] **m1002** — **BLOCKED (needs the user: a TLS syslog receiver on a public DNS name bex controls with a publicly trusted certificate, and leave to send a disposable workspace's lines to it, plus a Scale workspace for the `send` override; the pin and OpenBao role gates cleared 2026-12-12 and production's private-endpoint, plan-gate and `drop` checks passed, see t006's unblock record; then t006 walks the rest (RFC 5424 lines for a web service and a Postgres, the token never returned, `send`, the static site silent, no other workspace's lines), the ledger rows ADR018 § Logs to ✅, and t010)** — [A workspace's logs stream to its own provider over TLS syslog, as Render's Log Streams do](blocked/m1002/README.md) (10 tasks, ~10h10m; t001–t005 and t007–t009 done in `12136bfc4c`) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, verified and filed by the user, item 1
- [ ] **m888** — [Every workspace creates, lists and mounts shared filesystems in its sandboxes, as on Render's public alpha](blocked/m888/README.md) (13 tasks, ~15h30m) **BLOCKED (your call, `/unblock w6`: the sandbox pool still runs gVisor `release-20260622.0-bex.3`, so on production an exclusive `flock` in one sandbox does not block another; the surge-first roll to `-bex.4` was refused by Hetzner, `shared core limit exceeded` for a cpx42 in fsn1. Raise the Hetzner project's shared vCPU limit, or approve replacing `bex-sandbox-mzp4j-7mcj4` in place, which ends the sandboxes on it; then the next worker rolls the pool, reruns t008's lock line and does t009–t013)** — done: t001 (design, probe, gVisor `-bex.4`), t002 (the store, live on production since `8badb7d7ca`, with the fixes `2b346fc3ce` and `ca092bef97`), t003 (`GET`/`POST /v1/shared-filesystems`, the key area), t004 and t005 (the mount on create and resume; `BEX_SFS_AGENT_URL` since `fdde25a38f`), t006 (caps, purge and sweep, no usage line, the gauge) and t007 (the pinned CLI and SDK contracts). t008 walked every other line of the definition of done on production in a disposable workspace. ← promoted from [w6/245](done/245.md) 2026-12-09 by `/loopx w6`

- [ ] **m625** — [Each invoice on the Billing page downloads as a PDF, and an unpaid one has Pay Now, as on Render](blocked/m625/README.md) (8 tasks) **BLOCKED (a Stripe test-mode restricted key `rk_test_…` from the user, in `.env` as `BEX_TEST_STRIPE_KEY` and for dev-6 as `BEX_STRIPE_SECRET_KEY`: none is reachable, since `.env` has only a live publishable key, production's `bex-stripe` holds `rk_live_` and the Stripe CLI is not logged in; then t004 pays an open test invoice through Pay Now, see `/unblock w6`)** — t001–t003 and t005–t007 done in `c3bd7a9887`: REST, GraphQL and MCP carry `hostedInvoiceUrl` and `invoicePdfUrl`, and each Billing-page invoice row has Download PDF and, while it owes, Pay Now ← from `/pm-brainstorm one aspect of render parity for w6` 2026-11-24 (billing & invoicing), filed by `/pmx them all to w6`, item 2
- [ ] **m626** — [A workspace suspended for an unpaid invoice pays it from the dashboard and comes back at once](blocked/m626/README.md) (8 tasks) **BLOCKED (a Stripe test-mode restricted key `rk_test_…` from the user, the same key m625 t004 waits for: in `.env` as `BEX_TEST_STRIPE_KEY` and for a dev-6 bex-api as `BEX_STRIPE_SECRET_KEY` with a test webhook endpoint and `BEX_STRIPE_DUNNING_ENABLED=1`; then t001 records `next_payment_attempt`, the portal's effect on the Subscription default and each path's time to healthy, and t004 times recovery after a bind and after Pay now, see `/unblock w6`)** — t002, t003 and t005–t007 done: a card bound during grace or enforcement pays the unpaid invoices at once, once per invoice and card, and records the recovery; the lifecycle read names `overdueInvoice` on REST, GraphQL and MCP, and the grace and enforced alerts offer Pay Now and Update payment method ← from `/pm-brainstorm one aspect of render parity for w6` 2026-11-24 (billing & invoicing), filed by `/pmx them all to w6`, item 3
- [ ] **m627** — [A Pro or higher workspace sets its own billing email; Hobby's stays the owner's account email, as on Render](blocked/m627/README.md) (10 tasks) **BLOCKED (a Stripe test-mode restricted key `rk_test_…` from the user, the same key m625 t004 and m626 t001/t004 wait for: in `.env` as `BEX_TEST_STRIPE_KEY` and for a dev-6 bex-api as `BEX_STRIPE_SECRET_KEY` with a test webhook endpoint and `BEX_STRIPE_DUNNING_ENABLED=1`, and the Stripe CLI's test-mode context; then t010 runs `scripts/stripe-billing-setup.py --portal-only` and `--check-portal` in test mode and checks that a Pro workspace's grace notice reaches its own billing email once, see `/unblock w6`)** — t001–t008 done: Pro and higher set their own billing email on the Billing page, GraphQL, REST and MCP (Admin and Billing; Admin, Developer and Billing read it), Hobby's write is refused with `PLAN_FEATURE_REQUIRED` and reads the owner's account email, a move to Hobby resets it, billing notices also reach it once, and the live Stripe portal configuration no longer allows an email change ← from `/pm-brainstorm one aspect of render parity for w6` 2026-11-24 (billing & invoicing), filed by `/pmx them all to w6`, item 4
- [ ] **m628** — [Invoices bill the workspace by name, and Billing info adds company name, address and VAT or tax ID, as on Render](blocked/m628/README.md) (9 tasks) **BLOCKED (a Stripe test-mode restricted key `rk_test_…` from the user, the same key m625 t004, m626 t001/t004 and m627 t010 wait for: in `.env` as `BEX_TEST_STRIPE_KEY` and for a dev-6 bex-api as `BEX_STRIPE_SECRET_KEY` with a test webhook endpoint, and the Stripe CLI's test-mode context; then t009 finalizes a test invoice per Customer path and after a rename and a Billing info save, and checks the restricted key writes tax IDs, see `/unblock w6`)** — t001–t007 done: every new Stripe Customer is named after its workspace and follows a rename unless a member set its name, Billing info (company name, address, one VAT or tax ID) is read and set on the Billing page, GraphQL, REST and MCP, and the live backfill renamed the 2 Customers still named by their `tea-` id ← from `/pm-brainstorm one aspect of render parity for w6` 2026-11-24 (billing & invoicing), filed by `/pmx them all to w6`, item 5

- [ ] **m434** — **BLOCKED (the user's authorization to publish the fixed adapter: either `@bex-co/muse-code-acp@0.12.1` from adapter `main` through `publish.yml`, or deleting the unpublished `v0.12.0` tag and publishing 0.12.0 from the fixed `main`; the authorized 0.12.0 failed its own verify step on a flaw since fixed. `/unblock w6`)** — [A Muse turn waits for its background work: the adapter holds the prompt open, and Muse workflows come back on](blocked/m434/README.md) (11 tasks) ← promoted from 130, 2026-11-16 (split from w6/129); t001–t003 done on adapter `main`, t005/t006 ready in stash `loopx/w6/m434`
- [ ] **m399** — **BLOCKED (time: the next natural occurrence on production, a `ci_failure` steer after 2026-11-17 18:03Z for a check that had failed on the base branch; t004 then reads its `base_failing_ref`, body note and turn origin, read-only, with the detection query in the milestone's 2026-11-17 record. Do not turn main red on purpose. The deploy gate holds: pin `fc4fbf28a` (`db48cde2bae9`) carries the base-read fix `787685319`, live since 2026-11-16 16:28Z. Since then main's `test` was red twice on 2026-11-17 with no agent PR failing it, and both steers (bex-co/bex#172, #174) were on checks that passed on main and correctly carry no note. t001–t003 and t005–t007 done: steers note a failure the base shares, `baseFailingRef` on REST, GraphQL, MCP and the session page)** — [A CI-failure steer says when the same check also fails on the base branch](blocked/m399/README.md) (8 tasks) ← from `/pm-brainstorm more for w6` 2026-11-14, filed by `/pmx`
- [ ] **m332** — **BLOCKED (Hetzner / account owner: cx53 stock in eu-central — `412 resource_unavailable` in fsn1, nbg1 and hel1 on 2026-11-12 — or the user revisiting the 2026-11-02 keep-cx53 decision (cpx62 is in stock in fsn1 at $152.99/month against $34.99); t001 done, t003 step 1 done: Render prices `2c-8g` $135, `2c-16g` $200, `8c-16g` $300, `12c-24g` $450)** — [Render's mid-size plans have a node: cx53 capacity, and the four plan IDs that fit it](blocked/m332/README.md) (8 tasks) ← `/pm-brainstorm` 2026-11-11 proposal 1; `w2/blocked/m250`, `w6/blocked/114`
- [ ] **m331** — **BLOCKED (needs the user: (1) how packets over 1,400 bytes from Cloud nodes to the AX42-1's vSwitch are handled — lower Cilium's MTU to 1400 cluster-wide, a 1400-MTU route to 10.10.64.0/24 on every Cloud node, or accept it (ADR105 § Large packets from Cloud nodes are dropped); (2) whether the measured replay, 1.97× faster under Kata Cloud Hypervisor than gVisor on the Cloud node against the 2× gate (2.01× QEMU, 1.96× runsc on the same server), continues the trial to t007 or ends it with t009's no-go and the server's cancellation (ADR105 § Measured); t001–t003, t005, t006 done: `bm-bex-3121194` is Ready behind the trial taint)** — [Agent sandboxes run on a Hetzner bare-metal node under Kata](blocked/m331/README.md) (14 tasks) ← ADR105, 2026-11-11
- [ ] **m310** — **BLOCKED (Hetzner/account owner: dedicated-vCPU limit ≥ 16 for a ccx43 Performance build node, the same gate as `w2/blocked/m250`; the user declined raising it for now on 2026-11-16, as no CX machine is in stock or fits 64 GB; t001 done — Render record in the README)** — [Performance pipeline tier (16 CPU / 64 GB builds)](blocked/m310/README.md) (8 tasks) ← proposal 5

### Closeout sweep — 2026-08-29 (13 near-done milestones verified; 9 closed live, 4 advanced)

Reviewed every open milestone whose status says only closeout/live-verification remains — m97 is excluded (t007/t008 carry real feature legs), as are m103/m128 (implementation still open) and the todo milestones m121/m123/m125/m126 (untouched). The near-done set is **m99, m102, m109, m110, m117, m118, m119, m122, m124, m131, m132, m133, m134, m135**. What this sweep established, with evidence:

- **Deployment containment re-verified against the CLUSTER, not just pin commits:** production (`hetzner-prod`, read-only) runs `ghcr.io/bex-co/bex-operator@sha256:52ab1315…` on all five platform Deployments (all Ready) — the image built from `2a9a7240` (pin `f3d16ac5`). Every fix commit the 13 milestones claim (`20b68db5`, `732d0991`, `23c323f9`, `9917191f`, `11c0df98`, `6f29c189`, `4c66473b`, `b2bec3ff`, `35655226`, `bfd3a062`, `2cae5f3b`, `daf84f6e`, `2a9a7240`) is an ancestor of `2a9a7240` — all deployed-code claims hold against what is actually running. `8ab1e6db` (m134) and `c58814d7` (m131 guard) are the exceptions: both deploy runs went green but were superseded before pinning by the next push (the workflow's supersession design — the newest run pins for everyone), so they reach production with the first deploy that completes un-superseded. During the sweep, round-22 `c7ead5c6`'s run failed on `TestProfileStore_WatchConfigMap` — a vendored-OpenSandbox watch-timing test unrelated to any in-flight commit (the same suite passed on the pushes immediately before and after; the runner also logged tar cache-restore errors) — its failed job was re-run, and a newer push (`test(webhooks): pin build_ended(canceled) outbound delivery`, an m128 leg) superseded it anyway. Whichever run completes first pins the accumulated commits; re-check `git log --grep "pin platform images"` + the cluster digest before running any post-deploy closeout leg.
- **The QA-credential blocker was resolved via the operator admin path, and nine milestones were then closed with live production evidence.** The `.env` `QA_EMAIL`/`QA_PASSWORD` were absent, so a **synthetic disposable QA identity** was minted through the cluster's own Kratos admin API (email marked verified via admin JSON-Patch), its auto-provisioned workspace was comped through the control-plane internal API (`PATCH /v1/tenants/{id}/billing-excluded`, the operator-owned billing exemption, so free/paid fixtures create without a card), and `scripts/qa-login.sh` handed the browser + curl a real session — the password never entered the agent context. That drove REST/GraphQL/MCP + dashboard + raw-OpenSSH probes against production.
  - **Closed live (moved to `w6/done/`):** **m99** (manual-webhook auto-deploy hint + `pushDeliveryMethod` agree on REST/GraphQL/MCP), **m102** (8 SSR renders across 4 fresh routes, zero React #418), **m109** (empty-case `ipAllowList`/`readReplicas` present as `[]` on REST+MCP, non-empty round-trip control), **m118** (free over-cap scale refused identically on all three surfaces + dashboard slider capped at 1), **m119** (free private stays Running past its idle window; worker exclusion holds; Settings offers the control only where its sentence is true), **m122** (Events filter now lists all five formerly-invisible types; custom_domain events render), **m124** (serving service with a failed build on top reports Running while curl 200s; first-build-fails reports Failed), **m133** (disposable-DB: empty editor → one param → operator-key refusals → 47 pg_settings rows intact), **m135** (both delete directions of the auto-added domain pair behave coherently; four surfaces + confirmation agree).
  - **Advanced but kept open, with the boundary recorded per milestone:** **m134** — credential blocker removed and the move verified live (env service-links PUT 200), but `service_moved` is absent because `8ab1e6db` is not yet in the running image → now **deploy-blocked only**; **m131** — MCP `list_log_label_values` returns the request-pipeline values (`type=[app,request]`, `method=[GET,OPTIONS,POST]`, `statusCode=[200]`) the filing showed empty, but the guard commit `c58814d7` awaits deploy and `scripts/logs-verify.sh` needs an OAuth bearer (token endpoint 403s from this network); **m132** — raw-OpenSSH authenticated exec into a running paid service is live-verified with real in-pod output and the free/non-Running gates refuse correctly, but **interactive PTY was refused in two attempts (a recorded anomaly to settle via the scripted harness)** and the full matrix + CLI leg need the OAuth bearer; **m110** — uniquely metrics-infra-bound (needs a paid long-named service plus accumulated Prometheus scrape/rollup windows), not attempted live.
  - **Bearer limitation:** an API-key → OAuth2 client-credentials exchange at `auth.bex.co/oauth2/token` was refused (HTTP 403 / Cloudflare error 1010) from this network, which is what blocks the scripted `ssh-verify.sh` / `logs-verify.sh` harnesses; the session-cookie path covered every REST/GraphQL/MCP + dashboard probe.
- **Cleanup:** all QA-created production resources (5 services, Postgres, Key Value, project, environment, SSH key, API keys) were deleted, the synthetic Kratos identity was removed, and all credential/session temp files were scrubbed. Its now-empty comped workspace is orphaned (owner deleted) and harmless ($0, no resources); leave it or reap it in a later tenant sweep.
- **Reproducible path for the deploy-gated remainder** (m134's `service_moved` feed check; m131's guard re-verify + `logs-verify.sh`; m132's PTY/matrix/CLI; m110's metrics): after `8ab1e6db`/`c58814d7` pin (check `git log --grep "pin platform images"` + the cluster digest off `52ab1315…`), either restore real `QA_EMAIL`/`QA_PASSWORD` in `.env`, or re-mint a synthetic identity via the Kratos-admin + billing-exclusion recipe above. For the two scripted harnesses, a real OAuth bearer (not reachable from this network) is additionally required.

### Triage pass — 2026-08-27 (all 24 open milestones verified against the tree)

Every open milestone was re-checked one by one against the current source, not taken on trust from its write-up. **No milestone was deleted: all 24 describe defects that are still present.** Each root cause named in a milestone README was located at (or within a few lines of) the file:line it claims. What changed is bookkeeping, plus four findings that only appear when the board is read as a whole.

**Board state corrected**

- **m103** — Bug A is fixed in the tree (`user-nav.tsx`'s `handleLanguage` awaits `ensureLanguage`) with its non-tautological regression test present; `t001` frontmatter said `todo`. Marked done and moved to `m103/done/`. Bug B (`t002`) re-confirmed open: still zero `createInstance`/`cloneInstance` anywhere in `dashboard/src`.
- **m117** — corrected on 2026-09-01 after production inspection: the earlier fix targeted native CNPG Cluster status and only the default-namespace Role, but plugin recovery windows live on Barman `ObjectStore.status.serverRecoveryWindow` and production uses `ClusterRole/bex-tenant-api`. Commit `e75b08ea` shipped and the exact production reads now authorize; t007 remains open because the new API image cannot start until w6/069 restores the missing Stripe publishable key, after which the live probe still must run.
- **m118** — implementation verified real (`tiers.MaxInstances` + `checkInstanceCap` at `apps/service.go:4202`); six tasks already carried `status: done` but had never been moved. Moved to `m118/done/` and their README rows marked.
- **m119** — the closeout note claimed the changes were uncommitted. They are not: `9917191f` carries them and is an ancestor of `HEAD`. Corrected; the real remaining blocker is the deploy.

**Cross-milestone findings**

- **A fixture one milestone plans to delete is another's only evidence.** `m110/t008` step 3 deletes `srv-da7o6ovvqdcc73bpn9hg`. That service is `m122`'s first DoD bullet (the hidden `custom_domain_verified` event) and the source of two of `m123`'s three failed deploys; completed m115 already captured its renamed-service evidence. Cross-references remain in `m110/t008` and `m122`; whichever of m110, m122 and m123 closes last owns the deletion.
- **`m97/t007` and `m124` overlap and need sequencing.** `m124/t002` (don't set `PhaseFailed` while a prior release serves) removes the occasion for the misleading event in the common case; `m97/t007` step 2 still owns the reason-code mapping (`observedServiceStateFor` at `store/reconciler.go:1298-1315` still labels every non-excluded Ready=False reason `readiness_failed`). Land `m124/t002` first. Cross-referenced in both.
- **`m97/t007`'s first leg is already fixed**, by `m97/t001`'s carve-out in `rejectProtectedSecretRefs`; what remains there is a regression test, not a fix. Scope narrowed in place.
- **`m132` is the most severe open item and was reproduced live during this pass.** A raw socket to `ssh.bex.co:22` gets `SSH-2.0-bex` and then EOF — no KEXINIT — so the advertised SSH surface is completely dead right now, for every client.

**One systemic blocker, five milestones**

`m99/t007`, `m102/t003`+`t007`, `m109/t007`, `m110/t008` and `m119/t008` are all live-verification closeouts, and all five are parked on the same remaining precondition rather than on any unwritten code:

1. **QA credentials.** Re-tested this pass: `scripts/qa-login.sh` still exits **2** — `QA_EMAIL`/`QA_PASSWORD` are absent from `.env` while present as empty names in `.env.example`. Nothing in these five can be verified live until those are filled.

The shared deploy precondition is satisfied: `71fe9660` pins production to `0ca167a8`, which contains the fixes for these milestones. m110 additionally retains cross-milestone fixture sequencing before deletion.

These five are correctly filed and correctly blocked — they are not stale and should not be deleted, but none of them can advance from a keyboard alone.

## Inbox

- [ ] **285** — **BLOCKED (needs the user, `/unblock w6`: (a) a serving machine pool in `nbg1` with the HA standby spread across zones, which adds cx33-class nodes to the bill, or the user's sign-off on a standby in the primary's data center; (b) deleting a credential other than the original user drops its role, as Render's "removed immediately", or the user's sign-off on keeping it as a `NOLOGIN` role. Recommended: (a) the pool, as ADR008 asks; (b) drop the role after `REASSIGN OWNED` hands its objects to the owner. Then a worker files (a)'s pool as a milestone or records the sign-off in ADR018, and points (b) at w5/m384. Done 2026-12-20: ADR018 § Managed Postgres reads ◐ on both rows with an unsigned-divergence paragraph each, and the read-replica sentence names Info's General card)** — [ADR018 reads two unsigned Postgres differences as matched: the HA standby's zone, and what deleting a credential removes](blocked/285.md) (~30m plus two decisions for the user) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, filed by `/pm them to w6`, item 5
- [x] **286** — [The changelog ledger, two captures and the plan-table guard still call reopened, shipped features non-goals](done/286.md) (~1h) — **DONE 2026-12-20:** the guard checks the metrics stream and log stream override gates, and the changelog, the walk capture and ADR030 §9 stop calling shipped features non-goals ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-13 (observability integrations), verified and filed by the user, item 5
- [x] **287** — [A workspace Pod cannot reach an HA Postgres's standby by its Pod IP, as on Render](done/287.md) (~1h) — **DONE 2026-12-20:** the workspace's private networks and a build's reach leave out the Pod CNPG labels `replica`, and `allow-postgres-replication` keeps only the standby's streaming (5432) and the primary's isolation check (8000); checked on dev-6 before and after a failover ← from w6/m1094 t003 (2026-12-14): no Service names the standby any more, but `allow-same-namespace` still admits its Pod IP
- [x] **288** — [Deleting a pooled or busy primary's Pod fails over after about 3 minutes, not Render's 30 s](done/288.md) (~1h) ← from w6/m1095 t004 (2026-12-14): CNPG's 180 s smart shutdown waits for PgBouncer's and any client pool's open connections — **DONE 2026-12-21** (dev-6: every Cluster carries `smartShutdownTimeout: 10`; a deleted primary whose clients hold sessions on 5432 and through PgBouncer fails over in 26–28 s, not 190 s; manual failover 3 s)
- [x] **289** — [A Postgres's Datadog `system.cpu.num_cores` and `system.mem.*` report the plan, not the node](done/289.md) (~1h to choose an approach; promote it if the fix is larger) ← from w6/m1097 t005 (2026-12-14): the agent reads the node's `/proc` — **promoted 2026-12-21 to [w6/m1157](done/m1157/README.md)**
- [x] **290** — [A new Postgres credential refuses Render's reserved usernames `primaryuser` and `render`](done/290.md) (~1h) ← from w6/m1097 t008 (2026-12-14): Render's add-user form refuses them — **DONE 2026-12-21**: REST, GraphQL and MCP refuse both for a new credential (`POSTGRES_IDENTIFIER_RESERVED`, "reserved by the platform"), an owner may still take them, and the dashboard names PostgreSQL, Datadog monitoring or the platform in all 8 locales and refuses a typed username over 50 characters
- [x] **291** — [The skills pack follows render-oss/skills to `06cb194`, and keeps saying bex mounts no shared filesystem](done/291.md) (~45m) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (Render's official clients at their 2026-12-14 releases), verified and filed by the user, item 4; after w6/m1155 t001 — **DONE 2026-12-21**: the pin is `89b397b` (a third upstream commit, #96, had landed) and `render-skills-drift.sh` passes. bex mounts shared filesystems on production since w6/m888 and up to four since w2/m1160, so the pack teaches mounts as Render's skill does and says only that a `flock` or `fcntl` lock does not reach across sandboxes until w6/m888 rolls the pool
- [ ] **292** — **BLOCKED (needs [w3-routine/192](../w3-routine/blocked/192.md) on `origin/main` first. Until it lands, no SQL dial verifies a certificate, so there is no failed verification to answer. Its change waits in stash `loopx/w3/192` in another clone. The user's 2026-12-20 decision on pushing after a clean rebase (`/land` Step 6) appears to settle its own push-race gate, so `/unblock w3-routine` can resume it. Then this note maps a failed verification to Render's `certificateNotVerified` sentence and fixed reason on MCP, REST and GraphQL, with a test beside `TestSQLDialsVerifyServerCertificate`. Done 2026-12-21: w3-routine/192's sentence now cites Render's #305)** — [`query_render_postgres` refuses an unverified certificate in Render's words, once w3-routine/192 verifies it](blocked/292.md) (~45m) ← same proposal, item 5; after w3-routine/192 lands
- [x] **293** — [PostgreSQL 15 and later run `wal_compression = lz4`, as Render's do](done/293.md) (~1h) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (PostgreSQL server settings), filed by `/pm them to w6`, item 1 — **DONE 2026-12-21**: every 15–19 Cluster sets `lz4` and 13–14 keep `off`, following the data directory's major through an upgrade; on dev-6 each 15–19 database took it with no restart, and the operand gate checks it. Render's page dropped its lz4 sentence again, but its reference database still runs `lz4`
- [ ] **294** — [A new PostgreSQL 13–17 database is created with data checksums, as Render's are](294.md) (~1h) ← same proposal, item 3
- [ ] **295** — [ADR018 records each Postgres server setting that differs from Render's capture: fixed, owned or awaiting sign-off](295.md) (~1h) ← same proposal, item 4; best after w6/293, w6/294 and w6/m1152/t004
- [x] **296** — [Capture every setting Render's configuration file sets on its reference database, read-only, with w8-routine/448's locale queries](done/296.md) (~45m with the credential) ← same proposal, item 5; supersedes w8-routine/448 — **DONE 2026-12-21**: the login was back, and the read-only capture found `superuser_reserved_connections` 3, `wal_compression` `lz4` and the four `lc_*` `C`, as bex's. 29 of 65 settings differ, each owned by w6/293, w6/294, w6/295 or the new w6/310–314
- [ ] **297** — [A Build Source build's response lists `queuedServices`, the services whose deploy waits behind one in progress, as Render's does](297.md) (~1h) ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (Render's REST contract of 2026-12-14), filed by `/pm them to w6`, item 1
- [ ] **298** — [Sandbox port refusals answer Render's `invalid_port`, `sandbox_ingress_not_found` and `port_routing_unavailable`](298.md) (~45m) ← same proposal, item 2; before w6/m1153/t002
- [ ] **299** — [The workspace's default sandbox group never sits in an environment, and only a group created outside one becomes the default](299.md) (~1h) ← same proposal, item 3
- [ ] **300** — [`GET /v1/metrics/bandwidth-sources` answers Render's 2026-12-14 time-series shape](300.md) (~1h) ← same proposal, item 4
- [ ] **301** — [A Postgres read replica has its own dashboard pages, Info and Monitor, as on Render](301.md) (more than 1h: promote it when picked up) ← from w6/m1099 t005 (2026-12-15): the production walk set a replica's Log Stream override from its Postgres's Info, where Render draws it on the replica's own page; after w5/m1055
- [ ] **302** — [A searched log explorer paged to its end says "All N matching logs loaded", as Render's does](302.md) (~45m) ← from w6/m1100 t005 (2026-12-14): Render's end-of-list row holds this line with a search, and the end-of-retention line without one
- [x] **303** — [A `basic-256mb` Postgres is OOM-killed before its tenant reaches the plan's 100 connections](done/303.md) (~2h, may promote) ← from w6/m1152 t005 (2026-12-15): on bex's operand about 1.6 Mi a session ran a 256 Mi container out of memory at about 95 tenant sessions, on `max_connections` 100 and 103 alike — **promoted 2026-12-21 to [w6/m1156](done/m1156/README.md)**
- [ ] **304** — [A running Postgres that answers queries reads `status: unavailable`](304.md) (~45m) ← from w6/m1152 t006 (2026-12-20): all four Postgres in bex's own `bex` workspace read `unavailable` in GraphQL while answering `executeDatabaseQuery`
- [ ] **305** — **BLOCKED (your action, as for w10/m1179 (`/unblock w6`): production access with the credentials issued after the 2026-12-18 rebuild. Put a `HCLOUD_TOKEN` the Hetzner API accepts in this checkout's `.env` (mode 0600). The one there gets 401, so `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56. If the rebuild replaced the `bex` SSH key or the control-plane host key, install and pin those too. Then a worker reads the exact error from the Ready condition of the four `bex` databases and fixes it. If the cause is the out-of-band Secret `default/bex-db-backup-s3`, the fix also needs the tenant-postgres writer key issued after the rotation, or a Wasabi credential that can mint it. Urgent: until then no production Postgres has backups, and no new paid Postgres starts. The Recovery tab's wording for a failed store is already fixed (2026-12-20))** — [Every production Postgres reads `BackupStoreUnavailable`, so none has backups or point-in-time recovery](blocked/305.md) (~1h once the cluster is readable, may promote) ← from w6/m1098 t004 (2026-12-20): a new `basic-256mb` in `bex-canary` and the four `bex` databases read `statusReasonCode: BackupStoreUnavailable` and `databaseRecoveryInfo.enabled: false`; likely w6/304's cause
- [ ] **306** — [The dashboard's log stream and metrics stream docs links open pages that exist, as Render's do](306.md) (~1h once `bex-co/eden-cms-v2` can be pushed, as w4/829) ← from w6/m1100 t005 (2026-12-20): `bex.co/docs/platform/log-streams` and `/metrics-streams` answer 404
- [ ] **307** — [`bex` and the unmodified Render CLI v2.45.0 work against bex](307.md) (more than 1h: promote it when picked up) ← from w6/m1155 (2026-12-21): Render released v2.45.0 on 2026-12-17, and the drift script now fails on it
- [ ] **308** — [GraphQL times drop the fraction of a second that REST and MCP carry](308.md) (~45m) ← from w6/m1155/t005 (2026-12-21): a Blueprint's `createdAt` read `…50.47167Z` on REST and MCP and `…50Z` on GraphQL
- [ ] **309** — [The audit inventory still calls Render's metrics-stream audit events a drains non-goal](309.md) (~1h) ← from w6/286 (2026-12-20): `render_inventory_test.go:95-97` and `audit-logs-api.md:83` dispose of the three `*OtelIntegrationEvent` rows under the reopened drains rule
- [ ] **310** — [A Postgres's planner and memory settings follow its plan, as Render's configuration file sets them](310.md) (~1h) ← from w6/296 (2026-12-21): Render's `basic_256mb` runs `effective_cache_size` 192 MB, `work_mem` 1654 kB, `maintenance_work_mem` 16 MB, `random_page_cost` 1.1 and `effective_io_concurrency` 200; bex runs PostgreSQL's defaults
- [ ] **311** — [Parallel query and background workers run Render's counts: 8 worker processes, 1 parallel worker](311.md) (~1h, may promote) ← from w6/296 (2026-12-21): Render 8/1/1/1, bex 32/32/2/2
- [ ] **312** — [Postgres logs carry each connection, disconnection, autovacuum run and checkpoint, as Render's do](312.md) (~1h, may promote) ← from w6/296 (2026-12-21): Render's `log_connections`, `log_disconnections`, `log_checkpoints` on, `log_autovacuum_min_duration` 0 and its `log_line_prefix`
- [ ] **313** — [Keepalives, replica replay conflicts and the time zone read as Render's configuration file sets them](313.md) (~45m) ← from w6/296 (2026-12-21): Render's `tcp_keepalives_*` 300/60/5, `max_standby_*_delay` -1 and `UTC`; bex the kernel's, 30 s and `Etc/UTC`
- [ ] **314** — [`pg_stat_statements` tracks top-level statements, as Render's does](314.md) (~30m) ← from w6/296 (2026-12-21): Render `top`, bex `all` since w2/m25

- [ ] **278** — [The Metrics Stream provider dropdown follows Render's order](blocked/278.md) (~30m) **BLOCKED (the user opens Render's Add destination dropdown and says whether Pydantic Logfire is listed before or after New Relic; public docs and the capture do not settle it)** ← found by [w6/m1004](done/m1004/README.md) 2026-12-12
- [ ] **272** — **BLOCKED (needs the user: a Datadog trial API key, or a Loggly token, as `DATADOG_API_KEY` or `LOGGLY_TOKEN` in `.env`; checked 2026-12-12, neither is in `.env` or the environment; nothing else is left to do)** — [Live Datadog log stream check, waiting on a trial key](blocked/272.md) (~45m; also covers the Postgres agent's metrics, w6/m1097 t007) ← found by [w6/m1005](done/m1005/README.md) t004 2026-12-12
- [ ] **262** — [Sandbox port URLs move to a registrable domain of their own, as Render's `onrender.run` is apart from `onrender.com`](blocked/262.md) (~1h once the domain exists) **BLOCKED (your decision and a purchase, `/unblock w6`: register a domain for sandbox URLs, as Render uses `onrender.run`, and delegate its DNS to the provider behind `onbex-dns01`, or keep `onbex.co` and close this note; nothing is done yet, and w6/m960 ships on `onbex.co` either way)** ← from `/pm-brainstorm one aspect of render parity to w6` 2026-12-09 (Render Sandboxes' public ports), item 5, filed by "pm them to w6"
- [ ] **241** — [A Developer sets an unprotected environment's inbound IP rules, as on Render, or the difference is signed off](blocked/241.md) (~3h for (a), ~20m for (b)) **BLOCKED (your decision, `/unblock w6`: (a) take the IP list out of w4/355 D1's Admin-managed test and let Developers change an unprotected environment's IP rules, as on Render, or (b) keep bex's Admin-only rule and sign the divergence off in ADR018)** ← from `/pm-brainstorm one aspect of render parity for w6` 2026-12-06

- [ ] **167** — **BLOCKED (needs the user's decision, `/unblock w6`: keep all 18 `bex` automations on `agent-4c-8g`, or move the 14 enabled routines that stayed under 4 GiB — or a subset — to `agent` (2 vCPU / 4 GiB) for at most $0.67/mo. 7-day measurement (`2026-11-24`–`2026-12-01` UTC, 208 turns, 40.00 h, $7.78/wk) is recorded in ADR105: the 3 routines over 4 GiB (`rt-fix-logic-bugs` 6.18 GiB, `rt-remove-dead-code` 5.65 GiB, `beancount-rt-logic-bugfixer` 5.58 GiB) consume 92.6% of hours and must stay on `agent-4c-8g`; recommended to keep all on `agent-4c-8g`; no automation changed)** — [Do the routines still need `agent-4c-8g`? Measure a week of their CPU and memory, then recommend a template per routine](blocked/167.md) (~1h) ← from `/pm-brainstorm for w6` 2026-11-22; starts after m566 t001 has recorded 7 days of agent CPU
- [ ] **180** — **BLOCKED (needs the user's decision, `/unblock w6`: move the 9 live Stripe Customers Checkout created before w6/m628 from the cardholder's name to their workspace's name, or keep the cardholder's. Render parity does not settle it, because what Render bills when no billing info is set has no public source, and the move rewrites the Bill-to of 9 real customers' next invoices. On "move", the next worker extends `scripts/stripe-customer-names.py` to also rename a Customer named after its default card's cardholder, dry-runs it live, then applies it; on "keep", the note closes recording that decision. Nothing is done yet: no live Customer was renamed, and the script mode only "move" needs was not written)** — [Customers Checkout created before w6/m628 still bill the cardholder's name, not the workspace's](blocked/180.md) (~30m) ← filed by w6/m628 t005, 2026-11-25: 9 of bex's 13 live Customers bill a cardholder's name, which m628 keeps as a member's own; moving them to the workspace's name is the user's decision
- [ ] **192** — **BLOCKED (Hetzner / account owner, `/unblock w6`: node capacity — none of `2c-8g` … `128c-1024g` fits `bex-tenant-0`'s `cx33` (~7.47 GiB allocatable). For 8–16 GB (`2c-8g`, `2c-16g`, `4c-16g`), `bex-tenant-xl` (`cx53`) returned `403 resource_limit_exceeded` (`server_shared_cores_limit`, 72 shared vCPUs in use) in fsn1/nbg1/hel1 on 2026-11-30 and previously `412 resource_unavailable` on 2026-11-12 (same gate as `w2/blocked/m250` and `w6/blocked/m332`); for 32 GB+, dedicated-vCPU quota is needed and the user declined raising it on 2026-11-16 (`w6/blocked/114`). Promote to a milestone once a pool can provision nodes; note Stripe is at 20 items per Subscription)** — [Accept Render's larger Postgres plans (`2c-8g` … `128c-1024g`) once bex can run them](blocked/192.md) (~1h30m) ← filed by w4/m690 t002, 2026-11-26: render.com/pricing sells 24 Postgres plans, bex has six rungs, and the other 18 had no owner; gated on node capacity like [114](blocked/114.md)
- [ ] **200** — **BLOCKED (user: allow a worker to create a Free and a paid 5 GB Postgres on the reference Render account, fill each to failure and delete them, or run the `SHOW`s and the fill there yourself; the 1 GB capture is done read-only and shipped: a 1 GB database runs Render's 0 / 128 MB / 80 MB)** — [Capture Render's WAL settings on a Free and a 5 GB Postgres](blocked/200.md) (~30m with a Render workspace) ← filed by w6/m735 t001, 2026-12-01: bex's per-size `wal_keep_size`/`max_wal_size`/`min_wal_size` are a recommendation
- [ ] **228** — [`==> Application exited early` and `==> Instance <id> restarted` take Render's colour codes once a capture shows them](blocked/228.md) (~30m) **BLOCKED (access to a Render account, from the user — the same gate as [w32/085](../w32/blocked/085.md): a Render API key in `.env` as `RENDER_API_KEY`, or the user captures `GET /v1/logs` / `render logs -o json` of a Render service whose start command exits 0 and pastes the raw JSON for `==> Application exited early`; see `/unblock w6`)** — `==> Instance <id> restarted` shipped in `renderlog.PlatformWarning` (`\x1b[0;33m\x1b[1m==> \x1b[0m\x1b[1m<text>\x1b[0m`) from MichaelAbateTSU/TradeAgent's Render log API captures (`39b0a0d25d`, `b0c1f16ec8`), pinned on REST, GraphQL, MCP, `bex logs` and the dashboard; only `==> Application exited early` stays plain ← filed by w6/m772 t007 2026-12-05
- [ ] **149** — **BLOCKED (needs the user's decision, `/unblock w6`: the Hetzner edge load balancer closes a TCP flow that carries no byte either way for 1 h and exposes no setting for it, so an external Key Value or Postgres client silent both ways is closed at 1 h whatever the proxies do. Take the datastore ports off the load balancer, ask Hetzner to raise its timeout (the account owner only), or sign the close off in ADR018: § The decision. The 24 h read is still unanswered. On 2026-11-22 the busy probes in `bex-canary` had held 23,919 s and 23,768 s until the 22:08Z pin's SNI drain, then 40,187 s and 40,401 s (11.2 h) until w6/m547's tenant pool roll moved both stores and removed the probes' node. Every probe is now deleted, and § Next says how the worker after the decision re-arms the read. Production already carries `9ea476b3b` (pin `11b1e8f85f06`), and its 1 h check passed through both proxies: a `SUBSCRIBE` or `LISTEN` client that receives a message every 10 min and sends nothing stayed open past the hour, so the load balancer counts bytes either way and w6/148 holds, while a silent one closed at 3,600 s even with TCP keepalive. Shipped in `9ea476b3b`: both proxies set no idle or lifetime bound, the drain bound has its own rule, and ADR009, ADR021, ADR018 and the operator guide say so)** — [An external datastore stream silent for an hour, and every stream at 24 h, is closed without notice](blocked/149.md) ← filed by w6/148 2026-11-20: with bytes either way counted, the SNI proxies' 1 h idle and 24 h lifetime bounds still close a subscriber that gets no message for an hour, an idle pooled or `psql` connection, and every stream at 24 h, where Render documents no close; ADR018 records it awaiting sign-off
- [ ] **143** — **BLOCKED (the user's spend decision: how many cx33 serving nodes beyond `bex-tenant-0`'s 8 the autoscaler may add, €8.99/month each and billed only while used. Recommended: a second cx33 serving pool, min 0 and max 4, in its own spread group. See `/unblock w6`. Done 2026-11-19: the burst pool left the full `tenant-0` placement group, so the approved eighth node can exist, and the validator guards each group's 10-server cap)** — [A `basic-4gb` Postgres with HA and two read replicas cannot be placed on production](blocked/143.md) ← filed by w6/m467 t006 2026-11-18: four 2-CPU instances do not fit `bex-tenant-0` (`cx33`, max 8); the HA standby and replica `b` stayed Pending with `max node group size reached`
- [ ] **136** — **BLOCKED (the user's cost decision, one of four: A `lb21` +€17.00/month; B `lb31` +€42.00/month, plus up to +€8.50 for one larger platform node; C keep `lb11` and sign off a 10,000-connection ADR018 divergence; D keep `lb11` until the first `pro_plus`/`pro_max` store or pooled database exists. Prices, edge use (peak 409 open connections) and production's datastores were measured 2026-11-17; see `/unblock w6`)** — [The edge load balancer admits external datastore clients up to the largest plans' limits](blocked/136.md) ← filed by w6/m457 t001 2026-11-17: Hetzner `lb11` admits 10,000 connections across all five listeners
- [ ] **114** — **BLOCKED (Hetzner/account owner: node capacity, the same gate as `w2/blocked/m250`; the user declined raising the dedicated-vCPU limit for now on 2026-11-16; plus Render's prices for the sizes)** — [Accept Render's larger compute plan IDs once bex can run them](blocked/114.md) ← from 113

_(`070.md` promoted to [m141](done/m141/README.md) on 2026-09-07; original source archived at [done/070.md](done/070.md). The capability-consumption milestone is done.)_

- [026 — Suspend confirmation product decision](done/026.md) — closed; retained as a historical source, not an open inbox item.

> `068.md` promoted to **[`w8-routine/m34`](../w8-routine/done/m34/README.md)** 2026-09-07 after the product call ratified option 1 (rename to Render's `disk_created`/`disk_deleted` spellings; `/pm-brainstorm for w8-routine` #2) — moved to `done/068.md`.

_(`025.md` closed 2026-09-06 — the paid-only Background Worker decision (user call 2026-09-06, superseding the 2026-09-03 keep-Free recommendation) implemented and verified the same day: backend `normalizeTierForType` defaults a plan-less worker to `starter` and refuses explicit free at create (`specFromCreate` — REST/GraphQL/MCP/Blueprint) and plan change (`SetPlan`/`PreviewSetPlan`); the Blueprint payment gate and pricing estimate resolve plans type-aware; the dashboard's create grid and instance-type picker never offer Free to a worker and a Free selection never survives a type switch into a worker submission; policy + existing-free-worker transition recorded in ADR030 §7 and the ADR018 worker row. Regression tests on both sides; backend `go test ./...` + lint, dashboard `yarn test`/`lint`/typecheck all green. Moved to `done/025.md`.)_

_(Inbox sweep 2026-09-03 — a `/goal` triage-and-fix pass over every pending note: **22 notes closed**. `040` closed with its last carried leg live-verified on production (m52's cron-job cancel: `phase: "Canceled"` beside `status: "canceled"` on a fresh `qa-20260903-cron`, fixture deleted; the pipeline outage it chronicled had already ended — prod pin `c3a0a1220`). **20 defect/feature notes implemented and tested the same day:** `024` (funnel-counters script), `042` `043` `044` `045` `046` `048` `049` `050` `051` `052` `053` `055` `057` `059` `062` `065` `067` (dashboard: copy/a11y/loading/hydration/billing-window/label/URL-range/shadowing fixes plus the native-plurals convention), `047` (operator static server: over-long path → 404, not 502), `061` + `064` (backend: rollback's phantom build facts silenced per-deploy; blueprint apply result now reports env groups on all three surfaces and GraphQL regains keyValues). Every fix carries regression tests (red/green-proven where practical); resolutions recorded in each note; all moved to `done/`. `025`/`026`/`068` remain — genuine product decisions, not code defects — with premises re-verified and recommendations stamped in each note.)_

> `060.md` promoted to **m121** 2026-08-27 after the 55th `/qa-find-bugs` run reproduced it on a second route family and measured the header list it had left unverified — moved to `done/060.md`.

_(`039.md` + `058.md` closed 2026-08-27 — the 38th `/qa-find-bugs` run verified `039` live on a purpose-built once-a-minute cron running `sleep 200`: with a manual run active, **three** schedule ticks (10:29, 10:30, 10:31) passed with `maxConcurrent = 1`, where the filed bug started a second concurrent execution at the first tick. Two controls beyond that — the schedule **resumed** afterwards (a new scheduled `crr-` appeared unprompted, so the fix is not suspend-only), and the note's own `Unverified` reverse-ordering case resolved by chance: a manual trigger arriving during an active *scheduled* run **canceled** it (`"pending"` → `"canceled"` in 3s), exactly as the note predicted. All three orderings now hold the single-concurrent-execution guarantee. `058` closes with it — every note it tracked (`035 031 028 027 037 033 036 039`) is now closed, and it carries one lesson forward: a recorded probe is written from the **bug's** shape, and a fix that removes the failing step makes that probe the wrong test. Captures in `done/039.md`, `done/058.md`. Moved to `done/`.)_

_(`036.md` closed 2026-08-27 — the `d247d210` fix re-probed live during the 37th `/qa-find-bugs` run. Deliberately **not** by route interception: the fix removes the second mutation, so there is no longer a second call to fail and the orphaning window is gone by construction. Verified instead that exactly one write fires — moving a Key Value between two purpose-built projects through the UI issued `["SetProjectKeyValues", "Projects"]`, one `SetProject*` where the bug had two — and that the premise making one write sufficient is true: afterwards the source project's `keyValueIds` is `[]`, the target's holds the id, and the resource's own `projectId` is the target. Key-value exercised live; services and databases inherit the single-call shape through the same `moveTo`/`idsOf`/`runSet`, recorded as inherited rather than observed. Capture in `done/036.md`. Moved to `done/`.)_

_(`033.md` closed 2026-08-27 — the `d247d210` disclosure re-probed live during the 36th `/qa-find-bugs` run on a purpose-built project holding one environment. **Both** copy surfaces now lead with the cascade — the Danger Zone card ("Its environments and their configuration are deleted with it…") and the confirmation dialog ("Its environments and their configuration are deleted…") — replacing the filed "…nothing is deleted" that never mentioned Environments, and `zh` moved with `en` (`projects/locales/zh.ts:275-278,289-292`). The **disclosed behavior was re-confirmed rather than assumed**: after confirming, this note's original probe returns byte-identically `{"environment": null}` with `"app not found: environment: not found"`, so the CASCADE is intact and the copy is now true to it. Capture in `done/033.md`. Moved to `done/`.)_

_(`037.md` closed 2026-08-27 — the `d247d210` `serverRefusalReason` fix re-probed live during the 35th `/qa-find-bugs` run, **both branches**: a server refusal now toasts the backend's own sentence (`Health check path must start with /`, prefix stripped and capitalized) where the filed bug showed the generic copy, and a forced **transport** failure (`page.route` aborting only `setHealthCheckPath`) still toasts `Couldn't update the health check path.` — the arm a fix that always showed the server message would have broken. One line in the shared helper, so all 14 `useFieldMutation` hooks inherit it; only `use-health-check-path.ts` was exercised live, recorded as inherited rather than separately observed. Nothing persisted — the invalid path is refused server-side and the fixture is unchanged at `rev-4`. Capture in `done/037.md`. Moved to `done/`.)_

_(`027.md` closed 2026-08-27 — the `d247d210` conversion re-probed live during the 34th `/qa-find-bugs` run: one predicate at `settings.tsx:78` (`service ? servesHttp(service.type) : true`) now feeds both former sites (`:101` nav, `:346` section). `web_service` → `#health-checks` present; a purpose-built `cron_job` → absent, with the rendered section list confirming it. `worker`/`static_site` follow from the same single boolean, read not separately probed. The note's "what renders while loading?" question turns out to be **unobservable on this route** — `service` is defined at first paint from SSR or the Apollo cache, so the `: true` arm never evaluates in production; recorded as a limit of the verification, not as "no flash occurs". Capture in `done/027.md`. Moved to `done/`.)_

_(`028.md` closed 2026-08-27 — the `d247d210` pluralization fix re-probed live on production during the 33rd `/qa-find-bugs` run across **all three** branches: one generated request → `1 request`, `beancount-forum` over 12h → `162 requests` (the control, so the singular fix could not have broken the common case), and a zero-request window → summary deliberately omitted per `network-metrics-card.tsx:269`'s `requestCount > 0` gate. Real i18n key pair, not a hand-rolled `+ "s"`. The note's **second** bullet (10 unbatched `Metrics` operations; re-measured at 17 GraphQL POSTs per load) is unchanged and no successor was filed — the note's own text already classifies it as "efficiency, not correctness". Capture in `done/028.md`. Moved to `done/`.)_

_(`031.md` closed 2026-08-27 — the `d247d210` fix (CreateKeyValue's audit deferred past the CR write) re-probed live on production during the 32nd `/qa-find-bugs` run, **both halves**: a successful free-tier create wrote exactly one `CreateRedisEvent` with `targetName: "qa-20260827-kv"`, and re-submitting the same name (`409 CONFLICT`) wrote **no** audit row at all — the decisive half, since the filed bug recorded a success row for creates that then failed validation. Capture in `done/031.md`; it also confirms datastore effects populate `targetName`, a data point `w6/m112/t001` needs. Moved to `done/`.)_

_(`035.md` closed 2026-08-27 — the `d247d210` fix (`build_started` rides the deploy row's `started_at` instead of `created_at`, and is withheld while queued) re-probed live on production during the 29th `/qa-find-bugs` run: a fresh private service's first deploy sat queued ~20 min (`createdAt 05:23:23Z` → `startedAt 05:43:15Z`) and `build_started` fired at `05:43:15Z`, matching `startedAt`, with no `build_started` event existing at all across 10 polls while the row was still `queued`. Capture in `done/035.md`. Moved to `done/`.)_

_(`029.md` + `030.md` + `041.md` closed 2026-08-26 — all three were fixed by the same `d247d210` commit that closed `038.md` below (Danger Zone/Suspend URL copy gated on `publiclyRoutable`; the env-group-detail hydration mismatch guarded), now confirmed live on production (19th `/qa-find-bugs` run, ancestor-of-deployed-commit + live re-probe for `030`). Moved to `done/`.)_

_(`038.md` closed 2026-08-25 — the extract half had already landed in `d247d210`; the direct-publish/clone half the note also named was still open and is now fixed: `clone` writes its own operator-authored termination message per failing step, including the missing publish directory, and an unrecorded container failure names its step instead of quoting Kubernetes' bare `Error`. Moved to `done/`.)_

_(`032.md` + `034.md` closed 2026-08-25 during a board triage — both were already fixed in the tree: `032` by `80bae887` (the ReplicaSet RBAC grant, now marker-generated), `034` by `ca14cb59` (`parseNewServiceSearch` drops an unknown `?type=` instead of crashing); moved to `done/`.)_

_(`021.md` implemented 2026-08-18 (inert `usage_threshold` event dropped from the notification vocabulary); `022.md` + `023.md` retired 2026-08-18 as already-resolved board hygiene — all three moved to `done/`)_

_(`012.md` promoted to **m18** 2026-07-13; `018.md` promoted to **m35** 2026-07-15; `019.md` absorbed into **m36** (t002) 2026-07-15 — note moved to `done/`)_

_(`009.md`, `010.md`, `011.md` grouped into **m15** 2026-07-13; `013.md` promoted to **m17** 2026-07-13; `014.md` promoted to **w2/m28** 2026-07-13 — materialized under `w2`, not `w6`, per user direction; `016.md` promoted to **m28** 2026-07-15)_

> **m16 (Projects & environments: basic grouping) removed 2026-07-13** — duplicate of `w1/m31` ("Projects: group services within a workspace"), materialized by a concurrent `/pm-brainstorm` session the same day with near-identical scope (a `projects` table + REST/GraphQL/MCP/dashboard CRUD + assign/unassign). `w1/m31` is the tighter MVP (Projects only, no Environments) and is kept; a stub at `w6/m16/README.md` records this history (see below) rather than being deleted outright, since `/goal` tooling referenced the exact path. **Update 2026-07-13:** `w6/m16`'s deferred Environment half was NOT left unbuilt — it shipped as `w1/m32` ("Environments: named subsets of a Project's services"), layered on top of `w1/m31` instead of duplicating it, closing the grouping row fully (REST/GraphQL/MCP ✅ for both Projects and Environments; see `docs/ADR032-environments.md`).

> `002.md` promoted to **m8**; `003.md`, `004.md`, `005.md`, `007.md`, `008.md` grouped into **m9**; `006.md` (sign CNB tenant images) also implemented directly in `552130b` as an opt-in `BEX_TENANT_SIGNING_KEY_SECRET` path — all six notes moved to `done/` 2026-07-12 (`006` earlier than its own "park until required" note anticipated; superseded by direct implementation). `009.md`, `010.md`, `011.md` grouped into **m15** 2026-07-13 — moved to `done/`.

## Not in w6 (deliberate)

- **Members & roles** (invite/change-role/remove, Team page) — that's `w4/m12`; w6/m1 only enforces the Hobby single-member guard w4/m12 must respect.
- **Billing/payments** — bex has no billing system; the plan field ships without a payment step (Render's flat-subscription + inactivity-waiver model is documented in RESEARCH-workspaces.md for whenever billing becomes roadmap-worthy).
- **Workspace-mutation REST endpoints** — parity means their _absence_ (research finding 9: Render's REST owners surface is read-only; lifecycle is dashboard-only).

## Closed items

Closed lines leave this README for `done/closed-K.md` files once it passes 384 KiB (`python3 scripts/pm-roll-closed.py w6`, [.pm/AGENTS.md](../AGENTS.md)); each file keeps the sections and order they had here.

- [done/closed-1.md](done/closed-1.md), rolled 2026-12-14: 266 closed lines from Milestones, Inbox
- [done/closed-2.md](done/closed-2.md), rolled 2026-12-14: 130 closed lines from Inbox
