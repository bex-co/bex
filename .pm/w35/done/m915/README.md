# w35 · m915 — Require a first environment when creating a project

**Worker:** worker35 **Goal:** Omitted or empty environments are rejected without creating a project. Valid requests and the dashboard create the project and its first environment atomically. Existing projects remain readable. **Status:** done 2026-12-09

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Enforce the first environment on project creation — **DONE** | 35m | — |
| [t002](done/t002.md) | Align GraphQL and MCP project creation — **DONE** | 35m | w35/m915/t001 |
| [t003](done/t003.md) | Record the project creation contract — **DONE** | 15m | w35/m915/t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 15m | w35/m915/t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | w35/m915/t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | w35/m915/t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | w35/m915/t005, w35/m915/t006 |

## Definition of done

Omitted or empty environments are rejected without creating a project. Valid requests and the dashboard create the project and its first environment atomically. Existing projects remain readable.

## Source + Goal linkage

Render requires the environments field in POST /v1/projects and documents that each project has at least one environment. bex relaxes requiredness and permits empty input. This closes the API gap left after w4/m264 shipped dashboard creation with a first environment. See [Create project](https://api-docs.render.com/reference/create-project), [Projects and Environments](https://render.com/docs/projects), and [ADR018 Projects & environments](../../../../docs/ADR018/deployment-sources-iac.md).

Render parity applies to the customer-facing changes.

## Evidence

- The Render API marks `environments` required, and its project documentation describes the first environment as part of creation. The exact authenticated error response to an empty array was not captured.
- The shared service refuses an empty list before writing and always creates the project and named environments through a grouping transaction. The GraphQL argument type still accepts existing variable declarations. The service checks list length at runtime. MCP requires the first environment name.
- Composed REST and cross-surface regression coverage verifies refusal and confirms that legacy projects still read as `environmentIds: []`. Removing the shared guard reproduced the original `201` with an empty project. The dashboard creation hooks already send the initial environment and their tests passed.
- The serial backend suite, Go lint, and targeted dashboard tests passed.
