# w41 · m7 — Managed OIDC tokens carry Render's `jti`, `groups` and structured claims, so a provider rule written from Render's docs accepts bex's token

**Worker:** worker41 **Goal:** every token bex-api signs carries, beside `iss`, `sub`, `aud`, `iat` and `exp`, the three standard-service `groups` (`workspace:<tea>`, `workspace:<tea>:environment:<evm-…|default>`, `workspace:<tea>:service:<srv-…|crn-…>`) and Render's `workspace_id`, `environment_id`, `service_id` and `is_preview: false`. A MongoDB Atlas Group Membership rule, a Google Cloud `group/…` principal set, an Anthropic `claims.is_preview == false` CEL condition and an OpenAI `is_preview` mapping, each written from render.com/docs/oidc, then accept a bex token. ADR116, ADR018 and the docs ledger say so. Render's `jti` (a UUID) waits for a token per instance ([amendment 2026-12-22](#amendment-2026-12-22-no-jti-while-instances-share-a-token), [w41/017](../../017.md)). **Status:** done (t001–t007 in `7b188475f9`; t008 walked production pin `93e023a28f2b` in `bex-canary` on 2026-12-23; t009 closed it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The issuer signs `jti`, `groups` and the structured claims — **DONE** | 45m | — |
| [t002](done/t002.md) | Every token bex-api writes carries them, a running release's included — **DONE** | 30m | t001 |
| [t003](done/t003.md) | `oidc-verify` and `oidc-issuer-verify.sh` check the new claims — **DONE** | 30m | t001 |
| [t004](done/t004.md) | ADR116 D3, D12 and D13, ADR018 and the docs ledger say what bex's token carries — **DONE** | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Production walk in `bex-canary` — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 4h25m**.

## Definition of done

- **Claims.** A token minted for a service in an environment carries exactly `iss`, `sub`, `aud`, `iat`, `exp`, `groups`, `workspace_id`, `environment_id`, `service_id` and `is_preview` (amended 2026-12-22: no `jti`, [below](#amendment-2026-12-22-no-jti-while-instances-share-a-token)):
  - `groups` is `["workspace:<tea>", "workspace:<tea>:environment:<evm-…>", "workspace:<tea>:service:<srv-…>"]`, in that order, with `default` for a service in no environment and a `crn-` id for a cron job.
  - `workspace_id` is the `tea-` id, `environment_id` the `evm-` id (never the `env-` storage spelling) or `default`, `service_id` the `srv-` or `crn-` id, and `is_preview` is the boolean `false`.
  - No token carries `parent_service_id` or a `…:previews` or `…:preview_of:…` group: bex has no preview services ([`DO_NOT_DO.md`](../../../DO_NOT_DO.md), "Do not build PR preview environments"), and Render omits all three for a standard service.
- **Every token.** The runtime Secret (`<app>-oidc`), a service build's (`<app>-oidc-build`) and `/api oidc-test-token` carry the claims. A release deployed before the change gets them at its next refresh, at most 20 minutes after bex-api runs the change, with no redeploy.
- **Verification.** `go run ./cmd/oidc-verify` reports the new claims, and `scripts/oidc-issuer-verify.sh` checks them beside its go-oidc verification. `bash scripts/oidc-issuer-verify.test.sh` passes.
- **Docs.** ADR116 D3 lists the ten claims, records why there is no `jti`, and drops "There is no `nbf` and no `jti`: Render documents neither". D12 says why a Build Source build still gets no token: Render's page at `cbcf7e0e3504` names no `bds-` subject and no Build Source. D13 no longer says Group Membership waits. The ADR018 § Identity, workspaces & account: Managed OIDC row and the `oidc` row of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) say what bex's token carries, and that row's hash is the page bex read in full.
- **Live.** On production, in `bex-canary`, a service's mounted token carries the claims, and `scripts/oidc-issuer-verify.sh` passes (t008).
- **Suites.** These pass:
  - `go test ./internal/oidcissuer/... ./internal/managedoidc/... ./cmd/...` and `go test ./...` in `lego/backend`;
  - `make lint` (from `lego/operator/`);
  - `bash scripts/oidc-issuer-verify.test.sh` and `bash scripts/docs-links-validate.sh`.

## Source + Goal linkage

- **Source:** [w41/009](../../done/009.md), filed by [w41/m4/t003](../../done/m4/done/t003.md) on 2026-12-21 and promoted by `/loopx w41` on 2026-12-22 at `origin/main` `21b9a97197`.
  - **Render, render.com/docs/oidc**, re-read 2026-12-22 at hash `cbcf7e0e3504`. The w41/009 note read `a7d968e5b817`; Render rewrote the page since.
    - § Standard JWT claims: the example payload carries `iss`, `sub`, `aud`, `iat`, `exp`, `jti` and `groups`. `jti` is "A unique token ID, represented as a UUID string". `groups` is "An array of group memberships. These memberships differ between standard services and their preview services."
    - § Render-specific claims: `workspace_id` (`tea-`); `environment_id` (for a standard service, the `evm-` id or "always `default`"); `service_id` (`srv-`, `crn-` or `wfl-`); `is_preview` ("`true` for a preview service and `false` for a standard service"); `parent_service_id` ("present only if the connecting service is a preview service"). "Not all claims are present in every token."
    - § Group memberships, the Standard services tab: `workspace:{WORKSPACE_ID}`, `workspace:{WORKSPACE_ID}:environment:{ENVIRONMENT_ID}` (`default` outside every environment) and `workspace:{WORKSPACE_ID}:service:{SERVICE_ID}`. "Each group contains either standard services or preview services, never both."
    - § Controlling access for preview services gives each provider's rule: Google Cloud maps `google.groups=assertion.groups` and grants `group/workspace:{WORKSPACE_ID}`; Anthropic uses the CEL `claims.is_preview == false`; OpenAI sets `is_preview` to `false` in the mapping; MongoDB Atlas grants the group `workspace:{WORKSPACE_ID}`. AWS IAM "doesn't support filtering on" either claim.
    - § Troubleshooting: "If you last deployed your service before December 18, 2026, redeploy it. Render added the `groups` and `is_preview` claims on that date."
    - The rewrite names no `bds-` subject, no Build Source and no "build that does not belong to one service", all of which the w41/009 note quoted from `a7d968e5b817`. `wfl-` is Render Workflows ([`DO_NOT_DO.md`](../../../DO_NOT_DO.md), Workflows & tasks).
    - Render's discovery document is still the five fields, with no `claims_supported` (`https://oidc.render.com/tea-c0000000000000000000/.well-known/openid-configuration`, probed 2026-12-22), so bex's needs no change.
  - **bex at `21b9a97197`:**
    - `Issuer.Mint` (`lego/backend/internal/oidcissuer/issuer.go:117`) signs `iss`, `sub`, `aud`, `iat` and `exp` only, as [ADR116 D3](../../../../docs/ADR116-managed-oidc.md#d3--claims) decided ("There is no `nbf` and no `jti`: Render documents neither"). `TestMintCarriesRendersClaims` (`keyset_test.go:206`) pins exactly those five.
    - `Subject` (`issuer.go:72`) already holds the workspace, the environment (respelled `evm-`, or `default`) and the service (`srv-` or `crn-`), so every new claim derives from it. Mint's only callers are the minter (`managedoidc/minter.go:250`) and `/api oidc-test-token` (`cmd/api/oidc_keys.go:119`).
    - bex has no preview services: PR previews and preview environments are a `DO_NOT_DO.md` non-goal, `pullRequestPreviewsEnabled` and `previews` are refused (`apps/rest.go:651`), and `IS_PULL_REQUEST` is always `false`. So every bex workload is a standard service, and bex always knows it.
    - Build Sources get no build token ([ADR116 D12](../../../../docs/ADR116-managed-oidc.md#d12--build-time-w2m480)), because Render documented no Build Source subject. The `a7d968e5b817` read said it did; `cbcf7e0e3504` says it does not.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The token is what every Managed OIDC service reads. A provider rule written from Render's docs that matches `groups` or `is_preview` refuses every bex token today, and Atlas's Group Membership type cannot work at all ([w41/m6](../../blocked/m6/README.md) walks User ID only).
- **Expected outcome:** the provider rules on Render's page accept a bex token. An Atlas, GCP, Anthropic or OpenAI rule scoped to a workspace, an environment or one service by group or by `is_preview` works on bex as on Render.
- **Why now:** Render added the claims on 2026-12-18 and documented them on 2026-12-21. [w41/m6](../../blocked/m6/README.md) shipped Atlas, whose Group Membership type needs `groups`.
- **Design (the item's open choices, decided for parity):**
  - **Only standard-service claims.** Render's preview groups, `is_preview: true` and `parent_service_id` belong to preview services, which bex does not build. bex mints Render's standard-service shape for every workload and adds no preview fields to `Subject`.
  - **No redeploy.** Render's "redeploy" covers releases its own rollout recorded before 2026-12-18, when it did not know whether a workload was a preview. bex knows: it has no preview services. So a running release's token carries the claims from its next refresh, at most 20 minutes after bex-api runs the change, not from its next deploy. Record this in t004's D3 and in the result's `decisions:`.
  - **Build Sources stay tokenless.** Render's rewritten page names no `bds-` subject and no Build Source, so D12's basis still holds. t004 records the re-read in D12 instead of building a `bds-` token.
  - **`jti` is a UUID v4** (`github.com/google/uuid`, already in `lego/backend/go.mod`), as in Render's example (`8b7696d4-40d4-4bb6-a26a-36ad32f47a21`). One signing gives one `jti`, so a Secret's `.jwt` and legacy keys hold the same token. Superseded by the [amendment below](#amendment-2026-12-22-no-jti-while-instances-share-a-token): no `jti` while instances share a token.
- **Render parity task included (t005):** the token is a tenant-facing surface. Every container and build that reads it (runtime, cron runs, pre-deploy, SSH, native and Dockerfile builds) must carry the claims, and each provider rule on Render's page must accept them. Managed OIDC has no REST, GraphQL, MCP or dashboard field (ADR116 D8), so no API surface changes.
- **Production walk (t008):** needs a production pin that carries t001–t007. The milestone parks on that pin once they ship.

## Amendment 2026-12-22: no `jti` while instances share a token

- **Affects:** the Goal, the definition of done's **Claims** and **Docs** items, [t001](done/t001.md) (its step 5 asked for exactly this check) and the design bullet "`jti` is a UUID v4".
- **Source:** verified evidence, found by t001 step 5. No user decision is involved.
  - Anthropic's [WIF reference § JWT verification](https://platform.claude.com/docs/en/manage-claude/wif-reference#jwt-verification) (read 2026-12-22): "An assertion that carries a `jti` claim can be exchanged only once for each issuer … The issuer's `check_jti` field (enabled by default) controls this check. Assertions without a `jti` claim are not subject to it." Its SDK rereads `ANTHROPIC_IDENTITY_TOKEN_FILE` on every exchange.
  - bex writes one `<app>-oidc` Secret per service, and every instance mounts it (ADR116 D9). A rolling deploy's new instance reads a token that the instance it replaces may already have exchanged.
  - A `jti` would therefore make Anthropic refuse every instance's exchange but the first. That is the opposite of this milestone's goal, "an Anthropic `claims.is_preview == false` CEL condition … accept a bex token".
- **Chosen behavior:** sign the ten claims without `jti`. No Render provider rule matches on `jti`, so every rule on Render's page accepts the token.
  - Render's OIDC daemon runs beside each container and signs its tokens itself ([build write-up](https://render.com/blog/how-we-built-render-oidc)), so each Render instance most likely holds its own `jti`. Render does not say.
  - The remaining gap is that Anthropic's replay protection, and OpenAI's opt-in "Prevent assertion replay", never apply to a bex token. [w41/017](../../017.md) owns it: a token per instance, then the `jti`.
- **Remaining gate:** t008's production walk, once production's pin carries `7b188475f9`.

## Unblock 2026-12-23: production's pin carries `7b188475f9`

- **Affects:** [t008](done/t008.md), then [t009](done/t009.md).
- **Source:** verified finding, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `593bfa5cea`, pinning `93e023a28f2b`, and `git merge-base --is-ancestor 7b188475f9 93e023a28f2b` exits 0. [w41/m6/t011](../../blocked/m6/done/t011.md) walked the same pin and read the new claims on its Atlas token in passing.
- **Chosen behavior:** none changes. The gate cleared by itself, so the milestone leaves `blocked/` with nothing else open.
- **Next:** t008 runs `scripts/oidc-issuer-verify.sh` against production and reads a `bex-canary` service's mounted token in an environment over SSH, then deletes every fixture. t009 closes the milestone once its definition of done holds.
