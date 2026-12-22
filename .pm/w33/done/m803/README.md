# w33 · m803 — An env-var or secret-file write follows Render's value contract: it never wipes or invents a value it wasn't given

**Worker:** worker33 **Goal:** every env-var and secret-file write on REST, GraphQL and MCP accepts exactly Render's input shapes: one of a string `value` or `generateValue: true` for a variable, and `content` for a secret file. A JSON `null`, an omitted field or a contradictory pair is refused with the stored value untouched, never written as `""` or replaced by a generated secret. **Status:** done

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
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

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

## Unblock (2026-12-06)

**Source: verified evidence (loopx w33), no user decision involved. Affects t008.** The release gate cleared: the newest `chore(deploy): pin platform images to <sha>` commit on `origin/main` is `db5646ab09` (`… to 915739057174`, 2026-12-06 20:01 UTC), `git merge-base --is-ancestor 4b878c029f 915739057174` exits 0, and production's `bex-api` and `bex-controller-manager` Deployments run its pinned digest (`sha256:1ccdad615e908c7224f0f5d6c6f52b78cdad56b2541f59c672c678c878176eb6`). Next: t008's `bex-canary` replay, then close out.

## Production replay (2026-12-07 UTC, t008)

Pin `915739057174` (carries `4b878c029f`), the QA user through `scripts/qa-login.sh` and a temporary all-permissions API key on `bex-canary` (`tea-daif693dqjvc73e7as3g`), sent through `scripts/qa-mcp.py`'s request path to `https://api.bex.co` (REST, `/graphql` and `/mcp`). The cases are `lego/backend/internal/api/env_value_contract_test.go`'s, writer for writer and shape for shape. Three disposable fixtures, each seeded with `QA_KEEP=important-value` and a secret file `qa.txt` (`important-file`):

- the Free image web service `qa-20261206-m803-web` (`srv-dcb08ch0ttls739knk90`, `nginx:1.27-alpine`) (disposable);
- the git build source `qa-20261206-m803-bs` (`bds-dcb08cp0ttls739knkag`, `bex-co/bex` `examples/hello-go`, Docker) (disposable);
- the environment group `qa-20261206-m803-grp` (`evg-dcb08l90ttls739knke0`) (disposable).

Before each case the fixture was put back to exactly that variable and file, and read back. After each case every variable and every file's content were read through REST (`GET …/env-vars`, `GET …/secret-files/{name}`, `GET /v1/env-groups/{id}`).

1. **Refusals (DoD 1): 205 cases, each a refusal with the store byte-identical.**
   - Variable shapes: `"value": null` alone; no `value` and no `generateValue`; `generateValue: false` alone; `value: ""` with `generateValue: true`; `value: "abc"` with `generateValue: true`.
   - Their writers: REST `PATCH …/environment` and `PATCH /v1/env-groups/{id}/contents`, `PUT …/env-vars` and `PUT …/env-vars/{key}`; GraphQL `patchServiceEnvironment`, `setEnvVars`, `setEnvVar`, `patchEnvGroupEnvironment`, `setEnvGroupVars` and `setEnvGroupVar`; MCP `patch_service_environment`, `update_env_vars`, `set_env_var`, `patch_env_group_environment`, `update_env_group_vars` and `set_env_group_var`. The service's writers also ran against the build source.
   - The creates: REST `POST /v1/services?dryRun=true` and `POST /v1/env-groups`, GraphQL `createService(dryRun: true)` and `createEnvGroup`, MCP `create_web_service` (`dryRun`) and `create_env_group`.
   - Every variable refusal on GraphQL and MCP (110), on bex's own REST patch routes and on the group replace-all (20) carried `ENVIRONMENT_VALUE_INPUT_INVALID`, and the uncoded "pick one" text never appeared. Render's own REST operations answered `400` from the Render schema gate without a code, as t005 records. Secret-file refusals carry no code on any surface, as the test expects: 51 REST and 24 GraphQL and MCP refusals in all. No refused create left a group or a service behind.
   - Secret-file shapes: a patch naming `qa.txt` with no `content` or with `content: null`; on the service and build-source patches, `delete: true` or `fromName` together with `content: ""`; a group create item with no or `null` content. Each was refused with the file unchanged.
2. **Accepted shapes (DoD 2): 131 cases, each storing what it says.**
   - `{value: null, generateValue: true}` and `generateValue: true` alone stored a fresh 44-character value.
   - An explicit `value: ""` stored `""`.
   - On the patch writers, `{delete: true, value: null}` deleted `QA_KEEP`, and `{key: QA_RENAMED, fromKey: QA_KEEP, value: null}` moved `important-value` to `QA_RENAMED`.
   - `content: ""` stored an empty `qa.txt` on every file writer and group create.
   - The 12 groups that accepted creates made were read back and deleted (204, then 404).
   - One accepted MCP `set_env_var` (`generateValue: true`) on the service first answered `conflict: too many concurrent updates to service …; retry` while the service was rolling out the previous write (`rollout.PatchAppLocked`). The value was not touched, and the same case passed on each of three reruns.
3. **Cleanup:** the service, the build source and the group were deleted by their recorded ids (204 each), each then answered `GET` 404, and the workspace's lists named nothing with the `qa-20261206-m803` prefix (01:09:58Z). The API key was revoked (204), and the QA session was logged out (`qa-login.sh --logout`).
4. **Tests (DoD 3, 4):** `TestEnvValueContractAcrossSurfaces`, `TestEnvValueContractOnCreates` and `TestEnvGroupSecretFileCreateContract` pass on `840cc32069`. The full `go test ./...` and `make lint` passed when the fix shipped in `4b878c029f` (t005–t007). This production replay on the shipped image takes the place of the local `dev-N` pass the definition of done names; locally, the same shapes run through the composed server in those tests.
5. **Seen in passing, outside this milestone:** the build source's REST `POST /v1/build-sources` answered `404 not found` at 00:56:26Z, yet the build source existed with its seeded variable and file. `CreateBuildSource` ends in `GetBuildSource`, and `lego/backend/internal/apps/build_sources.go` has the create succeed before that read. Seen once; not filed here.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-06), item 1, checked against `HEAD` `b9a1f0b2ee` and Render's contract the same day; promotes and absorbs [w31/359](../../../w31/done/359.md), [w31/358](../../../w31/done/358.md), [w31/031](../../../w31/done/031.md) and [w31/513](../../../w31/done/513.md) (`/qa-find-bugs-mcp w31`, 2026-11-25 to 2026-12-02).
- **Render reference (read 2026-12-06):** Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) types `addUpdateEnvVarInput` as `oneOf` `envVarValue` (`required: ["value"]`, `value` a string, not nullable) and `envVarGenerateValue` (`required: ["generateValue"]`); the replace-all items are `{key, value}` or `{key, generateValue}`, and api-docs.render.com/reference/update-env-vars-for-service says `generateValue` "Cannot be combined with `value`." The secret-file replace-all (`update-secret-files-for-service`) requires `name` and `content`.
- **What is not captured on Render:** Render's live answer to an element-level `"value": null` (its schema refuses it, and bex's Render-schema routes already do; Render's server is known to be lenient on one shape, a top-level `null` replace-all body, which clears the list and which bex keeps (w9-routine/109, ADR018 § Environment & config)). Render's single-file secret PUT schema leaves `content` optional, and its answer to an empty body is uncaptured; bex's sparse `PATCH …/environment` and `PATCH /v1/env-groups/{id}/contents` have no Render counterpart, so they take the replace-all's rule that a file carries `content`.
- **Dropped from the proposal on verification:** `w34-routine/407` (a top-level `null` body to `PUT /v1/env-groups/{id}/env-vars` clears the group). Refusing it would diverge from Render's recorded `null` replace-all on services (w9-routine/109), so it stays in w31. `w34-routine/281` concerns the bex-only revision-checked patch and stays in w31.
- **Goal linkage:** ADR008 § Render parity first; ADR006's Render-compatible API contract ([docs/ADR018/environment-config.md](../../../../docs/ADR018/environment-config.md)).
- **Expected outcome:** a typed SDK, the Render CLI, the Terraform provider or an agent that serializes `null` or leaves a field out gets Render's 400, not a secret silently wiped to `""` or replaced by a random value.
- **Why now:** this is silent data loss on request shapes typed clients produce routinely, and every cited line is unchanged at `b9a1f0b2ee`. It complements `w9-routine/m797`, which carries `w31/406` (MCP schema nullability); this milestone fixes the server-side decoders and validators, so the two do not overlap.
- **Render parity:** included; the change touches REST, GraphQL and MCP env-var and secret-file writes and the dashboard callers of GraphQL `createService`, `setEnvVar` and `setEnvVars`.
