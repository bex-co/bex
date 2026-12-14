# w35 · m1085 — The Environment page edits variables and secret files on their own cards, as Render's does

**Worker:** worker35 **Goal:** the Variables card and the Secret Files card each have their own Edit, draft and save, on a service's Environment page and on an environment group's page, as Render's do **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Separate draft, Edit, Cancel and Save for the Variables and Secret Files cards on a service — **DONE** | 90m | — |
| [t002](done/t002.md) | Secret Files card: Edit in read mode for existing files, and a save toast that names the card — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The same split on the environment group page — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Drop the w1/178 note from ADR018 — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- On a service's Environment page, editing secret files never opens the variables draft, and the reverse; each card saves only its own changes with the page's save choices.
- An existing secret file is edited from the Secret Files card's own Edit, and the save toast names the card.
- An environment group's page behaves the same.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files): an audit of Render's dashboard bundle (entry `index-DPzq91A4.js` and its chunks, read 2026-12-10), re-verified by hand at `origin/main` `ad55de5347`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** changing one secret file no longer means opening and saving every variable.
- **Why now:** the divergence is recorded in ADR018 (w1/178) without a sign-off, which the parity rule does not let stand.
- **Related:** w1/m700 (blocked) owns the save choices per service type on the same save bar.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: Render's dashboard bundle (entry `index-DPzq91A4.js`, read 2026-12-10; re-read 2026-12-14 on entry `index-CyDLP_q0.js` sha256 `1837e4b2a7079bba…` `S8`/`x8`, `VariablesActionButtons-D-pbiaMI.js` sha256 `bb28d43bc4b646b5…` `Ct`/`Er`/`yr`/`Lt`, `EditableEnvGroup-C-LM2y10.js` sha256 `649be8b35b129ace…` `nt`/`Je`, `evcommon-BIRSTIBW.js` sha256 `f72485cea859d513…`): each card (`isFile: false` / `isFile: true`) runs its own `Ct` state, form, `deployPreference`, `yr` compact-list height/scroll, `Er` header `Edit` button, card-local Cancel/Save choices footer, and `isFile`-keyed save toast & error message.
- bex (before): `dashboard/src/features/services/components/service-environment-editor.tsx` opened a single combined draft for both cards, offered only `Add secret file` on the Secret Files card in read mode, and shared one save bar across both cards.

## Outcome (2026-12-14)

- **Implementation (`t001`–`t003`):** split `EnvironmentEditor` (`dashboard/src/features/services/components/service-environment-editor.tsx`) and `environment-draft.ts` into independent Variables (`envEdit`) and Secret Files (`filesEdit`) drafts, edit sessions, row validations, sparse patches, compact-list hooks (`useCompactEnvList` in `use-compact-env-lists.ts`), per-kind reveal clears (`useSensitiveReveals`), picked save choices, save errors, and shared card-local `<CardSaveFooter>` across services, build sources, and environment groups (`env-group-editors.tsx`). Secret Files shows `Edit` in read mode (and in `EnvironmentCardsSkeleton` in `env-rows-skeleton.tsx`) when files exist; `updatedTitle` names the saved card directly; saving one card leaves any sibling draft open, stays on the page rather than navigating over an unsaved sibling draft, persists per-card reauth drafts cleanly (with legacy combined-draft migration in `parseStoredEnvironmentDrafts`), and hands the committed CAS revision forward on environment groups so sequential saves in one tab do not self-conflict. Per-card edit/error copy updated in all 8 locales (`dashboard/src/features/services/locales/*.ts`).
- **Ledger (`t004`):** removed the `w1/178` single-Edit divergence note from `docs/ADR018/environment-config.md`, updated the toast notes in `docs/ADR018/environment-config.md` and `docs/render-artifacts/service-environment-page.md`, and cited `w35/m1085`.
- **Render parity (`t005`):** verified against Render's live public bundle (2026-12-14, hashes above) on service, build source, and environment group cards; confirmed REST, GraphQL, and MCP sparse writes (`lego/backend/internal/secrets/batch.go`, `lego/backend/internal/envgroups/patch.go`) are unchanged. Empty-card auto-edit drift (`Ct` starts editable 0-row cards in `editing`, whereas bex starts empty cards in read mode per `w1/211`) recorded and filed as [w35/006](../../006.md).
- **Simplify (`t006`):** extracted shared `patchDraftRows`, `advanceDraftRevision`, `setCardFlag` (with no-op change detection), and `CARD_FOOTER_COPY` in `service-environment-editor.tsx`, deduplicated `reidentifyRows` and `parseCardDraft` in `environment-draft.ts`, and guarded `useSensitiveReveals.clear(kind)` against stale capability generations and no-op updates.
- **Test coverage (`t007`):** updated `environment-draft.test.ts`, `service-environment-editor.test.tsx`, `service-environment-oidc.test.tsx`, `build-source-tabs.test.tsx`, and `env-group-editors.test.tsx`, and added dedicated `w35/m1085` suites covering independent card editing, existing secret-file edits from Secret Files' `Edit`, page save choices and card-named save toasts, saving one card with a pending sibling draft (including staying on the page and env-group CAS revision handoff), independent 10-row compact-list expand/scroll, validation/cancel/save-failure isolation, and per-card reauth restoration. Full dashboard suite (`1,106` files, `17,388` tests), `yarn typecheck`, `eslint`, and `knip` passed.
