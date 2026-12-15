# w4 · m1189 — Every unsigned divergence and every partial row in ADR018 carries one marker and names a live owner, and a check keeps it so

**Worker:** worker4 **Goal:** an ADR018 divergence the user has not signed off reads one way everywhere and names the open or parked item that will build Render's behavior or ask for the sign-off, every ◐ or ✖ row names its owner, and CI refuses a change that leaves either without one **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | One marker for an open divergence, history reworded, two wrong marks corrected — **DONE** | 45m | — |
| [t002](done/t002.md) | `scripts/adr018-owners.py`: every marker and every ◐/✖ row names a live owner, an anchor or a sign-off — **DONE** | 45m | t001, w4/m1188/t001 |
| [t003](done/t003.md) | File the sign-off digest for `/unblock`, with Render's evidence and a recommendation per divergence — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Point every marker and row at its owner, filing build notes where no decision is needed — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t005, t006 |

7 tasks, 240m (4h).

## Definition of done

1. An open divergence in `docs/ADR018/*.md` reads `**Unsigned divergence:**` followed by its owner link (an open or blocked board item) or a `DO_NOT_DO.md` / `#AUTH-…` anchor. The phrases "not signed off", "awaiting … sign-off", "pending … sign-off", "unsigned" and "until the user decides" appear nowhere else in the section files, so a past one reads as past ("had no sign-off" in a dated sentence, or reworded).
2. Every row with a ◐ or ✖ cell names an open or blocked owner, a `DO_NOT_DO.md` or `#AUTH-…` anchor, or a recorded sign-off.
3. `python3 scripts/adr018-owners.py` exits 0 on `main`, runs in CI on changes to `docs/ADR018/` or `.pm/`, and exits 1 naming the file, line and phrase for each fixture that breaks rule 1 or 2.
4. One inbox note lists every unsigned divergence that waits on the user, each with Render's evidence and a recommendation, so `/unblock` can take them in one sitting.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity` 2026-12-14, item 3, verified on `main` at `28c5cfd4b1`; filed to w4 by `/pm them to w4`.
  - Six spellings of an open divergence are in use ("not signed off", "awaiting the user's sign-off", "pending the user's sign-off", "unsigned", "Different, unsigned", "until the user decides"), and the same words describe past ones ("replacing the unsigned `—` omission", "w4/285 had kept it … with no sign-off"), so no check can tell open from history.
  - Unsigned divergences with no live owner in their paragraph (2026-12-14 census): `billing-invoicing.md` rows Invoices (Pay Now on an uncollectible invoice), Unpaid invoice (grace and enforcement choices), Billing email (which notices reach it), Billing info (tax ID field, Bill-to without info) and Included usage (the 80% and exhaustion emails, "Owner: none open"); `identity-workspaces-account.md` Avatars (the Deploys byline on a phone) and Help menu (Chat, recorded by w2/132, done); `managed-postgres.md` Datadog's node-wide `system.cpu.num_cores` and `system.mem.*`, and the `C`/`C` collation of databases created before the change; `other-datastores-storage.md` object storage's bex-chosen values; `render-operation-omissions.md` the sandbox storage cap (`BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE`, whose parity-sufficient value is 0); `services-lifecycle.md` Suspend / Resume (a refusal toasts the server's reason, not Render's sentence) and the Runtime row (owned by [w4/851](../../851.md) from 2026-12-14).
  - ◐ or ✖ rows with no live owner, anchor or sign-off: Sales tax and VAT collection, Outbound SMTP ports, Paid-intent payment-method gate, Suspend / Resume, Request duration / upload timeout; and PR preview environments, marked ✖ though `DO_NOT_DO.md` declines it.
  - Mislabelled: `deployment-sources-iac.md`'s Blueprint Key Value default `starter` is "awaiting the user's sign-off" though it is Render's blueprint-spec default.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [AGENTS.md](../../../../AGENTS.md): "A divergence stands only when its section file under docs/ADR018/ records the user's sign-off." An unsigned divergence with no owner is neither built nor put to the user.
- **Expected outcome:** every difference from Render is either being built, waiting on a named item, or signed off, and `/unblock` can put the open ones to the user in one pass.
- **Why now:** none of these reaches `/loopx` or `/unblock` today, and each milestone that records a new "awaiting sign-off" adds another under a new spelling.
- **Render parity task:** omitted. The milestone changes docs, a CI script and board notes, with no REST, GraphQL, MCP or dashboard surface; the build notes t004 files carry their own.
