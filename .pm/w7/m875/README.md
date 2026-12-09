# w7 · m875 — Show which services deployed a shared build

**Worker:** worker7 **Goal:** Reopening a Build Source build shows the service and cron deploys that used that build. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read persisted deploy history for the build detail | 80m | — |
| [t002](t002.md) | Render the build’s Linked Services history | 70m | t001 |
| [t003](t003.md) | Render parity | 30m | t002 |
| [t004](t004.md) | Simplify | 20m | t003 |
| [t005](t005.md) | Test coverage | 45m | t003, t004 |
| [t006](t006.md) | Closeout | 10m | t005 |

## Definition of done

- The build detail page lists actual deployment records associated with the stored build ID after automatic fan-out and after a specific-commit build targeting selected services. Reopening the page returns the same history.
- Rows show Service, Trigger and Deployed, including the supported cron deploy case. A build with no deployments shows Render’s empty state.
- The GraphQL detail read applies build and service visibility rules. The public REST build response follows the existing [Render schema](https://api-docs.render.com/reference/retrieve-build-source-build).

## Source + Goal linkage

- **Source:** Promoted [w2/091](../../w2/done/091.md) on 2026-12-09. Render’s current [ArtifactDrawer bundle](https://dashboard.render.com/assets/ArtifactDrawer--4HLmjTZ.js) queries `artifactDeploys` and displays a Linked Services tab. The dev-2 walk that found the gap is recorded in [w2/m862](../../w2/done/m862/README.md). At `origin/main` `cf769bc946`, `GetBuild` still returns the base build view with no deploy history, while the dashboard reads `build.deploys`.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR018 Build Sources](../../../docs/ADR018/services-lifecycle.md) and [ADR097](../../../docs/ADR097-build-sources.md).
- **Expected outcome:** An operator can see where a build went from the build detail page after refreshing or coming back later.
- **Why now:** Specific-commit builds and scoped fan-out already ship. The false empty state makes successful deployments look as if they never happened.
- **Render parity:** Included for the customer-facing dashboard flow and the server behavior that supports it.
