# w4 · m116 — CLI hunt sweep 1: psql trust, KV publish, one-off jobs, resume path

**Worker:** worker4 **Goal:** every CLI journey the 2026-09-17 hunt proved broken works end to end from a stock `bex` install **Status:** done 2026-10-29 — bullet 1 held live on the released `bex-cli/v0.3.3` (stock `bex psql` with no local CA trusts the server); bullets 2–6 held 2026-10-04.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- | --- |
| t001 | Make `bex psql`/`pgcli` connect without manual CA provisioning | 60m | — | — **DONE** |
| t002 | Let a private Key Value become public after create | 90m | — | — **DONE** |
| t003 | Gate one-off jobs (off-roadmap per DO_NOT_DO) and surface why they fail | 60m | — | — **DONE** (2026-10-02, gated with named 410; implemented locally, awaits /land) |
| t004 | Resume must restore the Postgres data path, not just the status | 60m | — | — **DONE** (closed not-reproduced 2026-09-21; cause owned by `w9/m164`) |
| t005 | Device login asks for the password twice; refresh the e2e helper | 45m | — | — **DONE** (2026-10-03, second entry evidenced as Kratos’s OAuth2 refresh; helper green live) |
| t006 | Empty CLI lists print `[]`, not `null` | 30m | — | — **DONE** |
| t007 | Render parity across the touched surfaces | 45m | t001–t006 | — **DONE** |
| t008 | Simplify the code this milestone changed | 30m | t007 | — **DONE** |
| t009 | Test coverage for the shipped behavior | 45m | t007 | — **DONE** |
| t010 | Closeout — **DONE** | 30m | t009 | live: bullets 2–6 held 2026-10-04; bullet 1 held 2026-10-29 on released `bex-cli/v0.3.3` |

## Definition of done

- On a machine with no `~/.postgresql/root.crt` and no `PGSSLROOTCERT`, `bex psql <new-free-pg> -c 'SELECT 1'` exits 0 and returns the probe row (exact mechanism per t001's decision: launcher CA provisioning or a public-CA edge — never a TLS downgrade).
- A free KV created private, then `bex keyvalues update <id> --ip-allow-list cidr=<caller>/32,description=qa` (or the explicit-publish equivalent t002 ships): `connection-info` carries an external `rediss://` string, `cliCommand` targets it, and `bex kv-cli <id> -- PING` answers `PONG` from outside the cluster.
- `bex jobs create <live-free-web> --start-command 'echo <marker>'` either reaches `succeeded` (marker in the job's logs) or is refused with a named error — never a bare `failed` with no reason. The DO_NOT_DO one-off-jobs tension is resolved on the record (fix or gate, with the file updated if the surface stays).
- Suspend then resume a free Postgres: once status reads `available`, `bex psql -c 'SELECT 1'` succeeds within 5 minutes; until the data path is up the status must not claim `available`.
- A fresh `bex login` device approval completes with a single password entry (or the second entry is proven required and the reason is documented); `scripts/ops/render-cli-auth-browser.cjs` drives the current `/auth/device` page end to end.
- `bex ea sandboxes list` and `bex workflows list` on an empty workspace print the Render-matching empty shape t006 establishes.

## Source + Goal linkage

- **Source:** live `/qa-find-bugs-cli` infinite loop, sweep 1, 2026-09-17 (~06:30–07:05 UTC). Workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), fixtures `qa-20260917-9ecd0a-*` (2 web, 1 static, 1 cron, 1 pg, 1 kv — all created and deleted in-sweep; baseline of 1 pre-existing sample service restored and verified). Installed `bex v0.2.1` (compatible with Render CLI v2.27.0, pin `a764810a7682`) plus a HEAD checkout build at `5d8bcc896` where a release-vs-HEAD comparison was needed. Human device-flow OAuth (granular `bex.read/write/sensitive`), never a machine token. Sanitized repro commands and redacted responses are inline in each task; no gitignored transcript carries evidence.
- **Goal linkage:** bex is the open-source Render alternative (ADR008); the pinned Render CLI is the wire-contract oracle, and every failed journey below is a place a Render user pointing `bex` at bex-api hits a wall Render does not have. Governing docs: ADR006 (bex-api surfaces), ADR009 (Postgres), ADR021 (Key Value), ADR012 (auth), ADR018 (parity ledger).
- **Expected outcome:** `bex psql`, `bex kv-cli`, `keyvalues update`, `jobs create`, datastore suspend/resume, and device login all complete from a stock install against production, and the empty-list wire shape matches Render.
- **Why now:** four of the six findings are regressions against previously green evidence (the Jul-18 psql supplement, the Jul-18 kv-cli acceptance, the `w7/m45` update tests, the checklist `[x]` rows); the longer the drift, the more users script around the breakage. The Render-parity closing task applies (REST/GraphQL/MCP/CLI surfaces all move).

## Outcome (2026-09-20) — four of six findings shipped, three gates left

### Shipped

**t001 — `bex psql`/`pgcli` provision their own TLS trust.** A new `lego/cli/internal/pgtrust` package intercepts the `psql`/`pgcli` invocations in the launcher (`lego/cli/main.go:62-67`), in the same interception class as the existing root `--version` path, resolving the target through cobra's own `RootCmd.Find` so it cannot drift from the upstream command tree. It reads the database's `serverCaCertificate` (the w4/m95 field) over the upstream authenticated client, writes it to a 0600 temp file, and sets `PGSSLROOTCERT` for the child — removing the file after the delegated command exits. TLS is never downgraded and no connection string is rewritten. An explicit user choice always wins (a set `PGSSLROOTCERT`, or an existing `~/.postgresql/root.crt`); a 503 "no CA yet" becomes a named refusal naming the tool, the database and `verify-full` instead of an opaque psql failure; an internal-only database and an unmodified upstream `render` binary are both untouched. `scripts/psql-compat-verify.sh`'s stale `sslmode == require` precondition now asserts `verify-full` plus a certificate-not-key CA and exports it for the unmodified binary it drives.

**t002 — a private Key Value can be published.** `KeyValuePatch.apply` wrote `spec.ipAllowList` and never `spec.public`, and the dedicated `PUT .../ip-allow-list` route wrote the CR itself, so a store born private could never become public on any surface: the update returned 200, the CIDR round-tripped, and `bex kv-cli` kept dialing the unroutable in-cluster `.svc` host. A nonempty allowlist on update now publishes — Render's own enabling event, which bex honored at create only — and every entry point converges on the one `apply` (the PUT route now delegates to `UpdateKeyValue`). The rule is deliberately one-way: clearing the allowlist opens the endpoint to all source IPs (Render's empty list means "open", not "off") and must not tear down an endpoint running clients are using, so withdrawing is an explicit act through the new `public` field on PATCH, `setKeyValuePublic`, or `update_key_value(public:false)`. Managed Postgres gained the same explicit control (`setDatabasePublic`, `update_postgres(public:)`) — the acceptance criterion's "PG mirror" — but deliberately not the implicit allowlist rule, because a private Postgres is an explicit choice against a public default. ADR021 records both.

**t003 (half) — a job that cannot be submitted says so.** `bex jobs create` returned **201 carrying a job that was already `failed`**, ~12-16ms later, with no reason on REST, GraphQL or MCP: the Kubernetes refusal was logged server-side and dropped. `Create` now returns the refusal (`jobSubmitError`), naming the job id so the record is findable and carrying the k8s cause verbatim. An RBAC refusal maps to **Unavailable (503), not Forbidden** — the caller passed `AuthorizeApp`; it is bex-api that lacks the grant, and telling a caller they lack permission they hold would be a lie. The failed record still lands, so history survives.

**t006 — `null` where an array is declared, fixed at the one boundary.** Render's public OpenAPI declares every list response `{"type":"array"}` with no `nullable`. `core.WriteJSON` (`internal/core/http.go:234`) — the single REST serialization boundary, 127 call sites — now substitutes an empty slice for a nil one, with two deliberate exclusions where `null`/`""` would be the regression (`json.Marshaler` implementors such as `json.RawMessage`, and byte slices, which encode as base64 strings). Seven nested-field `null`s that sit _past_ that boundary were fixed at their own shared helpers: `core.AllowListCIDRs` (both datastores' `ip-allow-list` routes), agent-session capabilities, account deletion-preview, the unbound-store API-key list (also MCP `list_api_keys`), the datastore-log direct-pod fallback, git claim selections, and push notification-settings overrides — plus MCP `get_postgres_ip_allow_list`'s `entries`. GraphQL was already clean (graphql-go builds `make([]interface{}, 0, len)`; all 22 non-null list fields checked).

### Correction to the ticket's premise (t006)

**The two live repros were not bex-api bugs.** `GET /v1/workflows` has written the literal `[]` since it was stubbed (`api/server.go:1350`) and `GET /v1/sandboxes` has built `make([]SandboxEnvelope, 0, len(out))` since July (`sandbox/rest.go:80`, `b5700dc45`); both were re-verified through the real mux. The `null` comes from the **pinned upstream CLI**: `listSandboxesPage` returns a nil slice on an empty page (`render-oss/cli@a764810a7682 pkg/sandbox/repo.go:48-50`), `client.ListAll` accumulates into a nil slice, and `printJSON` marshals that to `null`. So `bex ea sandboxes list -o json` → `null` is exactly what `render` prints against render.com — bex **matches** Render here, and `.pm/DO_NOT_DO.md`'s "do not fork or vendor a CLI" forbids the only fix. DoD bullet 6 is therefore met in the only sense available; the real `null`s the finding led us to were the nine above.

### t007 — parity

| Behavior | REST | GraphQL | MCP | CLI | Dashboard | Render |
| --- | --- | --- | --- | --- | --- | --- |
| psql/pgcli TLS trust | connection-info `serverCaCertificate` (unchanged, w4/m95) | same field | n/a (no connection-info tool, by design) | launcher provisions `PGSSLROOTCERT` | CA download in Connections panel (w4/m95) | Render uses public-CA hosts; bex's private-CA + client provisioning is a recorded divergence (ADR009) |
| KV publish on allowlist write | PATCH + PUT `ip-allow-list` | `setKeyValueIpAllowList` | `update_key_value(ipAllowList:)` | `keyvalues update --ip-allow-list` | Networking panel allowlist editor | matches — rule-addition is Render's enabling event |
| KV/PG explicit publish | PATCH `public` | `setKeyValuePublic` / `setDatabasePublic` | `update_key_value/update_postgres(public:)` | not exposed (no upstream flag) | — (hint now names Networking) | bex extension; Render clients ignore the unknown key |
| Job submit refusal | 503 + cause (superseded 2026-10-02 by t003's gate: `410 ONE_OFF_JOBS_UNSUPPORTED`) | same error (`extensions.code`) | same error (code-prefixed) | surfaces the message | — | Render runs the job; bex refuses by name (off-roadmap) |
| Empty lists | `[]` everywhere | already `[]` | `[]` | upstream prints `null` (see above) | n/a | matches |

The dashboard's Key Value connection hint promised an "Enable public access" control that existed nowhere; it now names the control that actually publishes — adding an inbound IP rule under Networking. `docs/cli-compatibility-checklist.md`'s `psql`, `pgcli` and `keyvalues update` rows are re-graded with what shipped and explicitly marked not-yet-live-re-probed.

### t008 / t009

The simplify pass is folded into the shipped code rather than bolted on after: `SetIPAllowList` stopped writing the CR and now delegates to `UpdateKeyValue` (which is what removed the drift that caused this bug), and every `null` fix landed at a shared helper rather than per handler. New tests, each mutation-spot-checked by reverting its fix: `TestAllowListWritePublishesAPrivateStore` (5 entry points), `TestPublishIsOneWayUntilExplicitlyWithdrawn`, `TestPublishedStoreGetsAnExternalConnectionString` (the `cliCommand` the CLI actually runs), `TestSubmitRefusalIsReportedNotSwallowed` + `TestSubmitFailureClassIsUnavailableNotForbidden` (the pre-fix run reproduces the finding verbatim: `201 {"status":"failed"}`), `TestWriteJSONNilSliceSerializesAsEmptyArray` (12 subtests), `TestEmptyListRoutesSerializeAsJSONArray` (41 routes) plus `TestEmptyListRouteTableCoversEveryGETRoute` (a drift guard failing on any new unclassified GET route), and the `pgtrust` suites in `lego/cli` (unit, `httptest` bex-api, and an end-to-end launcher→stub-API→stub-`psql` walk).

**Green:** `lego/backend` `go test ./...` all packages + `golangci-lint` 0 issues; `lego/cli` `go test ./...` all 8 packages, `gofmt`/`go vet` clean; dashboard `yarn test` 3518 + `typecheck` + `lint`; `scripts/psql-compat-verify.test.sh` PASS against the real `render` binary, with `shellcheck`/`bash -n` clean. `make lint` from `lego/operator` still fails in the `lego/cli` module only — `lego/cli/go.mod` declares `go 1.27.0` against a local `go1.26.5` toolchain, a pre-existing environment mismatch.

## Blockers — what this needs from you

1. **t003 — resolved 2026-10-02 (triage): gate, do not grant. Implemented 2026-10-02 (locally, awaits /land):** `POST /v1/services/{id}/jobs`, GraphQL `createJob` and MCP `create_job` refuse after authorization with `410 ONE_OFF_JOBS_UNSUPPORTED` (new `core.ErrGone`/`NewGoneError`), writing no record and submitting no Job; list/get/cancel keep serving history; the dead submit path (`createK8sJob`, `jobSubmitError`, `PGStore.CreateJob`) is removed; checklist + ADR018 re-graded. DO_NOT_DO needed no amendment — its line already keeps one-off jobs excluded, which is now what the code does. Details in [done/t003.md](done/t003.md). One-off jobs stay off-roadmap per DO_NOT_DO (the pillar-5 re-open covers sandboxes only); the grant branch is struck and t003 is now implementable. Original note: `.pm/DO_NOT_DO.md` line 22 lists one-off jobs among the "still-excluded surfaces", but line 18 re-opened pillar 5 on 2026-07-27 without amending it, so the two readings genuinely conflict and the endpoint ships today with tests and `[x]` checklist rows. **Grant** means giving bex-api a minimal audited `batch/jobs` create in tenant namespaces (`deploy/gitops/base/bex-api-apps-rbac.yaml:52-54` is `get,list` only) and hardening the submitted pod; **gate** means refusing with a named 405/410, re-grading the checklist rows, and keeping `jobs list/cancel` for history. Either way the DO_NOT_DO line needs amending so it stops contradicting itself. The honest-failure half is already shipped, so nothing is silent while this waits.
2. ~~**t004 — one throwaway suspend/resume reproduction on production, or a local stack.**~~ **Cleared 2026-09-21 — no longer a blocker, and no reproduction is needed.** `w9/m164` identified the cause from the evidence already recorded here: the task's "Ruled out: allow-list intact (`162.224.81.143/32` still present)" line checked an **IPv4** `/32` while every failing probe named the **IPv6** server literal. `*.db.bex.co` publishes both A and AAAA, the dual-stack client connected over IPv6, and the SNI proxy correctly denied that unlisted source by closing the connection — which psql reports as `SSL error: unexpected eof`. On 2026-09-21 the premise was re-tested on a fresh fixture with **both** families allow-listed: suspend → resume converged and `bex psql` returned the probe row on the first `available` reading and 5 consecutive probes. Resume never lied about `available`. t004 is closed as not-reproduced; the real defect (the trap plus the illegible denial) is `w9/m164`.

3. ~~**t005 — a live browser run against production auth.**~~ **Cleared 2026-10-03, t005 done.** Live request-level evidence shows that the challenge-bound `createBrowserLoginFlow` **does** carry `ory_kratos_session`. Kratos v1.3.1 (`selfservice/flow/login/handler.go:526-530`) forces `refresh=true` whenever Hydra's login request has `skip=false`, which happens when this browser holds no remembered `ory_hydra_session`. So the second password is upstream-designed OAuth2 re-authentication, not a dropped cookie. With a remembered Hydra session, the same ceremony needs **zero** entries, and the hook's short-circuit fires. The unmodified helper completed `scripts/ops/bex-cli-auth-e2e.sh` against production (login, refresh rotation, logout revocation). Details are in [done/t005.md](done/t005.md).
4. **t010 — the live closeout.** Four of the six DoD bullets are shipped but **not one has been re-probed live**: no production access from this session. Bullets 1, 2 and 3's "or refused with a named error" half are ready for a QA pass the moment the fixes deploy. **Update 2026-10-03:** bullets 2, 4 (2026-09-26) and 5 (t005, 2026-10-03) hold live, and bullet 6 matches upstream. Two bullets are still open. Bullet 3: live `bex jobs create <own-fixture> --start-command 'echo …'` → exit 1, `503 service unavailable: job job-… could not be submitted — the platform is not permitted to create it: jobs.batch is forbidden …`. That is a named refusal, so the DoD's literal wording is met, but it is not yet t003's `410 ONE_OFF_JOBS_UNSUPPORTED`. The cause is that the production platform pin is still `8f6a69e9e`; deploy runs `37158726980` and `37171066455` were superseded, with images built but not pinned and the rollout skipped. Bullet 1: the stock `v0.2.1` still lacks `pgtrust` (`w9/066`). Re-run t010 once `chore(deploy): pin platform images to <sha ⊇ d51bfdc8a>` lands on main and a CLI release ships.

## Live verification of DoD bullet 2 (2026-09-26, `/qa-find-bugs-cli` w8-routine sweep 36)

Production `726042a28`, released `bex v0.2.1` (pin v2.27.0), human device login, workspace `bex-canary`. Fixture: free Key Value `red-das3qk1smc7s73cq5mig`, created private (deleted afterwards). **DoD bullet 2 holds live:**

- Before publishing: `connection-info` → `externalConnectionString: ""` and a `.svc` `cliCommand`.
- `bex keyvalues update <id> --ip-allow-list cidr=<caller>/32,description=qa36` → exit 0. Within 10 s, `connection-info` carries `rediss://…@red-….kv.bex.co:6379` and `cliCommand` is `redis-cli --sni red-….kv.bex.co -u rediss://…`.
- `bex kv-cli <id> -o interactive -- PING|SET|GET|CONFIG GET maxmemory-policy|DEL` (PTY) → `PONG` / `OK` / `"hello"` / `noeviction` / `(integer) 1`.
- Also clean: `--memory-policy allkeys_lru` reached the running server (`CONFIG GET` → `allkeys-lru`) within about 35 s. Suspend → `suspended`, connection refused; resume → `available` plus `PONG` in about 2 min, and a key written before the suspend read back (`v1`). Re-listing to `203.0.113.0/24` refused the caller within 10 s.

The t002 half of the closeout (t010) is therefore satisfied. t003/t005 remain the blockers (both since done: t003 2026-10-02, t005 2026-10-03).

## Live verification of DoD bullets 1 and 4 (2026-09-26, `/qa-find-bugs-cli` w8-routine sweep 37)

Production `726042a28`, human device login, workspace `bex-canary`, no `~/.postgresql/root.crt`, no `PGSSLROOTCERT`. Fixture: free Postgres `dpg-das4du9smc7s73cq5mlg` (deleted).

- **Bullet 1:** holds on a HEAD build (`c65e32db9`): `bex psql <dpg> --command 'SELECT 1'` → the probe row. The released `v0.2.1` still fails with `root certificate file … does not exist`. That is release lag, owned by `w9/066`.
- **Bullet 4 holds:** marker row written → `postgres suspend` → `suspended` → `postgres resume` → status `creating` for about 50 s → the first poll that read `available` (≈52 s after resume) also returned the marker row through `psql`. The status never claimed `available` ahead of the data path.
- **Caveat for re-runs:** with only the caller's IPv4 `/32` allow-listed, a dual-stack client fails intermittently with `SSL error: unexpected eof` over IPv6 (`w9/m164`'s trap) before and after suspend. That can masquerade as a resume failure. Allow-list the IPv6 `/128` too when timing the data path.

## Live closeout run (t010, 2026-10-04, production pinned to `7bdb2b351`)

Production was pinned by `157431c63 chore(deploy): pin platform images to 7bdb2b351194`, and deploy run `37173569630` logged `deployment "bex-api" successfully rolled out` at 05:02Z. Released `bex v0.2.1` (pin v2.27.0), human device login via the unmodified `scripts/ops/render-cli-auth-browser.cjs` (with a Kratos logout added to the private copy), private `BEX_CLI_CONFIG_PATH`, workspace `bex-canary`. Fixture: free image web service `qa-20261004-*-jobs` (`srv-db0u0amkrnec73b0pv60`, whoami v1.11.0, live).

| DoD bullet | Result | Evidence |
| --- | --- | --- |
| 1 psql trust from a stock install | **Not met. Waits on the CLI release.** | `bex-cli/v0.2.1` (2026-09-10) is still the latest release, and `pgtrust` (`6208c7500`) is not in it. The HEAD build passed on 2026-09-26 (sweep 37). Owned by `w9/066`. |
| 2 KV publish | holds | 2026-09-26 sweep 36 (above); no code change since |
| 3 one-off jobs refused by name | **holds (t003 gate live)** | `bex jobs create <srv> --start-command 'echo qa-m116-t010' --confirm -o json` → exit 1 in 1 s, ``received response code 410 (ONE_OFF_JOBS_UNSUPPORTED): one-off jobs are not supported on bex; run the command in the service itself (`bex ssh <service>`), as a pre-deploy command, or as a cron job — existing jobs remain listable``. REST `POST /v1/services/<srv>/jobs` → `410 {"code":"ONE_OFF_JOBS_UNSUPPORTED","id":"gone",…}`. GraphQL `createJob` → `data.createJob: null`, `extensions.code: ONE_OFF_JOBS_UNSUPPORTED`. `bex jobs list <srv>` → `[]`, so no record is written. The same probe on 2026-10-03, before the rollout, still answered the old `503 … jobs.batch is forbidden` and left a `failed` record. |
| 4 suspend/resume data path | holds | 2026-09-26 sweep 37 (above) |
| 5 device login | holds | t005 (2026-10-03): the second entry is evidenced as Kratos's OAuth2 refresh. Today two more ceremonies used the unmodified helper; both printed `Login successful! CLI token saved.` |
| 6 empty lists | holds (matches upstream) | t006 premise correction (above) |

**Also verified live (w8-routine/037 logout isolation, now deployed):** two device logins A and B both passed `whoami`. After `bex logout` on B, A still passed `whoami` immediately and again after 35 s. The 2026-10-03 run against the old `8f6a69e9e` pin had signed A out.

Fixture deleted, `GET /v1/services/<srv>` → 404, workspace baseline (6 services) unchanged. Both CLI grants were ended with `bex logout` (bearer → 401), and both helper browser sessions were logged out (`204`).

**To close:** once `w9/066` ships a release containing `6208c7500`, rerun bullet 1 from that stock install. Use a fresh free Postgres, no `~/.postgresql/root.crt` and no `PGSSLROOTCERT`, and allow-list both the caller's IPv4 `/32` and IPv6 `/128` (the w9/m164 trap). Then run `/pm done w4/m116/t010`.
