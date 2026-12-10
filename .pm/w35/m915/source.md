# 002 — `POST /v1/projects` accepts omitted or empty `environments`, creating an environment-less project

Why: Render requires every project to be created with at least one environment; bex lets API callers create 0-environment projects that cannot exist on Render.

Render evidence: pinned OpenAPI `components.schemas.projectPOSTInput` requires `environments` (`"required": ["name", "ownerId", "environments"]`, "The environments to create when creating the project"), matching `api-docs.render.com/reference/create-project`; `render.com/docs/blueprint-spec`: "Each project must have at least one environment."

bex evidence (`origin/main`): `lego/backend/internal/api/render_openapi.go:102` (`"create-project": {"environments"}`) explicitly relaxes OpenAPI requiredness; `lego/backend/internal/projects/rest.go:167-186` and `service.go:458-560` allow both omitted `environments` and `environments: []`, creating a 0-environment project; `projects/mcp.go:62` documents "Omit it for an empty project". (The Blueprint-compiler side already refuses with a validation error naming the field, `w8-routine/407`; the delete-side invariant is enforced via `lastEnvironmentError`. Not `w1/blocked/242`, which only probes the sole-environment `DELETE` response.)

Fix: remove the `"create-project"` relaxation from `renderRequiredCompatibility`, require `len(req.Environments) > 0` in `POST /v1/projects` (mirroring the `w8-routine/407` refusal shape), and align GraphQL/MCP `createProject`; update `projects/rest_test.go`, `projects/environment_ids_test.go`, and the `docs/ADR018/deployment-sources-iac.md` row.

Acceptance:

- [ ] `POST /v1/projects` with omitted or `[]` environments returns `400` naming `environments`.
- [ ] GraphQL/MCP agree; backend suite passes.

Source: `/pm-brainstorm one aspect of render parity for w35` 2026-12-08 (agy session `0a56843c`, blueprints-projects audit). Estimate: sub-hour to ~1.5h — promote to a milestone if it grows past ~1h.
