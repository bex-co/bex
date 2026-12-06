# w33 · m803 — An env-var or secret-file write follows Render's value contract: it never wipes or invents a value it wasn't given

**Worker:** worker33 **Goal:** every env-var and secret-file write on REST, GraphQL and MCP accepts exactly Render's input shapes: one of a string `value` or `generateValue: true` for a variable, and `content` for a secret file. A JSON `null`, an omitted field or a contradictory pair is refused with the stored value untouched, never written as `""` or replaced by a generated secret. **Status:** blocked (t001–t007 done; pin must carry `4b878c029f`, then t008: the `bex-canary` replay on production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The four env-var JSON decoders read `"value": null` as no value (`w31/359`) — **DONE** | 35m | — |
| [t002](done/t002.md) | A secret-file patch records whether `content` was sent and refuses an omitted one or a `delete`/`fromName` that carries one (`w31/358`) — **DONE** | 35m | — |
| [t003](done/t003.md) | Single-key and whole-set env-var writes on MCP and GraphQL enforce `value` XOR `generateValue` with `ENVIRONMENT_VALUE_INPUT_INVALID` (`w31/031`) — **DONE** | 35m | t001 |
| [t004](done/t004.md) | GraphQL `createService(envVars:)` goes through `apps.toEnvVars`, the one create-time check (`w31/513`) — **DONE** | 25m | t001 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 3h35m**.

## Definition of done

- On a disposable service and environment group (a local `dev-N`, then `bex-canary` once production carries the commits), each of these answers 400 on REST, GraphQL and MCP and leaves the stored variable or file byte-identical:
  - an env-var entry with `"value": null` and no `generateValue`, `delete` or `fromKey`;
  - an entry with neither `value` nor `generateValue` (including `generateValue: false`);
  - `value: ""` or any other value together with `generateValue: true` (coded `ENVIRONMENT_VALUE_INPUT_INVALID` everywhere, never the uncoded "pick one" text);
  - a secret-file patch that names an existing file without `content`;
  - a secret-file patch with `delete: true` or `fromName` together with `content`.
- These succeed everywhere: `{value: null, generateValue: true}` (generates), `{delete: true, value: null}` (deletes), `{fromKey, value: null}` (renames), an explicit `value: ""` (stores `""`), an explicit `content: ""` (stores an empty file).
- A table-driven test sends every shape above through REST, GraphQL and MCP for services, environment groups, build sources and create inputs, and fails without the fixes.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-06), item 1, checked against `HEAD` `b9a1f0b2ee` and Render's contract the same day; promotes and absorbs [w31/359](../../../w31/done/359.md), [w31/358](../../../w31/done/358.md), [w31/031](../../../w31/done/031.md) and [w31/513](../../../w31/done/513.md) (`/qa-find-bugs-mcp w31`, 2026-11-25 to 2026-12-02).
- **Render reference (read 2026-12-06):** Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) types `addUpdateEnvVarInput` as `oneOf` `envVarValue` (`required: ["value"]`, `value` a string, not nullable) and `envVarGenerateValue` (`required: ["generateValue"]`); the replace-all items are `{key, value}` or `{key, generateValue}`, and api-docs.render.com/reference/update-env-vars-for-service says `generateValue` "Cannot be combined with `value`." The secret-file replace-all (`update-secret-files-for-service`) requires `name` and `content`.
- **What is not captured on Render:** Render's live answer to an element-level `"value": null` (its schema refuses it, and bex's Render-schema routes already do; Render's server is known to be lenient on one shape, a top-level `null` replace-all body, which clears the list and which bex keeps (w9/109, ADR018 § Environment & config)). Render's single-file secret PUT schema leaves `content` optional, and its answer to an empty body is uncaptured; bex's sparse `PATCH …/environment` and `PATCH /v1/env-groups/{id}/contents` have no Render counterpart, so they take the replace-all's rule that a file carries `content`.
- **Dropped from the proposal on verification:** `w34-routine/407` (a top-level `null` body to `PUT /v1/env-groups/{id}/env-vars` clears the group). Refusing it would diverge from Render's recorded `null` replace-all on services (w9/109), so it stays in w31. `w34-routine/281` concerns the bex-only revision-checked patch and stays in w31.
- **Goal linkage:** ADR008 § Render parity first; ADR006's Render-compatible API contract ([docs/ADR018/environment-config.md](../../../../docs/ADR018/environment-config.md)).
- **Expected outcome:** a typed SDK, the Render CLI, the Terraform provider or an agent that serializes `null` or leaves a field out gets Render's 400, not a secret silently wiped to `""` or replaced by a random value.
- **Why now:** this is silent data loss on request shapes typed clients produce routinely, and every cited line is unchanged at `b9a1f0b2ee`. It complements `w9/m797`, which carries `w31/406` (MCP schema nullability); this milestone fixes the server-side decoders and validators, so the two do not overlap.
- **Render parity:** included; the change touches REST, GraphQL and MCP env-var and secret-file writes and the dashboard callers of GraphQL `createService`, `setEnvVar` and `setEnvVars`.
