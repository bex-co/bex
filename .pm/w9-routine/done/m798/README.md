# w9-routine · m798 — MCP service & datastore creation contract parity

**Worker:** worker9 **Goal:** restore Render MCP's `"free"` plan default on `create_web_service`, restore Render's `"required parameter not present: runtime"` refusal on `create_web_service` and `create_cron_job`, and unify Key Value `ipAllowList` external-exposure resolution across REST, MCP `create_key_value`, and GraphQL `createKeyValue`. **Status:** done (2026-12-06; t001–t006 shipped in `13fabf12c0`, live `bex-canary` `dryRun: true` verification passed on production pin `4a9afa0a6266`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Default omitted `plan` on MCP `create_web_service` (`web_service` only) to `"free"` matching Render MCP, and amend `ADR030 §8` + `ADR018` (`w31/518`) — **DONE** | 30m | — |
| [t002](done/t002.md) | Restore Render's `"required parameter not present: runtime"` guard on MCP `create_web_service` and `create_cron_job` when no bex stand-in is present (`w31/525`) — **DONE** | 35m | — |
| [t003](done/t003.md) | Unify `keyvalue.CreateExposure` across REST, MCP `create_key_value`, and GraphQL `createKeyValue` so non-empty `ipAllowList` enables external access when `public` is omitted, and amend `ADR021` (`w31/013`) — **DONE** | 40m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 3h05m**.

## Definition of done

- MCP `create_web_service` with omitted `plan` and omitted/`"web_service"` `type` resolves `serviceDetails.plan == "free"` (without triggering the paid-plan payment-method gate), while `type: "private_service"` / `"background_worker"`, `create_cron_job`, REST `POST /v1/services`, GraphQL `createService`, and Blueprints keep `"starter"`. Both `docs/ADR030-pricing.md` §8 and `docs/ADR018/deployment-sources-iac.md` record the split.
- MCP `create_web_service` and `create_cron_job` with omitted `runtime` and no bex stand-in (`buildSourceId`, `image`, `builder`) return `"required parameter not present: runtime"` (ahead of missing `schedule` or invalid `plan`), while calls supplying `buildSourceId`, `image`, or `builder` continue to succeed; a guard test ensures every shared Render MCP tool relaxing an upstream-required arg is covered by `renderReadsFirst` and handler validation.
- MCP `create_key_value` and GraphQL `createKeyValue` with omitted `public` and a non-empty `ipAllowList` / `ipAllowListEntries` return `public: true` with the supplied CIDR rules preserved (matching REST `POST /v1/key-value`), while omitted/empty allowlists stay private and explicit `public: false` still forces private. `docs/ADR021-keyvalue-management.md` is amended.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and `dryRun: true` live probes on `bex-canary` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9` and `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9`; promotes and absorbs [w31/518](../../../w31/done/518.md), [w31/525](../../../w31/done/525.md), and [w31/013](../../../w31/done/013.md).
- **Goal linkage:** ADR008 § Render parity first — prevents silent `$7/mo` billing surprises on `create_web_service`, broken Docker-default builds on omitted `runtime`, and silently hidden Key Value firewall rules across REST/GraphQL/MCP ([docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md), [docs/ADR018/other-datastores-storage.md](../../../../docs/ADR018/other-datastores-storage.md)).
- **Expected outcome:** Agents calling `create_web_service`, `create_cron_job`, and `create_key_value` get Render-accurate defaults and required-argument feedback, and Key Value allowlist exposure agrees across REST, GraphQL, and MCP.
- **Why now:** All three are live-reproduced billing/correctness gaps introduced when REST/Blueprint defaults (`w1/122`), `buildSourceId` (`w2/m612`), and REST Key Value exposure (`w2/m57`) were not mirrored to MCP/GraphQL.
- **Render parity:** included — `t001` and `t002` close direct pinned Render MCP parity gaps; `t003` closes internal REST ↔ GraphQL ↔ MCP consistency on bex's `ipAllowList`/`public` extension (upstream Render MCP `create_key_value` exposes neither field).
- **Recommendation recorded under ADR008 § Render parity first:** `t001` amends `w1/122`'s MCP `create_web_service` scope (`starter` → `free` for `web_service`) because `w1/122` rested on the mistaken premise that Render defaults MCP `create_web_service` to `starter` (upstream `pkg/service/tools.go:209,301` explicitly sets `"free"`), matching the Key Value split already adopted in `ADR030 §8` (`w33/m436`). Keeping `starter` on MCP `create_web_service` would require explicit user sign-off in `docs/ADR018/`.

## Unblock & Live Verification (2026-12-06)

- **Gate cleared (verified evidence):** newest deploy pin commit on `origin/main` is `d61eb8e9ab` (`chore(deploy): pin platform images to 4a9afa0a6266`), and `git merge-base --is-ancestor 13fabf12c0 4a9afa0a6266` exited `0`. Unblocked `w9-routine/m798` and ran live `dryRun: true` probes against `https://api.bex.co` in `bex-canary` using a run-minted QA API key (zero resources created or mutated; `serverInfo` `bex 0.1.0`, `protocolVersion` `2025-06-18`).
- **Schema (`tools/list` on `/mcp`):** `create_web_service.plan` advertises `"defaults to free for web_service matching Render's MCP tool; a background_worker or private_service is paid-only, defaults to starter, and rejects free"`, and `create_key_value.public` documents the allowlist-driven exposure default.
- **`t001` (`w31/518`) — plan defaults (`dryRun: true`):**
  - MCP `create_web_service` (omitted `plan`, omitted `type`, `runtime: "docker"`) → `isError: false`, `service.serviceDetails.plan == "free"`.
  - MCP `create_web_service` (`type: "private_service"`, omitted `plan`, `runtime: "docker"`) → `isError: false`, `service.serviceDetails.plan == "starter"`.
  - MCP `create_cron_job` (omitted `plan`, `image: "busybox:latest"`, `schedule: "0 0 * * *"`) → `isError: false`, `service.serviceDetails.plan == "starter"`.
  - REST `POST /v1/services?dryRun=true` (`type: "web_service"`, omitted `plan`, `runtime: "docker"`) → `200`, `serviceDetails.plan == "starter"`.
  - GraphQL `createService` (`type: "web_service"`, omitted `plan`, `runtime: "docker"`, `dryRun: true`) → `200`, `plan == "starter"`.
- **`t002` (`w31/525`) — required `runtime` refusal (`dryRun: true`):**
  - MCP `create_web_service` (bare `repo`, omitted `runtime`) → `isError: true`, exact `"required parameter not present: runtime"`.
  - MCP `create_cron_job` (bare `repo`, omitted `runtime`, omitted `schedule`, `plan: "bogus"`) → `isError: true`, exact `"required parameter not present: runtime"` (ahead of missing `schedule` and invalid `plan`).
  - Stand-in positive controls: MCP `create_web_service` (`image: "nginx:alpine"`, omitted `runtime`, omitted `plan`) → `isError: false`, `runtime == "image"`, `plan == "free"`; MCP `create_cron_job` (`image: "busybox:latest"`, `schedule: "0 0 * * *"`, omitted `runtime`, omitted `plan`) → `isError: false`, `runtime == "image"`, `plan == "starter"`.
- **`t003` (`w31/013`) — Key Value `CreateExposure` (`dryRun: true`, `plan: "free"`):**
  - MCP `create_key_value`: omitted `public` + omitted/`[]` → `public: false`, `ipAllowList: []`; omitted `public` + `ipAllowList: ["203.0.113.10/32"]` → `public: true` with `203.0.113.10/32`; omitted `public` + `ipAllowListEntries: [{"cidrBlock": "203.0.113.11/32", "description": "office"}]` → `public: true` with CIDR + description preserved; explicit `public: false` + `ipAllowList` → `public: false`, `ipAllowList: []`; explicit `public: true` + `[]` → `public: true` unrestricted (`0.0.0.0/0`, `::/0`).
  - GraphQL `createKeyValue`: all 5 matrix cells matched MCP (`omitted+omitted`, `omitted+ipAllowList`, `omitted+ipAllowListEntries`, `public: false + ipAllowList`, `public: true + []`).
  - REST `POST /v1/key-value?dryRun=true`: `omitted+omitted` → `public: false`, `[]`; `omitted+ipAllowList` → `public: true` with `203.0.113.13/32` (`rest`); `public: false + ipAllowList` → `public: false`, `[]`.
- **Regression & cleanup:** `cd lego/backend && go test ./...` passed, `cd lego/operator && make lint` reported `0 issues`, run-minted QA API key was revoked (`204`), and the QA Kratos session was logged out.
