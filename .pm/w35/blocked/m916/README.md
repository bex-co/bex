# w35 · m916 — Require ownerId on public REST log queries and live tails

**Worker:** worker35 **Goal:** All three REST operations reject missing ownerId with a documented 400. Explicit log requests succeed through the CLI, dashboard, and supported mobile app. **Status:** blocked (t001 done; mobile rollout required)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Send ownerId from first-party REST log callers — DONE | 40m | — |
| [t002](t002.md) | Restore required ownerId on log REST operations | 45m | w35/m916/t001 |
| [t003](t003.md) | Document required log workspace selection | 15m | w35/m916/t002 |
| [t004](t004.md) | Render parity | 15m | w35/m916/t003 |
| [t005](t005.md) | Simplify | 15m | w35/m916/t004 |
| [t006](t006.md) | Test coverage | 30m | w35/m916/t004 |
| [t007](t007.md) | Closeout | 15m | w35/m916/t005, w35/m916/t006 |

## Definition of done

All three REST operations reject missing ownerId with a documented 400. Explicit log requests succeed through the CLI, dashboard, and supported mobile app.

## Source + Goal linkage

Render marks ownerId required for [log reads](https://api-docs.render.com/reference/list-logs), [label values](https://api-docs.render.com/reference/list-logs-values), and [subscriptions](https://api-docs.render.com/reference/subscribe-logs). bex relaxes it and defaults to a workspace. Explicit workspace selection matters for multi-workspace clients. See [ADR018 Application logs](../../../../docs/ADR018/logs.md). w4/m883 already shipped label filtering, so the prior sequencing dependency on the local draft m865 is unnecessary.

Render parity applies to the customer-facing changes.


## Mobile rollout prerequisite

The pinned official Render CLI supplies `OwnerId` from the selected workspace in its log loader. Dashboard live and paused streams now add `ownerId` from the selected workspace. The mobile service Logs screen now scopes both history and live tail to the selected workspace.

[bex mobile v0.3.1](https://github.com/bex-co/bex/releases/tag/bex-mobile%2Fv0.3.1) is the latest published release. Its log transport uses `/v1/logs` and `/v1/logs/subscribe` without `ownerId`, with no alternate transport. Older builds with that transport would receive a 400 on both routes after the required-parameter gate is restored. The mobile release workflow produces app-store binaries and no OTA rollout or minimum-version mechanism is configured.

Resume after a store release containing t001 is verified and the v0.3.1-and-earlier support boundary is established. Then update the REST request validator and existing API test and verification callers, and confirm omission is rejected before starting a stream. Render's documentation and pinned OpenAPI establish the required parameter. Its exact authenticated omission response remains unverified.
