# w35 · m915 — Require a first environment when creating a project

**Worker:** worker35 **Goal:** Omitted or empty environments are rejected without creating a project. Valid requests and the dashboard create the project and its first environment atomically. Existing projects remain readable. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Enforce the first environment on project creation | 35m | — |
| [t002](t002.md) | Align GraphQL and MCP project creation | 35m | w35/m915/t001 |
| [t003](t003.md) | Record the project creation contract | 15m | w35/m915/t002 |
| [t004](t004.md) | Render parity | 15m | w35/m915/t003 |
| [t005](t005.md) | Simplify | 15m | w35/m915/t004 |
| [t006](t006.md) | Test coverage | 30m | w35/m915/t004 |
| [t007](t007.md) | Closeout | 15m | w35/m915/t005, w35/m915/t006 |

## Definition of done

Omitted or empty environments are rejected without creating a project. Valid requests and the dashboard create the project and its first environment atomically. Existing projects remain readable.

## Source + Goal linkage

Render requires the environments field in POST /v1/projects and documents that each project has at least one environment. bex relaxes requiredness and permits empty input. This closes the API gap left after w4/m264 shipped dashboard creation with a first environment. See [Create project](https://api-docs.render.com/reference/create-project), [Projects and Environments](https://render.com/docs/projects), and [ADR018 Projects & environments](../../../docs/ADR018/deployment-sources-iac.md).

Render parity applies to the customer-facing changes.
