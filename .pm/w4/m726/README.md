# w4 · m726 — A new Free Key Value instance is in-memory with Render's 25 MB, and moving it to a paid plan warns that its data is deleted, as on Render

**Worker:** worker4 **Goal:** a Free Key Value created from now on matches Render's Free tier — 25 MB, in memory, no volume — on every surface, upgrading it warns in Render's words, and stores that already exist keep their data. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's Free Key Value contract, and keep existing free stores as they are | 30m | — |
| [t002](t002.md) | A new Free Key Value instance runs with 25 MB and no volume claim | 1h15m | t001 |
| [t003](t003.md) | Persistence on Free is Off on every create and update surface | 1h | t002 |
| [t004](t004.md) | Free to paid: the volume appears, and the Compute confirm warns that the data is deleted | 1h | t002 |
| [t005](t005.md) | The plan pickers carry Render's Free Key Value note, in eight locales | 45m | t003 |
| [t006](t006.md) | ADR021 and ADR018 say what shipped; live check on dev-4 | 45m | t004, t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, about 6h30m**.

## Definition of done

1. A Free Key Value created after this milestone has `maxmemory` 25 MB, no volume claim and `persistenceMode` `off` on REST, GraphQL, MCP, Blueprint and the dashboard; a durable mode on it is refused.
2. Upgrading such a store to a paid plan gives it a volume and durable persistence, and the dashboard confirm shows "Free instances have no persistence, so all existing data will be deleted.".
3. The create page and Compute section show Render's Free note in all eight locales.
4. Free stores created before it are unchanged, and ADR021 and ADR018 say so.
5. Verified live on dev-4 (t006).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-11-30 (the aspect: the Free compute plan — what Render refuses, tells and withholds on a Free instance, as [render.com/docs/free](https://render.com/docs/free) and Render's public dashboard bundle, entry `index-D5V4ZgbE.js` read 2026-11-30 without sign-in, show), filed by `/pmx them to w4` at `origin/main` `3cf8c29a61`, item 2.
- **Evidence:** [render.com/docs/free](https://render.com/docs/free) § Free Key Value (in memory, data lost on restart and on upgrade); Render's price table (25 MB); Render's bundle (the Free note and the upgrade warning, quoted in t001). bex: `lego/types/tiers/tiers.yaml:174-180` (128Mi, `storageGB: 1`), ADR021 line 69 ("a conscious divergence", no user sign-off).
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)): a divergence stands only when ADR018 records the user's sign-off. `w4/m712` set the precedent that an unsigned "conscious divergence" does not stand.
- **Expected outcome:** Free Key Value behaves as on Render, and new Free stores stop holding a Hetzner volume (at least 10 GB each, on `hcloud-volumes`) and five times Render's memory.
- **Why now:** signup is open (2026-11-21), and every new Free Key Value adds a volume and memory that Render's Free tier does not give.
- **Open decision, recorded as the proposal's recommendation (not a user decision):** matching Render is the default under ADR008. The user may instead sign off bex's more generous durable Free tier in ADR018 § Other datastores & storage, which retires this milestone. Grandfathering existing Free stores (t001) and refusing an explicit durable mode on a new Free store (t003) are the proposal's recommendations too.
- **Render parity task:** included (t007): REST, GraphQL, MCP, Blueprint and the dashboard change.
