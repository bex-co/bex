# w42-routine · m1 — Mobile actions work in every workspace and say what happened

**Worker:** worker42 **Goal:** a person can act on their services and databases from the phone in any workspace they belong to, and sees the result. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The app names its workspace when it asks which actions are allowed — **DONE** | 1h | — |
| [t002](done/t002.md) | Action projections without ownerId follow the resource's own workspace — **DONE** | 1h | — |
| [t003](done/t003.md) | Every action reports its result, and a refusal says why — **DONE** | 2h | t001 |
| [t004](done/t004.md) | Allowed actions stay current while a service page is open — **DONE** | 1h | t001 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 1h | t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 30m | t007 |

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
| Unmodified 0.3.1 shows them after the deploy | Yes, on 2026-12-23: see [Result](#result-2026-12-23). |
| Every action leaves a visible result, and a refusal shows the server's reason | Each action above left its result on the page. A restart confirmed just after the service was suspended elsewhere was not sent, and the page said the state had changed. The server's own refusal reason is proven by a rendered test only. |
| Suspended elsewhere offers Resume in one poll or on pull | Suspended through REST: Resume was offered 31 s later without a touch. Pull to refresh was checked the other way: resumed through REST, a pull updated the page within 4 s. A rendered test covers both for a suspend. |
| A non-member gets `not found` from all four | Yes, in the API tests. |

The app changes reach customers only with a mobile release (`/release mobile`). The server change reaches installed 0.3.1 copies on its own.

## Unblocked (2026-12-23)

- **Affected:** t002 and t008. **Source:** verified evidence. Production is pinned to `93e023a28f2b`, which contains `daaae4add1` (`git merge-base --is-ancestor daaae4add1 93e023a28f2b`).
- **Remaining gates:** none. The pin is not proof that the check passed.
- **Next:** on production in `bex-canary`, with an account whose default workspace is another one: ask all four projections for a fixture without `ownerId`, ask them as a non-member, and open the app built from tag `bex-mobile/v0.3.1`. Then t008.

## Result (2026-12-23)

Checked on production in `bex-canary`, as an Admin whose default workspace is another one (`GET /v1/owners/own-…` answers with the default). The fixtures were a web service `srv-dclp8tfojpmc73diep2g`, a Postgres `dpg-dclp8tfojpmc73diep10` and a Key Value `red-dclp8te9gh4s73e1jur0` (all disposable, free plan, about 20 minutes, $0 list price; deleted, each then answered 404).

**API, without `ownerId`:**

| Caller | `serverActions` | `deployActions` | `databaseActions` | `keyValueActions` |
| --- | --- | --- | --- | --- |
| The Admin, on the fixtures | 11 rows | 3 rows | 7 rows | 5 rows |
| A non-member, on resources of a workspace it is not in | `not found` | `not found` | `not found` | `not found` |

The non-member was an API key bound to `bex-canary` alone (revoked afterwards). As a control, the Admin got rows for the same service, Postgres and Key Value. For `serverActions`, an id that does not exist and a wrong `ownerId` also answered `not found`.

**App 0.3.1:** a Release build of the unmodified `bex-mobile/v0.3.1` source, on the iPhone 17e simulator (iOS 26.5). The actions card showed on all three fixtures. These ran, and the API agreed after each: service deploy, suspend and resume; Postgres restart; Key Value suspend and resume.

**Not run on a device in either check:** canceling a deploy, and rollback. Rendered and unit tests cover them.

**What 0.3.1 still does wrong.** Both are fixed on `main` and wait for a mobile release (`/release mobile`), as do t001, t003 and t004:

- After a new deploy, Rollback names the deploy that is already live, which the server refuses. Fixed in `e70501c9e7`.
- A disabled Resume says "The server could not confirm this action right now" on a resource that is simply not suspended. Fixed in `17e983349b`.
