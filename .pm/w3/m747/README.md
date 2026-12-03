# w3 · m747 — Render CLI v2.40.0: adopt it, with `sandboxes suspend` working and the alpha ports and shared-filesystem commands refused by name

**Worker:** worker3 **Goal:** the `bex` launcher runs Render CLI v2.40.0: its `sandboxes suspend [--wait]` works against bex, its alpha ports and shared-filesystem commands say plainly that bex does not offer them, no help text names Render at any terminal width, and the scheduled schema-drift job's CLI check passes. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Move the pin to Render CLI v2.40.0 (`ef8c8b9e…`): `go.mod`, the values in `UPSTREAM_RENDER_CLI.md`, the toolchain | 30m | — |
| [t002](t002.md) | Re-diff the seams in "Updating the pin" steps 2–9: help tree and `ea` names, wire transport, telemetry, skills, branding | 60m | t001 |
| [t003](t003.md) | `sandboxes suspend [--wait]` (v2.39.0) against bex's `POST /v1/sandboxes/{id}/suspend`, with contract tests on both sides | 45m | t002 |
| [t004](t004.md) | `sandboxes ports expose|hide|list` and `create --expose-ports` (v2.40.0, alpha on Render): a refusal that names the feature, and a watch row | 45m | t002 |
| [t005](t005.md) | `--shared-filesystem` and `shared-filesystems list` (v2.40.0, alpha): refused by name; the checklist walked for both releases | 40m | t003, t004 |
| [t006](t006.md) | Render parity — the new CLI commands against REST, and the refusals against Render's contract | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

## Definition of done

1. `bex --version` names v2.40.0, and `lego/cli/UPSTREAM_RENDER_CLI.md` records the release, commit `ef8c8b9e…` and date.
2. `bex sandboxes suspend <id>` and `--wait` end with the sandbox `suspended` on bex; the running, already-suspended and not-running cases are pinned by contract tests on both sides, and the measured `--wait` timings are in the checklist.
3. `bex sandboxes ports expose|hide|list`, `sandboxes create --expose-ports`, `sandboxes create --shared-filesystem` and `shared-filesystems list` each print a refusal naming the feature and exit non-zero; none answers a bare 404 and no flag is ignored.
4. `docs/cli-compatibility-checklist.md` has a row for every command and flag v2.39.0 and v2.40.0 added.
5. `bash scripts/render-schema-drift.sh` reports no CLI release drift; `cd lego/cli && go test ./...` and `bash scripts/bex-cli-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3`, 2026-12-02, item 2, filed by `/pmx 1,2,3,4 to w3`. Evidence: `render-oss/cli` releases v2.39.0 (2026-11-24) and v2.40.0 (2026-12-01) and the drift script's failure. Precedent: `w22/m604` (v2.38.0).
- **Goal linkage:** `.pm/DO_NOT_DO.md`: bex builds no CLI of its own; Render's official CLI, unmodified, is the fifth parity surface and `docs/cli-compatibility-checklist.md` grades it ([ADR018 § A fifth surface](../../../docs/ADR018-render-parity.md)).
- **Expected outcome:** a `bex` user can suspend a sandbox from the terminal, and the drift job's `render-schema` job is green once `w3/m746` has also landed.
- **Why now:** the pin is two releases behind, and after `w3/m746` it is the only red line left in the scheduled job.
- **Render parity task included:** the launcher is a user-facing surface, and t004 and t005 add REST refusals.

## Notes / risks

- **Recorded as the proposal's recommendation, not a user decision:** sandbox ports and shared filesystems are refused by name and not built, because Render labels both alpha (SDK v1.12.0 changelog; `cmd/sharedfilesystems.go`) and ADR104 keeps early-access sandbox features outside the parity bar. bex did serve one alpha contract before, sandbox credentials (ADR122), on an explicit user decision; the same decision would reopen ports.
- v2.39.0 wraps help paragraphs to the terminal width, which can split a phrase the branding rewrites match. t002 tests narrow widths.
- The dev cluster's sandbox leg may be held by another `dev-N` (see `w3/m405`'s gate). t003 then measures on production after the pin carries the change.
- Releasing a new `bex-cli/v*` is `/release`, not this milestone.
