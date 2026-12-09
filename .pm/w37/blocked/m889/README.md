# w37 · m889 — Publish Free limits and link them from service settings

**Worker:** worker37 **Goal:** Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows. **Status:** blocked

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Publish the Free limits guide](t001.md) | 75m | — |
| t002 | [Link Free settings to the guide](t002.md) | 45m | t001 |
| t007 | [Move the Free notice before the Create plan rows](done/t007.md) — **DONE** | 30m | — |
| t003 | [Render parity](t003.md) | 30m | t002, t007 |
| t004 | [Simplify](t004.md) | 20m | t003 |
| t005 | [Test coverage](t005.md) | 30m | t003 |
| t006 | [Closeout](t006.md) | 15m | t005 |

## Definition of done

Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37, [ADR018 — Free instance notices](../../../../docs/ADR018/services-lifecycle.md#services--lifecycle).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Includes a Render parity task for dashboard.
- **Expected outcome:** Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows.
- **Why now:** w4/m727 shipped notices and the Billing link. A missing guide and picker placement keep this journey partial.


## Blocked

The public docs site builds from the private `bex-co/eden-cms-v2` repository. `https://bex.co/docs/platform/free` returned 404 during triage. The public bex repository has documentation checks but does not deploy customer docs to that site. Publication needs permission specific to the separate docs repository, as recorded for [w4/760](../../../w4/blocked/760.md). The draft is in [t001](t001.md).

The independent Create picker placement is implemented for web services and Postgres, including Postgres loading. Existing Free selection, paid-selection behavior, and translated text are covered by the dashboard checks. After the docs page returns 200, add the guide link alongside remaining usage in Settings and complete the remaining parity and closeout tasks.
