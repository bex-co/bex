# w22 · m1043 — Render's Terraform provider runs with a fine-grained API key holding only what each resource needs

**Worker:** worker22 **Goal:** a bex user who gives Terraform the least API key Render's permission table calls for can create, refresh, import and destroy each provider resource. A refresh by a key that may not read env group values keeps the values already in state, as provider PR #120 does against Render. **Status:** done (2026-12-13: on production at pin `f671026b8f7f`, all 28 tests that pass with an Admin's key pass with their package's least key, and a key without `env_group_values: read` refreshes an env group with an empty plan and its values kept. One grant differs from Render's table: Monitoring Read does not cover the stream-settings reads, filed as [w22/080](../080.md). The harness mints and revokes a key with `TF_VERIFY_KEY_GRANTS`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Map each provider resource's and data source's API calls to Render's permission areas and levels: the least key per package — **DONE** | 45m | — |
| [t002](done/t002.md) | The harness mints a key with the grants it is given (`TF_VERIFY_KEY_GRANTS`) for a run, and revokes it after — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Run each package with its least key on `dev-10`, and refresh `render_env_group` with a key that may not read its values — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Grades in the checklist and ADR018, and each mismatch filed — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~4h25m**.

## Definition of done

1. `docs/terraform-compatibility-checklist.md` has a least-key table: for each provider package, the permission areas and levels its calls need by Render's table, and the grants the run used.
2. On `dev-10`, each package's tests that pass with an Admin's key also pass with that package's least key. Any that fail are graded, with the refused request and its status.
3. A `terraform refresh` of a `render_env_group` by a key without `env_group_values: read` keeps the values already in state, and the plan stays empty. For a generated value the provider cannot know, it gives the provider's documented error ("Grant permission to read environment group secrets"). bex's answer omits `envVars` and `secretFiles` as Render's does (w36/m921).
4. Each case where Render's table grants a call and bex answers 403, or denies it and bex allows it, has a board item.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-11 (Terraform provider run), item 4. Checked again and filed by `/pm them to w22` on 2026-12-12 at `origin/main` `5f66615a4b`.
  - Render made fine-grained API keys generally available on 2026-11-18 ([render-changelog.md](../../../../docs/render-artifacts/render-changelog.md), row 2026-11-18).
  - Provider PR #120, "Keep EnvGroup State when Secret Values are Unavailable", was merged 2026-11-16 and is in the pinned v1.9.2. It handles exactly the answer a scoped key gets (`internal/provider/envgroup/models.go:22–47`).
  - bex has scoped keys:
    - per-area grants and one workspace per key: w9-routine/m496 and w9-routine/m539;
    - `keyPermissionOps` maps every operation to Render's table (`lego/backend/internal/api/key_permission_ops.go`);
    - `env_group_values: read` omission: w36/m921, [ADR018 § Environment config](../../../../docs/ADR018/environment-config.md).
  - Every Terraform run so far (A–N) used an Admin's key with all permissions. `python3 scripts/pm-search.py "fine-grained terraform"` finds no item.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); API keys ([ADR024](../../../../docs/ADR024-members.md), [ADR018 § Identity, workspaces & account](../../../../docs/ADR018/identity-workspaces-account.md)); Render's Terraform provider as a client to verify ([ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md)).
- **Expected outcome:** the Terraform checklist says which key each resource needs on bex. A grant bex enforces differently from Render's table becomes a filed item instead of a user's failed `apply`.
- **Why now:** Render's provider changed for scoped keys a month ago, and Render's docs now steer users to least-privilege keys. bex's scoped keys and the provider have never run together.
- **Render parity task:** omitted. This milestone changes the harness and the ledgers only, and each mismatch it finds is filed as its own item with its own parity check.
- **Ship gate:** none. Nothing here touches `lego/backend`.
