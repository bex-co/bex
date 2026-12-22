# w6 · m1159 — `bex` and the unmodified Render CLI v2.46.0 work against bex: Postgres 19 and its minor version, `sandboxes create` without `--region`, and `sfs delete`

**Worker:** worker6 **Goal:** bex's launcher imports Render CLI v2.46.0, the commands v2.45.0 and v2.46.0 changed behave on bex as on Render (with Render's CLI and with `bex`), the regenerated client's wire calls are re-diffed against bex-api, and the CLI compatibility checklist grades both releases from a production walk. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Bump the launcher's upstream pin to v2.46.0 and work through the pin-bump checklist — **DONE** | 45m | — |
| [t002](done/t002.md) | The help and run-time copy of the changed commands name bex — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Re-diff the regenerated client's wire calls against bex-api — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The drift script's CLI lines pass: release, client-only operations and client vocabulary — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Telemetry, skills, `ea` names and the pin-conditional rows at v2.46.0 — **DONE** | 30m | t001 |
| [t006](done/t006.md) | Grade v2.45.0 and v2.46.0 in the checklist from a production walk with both CLIs — **DONE** | 1h30m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 6h40m**.

## Definition of done

- `lego/cli/go.mod` and `lego/cli/UPSTREAM_RENDER_CLI.md` name v2.46.0 (`b9cd95553564a95d968a503ba6092bbc547c00dd`). `bash scripts/ops/bex-cli-validate.sh` and `cd lego/cli && go test ./...` pass.
- `scripts/render-schema-drift.sh`, run with a GitHub token, prints no "Render CLI release drift" line. It prints no "Render client-only operation" line for an operation that v2.46.0's client sends, and its client vocabulary for v2.46.0 matches `docs/render-artifacts/render-client-vocabulary.md`. Lines about a Render SDK pin belong to other items.
- On production, in `bex-canary`, the unmodified `render` v2.46.0 and the `bex` launcher each:
  - create a Postgres with `postgres create --version 19` (on the free plan, or a paid one within the $1 walk budget), whose details print `Version: 19` and a `MinorVersion` line, then delete it;
  - fail `sandboxes create --region <r>` as an unknown flag, and create a sandbox without the flag in its group's region (disposable, terminated at once);
  - list `32c-128g` in `sandboxes create --help`; with that plan, bex answers as [w41/001](../../../w41/done/001.md) records;
  - run `sfs delete <name>` as a preview, and `sfs delete <name> --confirm`, which deletes the filesystem once [w8-routine/m986](../../../w8-routine/blocked/m986/README.md)'s route is on production. Before then the walk records bex's answer and grades the row `[ ]`, naming that milestone;
  - still complete `blueprints list|create|plan|approve|update` on a disposable Blueprint, as on w6/m1155's walk.
- `bex` prints `bex` in every new help page, example and next step, and no new page links `render.com/docs`.
- [docs/cli-compatibility-checklist.md](../../../../docs/cli-compatibility-checklist.md) grades every command v2.45.0 and v2.46.0 changed, from that walk. `workflows signals send` and `workflows dev` are graded `[-]` (non-goal).

## Source + Goal linkage

- **Source:** [w6/307](../../done/307.md), filed by w6/m1155's closeout on 2026-12-21 and extended by routine `cli-qa` sweep 8e81 (w8-routine) on 2026-12-22. It was promoted by `/loopx w6` on 2026-12-21, at `origin/main` `2a2b7714da`.
  - **Render:** `render-oss/cli` v2.45.0 (2026-12-17, tag commit `40ec24a55dcc`) and v2.46.0 (2026-12-22 00:53 UTC, tag commit `b9cd95553564`). From the CHANGELOG and `git log v2.44.0..v2.46.0`:
    - "`render postgres create --version 19`" and "Postgres details now include the database's minor version" (`9a37b20`, #991; `pkg/text/postgres.go` prints `MinorVersion: <v>` or `MinorVersion: null`);
    - "**Breaking:** Removed `--region` from `render sandboxes create`. The flag never had an effect" (`f20e924`, #993);
    - "Alpha: `render shared-filesystems delete` (alias `render sfs delete`) … previews the filesystem by default; pass `--confirm` to delete" (`1af42c6`, #1017). It finds the filesystem in the list by id, then by name, and sends `DELETE /shared-filesystems/{id}`;
    - "`render sandboxes create --help` now lists the `32c-128g` sandbox plan" (the regenerated `SandboxPlan` adds `16c-32g`, `32c-64g`, `32c-128g`);
    - the regenerated client (`446fead` breaking, 150 endpoints; `3ebfca0`; `95c86b2`; `b66177a`). Its new operations are `CreateHostedRepoUploadUrl`, `LinkServicesToBuildSource`, `DeleteSharedFilesystem` and five workflow `Schedule` operations. `CreateBlueprint` and `CreateBlueprintSync` gained an `includePlan` query parameter, which `pkg/blueprint/repo.go` passes as `nil`. A sync carries a structured `plan`. A sandbox mount gains `readOnly`, and the sandbox read gains `connectHost`;
    - `workflows signals send` is unhidden, `workflows dev` serves signal steps and reads zstd payloads, and `golang.org/x/crypto` v0.61.0, `golang.org/x/net` v0.65.0 and `klauspost/compress` v1.20.2 are bumped. Upstream stays on `go 1.27.5`.
  - **bex at `2a2b7714da`:**
    - `lego/cli/go.mod:16` pins `v1.1.3-0.20261214182018-63b32e555741` (v2.44.0).
    - bex-api already offers Postgres `19` (`supportedPostgresVersions`, `lego/backend/internal/postgres/service.go:57`) and a `minorVersion` (`lego/backend/internal/postgres/minor_version_test.go`).
    - `DELETE /v1/shared-filesystems/{id}` is a mux miss (`404`): [w8-routine/m986](../../../w8-routine/blocked/m986/README.md)/t001 builds it.
    - The checklist's `sandboxes create --region` row is `[~]` (`docs/cli-compatibility-checklist.md:62`).
  - **The drift job:** run at `2a2b7714da` with a GitHub token, `scripts/render-schema-drift.sh` exits 1 with "render-oss/cli v2.46.0 is newer than bex's pin v2.44.0". Render's Python SDK 1.17.0 already sends seven client-only operations: `/schedules` (five), `POST` and `PUT /hosted-repos/{id}/source`, and `DELETE /shared-filesystems/{id}`. v2.46.0's client sends the same ones.
- **Goal linkage:** the fifth surface is Render's own CLI pointed at bex ([`.pm/DO_NOT_DO.md`](../../../DO_NOT_DO.md), first-party CLI) and `bex` built on it, under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:**
  - A user who upgrades Render's CLI as its update notice asks, or who runs `bex` built at the new pin, runs a client that bex has graded.
  - `postgres create --version 19` and the minor version work.
  - `sandboxes create` scripts that dropped `--region` work.
  - `sfs delete` works as soon as bex serves the route.
- **Why now:** the daily drift job is red on the CLI release line until the pin moves, and that hides any new drift behind it. w8-routine/m986 adds the server side of `sfs delete`, and `bex sfs delete` reaches users only with this bump.
- **Render parity task included (t007):** the CLI's commands, help and output change, and the walk compares them with REST, GraphQL and MCP for the same Postgres, sandbox and filesystem.
- **Related, not duplicated:**
  - [w8-routine/m986](../../../w8-routine/blocked/m986/README.md) builds `DELETE /v1/shared-filesystems/{id}` and `readOnly` mounts. This milestone builds neither.
  - [w41/001](../../../w41/done/001.md) answers the large sandbox plans.
  - The SDK pins (Python 1.17.0, TypeScript 1.18.0) belong to the items that move `scripts/render-sdk-compat.sh`.

## Result (2026-12-22)

- **Pin:** `lego/cli/go.mod` and `lego/cli/UPSTREAM_RENDER_CLI.md` name v2.46.0 (`b9cd95553564a95d968a503ba6092bbc547c00dd`). `bash scripts/ops/bex-cli-validate.sh` and `cd lego/cli && go test ./...` pass. The bump broke only one test: the regenerated client decodes the secret-file upsert on the `200` bex-api has answered since w2/m1156.
- **Drift script:** run with a GitHub token, `scripts/render-schema-drift.sh` prints no CLI release line, no client-only operation line and no vocabulary line.
  - Eight new operations have ledger rows: five workflow `/schedules` (non-goal), two Hosted Git source operations and the shared-filesystem delete (omitted).
  - Three window parameters left the vocabulary ledger, because no client knows them any more.
  - Its two remaining failures are the SDK pin lines, filed as [w6/325](../../325.md).
- **Production walk** (2026-12-22, pin `96819d121ef8`, `bex-canary`), with the unmodified `render` v2.46.0 and `bex` (t006):
  - Postgres 19 was created, read (`Version: 19`, `MinorVersion: 0`) and deleted by each CLI.
  - `sandboxes create --region` is an unknown flag on both CLIs. A create without it landed in the group's region (`frankfurt`) and was stopped.
  - `--help` lists `32c-128g`. On pin `96819d121ef8`, `--plan 32c-128g` got bex's `400 invalid_sandbox_plan` "unknown sandbox plan", the answer [w41/001](../../../w41/done/001.md) recorded. w41/001 shipped the refusal by name with the capacity reason (`e777cf7e72`) while this milestone ran, and production gets it with the next deploy.
  - `sfs delete` previews by name and by id. On pin `96819d121ef8`, `--confirm` got bex's `404`, and the row is graded `[ ]` for [w8-routine/m986](../../../w8-routine/blocked/m986/README.md). That milestone shipped the route on `main` (`b89da5de25`) while this one ran, and its production walk grades the delete. The walk's filesystem `qa-20261222-3c46-sfs` (disposable) is left for that walk to delete.
  - `blueprints list|create|plan|approve|update` completed on a disposable Blueprint with each CLI.
- **Branding:** `bex` prints `bex` in every new help page, example and next step, and no new page links `render.com/docs`.
- **Checklist:** [docs/cli-compatibility-checklist.md](../../../../docs/cli-compatibility-checklist.md) § Scoped v2.45.0 and v2.46.0 grades every changed command from that walk. `workflows signals send` and `workflows dev` are `[-]`.
- **Contracts:** `lego/cli/testdata/sandbox-not-offered-contract.json` records the `sfs delete` request with the route's `204`, moved from the router's `404` when the rebase met w8-routine/m986's route. A CLI test drives the pinned command against it, and a backend replay holds bex-api to it.
- **Parity (t007):** REST, GraphQL and MCP agree on each fixture. Two drifts are filed: [w6/323](../../323.md) (`minorVersion` is `"0"` where Render answers `"17.12"`) and [w6/324](../../done/324.md) (boolean flags in a usage error, from the launcher's newer pflag).
- **Deviation:** the README expected `postgres create --help` to offer `--version 19`. Upstream's flag was already a number with no list, so the help is unchanged and only the enum learned 19.
