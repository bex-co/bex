# w42-routine · m1 — Mobile actions work in every workspace and say what happened

**Worker:** worker42 **Goal:** a person can act on their services and databases from the phone in any workspace they belong to, and sees the result. **Status:** blocked: t001 and t003–t007 are done and the code for t002 shipped in `07618646de`; the production check in t002 and then t008 wait for the pin

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The app names its workspace when it asks which actions are allowed — **DONE** | 1h | — |
| t002 | [Action projections without ownerId follow the resource's own workspace](t002.md) | 1h | — |
| [t003](done/t003.md) | Every action reports its result, and a refusal says why — **DONE** | 2h | t001 |
| [t004](done/t004.md) | Allowed actions stay current while a service page is open — **DONE** | 1h | t001 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 1h | t006 |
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

## Checked so far (2026-12-22)

A Release build of this change ran on the iOS simulator against production, which did not have the server change yet. The account was in `bex-canary`, which is not its default workspace. The fixtures were a web service `srv-dcl0abq7i63s73c2ebjg`, a Postgres `dpg-dcl0a8ve2svs73fm0bdg` and a Key Value `red-dcl0a8ve2svs73fm0bf0` (all disposable, free plan, about 10 minutes, $0 list price; deleted, each then answered 404).

| Definition of done | Result |
| --- | --- |
| Actions show and run in a non-default workspace | Yes. Ran on the simulator: service deploy, restart, suspend and resume; Postgres suspend and resume; Key Value suspend. Cancel, rollback and Postgres restart were offered but not run. |
| Unmodified 0.3.1 shows them after the deploy | Open: needs the pin (t002). |
| Every action leaves a visible result, and a refusal shows the server's reason | Each action above left its result on the page. A restart confirmed just after the service was suspended elsewhere was not sent, and the page said the state had changed. The server's own refusal reason is proven by a rendered test only. |
| Suspended elsewhere offers Resume in one poll or on pull | Suspended through REST: Resume was offered 31 s later without a touch. Pull to refresh was checked the other way: resumed through REST, a pull updated the page within 4 s. A rendered test covers both for a suspend. |
| A non-member gets `not found` from all four | Yes, in the API tests. |

The app changes reach customers only with a mobile release (`/release mobile`). The server change reaches installed 0.3.1 copies on its own.
