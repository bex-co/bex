# w2 · m477 — A service with `AWS_ROLE_ARN` gets a short-lived AWS identity token, as on Render's Managed OIDC

**Worker:** worker2 **Goal:** A Pro-or-higher service that sets `AWS_ROLE_ARN` gets, after its next deploy, a bex-signed token refreshed before its 60-minute expiry and named by `AWS_WEB_IDENTITY_TOKEN_FILE` in every container bex runs for it, so the AWS SDKs assume the role with no stored keys. This milestone builds the delivery mechanism the other providers reuse. **Status:** blocked (t001–t005, t008, t009 done; t006 needs an AWS account trusting `oidc.bex.co/<tea>` and a production pin carrying this work, then t007, t010)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Design addendum: who mints, how the token reaches the pod, refresh, redeploy, below-Pro — **DONE** | 30m | w2/m476/t001 |
| t002 | Detect the trigger variable and gate on the workspace plan — **DONE** | 60m | t001 |
| t003 | Minter: issue and refresh each App's token before expiry — **DONE** | 90m | t002, w2/m476/t003 |
| t004 | Mount the token and set `AWS_WEB_IDENTITY_TOKEN_FILE` in every container bex runs for the service — **DONE** | 75m | t003 |
| t005 | In-cluster proof: an STS-compatible relying party exchanges the mounted token, across a refresh — **DONE** | 60m | t004, w2/m476/t006 |
| t006 | Production acceptance on real AWS (user gate: an AWS account trusting `oidc.bex.co/<tea>`) | 45m | t005 |
| t007 | Render parity | 20m | t006 |
| t008 | Simplify — **DONE** | 15m | t007 |
| t009 | Test coverage — **DONE** | 30m | t007 |
| t010 | Closeout | 10m | t008, t009 |

## Definition of done

- A service in a Pro workspace that sets `AWS_ROLE_ARN` (through REST, GraphQL, MCP, the dashboard, a Blueprint or a linked env group alike) has, after its next deploy, `AWS_WEB_IDENTITY_TOKEN_FILE` naming a read-only file with a bex-signed token (`aud` `sts.amazonaws.com`, Render's `sub`, `exp` = `iat` + 3600) in its instances, cron runs, pre-deploy Job and SSH sessions, and the file is replaced before expiry (observed across one refresh).
- That token gets credentials from an in-cluster STS-compatible relying party trusting `https://oidc.bex.co/<tea>` (`scripts/oidc-aws-verify.sh` exits 0) and, once the user's AWS gate is met, from real AWS STS; a trust policy pinning another service's `sub` refuses it.
- A Hobby-workspace service with `AWS_ROLE_ARN` keeps the variable, gets no token, and its deploy log says why; a service without a trigger variable has a byte-identical pod spec.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-11-17); the user filed all five proposed milestones with `/pm them all to w2` the same day. That reopens the 2026-08-23 deferral recorded in [`.pm/FUTURE-MAYBE.md`](../../../FUTURE-MAYBE.md) (from `w2/025`) under the Render-parity-first rule (AGENTS.md, user decisions 2026-10-17/2026-10-20; precedent: `w2/m252` absorbed a FUTURE-MAYBE item under the same rule). Ledger: [ADR018](../../../../docs/ADR018-render-parity.md) row "Managed OIDC for AI providers" (✖ on REST/GraphQL/MCP/UI, the last all-✖ row that is not an anti-goal) and [ADR030](../../../../docs/ADR030-pricing.md)'s pricing-parity table ("Open gap | OIDC authentication").
- **Goal linkage:** Render parity first (ADR008); services stop storing long-lived cloud keys.
- **Expected outcome:** An app configured for Render's AWS OIDC moves to bex unchanged: only the issuer its AWS role trusts changes.
- **Why now:** The delivery mechanism here is what w2/m478–m480 reuse; AWS goes first because an STS-compatible relying party can prove it in-cluster without waiting on external accounts.
- **Render parity:** Included: tenant-facing behavior of an env var set through REST, GraphQL, MCP, the dashboard, Blueprints and the CLI, the plan gate's wording on each surface, and runtime files compared with Render's page.
- **Depends on:** w2/m476 (issuer and signer).
- **User gate:** t006 needs an AWS account; see the task.
- **Brainstorm recommendations, not user decisions** (record the chosen answer and its basis in the ADR): D2 issuer host `oidc.<root domain>` (`oidc.bex.co` in production, configurable for self-hosters); D3 deliver the token through a per-App Secret that bex-api refreshes and the pod mounts read-only (kubelet keeps Secret volumes in tmpfs; residual: a ≤60-minute token sits in etcd), with memory-only CSI delivery filed to FUTURE-MAYBE as the stricter variant; D4 below Pro the trigger variable is accepted and kept, no token is mounted, and the deploy log says why (Render's Hobby behavior is **unverified**); D5 one shared ES256 P-256 key set in a `bex-system` Secret, not OpenBao transit, so token refresh does not depend on OpenBao's manual unseal.

## Park 2026-11-18

- **Shipped:** the delivery mechanism ([ADR116 D9](../../../../docs/ADR116-managed-oidc.md#d9--runtime-delivery-w2m477)): the plan label (`core.FeatureManagedOIDC`, `store.ManagedOIDCLabel`), the operator's per-release decision and read-only mount at `/var/lib/render/oidc/aws-token` with `AWS_WEB_IDENTITY_TOKEN_FILE` in instances, cron runs, the pre-deploy step and the initial deploy hook, the minter (`internal/managedoidc`), the Hobby deploy-log line, `scripts/oidc-aws-verify.sh`.
- **Done:** t001–t005, t008, t009. On dev-2 a MinIO STS trusting the workspace's issuer exchanged the mounted token, refused it for another audience, and exchanged the refreshed one 1222 s later ([t005](done/t005.md)); a Hobby service kept `AWS_ROLE_ARN`, got no token and its deploy log said why.
- **Gate (user):** an AWS account with an IAM OIDC provider for `https://oidc.bex.co/tea-daif693dqjvc73e7as3g` (audience `sts.amazonaws.com`) and two roles trusting it, one pinning the QA service's `sub` and one another service's; the user passes the two role ARNs ([t006](t006.md) has the exact policy). bex holds no AWS credential.
- **Gate (clears by itself):** a production pin carrying this milestone's commit and w2/m476's `68b45459b`. Check: `curl -sS https://oidc.bex.co/tea-daif693dqjvc73e7as3g/.well-known/openid-configuration` answers 200, and production's `bex-operator` image is at or after this commit.
- **Then:** t006's checks with their output in this README, t007's production walk (GraphQL, MCP and env-group writes, which dev-2 cannot make without OpenBao), t010.

## Note 2026-12-10 (w22/m958)

- Render's `oidc` page (hash `10fc957da14e`) now says `AWS_ROLE_ARN` names the service's default role and that one service can use several roles: each role gets the same trust relationship, and a command run as `AWS_ROLE_ARN=<another role> aws sts get-caller-identity` assumes that role from the same token file. "You can assign only one role per service" is gone. [ADR116 D9](../../../../docs/ADR116-managed-oidc.md#d9--runtime-delivery-w2m477) records why bex already matches: the token names no role.
- When t007's production walk runs, add this case. With `AWS_ROLE_ARN` set to the role pinning the QA service's `sub`, run the command above inside the service with a second role that trusts the same issuer and `sub`. It must return the second role's ARN. The role pinning another service's `sub` must still refuse.
