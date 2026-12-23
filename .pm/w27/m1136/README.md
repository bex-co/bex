# w27 · m1136 — A Google Artifact or ECR credential needs no host, as on Render

**Worker:** worker27 **Goal:** a Google Artifact Registry or AWS ECR credential is created with Render's own fields on REST, GraphQL, MCP and the dashboard, and serves any image of its registry, because the image names the host. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Settle the contract of a credential with no host, and correct ADR018 | 30m | — |
| [t002](t002.md) | REST, GraphQL and MCP create, update and read a credential that has only a registry | 1h30m | t001 |
| [t003](t003.md) | The image's own host picks the login: binding, image check and pull Secret | 1h30m | t002, w27/006 |
| [t004](t004.md) | Restart, rollback and credential replacement work without a stored host | 1h | t003 |
| [t005](t005.md) | A Dockerfile build logs in to its private base's host with a credential that names none | 1h30m | t003 |
| [t006](t006.md) | The dashboard stops asking for a registry host | 1h | t002 |
| [t007](t007.md) | Render's Terraform provider and CLI use an ECR credential unchanged | 30m | t003 |
| [t008](t008.md) | Render parity | 30m | t004, t005, t006, t007 |
| [t009](t009.md) | Simplify | 20m | t008 |
| [t010](t010.md) | Test coverage | 45m | t008, t009 |
| [t011](t011.md) | Closeout | 10m | t010 |

Total: **11 tasks, ~9h15m**.

## Definition of done

1. Render's exact `POST /v1/registrycredentials` body, and its PATCH body, succeed for all five registries, and GraphQL, MCP and the dashboard's Add Credential dialog need no host either (tests).
2. A credential without a host serves images of its registry in more than one account, region or location, and survives a restart, a rollback, a move to another account and a replacement (tests).
3. A Dockerfile build with a private base logs in with such a credential, or the milestone records why that cannot be built and the user's decision.
4. The token is never sent to a host outside its registry's anchored patterns, lookalike hosts included (tests).
5. A credential stored with a host behaves as before and serves only that host (tests).
6. ADR018's "Registry credentials (private images)" row says what ships, and whether a real private ECR or Google pull was ever made.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w27` (2026-12-23), item 3. An independent read-only check the same day confirmed the gap on `8d93dc923b`, found no owner and no user sign-off for the `host` requirement, and corrected the plan: the Dockerfile design, the restart, rollback and replacement paths, the merged pull Secret and the anchored host match.
- **Evidence:** Render's OpenAPI and dialog have no host. bex answers the same body with 400 "registry AWS_ECR needs host" on REST, GraphQL and MCP.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and ADR018's [Registry credentials row](../../../docs/ADR018/deployment-sources-iac.md). Render parity applies: the change is on REST, GraphQL, MCP and the dashboard.
- **Expected outcome:** a script or Terraform configuration written for Render creates and uses these credentials on bex with no added field, and one credential covers every region of an account.
- **Why now:** ADR018 marks the row ✅, which hides the gap. [w27/006](../done/006.md) makes ECR logins work at all, and this milestone's pull work builds on it.
- **Not verified:** a real private pull from ECR or Google, which needs a private image and a cloud account ([w7/m873](../../w7/blocked/m873/README.md) waits for the same), and how Render's server matches hosts or logs in for Dockerfile builds.
- **No divergence is signed off here.** `host` stays as an optional extra input. If t005's design fails, asking for a host on Docker builds needs the user's sign-off.
