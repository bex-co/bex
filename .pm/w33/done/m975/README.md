# w33 · m975 — A third-party agent client cannot delete a workspace, weaken its sign-in rules, or turn write access into a secret

**Worker:** worker33 **Goal:** ADR012 §7 states which verbs a third-party OAuth client may not call, every such verb enforces it on every surface while Render's API-key paths keep the export gate, and a census keeps gates and classes in step. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR012 §7 states which verbs a third-party client may not call — **DONE** | 45m | — |
| [t002](done/t002.md) | Deleting a workspace takes the mint gate — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Sign-in, 2FA, IP-allow-list and rename policy changes take their class gate — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | Changing a sandbox credential's domain without resending its value takes the export gate — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Revoking an organization audit-log token takes the mint gate — **DONE** | 20m | t001 |
| [t006](done/t006.md) | Making a bucket public needs the sensitive class — **DONE** | 30m | t001, w33/m974/t004 |
| [t007](done/t007.md) | The billing email and a customer-supplied model key take the export gate — **DONE** | 45m | t001 |
| [t008](done/t008.md) | Creating a router key takes the mint gate — **DONE** | 20m | t001 |
| [t009](done/t009.md) | A census keeps every class gate and its operations' class in step — **DONE** | 2h | t002, t003, t004, t005, t006, t007, t008 |
| [t010](done/t010.md) | Live check on production — **DONE** | 30m | t009 |
| [t011](done/t011.md) | Render parity — **DONE** | 30m | t010 |
| [t012](done/t012.md) | Simplify — **DONE** | 20m | t011 |
| [t013](done/t013.md) | Test coverage — **DONE** | 40m | t011 |
| [t014](done/t014.md) | Closeout — **DONE** | 10m | t012, t013 |

14 tasks, 560m (9h20m).

## Definition of done

1. ADR012 §7 states which verbs a third-party client may not call, the rule that keeps Render's API-key paths on the export gate, and the gate each verb takes.
2. A third-party OAuth token holding `bex.write` and `bex.sensitive` is refused, on REST, GraphQL and MCP, by: workspace delete; organization and workspace sign-in, 2FA, IP-allow-list and rename changes; a sandbox credential's domain change without its value; organization audit-token revoke; the billing email; a customer-supplied model key; router key creation. A token without `bex.sensitive` cannot make a bucket public.
3. A signed-in member still succeeds at each; an attributed key with the catalog action keeps every export-gated verb (sandbox credentials, workspace-level policy, billing email, model key).
4. The census fails when a gated verb's operation is not `OpClassMint`, when an `OpClassMint` operation reaches no gate, or when a mint-class MCP tool says it is read-only.
5. t010's production check is recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w33`, item 2, 2026-12-10, re-verified by an independent read of origin/main `ce86b8fc05` and against Render's pinned OpenAPI before filing. Absorbs w34-routine/136, 160 (class half), 210, 225, 272, 273, 275, 277 (billing email and model key), 344 and 539 (`/qa-find-bugs-mcp w31`, 2026-11-27 to 12-05); each is `source-NNN.md` here.
- **Why the threat is real:** Render's client ids `claude`, `codex`, `cursor` and `pi`, seeded on 2026-12-02 by [w4/m743](../../../w4/done/m743/README.md), are not platform clients. They are granted `bex.read bex.write bex.sensitive bex.cloud_agents`, one audience check accepts their tokens on REST and GraphQL as well as MCP, and they are public PKCE clients with loopback redirects. So an agent connected through Claude Code can today delete the workspace (272), weaken its sign-in rules (273) or send a sandbox credential to a host it controls (275).
- **Dropped while verifying:** every "missing fresh re-check" claim (write relations are uncached since `c52b4835bd`); reclassification alone (`OpClassMint` acts as write at dispatch). Left in w34-routine with a dated note, as low or as a regression risk if gated by the mint gate: 223, 258, 264, 269, 270, 345, 348, 349. 345's repository-environment half is for t001's test to settle.
- **Goal linkage:** ADR008 AI-native (agents are first-class users, so a delegated agent's power stops short of what the person did not consent to) and [ADR012 §7](../../../../docs/ADR012-auth.md#7-oauth-21-provider-for-agents-one-dashboard-login-first-party-sessions--third-party-clients-w4m9). Render parity: verbs Render's API lets a key call keep the export gate.
- **Expected outcome:** an agent signed in through Claude Code, Codex or Cursor keeps every Render MCP tool and bex's deploy and service verbs, and loses only the irreversible and policy-weakening ones. A census keeps the gates and classes in step.
- **Why now:** w4/m743 made these clients live nine days ago, and the class is enforced only inside each verb, which QA keeps finding missing one verb at a time.
- **Render parity:** included (t011). None of the gated verbs is in Render's MCP server, so connected agents lose only bex extras; Render API-key paths stay on the export gate.

## Parked 2026-12-11

t001–t009 shipped in `4d253df1a9`. t010 checks the definition of done on production, so it waits for a `chore(deploy): pin platform images` that carries that commit; t011–t014 follow it. On resume: in `bex-canary` as the QA user (`scripts/qa-login.sh`), mint an All-permissions key, send it `deleteWorkspace` with a wrong confirmation (want `403 FORBIDDEN`, not the confirmation's `400`) and the org policy, audit-token and router-key verbs t010 names, record each answer, the pin and whether production's bex-api sets `BEX_ROUTER_URL` (t008), revoke the key, then walk t011. Simplify ran over the change before it shipped, and the tests t013 asks for shipped with each task (each task file names them), so t012 and t013 are a review of that.

## Unblocked 2026-12-11

- **Affected:** t010–t014. **Source:** verified evidence. The newest `chore(deploy): pin platform images to d78ccf58f0d6` (`f9e7562b1b`) carries `4d253df1a9` (`git merge-base --is-ancestor 4d253df1a9 d78ccf58f0d6` holds), and both `bex-api` pods run that pin's `bex-operator` digest (`sha256:adc568b5…`, as `deploy/gitops/base/bex.yaml` at the pin names it). The gate cleared by itself; no decision was needed.
- **Next:** t010's production check, then t011–t014, as the park note says.

## Production check 2026-12-11 (t010)

Pin `d78ccf58f0d6` (both `bex-api` pods on its digest), workspace `bex-canary` and its organization, the QA user. One run-minted All-permissions key (`qa-20261211-m975-all`, revoked afterwards: `DELETE /v1/api-keys/{id}` 204, and the workspace's key list no longer held it) and two tokens of Render's `claude` client, obtained as Claude Code obtains one (PKCE, `http://localhost:<random>/callback`, `resource=https://api.bex.co/mcp`, bex's consent page approved): one with `bex.read bex.write bex.sensitive bex.cloud_agents`, one with `bex.read bex.write`. Both were revoked in Connected Agents afterwards (204; each access token then answered 401 and each refresh token `invalid_grant`, and the list again held only the bex CLI), and the QA session was logged out. Every write carried a wrong confirmation, an unknown id or the value already stored, and the workspace's and organization's settings read the same afterwards.

1. **All-permissions key, mint gate.** GraphQL `deleteWorkspace` with a wrong confirmation answers `FORBIDDEN`, where the session gets the confirmation's 400 ("confirmation must be …"). `renameOrganization`, `setOrganizationRequireTwoFactor`, `updateIs2FARequiredForOrg`, `setOrganizationRequireGoogleLogin`, `updateOrgAllowedLoginMethods`, `revokeOrganizationAPIToken` (an unknown token; the session gets `NOT_FOUND`) and `createRouterKey` (the session gets "the router is not enabled for this workspace") each answer the class's bare `FORBIDDEN`.
2. **All-permissions key, export gate.** The key is attributed, so it keeps these: `setWorkspaceRequireTwoFactor` and `setWorkspaceRequireGoogleLogin` (off, as stored), `renameWorkspace` (its own name) and the billing email (the stored address) on GraphQL `setWorkspaceBillingEmail`, REST `PUT /v1/workspaces/{id}/billing/email` and MCP `update_billing_email` each answered with the value. The IP allow-list was not re-sent with the key, because re-saving a stored list re-runs its projection.
3. **`claude` token with the four capabilities.** Every gated verb answers `FORBIDDEN`: GraphQL `deleteWorkspace` (wrong confirmation), `renameWorkspace`, `setWorkspaceRequireTwoFactor`, `setWorkspaceRequireGoogleLogin`, `setWorkspaceIPAllowList`, `setWorkspaceBillingEmail`, the five organization verbs, `revokeOrganizationAPIToken` and `createRouterKey`; REST `PUT …/billing/email` 403 `FORBIDDEN`; MCP `update_billing_email` `FORBIDDEN: forbidden` (`/mcp/cloud-agents` registers no such tool). Setting a model key is refused on GraphQL `updateAgentEnvironment`, REST `PATCH /v1/agent-environment` and MCP `update_agent_environment`, while a clear still answers (`modelKeySet` stayed false). The same token read the workspace on GraphQL and listed workspaces on MCP.
4. **Bucket publishing.** The `bex.read bex.write` token: REST `PUT /v1/object-storage/{bex-canary}/buckets/render-frankfurt/public` 403 and GraphQL `setObjectBucketPublic`, each `insufficient_token_scope` naming `bex.sensitive`. The four-capability token reaches the verb (`public: false`, sent `enabled: false` to the private bucket).
5. **Not sent on production:** moving a sandbox credential to a new domain, which would need a credential made in `bex-canary` for it; `TestMovingAStoredCredentialToANewDomainTakesTheExportClass` covers it.
6. **Router (t008).** Production's `bex-api` sets no `BEX_ROUTER_URL` (its container env has no such variable and no `envFrom`), so the router is off there; the class answers before that check.

## Render parity 2026-12-11 (t011)

- **Surfaces answer alike.** Each gated verb gives the same refusal on every surface it exists on: REST 403 `{"code":"FORBIDDEN"}`, GraphQL `extensions.code` `FORBIDDEN`, MCP `isError` with `FORBIDDEN: forbidden`. The billing email and the model key are the gated verbs with REST and MCP twins; the others exist on GraphQL only.
- **Render's API keeps its paths.** Of the gated verbs, Render's public API (pinned `render-public-api-1.json`) lets a key call only the sandbox-group credentials. That branch, the workspace-level rules, the billing email and the model key take the export gate, so an attributed key keeps them (production item 2, `TestMovingAStoredCredentialToANewDomainTakesTheExportClass`, `TestUpdateEnvironmentEnforcesKeyGrantsDirectly`).
- **Render's MCP tools.** No tool of Render's MCP server (`render-mcp-tools.json`) is `mint` or reaches a class gate (the census names none), and on production the `claude` token's `tools/list` was the All-permissions key's (301 tools): every Render tool but the 20 Workflows ones, which neither credential sees (Render Workflows is a recorded non-goal, `docs/ADR018/render-operation-omissions.md`).
- **ADR018.** The agent sign-in row of [identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md) now records what a connected agent may not call and this walk. Nothing to file.

## Simplify and test coverage 2026-12-11 (t012, t013)

- `/simplify` over `4d253df1a9`'s code: nothing to change. Each verb gains one call to the existing `AuthorizeMintClass` or `AuthorizeExportClass`, and the census walks syntax file by file where `audit_verb_frames_test.go` parses whole packages, so sharing a walker would be an unrelated refactor.
- Mutation spot-checks: removing each gate fails the census, the verb's own test and, for the verbs it lists, the cross-surface test; reverting the `deleteWorkspace` or bucket-publishing override fails `TestScopeMatrixCoversLiveOperations`, and the generated entry also fails the census or `TestPublishingABucketNeedsTheSensitiveCapability`; dropping `get_deploy_hook`'s hints fails `TestMintClassMCPToolsAreNotReadOnly`.
- One gap, fixed: `TestCreatingARouterKeyTakesTheMintClass` passed without the router's gate, since the router bridge takes only sessions and refuses a token by itself. It now also pins the order production showed: with no router configured, the agent gets the class's refusal and the session `ErrNotEnabled`, which fails without the gate.

