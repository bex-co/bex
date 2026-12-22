# w36 · m1148 — Shell re-render cascades & background polling hygiene: stabilize `CapabilitiesProvider`, gate 15 hidden-tab timers, and fix idle poll storms

**Worker:** worker36 **Goal:** stop `CapabilitiesProvider` from re-rendering all 92 mounted consumer files every 25s and double-firing on tab focus (while strictly preserving ADR087's fail-closed focus withdrawal and `use-resource-actions.ts`'s `checkedAt` receipt), stop `PaymentSetupGate` from firing 403/Stripe bursts for non-Billing roles, memoize the 6 unmemoized route/metrics Context providers, visibility-gate all 15 ungated background-tab timers/pollers (plus set a global Apollo default), fix idle 5s/duplicate poll storms, and add a static poll-hygiene guard so background-tab regressions cannot return. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                              | est   | depends_on                     |
| ---- | -------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ------------------------------ |
| t001 | [Stabilize `CapabilitiesProvider`: split `checkedAt` receipt context, keep unchanged 25s polls referentially stable, coalesce focus+visibility bursts](done/t001.md) — **DONE** | 1h30m | —                              |
| t002 | [Gate `PaymentSetupGate` on loaded billing capability and memoize the 6 unmemoized route/metrics Context providers](done/t002.md) — **DONE**                       | 45m   | w36/m1148/t001                 |
| t003 | [Visibility-gate all 15 ungated background-tab timers/pollers (`useLiveRange`, 4 `setInterval`s, 10 Apollo pollers) + global Apollo default](done/t003.md) — **DONE** | 1h15m | —                              |
| t004 | [Fix idle/buggy poll storms (`useAgentSessions`/`Tree`/`Session` 5s empty/null pin, `GlobalSearchDialog` 6 pollers, 15s insights/billing/limits)](done/t004.md) — **DONE** | 50m   | —                              |
| t005 | [Add static poll-hygiene invariant test covering `pollInterval`, `startPolling`/wrappers, raw `setInterval`, and `apolloDefaultOptions`](done/t005.md) — **DONE**  | 35m   | w36/m1148/t003, w36/m1148/t004 |
| t006 | [Simplify](done/t006.md) — **DONE**                                                                                                                                | 20m   | w36/m1148/t002, w36/m1148/t005 |
| t007 | [Test coverage](done/t007.md) — **DONE**                                                                                                                           | 30m   | w36/m1148/t002, w36/m1148/t005 |
| t008 | [Closeout](done/t008.md) — **DONE**                                                                                                                                | 10m   | w36/m1148/t006, w36/m1148/t007 |

## Definition of done

- When a 25s `CapabilitiesProvider` poll resolves with unchanged role/grants, mounted `useCapabilities()` consumers (98 call sites across 92 non-test files) perform **0** unnecessary re-renders, while `use-resource-actions.ts` still receives receipt updates via `useCapabilityReceipt()` before the 30s expiry (`resource-action-freshness.test.tsx:226-251` green).
- Returning to a tab fires **at most 1** `"focus"` `ViewerCapabilitiesDocument` request (coalescing back-to-back `visibilitychange` + `focus` events without aborting the first in-flight check), while strictly preserving ADR087's fail-closed focus withdrawal (`use-capabilities.test.tsx:163-192` green).
- Non-Billing roles (`Viewer`, `Contributor`, `Developer`) fire **0** `BillingReadiness` Stripe requests on cold load (`PaymentSetupGate` remains fail-open when capabilities are unavailable; `payment-setup-gate.test.tsx` green), and the 6 route/metrics Context providers (`blueprints`, `databases`, `keyvalue`, `sandbox-groups`, `services.$serviceId.metrics`, `webhook`) pass memoized values.
- With `document.hidden === true`, all 15 previously ungated timers/pollers — including `useLiveRange` (10–20+ metrics queries/tick), `useRangeStart`, `useNow`, `RouterContent`, `SessionDetailHeader`, and all 10 Apollo pollers — fire **0** GraphQL requests and **0** timer-driven re-renders; `useLiveRange` and `useRangeStart` resample immediately on visibility restore only when a tick was skipped or elapsed ≥ interval. `apolloDefaultOptions.watchQuery.skipPollAttempt` is set to `skipPollWhenHidden`.
- Workspaces with 0 agent sessions (and empty `mine: true` sidebar / null not-found session) poll at the idle 25s cadence rather than 5s forever; opening `GlobalSearchDialog` starts **0** background pollers; `useDatabaseInsights`, `useBillingOnboarding` default, and `useResourceLimits` align to `RESOURCE_POLL_INTERVAL_MS` (`25_000`) or `60_000` (outside Chrome's `26_000..32_000` QUIC idle band).
- A static poll-hygiene invariant test passes in `yarn test` and rejects any new ungated `pollInterval` / `startPolling` / `useConvergingPoll` / `useBuildPolling` / `useSettlingPoll` / `setInterval` poller.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm diagnoze where we need performance optimization for dashboard` (2026-12-14, item 3), independently verified and reshaped by adversarial verifier at `0f1c35c17e` (preserving ADR087 fail-closed focus withdrawal, splitting `checkedAt` for `use-resource-actions.ts`, dropping `InviteDialogs` because its `useEffect` is mandatory SSR hydration safety, and dropping Render-parity cadences on `use-service-jobs.ts:49` and `use-group-pages.ts:111`):
  - `dashboard/src/features/capabilities/context/capabilities-provider.tsx:230-276,312-328,354-418` (98 `useCapabilities()` call sites across 92 files; sole `checkedAt` consumer is `use-resource-actions.ts:54`).
  - `dashboard/src/features/onboarding/components/payment-setup-gate.tsx:46-53` fires unbatched `BillingReadiness` (`STRIPE_READS`) while `capabilities.loaded === false`, triggering audited 403s for Viewer/Contributor and ~400ms Stripe lookups for Developer.
  - 6 unmemoized route/metrics Context providers (`routes/blueprints.$blueprintId.tsx:262`, `databases.$databaseId.tsx:249` + `use-database-lifecycle.ts:110`, `keyvalue.$keyValueId.tsx:211`, `sandbox-groups_.$sandboxGroupId.tsx:218`, `services.$serviceId.metrics.tsx:274`, `webhook.$webhookId.tsx:180` + `use-webhook.ts:77`).
  - 15 verified ungated hidden-tab timers/pollers: 5 `setInterval`s (`use-live-range.ts:50-53`, `use-group-pages.ts:70`, `router/page.tsx:74`, `use-now.ts:31`, `session-detail-header.tsx:162`) and 10 Apollo pollers (`use-agent-repo-environment-builds.ts:41,95`, `use-agent-repo-environments.ts:36`, `database-version-upgrade.tsx:162`, `use-database.ts:40`, `use-recovery.ts:126`, `use-key-value.ts:37`, `router/data.ts:21`, `use-group-pages.ts:331,409`).
  - Idle/buggy poll storms: `use-agent-sessions.ts:182-189`, `use-agent-session-tree.ts:38-44`, `use-agent-session.ts:46`, `global-search-dialog.tsx:139-147`, `use-database-insights.ts:72,84`, `use-billing-onboarding.ts:117`, `use-resource-limits.ts:77`.
- **Goal linkage:** `docs/ADR008-vision.md` — cuts browser main-thread waste and eliminates hidden-tab GraphQL/Stripe/OpenFGA/Prometheus traffic hitting `bex-api`.
- **Expected outcome:** Background tabs go completely quiet, 25s app-wide shell re-render pulses stop, duplicate focus aborts disappear, and non-Billing roles stop generating 403/Stripe chatter.
- **Why now:** Directly lowers unnecessary `bex-api` and Stripe traffic alongside `w22/blocked/m1089`–`m1090`'s backend capacity work and closes regressions accumulated since `w9-routine/m62`.
- **Render parity:** Omitted — changes only background poll gating, idle cadence alignment, and React context identity; rendered output and API contracts are unchanged (same precedent as `w9-routine/done/m62`).

## Results

Verified 2026-12-20 on the shipped tree:

- **Unchanged 25 s poll.** A `useCapabilities()` consumer renders 0 more times over two unchanged polls. `useCapabilityReceipt()` advances to the newer receipt, and `allows("can_create")` stays true 50 s after the first answer (`use-capabilities.test.tsx`, "re-renders no consumer…"). `resource-action-freshness.test.tsx` passes, now driving the receipt through `useCapabilityReceipt`.
- **Expiry.** Once polls stop answering, the answer expires exactly 30 s after its last receipt, not its first (`stale: true`, `allows()` false, `reasonKey` `capabilities.grantStale`).
- **Tab return.** `visibilitychange` and `focus` fired together send 1 `ViewerCapabilities` request with `fresh: true`. Its signal is not aborted, and eligibility is withdrawn until it answers. A later focus withdraws and asks again. ADR087's "stays denied while a focus re-check runs" test is green.
- **Payment wall.** `PaymentSetupGate` sends no `BillingReadiness` while capabilities are checking or unavailable, and none for a caller without `can_manage_billing`. It still renders the page (`payment-setup-gate.test.tsx`).
- **Route contexts.** The `blueprints`, `databases`, `keyvalue`, `sandbox-groups`, metrics (`ChartEmptyContext`) and `webhook` context values are memoized. `useDatabase`'s and `useKeyValue`'s `refetch`, `useDatabaseLifecycle`'s result and `useWebhook`'s result keep their identity across a re-render (identity tests in each hook's suite).
- **Hidden tabs.** With `document.hidden`, these send no request and cause no timer re-render:
  - `useLiveRange`, `useRangeStart` and `useNow`;
  - `RouterContent`, via `useNow(30_000)`;
  - `SessionDetailHeader`, via `useNow(1_000)`;
  - the 10 Apollo pollers.

  On show, `useLiveRange` and `useRangeStart` resample once only if a full interval passed. `apolloDefaultOptions.watchQuery.skipPollAttempt === skipPollWhenHidden`, and `default-options.test.tsx` shows a query polled through `pollInterval` or `startPolling` sends nothing while hidden.
- **Idle polls.** A resolved not-found agent session polls at 25 s. Empty session lists already did, since w35/m1141. Opening ⌘K reads its 6 polling lists with `poll: false`. Cadences are now:
  - DB Insights' parameter reads: 25 s;
  - `useBillingOnboarding`'s default: 25 s;
  - `useResourceLimits`: 60 s, the Usage page's cadence.

  `poll-cadence-invariant.test.ts` passes.
- **Guard.** `poll-visibility-invariant.test.ts` passes with an empty `ALLOWED`. Removing one gate from `use-key-value.ts` and one from `use-now.ts` fails it, naming each file and line.
- **Suites.** `cd dashboard && yarn lint && yarn test` passes.
