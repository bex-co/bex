# w28-routine · m1 — Every day a browser signs up on production, checks each step and deletes the account

**Worker:** worker28 **Goal:** a broken sign-up is found within a day, by bex and not by a new customer. **Status:** done (2026-12-26, `010b363fdf`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A QA sign-up's emailed code can be read from the shell — **DONE** | 45m | — |
| [t002](done/t002.md) | The skill `/qa-find-bugs-sign-up` — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Walk it once on production — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Schedule it every day — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 20m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, about 4h**.

## Definition of done

- `/qa-find-bugs-sign-up w28-routine` signs up on production in a real browser at 390 and 1280 px (email, emailed code, password, payment step), signs out and in again, and binds no card.
- After each run the account and its workspace are gone, confirmed in Kratos and in bex; a leftover of an interrupted run is removed by the next one.
- Nothing the run uses can read or delete an account whose address is not a QA sign-up address.
- The routine `sign-up-qa` is on the board every 24 hours, and the guard lists it with no problems. Its first scheduled run comes after this milestone closes, because a routine waits while a board item is ready; t003 is the proof that the walk works.

## Source + Goal linkage

- **Source:** the user, 2026-12-25: a daily walk of sign-up as `/qa-find-bugs-sign-up`, using a browser, that deletes what it created. From the `/recap-fix-by-the-way` of the same day, item 2.
- **Goal linkage:** open signup and first-run activation (`docs/ADR075-user-onboarding.md`).
- **Expected outcome:** a sign-up that stops working shows up in a filed finding the same day.
- **Why now:** production's sign-up order changed on 2026-12-23. It depends on Kratos, the mail relay, bex-api and the dashboard together, and no QA skill or routine walks it.
- **Render parity:** omitted. This adds a QA skill, a script and a schedule, and changes no REST, GraphQL, MCP or dashboard surface.

## Mail to the QA addresses (for the user, not a gate)

A walk sends about four emails to `qa-signup-…@bex.co`, addresses with no route in Cloudflare Email Routing. Unless its catch-all rule is on, Cloudflare rejects mail to an address with no rule ([docs](https://developers.cloudflare.com/email-routing/setup/email-routing-addresses/), read 2026-12-26), so each address is likely to leave a bounce at SendGrid. The walk works either way: it reads the code from the database.

To have the mail accepted and dropped, in Cloudflare → `bex.co` → Email → Email Routing → Routing rules, turn **Catch-all address** on with the action **Drop**. That drops mail to every `bex.co` address that has no rule of its own, not only these: Cloudflare has no rule for a prefix. The narrower way is a Worker as the catch-all that drops `qa-signup-*` and rejects the rest.

## Closeout (2026-12-26)

1. **The walk holds on production.** An agent that had not seen the skill being built ran it at 390 and 1280 px: email, emailed code, password, payment step, sign out, sign in, delete. Every step passed and no card was entered ([t003](done/t003.md)).
2. **Nothing is left.** `scripts/qa-sign-up-code.sh --accounts`, which reads Kratos and bex, printed `none` after the run and again at closeout. The run also removed the account of a sign-up interrupted at the payment step.
3. **Only QA addresses.** The script refuses any other address before it calls the cluster, and removing that check fails its test ([t006](done/t006.md)). Accounts are deleted only in their own session, through the product.
4. **The routine is scheduled.** The guard lists `sign-up-qa` as due with no problems ([t004](done/t004.md)). It has not run on schedule yet: it waits until the workstream's inbox is empty.

Filed on the way: [001](../../001.md), [002](../../002.md), [003](../../003.md).
