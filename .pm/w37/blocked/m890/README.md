# w37 · m890 — Match Render’s terminal deploy-event payloads

**Worker:** worker37 **Goal:** Both service event REST reads match the verified terminal event payload by kind and outcome. **Status:** blocked

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Capture terminal build, deploy and pre-deploy events on Render](t001.md) | 45m | — |
| t002 | [Map confirmed terminal status values from stored outcomes](t002.md) | 65m | t001 |
| t003 | [Align the event read contracts and conformance fixtures](t003.md) | 40m | t002 |
| t004 | [Render parity](t004.md) | 30m | t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

Both service event REST reads match the verified terminal event payload by kind and outcome.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37, [ADR018 — Service event types and details](../../../../docs/ADR018/api-contract.md#allowlisted-response-schema-divergences-w3-routinem272).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Includes a Render parity task for REST.
- **Expected outcome:** Both service event REST reads match the verified terminal event payload by kind and outcome.
- **Why now:** w33/m750 closed the initial hook event fields. The deprecated integer status is still recorded as missing in the pinned contract.

## Triage (2026-12-09)

**Blocked at t001.** The pinned and current [Render OpenAPI](https://api-docs.render.com/openapi/render-public-api-1.json) both require the deprecated integer `details.status` on the retrieve-event terminal build, deploy and pre-deploy detail members. Neither declares integer values or an outcome mapping. The public retrieve endpoint requires authentication, and this checkout has no available Render credential. Existing bex events retain the named terminal statuses. Those names do not establish the integer wire values.

**Gate:** Either the user supplies sanitized Render list and retrieve captures for successful and failed terminal events, or provides access to a disposable Render workspace by setting `RENDER_API_KEY` in the local environment and authorizes using paid compute for the pre-deploy runs. The [Render deploy guide](https://render.com/docs/deploys#pre-deploy-command) limits pre-deploy commands to paid web services, private services and workers. See [t001](t001.md) for the probe matrix.
