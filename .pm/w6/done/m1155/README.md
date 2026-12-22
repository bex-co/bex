# w6 · m1155 — `bex` and the unmodified Render CLI v2.44.0 run `blueprints list|create|plan|approve|update` against bex

**Worker:** worker6 **Goal:** bex's launcher imports Render CLI v2.44.0, its new public-alpha `blueprints` commands behave as `ea blueprints` already does on bex (branding, next steps, workspace handling), and the CLI compatibility checklist grades v2.44.0 from a production walk. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Bump the launcher's upstream pin to v2.44.0 and work through the pin-bump checklist — **DONE** | 50m | — |
| [t002](done/t002.md) | `bex blueprints …` is branded, prints `bex` next steps and addresses typed ids as `ea blueprints` does — **DONE** | 40m | t001 |
| [t003](done/t003.md) | A repeated `--shared-filesystem` is still refused while bex offers no shared filesystems — **DONE** | 20m | t001 |
| [t004](done/t004.md) | Grade v2.44.0 in the checklist from a production walk of the five commands — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

- `lego/cli/go.mod` and `lego/cli/UPSTREAM_RENDER_CLI.md` name v2.44.0 (`63b32e5557416e7ded5b7c032e2057c6349f9bbc`). `bash scripts/ops/bex-cli-validate.sh` and `cd lego/cli && go test ./...` pass, and `scripts/render-schema-drift.sh` reports no CLI release drift when run with a GitHub token.
- On production, in `bex-canary`, with a disposable Blueprint:
  - the unmodified `render` v2.44.0 and the `bex` launcher both complete `blueprints list`, `create`, `plan`, `approve` and `update`;
  - `bex blueprints …` prints `bex` in every next step;
  - `ea blueprints` still works.
- [docs/cli-compatibility-checklist.md](../../../../docs/cli-compatibility-checklist.md) grades v2.44.0's new and changed commands with that evidence.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (Render's official clients at their 2026-12-14 releases), item 3. The user had it verified against `origin/main` `20761f1827` and filed it ("verify if they are valid, if yes, then /pm them to w6").
  - **Render:** `render-oss/cli` v2.44.0 (2026-12-14T18:26Z):
    - "Alpha: `render blueprints list`, `create`, `plan`, `approve`, and `update` to manage Blueprints. The `render ea blueprints` commands still work" (#964, `ce5850c`). It registers the same commands twice and changes their next-step text in `pkg/blueprint/output.go`; the wire calls are unchanged.
    - "`render sandboxes create` accepts `--shared-filesystem` more than once" (#986, `ef9e0dc`).
  - **bex at `20761f1827`:** `lego/cli/UPSTREAM_RENDER_CLI.md` pins v2.43.0 (`87602d9d18fc`). `ea blueprints` paths appear by name in:
    - `runtimeStdout` (`lego/cli/internal/branding/runtime.go:141-144`), the next-step rewrite;
    - `usesDirectResourceAddress` (`lego/cli/main.go:344`), which skips the workspace read for a typed id;
    - the docs map (`lego/cli/internal/branding/branding.go:54`).
    The new `blueprints` paths are in none of them.
  - **The drift job:** on 2026-12-14 `render-schema-drift.sh` could not read the release without a GitHub token. `gh api repos/render-oss/cli/releases` lists v2.44.0 as the latest.
- **Goal linkage:** the fifth surface: Render's own CLI pointed at bex, never a bex competitor ([`.pm/DO_NOT_DO.md`](../../../DO_NOT_DO.md), first-party CLI). See also [ADR018 § CLI runtime copy: `ea blueprints` next steps](../../../../docs/ADR018/render-operation-omissions.md#cli-runtime-copy-ea-blueprints-next-steps-w2m263).
- **Expected outcome:** a user who follows Render's new `render blueprints` instructions, with Render's CLI or with `bex`, gets the same result on bex, and the bex launcher never tells them to run `render`.
- **Why now:** Render's docs and CLI help now lead with `render blueprints`, and without this the launcher's new commands would print `render` next steps and read the workspace for a typed id.
- **Render parity task included (t005):** the CLI's commands and output change.

## Result (2026-12-21)

- **Already met by w2/m1158 (`5eac77bfe1`, 2026-12-15):** the v2.44.0 pin and the `blueprints` entries in `runtimeStdout` and the typed-id list. That milestone graded the commands from a dev-2 walk with the launcher only.
- **This milestone:**
  - walked production in `bex-canary` with the unmodified `render` v2.44.0 and `bex`, and recorded it in [docs/cli-compatibility-checklist.md](../../../../docs/cli-compatibility-checklist.md) § Scoped v2.44.0;
  - recorded both CLIs' refusals of a repeated `--shared-filesystem` on production;
  - made ADR018 § CLI runtime copy name both paths;
  - added the tests below.
- **Tests:**
  - two that walk the pinned tree, so a pin cannot add a command under `ea blueprints` without its root twin (`TestRuntimeStdoutCoversBothBlueprintPaths`, `TestBlueprintTwinsAddressTypedIDsAlike`);
  - one for `plan` and `update` next steps in every format on both paths;
  - stale-workspace cases for the root paths.
- **Parity:** help, next steps and errors differ from Render's CLI only by the branding rewrite. REST, GraphQL and MCP agree on the walk's Blueprint, except for GraphQL's whole-second times ([w6/308](../../308.md)).
- **Deviation:** the drift clause of the first definition-of-done line held at v2.44.0 (w2/m1158, 2026-12-15). Render released v2.45.0 on 2026-12-17, so the script now reports that release, which is [w6/307](../../done/307.md).
