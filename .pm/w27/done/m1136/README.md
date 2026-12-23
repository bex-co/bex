# w27 · m1136 — A Google Artifact or ECR credential needs no host, as on Render

**Worker:** worker27 **Goal:** a Google Artifact Registry or AWS ECR credential is created with Render's own fields on REST, GraphQL, MCP and the dashboard, and serves any image of its registry, because the image names the host. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Settle the contract of a credential with no host, and correct ADR018 — **DONE** | 30m | — |
| [t002](done/t002.md) | REST, GraphQL and MCP create, update and read a credential that has only a registry — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The image's own host picks the login: binding, image check and pull Secret — **DONE** | 1h30m | t002, w27/006 |
| [t004](done/t004.md) | Restart, rollback and credential replacement work without a stored host — **DONE** | 1h | t003 |
| [t005](done/t005.md) | A Dockerfile build logs in to its private base's host with a credential that names none — **DONE** | 1h30m | t003 |
| [t006](done/t006.md) | The dashboard stops asking for a registry host — **DONE** | 1h | t002 |
| [t007](done/t007.md) | Render's Terraform provider and CLI use an ECR credential unchanged — **DONE** | 30m | t003 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t004, t005, t006, t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 45m | t008, t009 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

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
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and ADR018's [Registry credentials row](../../../../docs/ADR018/deployment-sources-iac.md). Render parity applies: the change is on REST, GraphQL, MCP and the dashboard.
- **Expected outcome:** a script or Terraform configuration written for Render creates and uses these credentials on bex with no added field, and one credential covers every region of an account.
- **Why now:** ADR018 marks the row ✅, which hides the gap. [w27/006](../006.md) makes ECR logins work at all, and this milestone's pull work builds on it.
- **Not verified:** a real private pull from ECR or Google, which needs a private image and a cloud account ([w7/m873](../../../w7/blocked/m873/README.md) waits for the same), and how Render's server matches hosts or logs in for Dockerfile builds.
- **No divergence is signed off here.** `host` stays as an optional extra input. If t005's design fails, asking for a host on Docker builds needs the user's sign-off.

## Closeout (2026-12-23)

Each definition-of-done line, with what shows it:

1. **Render's bodies.** `TestRESTAcceptsRendersRegistryEnum` posts and patches Render's exact bodies for the five registries. The GraphQL, MCP and dialog tests need no host. On dev-7, Render's unmodified Terraform provider created an ECR and a Google credential, a second plan was empty and destroy passed.
2. **More than one account, region and location.** `TestCredentialWithoutAHostThroughAServicesLife` (ECR: a move to another account that fails, a restart, a rollback, a replacement) and `TestGoogleCredentialWithoutAHostServesEveryLocation`. On dev-7, the CLI put one ECR credential on two accounts and three regions.
3. **Dockerfile builds.** `TestDockerfileBuildSignsInToItsPrivateBases` on the pinned BuildKit: an `ARG` base, a second stage and `COPY --from` got the login, and a lookalike host did not. The token was in no log, config or layer. Asking for a host was not needed.
4. **Lookalikes.** `TestCredentialNeverSignsInOutsideItsScope`, `TestServes`, `TestServesECR` and `TestCredentialHelperAnswersForItsRegistrysHostsAlone`.
5. **Stored hosts.** `TestCredentialWithAHostKeepsToIt` and `TestRegistryCredentialRegistryBackfill`.
6. **ADR018.** The row says what ships, and that no real private ECR or Google image was pulled. That pull waits with [w7/m873](../../../w7/blocked/m873/README.md).

**Not run:** a Dockerfile build on a cluster. The shared local operator serves every dev stack and was not replaced. The build Job's own script ran on the pinned BuildKit image instead.
