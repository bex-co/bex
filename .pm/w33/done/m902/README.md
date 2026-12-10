# w33 · m902 — Enforce Render reserved ports for configured services

**Worker:** worker33 **Goal:** Configured-port web services reject 18012, 18013, and 19099 before persistence across their supported entry points. A legacy service can be corrected and then exported successfully. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Apply the shared reserved-port rule — **DONE** | 45m | — |
| [t002](done/t002.md) | Make reserved legacy ports recoverable during export — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

## Definition of done

Configured-port web services reject 18012, 18013, and 19099 before persistence across their supported entry points. A legacy service can be corrected and then exported successfully.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/383](source.md), [Render web service port binding](https://render.com/docs/web-services#port-binding), and [ADR018](../../../../docs/ADR018/services-lifecycle.md).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render parity is included because this affects customer-facing behavior.
- **Expected outcome:** Configured-port web services reject 18012, 18013, and 19099 before persistence across their supported entry points. A legacy service can be corrected and then exported successfully.
- **Why now:** Render documents all three reserved ports for web services. QA found configured native and buildpack paths accept them while Docker/image and PORT checks already enforce the restriction. Legacy stored values then break Blueprint export. Enforce the shared rule before new bad state can be written.

## Acceptance evidence

- The service API suite covers all three reserved ports on native web creation, updates and dry runs over REST, GraphQL and MCP. It checks persistence and proves the dashboard's GraphQL mutation can correct a stored legacy port.
- Native web and private starts and buildpack create validation reject all three reserved ports and accept the neighboring port 18014. Image-port detection and clearing continue to pass their existing tests.
- REST, GraphQL and MCP Blueprint generation identify the service and the reserved port, and export succeeds after the dashboard mutation saves a usable port. The dashboard port and export suites pass (32 tests).
- Restoring the original implementation reproduces invalid admission and loses the export diagnostic. [Render parity evidence](../../../../docs/ADR018/services-lifecycle.md#configured-service-port-restrictions).
