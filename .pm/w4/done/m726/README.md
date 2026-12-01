# w4 · m726 — A new Free Key Value instance is in-memory with Render's 25 MB, and moving it to a paid plan warns that its data is deleted, as on Render

**Worker:** worker4 **Goal:** a Free Key Value created from now on matches Render's Free tier — 25 MB, in memory, no volume — on every surface, upgrading it warns in Render's words, and stores that already exist keep their data. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's Free Key Value contract, and keep existing free stores as they are — **DONE** | 30m | — |
| [t002](done/t002.md) | A new Free Key Value instance runs with 25 MB and no volume claim — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Persistence on Free is Off on every create and update surface — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Free to paid: the volume appears, and the Compute confirm warns that the data is deleted — **DONE** | 1h | t002 |
| [t005](done/t005.md) | The plan pickers carry Render's Free Key Value note, in eight locales — **DONE** | 45m | t003 |
| [t006](done/t006.md) | ADR021 and ADR018 say what shipped; live check on dev-4 — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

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
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): a divergence stands only when ADR018 records the user's sign-off. `w4/m712` set the precedent that an unsigned "conscious divergence" does not stand.
- **Expected outcome:** Free Key Value behaves as on Render, and new Free stores stop holding a Hetzner volume (at least 10 GB each, on `hcloud-volumes`) and five times Render's memory.
- **Why now:** signup is open (2026-11-21), and every new Free Key Value adds a volume and memory that Render's Free tier does not give.
- **Open decision, recorded as the proposal's recommendation (not a user decision):** matching Render is the default under ADR008. The user may instead sign off bex's more generous durable Free tier in ADR018 § Other datastores & storage, which retires this milestone. Grandfathering existing Free stores (t001) and refusing an explicit durable mode on a new Free store (t003) are the proposal's recommendations too.
- **Render parity task:** included (t007): REST, GraphQL, MCP, Blueprint and the dashboard change.

## What shipped (2026-12-01)

- **t001, t006, t007:** [ADR021 § 2](../../../../docs/ADR021-keyvalue-management.md) records Render's Free Key Value contract and the grandfathering rule, and replaces w6/m127's unsigned "conscious divergence". The Key Value row of [ADR018 § Other datastores & storage](../../../../docs/ADR018/other-datastores-storage.md) says what shipped, with its two residual divergences: the typed `sudo clear key value <name>` phrase the upgrade review keeps, and Render's Maxmemory Policy lock on Free, filed as `w4/765`. [render-artifacts/key-value.md § Plan review](../../../../docs/render-artifacts/key-value.md) is amended too.
- **t002 (operator):** `tiers.yaml` `free` is 25Mi of memory, the whole `maxmemory` budget (26214400 bytes), in a 64Mi container (`containerMemory`), with `storageGB: 0`. The 39Mi above the budget is for Valkey's process baseline, 50 clients' buffers and allocator fragmentation. `withVolume` (128Mi, 1 GB) is the shape an older Free store keeps (`ValkeyCatalog.ForStore`). A new Free StatefulSet has no claim template, a 64Mi `emptyDir` at `/data`, no persistence initializer, no LUKS passphrase, and `--appendonly no --save ""` whatever the spec says. Its status records `allocatedStorageGB: 0` and `StorageReady` reason `StorageInMemory`.
- **t003 (backend):** `keyvalue.SettleFreeSpec` is shared by REST, GraphQL and MCP create and update, GraphQL `updateKeyValuePlan`, and the Blueprint create, sync and plan. A new Free store with no mode gets `off`. A durable mode on a store that stays in memory, or `storageGB` on a Free create, is refused with `400 KEY_VALUE_FREE_IN_MEMORY`, naming the field and a paid plan as the remedy (REST's Render-shaped body carries no code). Views carry `inMemory` (GraphQL, REST, MCP). The dashboard's create form locks Persistence Mode at Off on Free.
- **t004:** an upgrade from an in-memory store takes `journal_snapshot` unless the write names a mode. The operator deletes the claimless StatefulSet (foreground) and creates one with the paid claim. The plan review shows Render's "Free instances have no persistence, so all existing data will be deleted." for an in-memory store only.
- **t005:** Render's Free note shows under the plan list on the create page (Free chosen, the route skeleton included) and in an in-memory store's Compute section. It is in all eight locales, with Render's review sentence and the locked-persistence hint.

## Live check on dev-4 (t006, 2026-12-01 08:43–08:53 UTC)

The shared cluster's operator was rebuilt from this tree (`bash scripts/mock-cluster.sh operator`) and dev-4's bex-api from it (`bash scripts/dev-env.sh 4 up`). Two throwaway Kratos users, registered and email-verified through dev-4's Mailpit, made workspaces `tea-dc78k59jg4r6h1ravbe0` (disposable) and `tea-dc78kt9jg4r6h1ravbgg` (disposable).

1. **REST** `POST /v1/key-value` with `plan: free` and `persistenceMode: journal_snapshot`: `400`, "Free Key Value instances have no persistence, so persistenceMode must be off on the free plan, not "journal_snapshot"; choose a paid plan (starter or larger) for snapshot or journal_snapshot", `params.field: persistenceMode`. The same create without the mode: `201`, `options.persistenceMode: off`, `inMemory: true`.
2. Once Ready: no claim template and no PVC, a 64Mi `emptyDir` `data` volume, a 64Mi container, args `--appendonly no --save "" --maxmemory 26214400` (`CONFIG GET maxmemory` 26214400), no init container, `status.allocatedStorageGB` empty, and `StorageReady` reason `StorageInMemory`.
3. `SET greeting hello`, `SET counter 42`, `DBSIZE` 2. After the pod was deleted (new pod UID) the store read `DBSIZE` 0, and `GET greeting` was nil.
4. **REST** `PATCH {"persistenceMode":"snapshot"}`: `400`. **GraphQL** `updateKeyValuePlan(plan: "starter")`: `plan: starter`, `persistenceMode: journal_snapshot`, `inMemory: false`, `status: config_restart`. The operator read "moving the in-memory Free instance onto a volume for its new plan; its data is deleted" while the old StatefulSet (UID `55a0660f…`) went. A new one (UID `777dc41d…`) claimed 1Gi on `hcloud-volumes` with 256Mi. PVC `data-red-dc78k7hjg4r6h1ravbf0-0` was Bound and the store Ready within 10 s, with `persistenceMode: journal-snapshot` and `allocatedStorageGB: 1`.
5. **Dashboard** (the tree's dev server against dev-4, headless Chromium, 1280×1000): `/new/redis` opened with Free selected, "Free 0.1 CPU 25 MB RAM 50 connections $0.00/month", Persistence Mode disabled at "Off" with the hint "Free instances aren't backed by a persistent disk, so persistence is Off.", and Render's Free note under the plan list. On Starter, the control returned to "Journal + Snapshot" and the note went. Free store `m726-ui-free` was created from the form. Its Info page showed the Free note in the Compute section and a locked Persistence Mode card with no edit button. Starter → Save opened the review "Your Key Value instance will be unavailable while updating. Free instances have no persistence, so all existing data will be deleted. To continue, type sudo clear key value m726-ui-free". After the phrase, Upgrade compute moved it to Starter with `journal-snapshot` and a Bound 1Gi PVC.
6. No Free store created before this change was on the cluster, so the grandfathering rule is verified by envtest (`keeps a Free store that has a volume…`) and by `TestOlderFreeKeyValueTemplateIsUnchanged`, which builds the StatefulSet from the pre-m726 catalog entry and from `withVolume` and finds them identical.

Afterwards both stores were deleted.

## Simplify and test coverage (t008, t009)

`/simplify` ran over the diff with three reviewers (reuse, quality, efficiency). Applied:

- `keyvalue.inMemory` reads `tiers.Valkey.EffectiveStorageGB` and is unexported. `SettleFreeSpec` takes a create's own mode as declared, and its refusals name `core.FreePlanID`.
- The operator decides in-memory from the resolved plan everywhere. `replaceInMemoryKeyValue` deletes only a StatefulSet the KeyValue controls, and its requeue is the 10 s storage backstop, since the StatefulSet and pod watches drive it.
- The Blueprint plan lists the `persistenceMode` change an upgrade makes, as the apply writes it. A view reads `off` for an in-memory store whatever a hand-written spec says. The dashboard uses `isFreeDatastorePlan`, does not lock persistence on a failed catalog, and asks for the phrase on any in-memory upgrade.
- The tests reuse the packages' helpers (`kvSpec`, `kvGQLSchema`, `countKeyValues`, `keyValuesBlueprint`, `storedKeyValue`, `starterValkeyTier`).

Left as they are: the `ServerMemory` accessor's name, a `"data"` volume-name constant (pre-existing literals), and a shared envtest cleanup helper.

Test coverage, checked by reverting each guard in turn, each failing its test:

- operator: forced Off args and the 25 MB budget (`TestValkeyArgsInMemory`), `withVolume` (`TestOlderFreeKeyValueTemplateIsUnchanged`), and the claim skip and StatefulSet replacement (envtest).
- backend: the durable refusal (`TestSettleFreeSpec`, `TestRESTFreeKeyValueCreateIsInMemory`), the upgrade default (`TestFreeKeyValueUpdateIsInMemoryUntilItUpgrades`), the Blueprint sync settle and plan field (`TestBlueprintFreeKeyValueIsInMemory`), and the view's Off (`TestInMemoryFreeKeyValueReadsOffWhateverItsSpecSays`).
- dashboard: the create lock and submitted Off, Render's review sentence and its phrase, the Persistence Mode card lock, and the `inMemory` mapping.

