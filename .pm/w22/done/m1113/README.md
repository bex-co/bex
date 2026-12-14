# w22 · m1113 — A Key Value credential change never reuses an immutable Secret's name, so no node's kubelet serves a new pod the old password or URL

**Worker:** worker22 **Goal:** when a Key Value store's password or connection Secret changes, the store and its linked services reach Ready with no pod replaced by hand, wherever their pods land. The operator writes a changed authority under a name no kubelet has cached, and the connection Secret's rebuild is checked and fixed the same way. **Status:** done (2026-12-14; verified on production pin `1e958ae43ccf`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The password replacement writes its new authority under a fresh name, recorded in `status.credentialSecretName`, and deletes the old one only once no pod names it; a store whose password does not change keeps `<id>-auth` and rolls nothing — **DONE** | 2h | — |
| [t002](done/t002.md) | dev-10: force the stale case, a pod naming the old authority on every node, and watch the replacement reach Ready with no pod deleted by hand; without t001 the same run stalls — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The connection Secret `<id>`: reproduce whether a linked service's new pod reads the old `uri` after Enable Internal Authentication or an access flip, and fix it if it does — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | Production check once the pin carries the code: the upgrade rolled no store, every store is Ready and names its authority as before; ADR021 and ADR018's Key Value row — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~6h**.

## Definition of done

1. Operator tests pin the rule. A replacement writes its new authority under a name no earlier authority of the store had. `status.credentialSecretName` names it, and so do the Valkey container's, the `persistence-handoff` init container's and the auth proxy's env. The old authority is deleted only once no pod of the store names it. An operator restart at any point of the replacement leaves exactly one new authority. A store whose password does not change keeps `<id>-auth`, and its StatefulSet's and proxy's templates do not change across the upgrade. Each test fails with its part of the rule reverted. `make test` and `make lint` pass in `lego/operator`.
2. On dev-10, a private, cut-over, persisted store seeded with a password holding a `-` gets a new one while a pod naming its old authority runs on every worker. Its proxy and Valkey reach Ready with no pod deleted by hand, and its keys survive. Built from the commit before t001, the same run leaves the new proxy pod unready on `upstream authentication failed`.
3. The connection Secret's rebuild is checked the same way on dev-10: Enable Internal Authentication and an access flip, each followed by a linked service's deploy, with a pod naming `<id>` on every worker. Either the new pods read the new strings, with the evidence recorded, or the fix ships with a test that fails without it.
4. On production, once the pin carries the code, every Key Value store reads Ready, none rolled because of the upgrade, and each still names its authority as before.
5. ADR021 § Provision and § 6 say how a changed authority is named and when the old one goes. ADR021's and ADR018's sentence "two of the four rolls stalled" ends with what the fix does.

## Decision (2026-12-14, `/loopx w22`, from w22/097's evidence and the code at `9580858541`)

- **Affected:** t001 and t002. The note offered two directions, and this milestone picks a fresh name for the authority.
- **Why not a rollout order.** A node's kubelet keeps serving its copy of an immutable Secret while any pod there names it. Both the Valkey pod and the auth proxy pods name `<id>-auth`. Valkey is a single replica, and the proxy rolls with `maxSurge: 1, maxUnavailable: 0`, so the old proxy pod runs until the new one is Ready. An order in which no node serves the old copy would have to stop every old pod on a node before a new one starts there. For the proxy that means `maxUnavailable` above 0, an outage window that the rolling update exists to avoid. Valkey's new pod could still land beside an old proxy pod.
- **Why a fresh name works.** No kubelet has cached a name that never existed. `status.credentialSecretName` already exists, and bex-api reads the authority through it (`loadSecret`, `lego/backend/internal/keyvalue/service.go`). Every pod template takes the name from `intent.authSecretName`, so the new name reaches every reader through one field.
- **Upgrade.** A store whose password does not change keeps `<id>-auth`, so nothing rolls when the operator upgrades. Production's four stores are already of Render's shape (w22/m1092), so none gets a new name there.
- **The connection Secret is left to t003.** Linked services name `<id>` directly in `spec.env`, so a fresh name there would reach their pods only through their next deploy. t003 reproduces the stall first and records its choice.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/097](../../done/097.md), found by [w22/m1092](../../done/m1092/README.md) t002 and t003 on production pin `c6b53722a450` (2026-12-14). Two of the four password replacements left a store with no ready `kv-internal-proxy` pod until the pods were replaced by hand: bex's `twenty-redis` for 86 minutes, `bex-canary`'s fixture `qa-20261110-81b5-kv` for 6. The new proxy pod landed on a node that still ran the old one, and that node's kubelet served it the deleted `<id>-auth`'s password.
- **Goal linkage:** Key Value ([ADR021](../../../../docs/ADR021-keyvalue-management.md) § Provision, § 6 and § Enable Internal Authentication). Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): on Render a store whose credentials change serves its clients again without a person restarting anything ([ADR018 § Other datastores & storage](../../../../docs/ADR018/other-datastores-storage.md), Key Value row).
- **Expected outcome:** a password replacement on any install completes by itself. A linked service's next deploy after Enable Internal Authentication reads the credentialed URL on every node, as ADR021 promises.
- **Why now:** w22/m1092's Goal, "no client that worked before stops working", failed on this. No production store meets the replacement rule now, but any store on another install does, and production's Enable Internal Authentication and access flips rebuild the connection Secret today, which t003 checks for the same stall.
- **Render parity task:** included (t005). Connection info over REST, GraphQL and the dashboard reads the authority through `status.credentialSecretName`, and a linked service's env reads the connection Secret (t003). MCP serves no credential.

## Gate (2026-12-14)

**Gate:** pin must carry `1bd4a3e9dc`. Nothing is needed from the user. Then a worker runs [t004](done/t004.md): every production store reads Ready, none rolled because of the upgrade, each still names `<id>-auth` (its before-record is in t004), and ADR021's and ADR018's sentence on the stalled rolls gains the date and the pin. Then t005–t008.


## Unblock (2026-12-14T14:04Z, `/loopx w22`, verified evidence)

- **Affected:** t004–t008.
- **Source:** verified evidence, no user decision. `git merge-base --is-ancestor 1bd4a3e9dc 1e958ae43ccf` holds, and production runs that pin: Argo's `bex-operator` reads Synced and Healthy at `857bab2e99` (`chore(deploy): pin platform images to 1e958ae43ccf`), and `bex-system/bex-controller-manager`'s one pod runs `ghcr.io/bex-co/bex-operator@sha256:cdb61679…`, the controller digest that commit pins, Ready since 13:51:15Z with no restart.
- **Remaining gates:** none.
- **Next:** t004 compares production with its before-record and amends ADR021 and ADR018 with the date and the pin. Then t005 (Render parity), t006 (Simplify), t007 (Test coverage) and t008 (Closeout).
