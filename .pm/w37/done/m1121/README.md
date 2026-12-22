# w37 · m1121 — Expose `deploy.image_sha` on `ServiceEventDetails` so tag-only image deploys show their 7-char digest in Metrics titles

**Worker:** worker37 **Goal:** close the Render parity gap left by `w37/033` so tag-only image deploys (whose resolved digest lives on `deploys.image_sha` rather than `details.image`) render Render's `"Deploy <started|live|failed|canceled> for <7-char digest>"` title on service Metrics charts and the event timeline across all eight locales. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                       | est | depends_on                     |
| ---- | --------------------------------------------------------------------------------------------------------------------------- | --- | ------------------------------ |
| t001 | [Project `deploys.image_sha` through `store/events.go` and `events/service.go` onto GraphQL `ServiceEventDetails.imageSha`](done/t001.md) — **DONE** | 40m | — |
| t002 | [Select `imageSha` in `events.graphql`, format tag-only image deploy titles in `chart-events.ts`, and update ADR018](done/t002.md) — **DONE** | 35m | w37/m1121/t001 |
| t003 | [Render parity](done/t003.md) — **DONE** | 20m | w37/m1121/t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | w37/m1121/t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 25m | w37/m1121/t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 10m | w37/m1121/t004, w37/m1121/t005 |

## Definition of done

- `store/events.go` (`serviceEventsQuery` and `getServiceEventQuery`) projects `d.image_sha` onto `ServiceEventRow`, `events/service.go` carries it onto `Details.ImageSHA`, and GraphQL `ServiceEventDetails` exposes `imageSha: String` (`lego/backend/internal/api/testdata/schema.graphql` updated and `TestGraphQLSchemaGolden` passing).
- REST `GET /v1/events/{eventId}` and MCP `get_service_event` stay faithful to Render's OpenAPI deploy event schema (verified in `t003`).
- `dashboard/src/features/services/api/events.graphql` selects `imageSha` (within `TestGraphQLClientDocumentsPassTheGates`'s byte gate), and `describeEvent` in `dashboard/src/features/metrics/lib/chart-events.ts` formats tag-only image deploys as `"Deploy <started|live|failed|canceled> for <7-char imageSha>"` across all eight locales while falling back to the plain deploy title only when neither `commitId`, an inline digest in `image`, nor `imageSha` is present.
- `docs/ADR018/metrics.md` and `docs/render-artifacts/metrics-page.md` drop the tag-only `imageSha` kept difference.
- Backend real-DB tests, dashboard `yarn lint && yarn test`, and `bash scripts/ship-gates.sh origin/main` pass.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w37` (2026-12-14, item 2), surfacing the unfiled Render parity gap left by [w37/033](../done/033.md) at `c45aa1ddc1c6` (`lego/backend/internal/store/events.go:494-496`, `lego/backend/internal/events/graphql.go:201`, `dashboard/src/features/metrics/lib/chart-events.ts:205`, `docs/ADR018/metrics.md:55`).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) on the service Metrics event timeline and chart markers (`docs/ADR018/metrics.md`).
- **Expected outcome:** Customers deploying tag-pinned container images (e.g. `nginx:latest`) see `"Deploy live for <7-char>"` on service Metrics markers and timeline rows, matching Render's `event-timeline-utils` `P` title formatting.
- **Why now:** `w37/033` left this gap in ADR018 prose without a user sign-off or follow-up item even though `deploys.image_sha` is already persisted by migration `0158_deploy_image_sha.up.sql:8`.
- **Render parity:** Included (`t003`) — changes customer-facing GraphQL `ServiceEventDetails` and the dashboard Metrics UI.

**Done 2026-12-21:** GraphQL `ServiceEventDetails.imageSha` serves `deploys.image_sha` on `deploy_started` and `deploy_ended`, through `attachDeployEnds` on the list and the by-id read, and is null while unknown or for a Git-backed deploy. REST and MCP add no digest, as Render's OpenAPI deploy event members carry none. `events.graphql` selects it, and `describeEvent` titles a tag-only image deploy `Deploy <started|live|failed|canceled> for <7-char imageSha>` in eight locales, after `commitId` and before a digest pinned in `image`, as Render's `P` does (re-read 2026-12-21). ADR018's kept difference (f) no longer lists it. Pinned by `TestPGServiceEventsCarryTheDeployImageDigest`, `lego/backend/internal/events/image_sha_test.go`, `chart-events.test.ts` and `event-timeline.test.tsx`.
