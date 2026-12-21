# w5 · m384 — Round-24 hosting hardening: approve binds the plan it approves, a Grafana session ends soon after ops removal, a retired Postgres login's sessions end

**Worker:** worker5 **Goal:** three defense-in-depth gaps from round 24's hosting hunt close: a Blueprint approval applies only the plan its caller saw, a removed ops member loses obs.bex.co within the hour, and retiring a Postgres login (or restoring past its retirement) ends what it could still do. **Status:** done (2026-12-21)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Blueprint approve binds the plan its caller saw (an optional sync id on REST, GraphQL and MCP; MCP passes it) — **DONE** | 45m | — |
| [t002](done/t002.md) | obs.bex.co: shorter Grafana sessions and an explicit insecure-email-lookup off; amend ADR088 §4 — **DONE** | 20m | — |
| [t003](done/t003.md) | A retired Postgres login's open sessions are terminated, and a point-in-time restore re-retires logins retired after its target — **DONE** | 1h30m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 15m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t006 |

Total: **7 tasks, about 3h40m**.

## Definition of done

1. Approving a Blueprint with the sync id of a plan that is no longer the newest planned sync answers 409 and applies nothing; without a sync id it behaves as today; the MCP `approve_blueprint` tool takes and passes the id the plan step returned.
2. Grafana's `login_maximum_lifetime_duration` and `login_maximum_inactive_lifetime_duration` are at most 1h, `oauth_allow_insecure_email_lookup` is set false explicitly, and ADR088 §4 states the new bound. A deployment check confirms the break-glass local login and basic auth are not reachable from the internet.
3. Retiring a managed Postgres login terminates its open sessions; a point-in-time restore whose target precedes a login's retirement retires it again before the restored database serves connections.
4. Each is covered by a regression test that fails on the pre-milestone code (the deployment check in DoD 2 excepted).

## Source + Goal linkage

- **Source:** inbox note [w5/190](../190.md), from security review round 24 ([ADR107](../../../../docs/ADR107-security-review-round24.md), hosting hardening notes). Promoted by `/loopx w5` on 2026-11-13: three parts, together over an hour, and the Postgres part needs a privileged SQL path that does not exist yet.
- **Evidence:** `apps/blueprint_onboarding.go` `ApproveBlueprint` approves `LatestBlueprintPlan` with no binding; `deploy/gitops/overlays/prod/values/grafana.values.yaml` sets 24h/8h session lifetimes (ADR088 §4); the operator retires a login declaratively (`database_controller.go` `managedRoles`: NOLOGIN, NULL password), which does not end its open sessions, and `postgres/recovery.go` restores to a point that may precede a retirement.
- **Goal linkage:** Blueprints (ADR049), platform observability (ADR088), managed Postgres (ADR009); the security-review lineage (ADR107).
- **Expected outcome:** each of the three gaps is closed with a test.
- **Why now:** the remainder of round 24's hosting findings.
- **Render parity:** included (t004). The sync-id binding is an optional bex extension on Render-shaped approve surfaces; retiring a credential matches Render's "delete credential", whose sessions end.

## Findings (2026-11-13)

- **Decision needed for t003's session termination (security design, not taken unilaterally).** Ending a retired login's open sessions needs `pg_terminate_backend` from a role that may signal it, and nothing bex runs has one: the owner bex-api dials as holds only `pg_monitor`, and the operator has neither `pods/exec` nor CNPG's superuser access. The options:
  - **A.** Grant the owner `pg_signal_backend` and terminate from bex-api. Cheapest, but the tenant's owner gains the power to end any non-superuser backend in its cluster, including replication connections.
  - **B.** Give the operator `pods/exec` on database pods and run `psql` as `postgres` over the local socket. No tenant-visible power, but a new standing operator privilege.
  - **C.** A superuser-owned `SECURITY DEFINER` function that ends only bex-retired (NOLOGIN) roles' backends, installed by the operator in each database. Narrowest power, but needs an install path for existing clusters.
  - **Recommendation:** C, narrowest standing power; B if an install path for existing clusters is out of reach. Record the choice through `/unblock w5`.
- **Done in t003:** a recovered instance carries the source's retired logins (minus the owner, its default credential), so a login retired after the restore target is retired again once the restored primary starts.
- **Still open in t003:** a restored owner keeps its backup-time password, since the operator's recovery bootstrap sets neither `owner` nor `secret`. Check on a cluster whether setting them makes CNPG reset the owner's password after recovery (blocked locally by the w5/m370 inotify gate).
- **t002's deployment check:** after the next production deploy, confirm the Grafana break-glass login and basic auth are not reachable from the internet.

## Unblock 2026-12-20

- **Affected:** `w5/m384/t003` (and the DoD 2 deployment check left in t002).
- **Source:** the user's standing instruction that agents take the open decisions on bex and continue, applied to the recommendation in § Findings above. The choice was put to the user on 2026-12-20 before `/loopx w5` and drew no objection. It is not recorded as the user's own pick.
- **Decision: option C.** A superuser-owned `SECURITY DEFINER` function, installed by the operator in each managed database, ends the backends of bex-retired (`NOLOGIN`) roles only. bex-api calls it through its existing owner connection once a role is retired. It is the narrowest standing power of the three. A gives the tenant's owner `pg_signal_backend` over every non-superuser backend, replication connections included. B gives the operator a standing `pods/exec`. Render documents only the result: "The user and its credentials are removed immediately" ([postgresql-credentials](https://render.com/docs/postgresql-credentials)), so a retired login keeps no open session.
- **Shape of the function:** `SECURITY DEFINER` with `SET search_path = pg_catalog`. It takes a role name, refuses one with `rolcanlogin`, a superuser, the database owner and CNPG's `streaming_replica`, and calls `pg_terminate_backend` on that role's `pg_stat_activity` rows only. `EXECUTE` is revoked from `PUBLIC` and granted to the owner alone. The operator installs it in every managed database, existing clusters included, and replaces it when its version comment differs. Finding the install path is part of t003, because the operator has no superuser connection today (§ Findings). For new and recovered clusters, look at CNPG's post-init SQL hooks. For existing clusters, use the narrowest path that works, and record which one was chosen and why. If no path reaches existing clusters, fall back to B, as § Findings recommends; never to A.
- **Gates cleared:** the `w5/m370` inotify gate that held the restored-owner password check is closed (`w5/m370` is in `done/`).
- **Sequence:** start after `w5/m1056` lands. It reworks `recovery.go`'s retired logins and `deleteUser`/`retireOwner` in `access.go`, the code this task calls from. `w6/285` (b) points here: retiring a non-owner credential as `NOLOGIN` instead of dropping it is not decided by this record.
- **Next steps:** 1) the function and its operator install, with an envtest or real-Postgres test that a retired role's open session ends and that the function refuses a login role and the owner; 2) call it from `deleteUser`/`retireOwner` once the `NOLOGIN` projection is observed; 3) on a cluster, check whether setting the recovery bootstrap's `owner` and `secret` makes CNPG reset a restored owner's password, and record the result; 4) after the deploy that carries t002, the DoD 2 check that Grafana's break-glass login and basic auth are not reachable from the internet; then t007.

## Progress 2026-12-20 (`/loopx w5`): t003 done, parked on production access

- **t003 is done, without option C's function.** C assumed that no role bex runs could end a retired login's sessions. That has been false since w5/m1056 (`008db6b51d`), whose `managedRoles` makes the default credential a member of every retired login and of a retired owner. PostgreSQL lets a role terminate the backends of a role whose privileges it has. So a credential delete, once the primary and each read replica report the login retired, ends its sessions from bex-api's existing default-credential connection. Nothing new is installed or granted: no `SECURITY DEFINER` function, no `pg_signal_backend` (A), no operator `pods/exec` (B). This is narrower than C, the reason C was chosen. Details and tests are in [t003](done/t003.md#done-2026-12-20).
- **The restored owner's password** (§ Findings, "Still open in t003"; unblock next step 3) was settled on 2026-11-21 by [w34-routine/007](../../../w34-routine/done/007.md). The recovery bootstrap names the owner, CNPG resets its password to the copy's generated `<id>-app` Secret, and the source's password was refused on a production copy.
- **DoD 1, 3 and 4 hold.** DoD 2's values and ADR088 §4 shipped in `622f89a2a3`, and production already carries `622f89a2a3` (the newest deploy pin, `9d6e17e042`, is `b30b6c89aab8`, which contains it). Its deployment check cannot run: the `.env` `HCLOUD_TOKEN` gets 401, so `bash scripts/ops/fetch-app-kubeconfig.sh` fails, as for w5/m988.
- **Next, once production access works:** from outside the cluster, confirm that Grafana's break-glass local login (`/login` with a username and password) and basic auth (an `Authorization: Basic` request to `/api/...`) are not reachable at obs.bex.co. Record the result in t002, then close with t007. Optionally, also check in `bex-canary` that deleting a credential ends a session opened with it.

## Unblock 2026-12-21

- **Affected:** `w5/m384/t002` (its DoD 2 deployment check), then `w5/m384/t007`.
- **Source:** verified evidence, applied by `/loopx w5`. The gate was production access, but the check left is an external probe of https://obs.bex.co: it needs no kubeconfig, no SSH and no `HCLOUD_TOKEN`. So the w5/m988 access gate does not hold this item.
- **Pin:** production carries `622f89a2a3`, t002's values and ADR088 §4. The newest deploy pin, `e12e77282f`, pins `c7652b19a3c4`, which contains it.
- **Remaining gates:** none.
- **Next steps:** from this machine, with throwaway or empty credentials only (never a real password or admin secret), check that Grafana's own login form and HTTP basic auth on `/login`, `/api/user` and `/api/health` are refused or never reach Grafana, and that sign-in goes through the OAuth path only. Record the requests and answers in t002, then close with t007 if DoD 1–4 hold. If one is reachable, fix it in this repository's config, or park with the evidence.

## Closeout 2026-12-21 (`/loopx w5`)

- **DoD 2's deployment check did not hold at first, and now does.** The external probe found that Grafana's own login form and HTTP basic auth on obs.bex.co reached Grafana from the internet. `830aed4255` turned basic auth off in the production values, and added edge routes that answer `403` to a submit of the form on both entrypoints (`deploy/gitops/charts/obs-sign-in-edge`, delivered with the grafana Application). The break-glass admin signs in over `kubectl -n monitoring port-forward svc/grafana 3000:80`, which skips Traefik (ADR088 §3, amended). `scripts/gitops-validate.sh` holds both settings, and fails on each of eight mutations of them. The rerun on production at 15:22Z is recorded in [t002](done/t002.md#deployment-check-2026-12-21).
- **DoD 1–4 hold.** DoD 1 (t001), DoD 3 (t003) and DoD 4's tests are as the 2026-12-20 progress note records, and DoD 2's values, ADR088 §4 bound and deployment check are now all in place.
