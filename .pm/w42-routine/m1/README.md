# w42-routine · m1 — Mobile actions work in every workspace and say what happened

**Worker:** worker42 **Goal:** a person can act on their services and databases from the phone in any workspace they belong to, and sees the result. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The app names its workspace when it asks which actions are allowed](t001.md) | 1h | — |
| t002 | [Action projections without ownerId follow the resource's own workspace](t002.md) | 1h | — |
| t003 | [Every action reports its result, and a refusal says why](t003.md) | 2h | t001 |
| t004 | [Allowed actions stay current while a service page is open](t004.md) | 1h | t001 |
| t005 | [Render parity](t005.md) | 30m | t002, t003, t004 |
| t006 | [Simplify](t006.md) | 30m | t005 |
| t007 | [Test coverage](t007.md) | 1h | t006 |
| t008 | [Closeout](t008.md) | 30m | t007 |

## Definition of done

- In a workspace that is not the account's default, an Admin sees and can run the service, Postgres and Key Value actions their state allows.
- The unmodified 0.3.1 app shows those actions once the server change is deployed.
- Every action leaves a visible result, and a refusal shows the server's reason.
- When a service is suspended elsewhere, the open page offers Resume within one 30 s poll or on pull to refresh.
- A non-member still gets `not found` from all four projections.

## Source + Goal linkage

- **Source:** `/qa-find-bugs-mobile w42-routine` run of 2026-12-21 (routine `mobile-qa`).
- **Goal linkage:** ADR048 (the phone app supervises and safely operates workloads) and ADR087 (per-resource action decisions).
- **Expected outcome:** restart, suspend, resume, deploy, cancel and rollback are usable from the phone for people with more than one workspace.
- **Why now:** the app's main operating feature is missing for these people in the shipped version. t002 fixes that for installed copies without an app release.
