# w4 · m741 — A Blueprint-declared variable can be changed outside the Blueprint until the next sync puts it back, and Generate Blueprint writes `sync: false`, as Render's do

**Worker:** worker4 **Goal:** REST, GraphQL, MCP, the Render CLI and the dashboard can change or delete a variable a connected Blueprint declares, the next sync restores the file's value and its plan says so, and a generated `render.yaml` carries no variable value. **Status:** done (shipped in `706e468f8c`; verified on production pin `8bb04210715b` 2026-12-02)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's rule for Blueprint-managed variables and generated Blueprints — **DONE** | 30m | — |
| [t002](done/t002.md) | Writes to a Blueprint-declared variable succeed and take effect — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The next sync puts the file's value back, and the plan shows it — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The Environment page edits Blueprint-declared rows — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Generate Blueprint exports every service variable as `sync: false` — **DONE** | 45m | t001 |
| [t006](done/t006.md) | Amend ADR013, ADR018, ADR049 and the CLI checklist — **DONE** | 30m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 25m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 6h50m**.

## Definition of done

On a service a connected Blueprint manages: `PUT /v1/services/{id}/env-vars/{key}` on a key the file declares answers 200 and the service runs the new value after its deploy; MCP `update_environment_variables` (merge and `replace: true`) and the dashboard do the same; no surface answers `ENV_VAR_MANIFEST_MANAGED`. The Blueprint's next plan reports that key as an `envVars` update, and the sync puts the file's value back. `POST /v1/blueprints/generate` (and GraphQL, MCP, the dashboard's Create Blueprint page) writes every service variable as `key` + `sync: false`, and re-planning the generated file against the same services is still a no-op.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: environment variables, secret files and environment groups, as Render's docs and its dashboard bundle `index-cUtRrPdm.js` read on 2026-12-01 describe). Three parallel research agents compared each claim with the code; every quote, bundle snippet and `file:line` below was re-checked by hand at `origin/main` `79274c81dc` before filing, and the board (with `done/` and `blocked/`) was searched for an owner. Filed by `/pm` on the user's request.
- **Evidence (re-checked 2026-12-01):** `https://render.com/docs/infrastructure-as-code.md` § Modifying a resource outside of its Blueprint: "You _can_ still make changes to a Blueprint-managed resource via other mechanisms (the Render Dashboard, the Render CLI, and so on). _However_, if any such changes conflict with Blueprint-defined configuration, the next Blueprint sync _overwrites_ them." Same page, § Generating a Blueprint: "The generated `render.yaml` file does _not_ include environment variable values… the generated file sets `sync: false` for all environment variables". Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) lists no 409 on any `/services/{serviceId}/env-vars` write; Render's MCP `update_environment_variables` (`render-oss/render-mcp-server@a18ef3e`, `pkg/service/tools.go:945-990`) merges or replaces the whole set and PUTs it; Render's editor chunks (`evcommon`, `VariablesActionButtons`) hold no Blueprint lock. bex: `refuseManifestKeys` (`lego/backend/internal/secrets/service.go:657-686`) answers 409 `ENV_VAR_MANIFEST_MANAGED` from `SetEnvVars`, `SetEnvVar`, `DeleteEnvVar` and `PatchEnvironment` (`batch.go:104-108`), so the Render CLI and MCP get it too; `replace: true` leaves declared keys (`batch.go:330-350`); the dashboard shows them read-only (w4/m120). `docs/ADR018/environment-config.md` row "Env vars" says "Render's Blueprint-managed vars are likewise read-only in its dashboard" with no capture behind it, so the lock has no sign-off as a divergence. `lego/backend/internal/apps/blueprint_generate.go:668-674` emits literal values, `:835-848` a synthesized `PORT`; `docs/ADR018/deployment-sources-iac.md:17` calls it "names-only".
- **Goal linkage:** ADR008 Render parity first; the Render CLI and agents using Render's MCP tools change configuration on bex as they do on Render.
- **Expected outcome:** a quick dashboard, CLI or MCP edit to a Blueprint-managed variable works, and exported Blueprints stop carrying values.
- **Why now:** CLI and MCP compatibility is a stated bex surface, and ADR018 records this divergence as parity, so no other check will catch it. It also changes how w34-routine/548 (dropped variables stay locked) and w34-routine/340 (responses omit declared variables) should be fixed.
- **Render parity:** included. The w4/m120 lock is withdrawn under ADR008's parity-first rule (it was never signed off as a divergence); ADR013, ADR018 and ADR049 are amended rather than kept.

## Unblock 2026-12-02

- **Affected:** t007 (step 1–2's production check) and t010.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to 8bb04210715b` (`3de5d8b625`) on `origin/main` carries `706e468f8c` (`git merge-base --is-ancestor 706e468f8c 8bb04210715b` succeeds), so the gate `pin must carry 706e468f8c` holds.
- **Next:** a worker signs in as the QA user and, in `bex-canary` on a disposable Blueprint and its service, runs t007's production check (REST `PUT`/`DELETE /v1/services/{id}/env-vars/{key}` and MCP `update_environment_variables` on a declared key answer 200 and the service serves the new value after a deploy; the next plan lists `envVars` and the sync puts the file's value back; Generate Blueprint writes no value), deletes the fixtures, then runs t010. No gate remains.
