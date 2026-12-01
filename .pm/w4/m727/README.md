# w4 · m727 — A Free web service's Events, Deploys and Settings pages and the plan pickers say what Free means, as Render's do

**Worker:** worker4 **Goal:** a Free web service's owner sees, where Render shows it, that the service sleeps when idle, where its free usage stands, and what Free does not include. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's three Free surfaces and pick each link's bex target | 30m | — |
| [t002](t002.md) | Events and Deploys show Render's spin-down notice on a Free web service | 1h15m | t001 |
| [t003](t003.md) | Settings → General points a Free service at its remaining free usage | 30m | t001 |
| [t004](t004.md) | The plan pickers say what Free means for a web service and a Postgres database | 45m | t001 |
| [t005](t005.md) | Eight locales | 45m | t002, t003, t004 |
| [t006](t006.md) | Walk a Free and a paid web service on dev-4 and production | 45m | t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, about 5h45m**.

## Definition of done

1. A Free web service that is not suspended shows "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more." with **Upgrade now** (to Compute) on its Events and Deploys pages; a paid or suspended service does not.
2. A Free service's Settings → General shows "See remaining free usage, or learn about free service limits." with working links (or the Usage link alone, as t001 records).
3. The web service plan pickers and the Postgres create page show Render's Free notes (web without "one-off jobs").
4. All eight locales; loading frames match the ready state; walked at 1440 and 390 px (t006).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-11-30 (the aspect: the Free compute plan — what Render refuses, tells and withholds on a Free instance, as [render.com/docs/free](https://render.com/docs/free) and Render's public dashboard bundle, entry `index-D5V4ZgbE.js` read 2026-11-30 without sign-in, show), filed by `/pmx them to w4` at `origin/main` `3cf8c29a61`, item 3.
- **Evidence:** Render's bundle (`qN`, the Settings General notice and `Zj`, quoted in t001). None of the strings exists in bex's dashboard; `w8/178` quotes the spin-down notice only as evidence for the activator hold.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a Free user learns that the service sleeps and how much Free usage is left before either surprises them.
- **Why now:** signup is open (2026-11-21); Free users are the largest new group and today get no such notice.
- **Divergence for the user's sign-off:** the web note leaves out "one-off jobs" because they are an anti-goal ([`.pm/DO_NOT_DO.md`](../../DO_NOT_DO.md)), the same choice `w1/m693` records. The Render parity task records it in ADR018.
- **Not a duplicate of:** `w1/m693` (the Shell and Disk upgrade dialog), `w3/125` (the suspended notices), `w8/m126` (free database expiry notices).
- **Render parity task:** included (t007): dashboard pages change; REST, GraphQL and MCP do not.
