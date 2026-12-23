# w41 · m6 — Managed OIDC authenticates to MongoDB Atlas, as on Render: `MONGODB_ATLAS_OIDC_AUDIENCE` mounts `mongodb-atlas.jwt` for the audience the service chose

**Worker:** worker41 **Goal:** a service in a Pro-or-higher workspace that sets `MONGODB_ATLAS_OIDC_AUDIENCE` and deploys gets a rotating token at `/var/lib/render/oidc/mongodb-atlas.jwt`, whose `aud` is the trimmed variable, named by `MONGODB_ATLAS_IDENTITY_TOKEN_FILE`, in every container bex runs for it and in its native and Dockerfile builds. An empty, over-255-byte or reserved audience mounts nothing, and the deploy log says why by name. ADR116, ADR018 and the docs ledger say so, and an Atlas cluster accepts the token. **Status:** blocked (t001–t010 done in `eede7d5e51`, t011 walked on production pin `93e023a28f2b` on 2026-12-23; t012 needs the user's MongoDB Atlas organization with an M10 cluster trusting bex's issuer, then t013)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The fifth provider and Render's audience rules — **DONE** | 45m | — |
| [t002](done/t002.md) | The operator decides, records and mounts the Atlas token — **DONE** | 1h | t001 |
| [t003](done/t003.md) | bex-api mints the token for the release's own audience — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | The deploy log names a refused Atlas audience — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Native and Dockerfile builds get `mongodb-atlas.jwt` — **DONE** | 30m | t002, t003 |
| [t006](done/t006.md) | The dashboard's OIDC recommendation follows Render's for MongoDB — **DONE** | 45m | — |
| [t007](done/t007.md) | ADR116 D13, ADR018, the docs ledger and `oidc-audience-verify.sh` say what bex does — **DONE** | 45m | t001, t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Production walk in `bex-canary` — **DONE** | 45m | t009, t010 |
| [t012](t012.md) | A real MongoDB Atlas cluster accepts the token | 45m | t011 |
| [t013](t013.md) | Closeout | 10m | t012 |

Total: **13 tasks, about 7h55m**.

## Definition of done

- **Runtime.** A release with `MONGODB_ATLAS_OIDC_AUDIENCE=mongodb-atlas-prod` in a Pro-or-higher workspace mounts `/var/lib/render/oidc/mongodb-atlas.jwt`, read-only, whose `aud` is `mongodb-atlas-prod` and whose other claims are ADR116 D3's. `MONGODB_ATLAS_IDENTITY_TOKEN_FILE` names that path in its instances, cron runs, pre-deploy step and initial deploy hook, and SSH sessions inherit both. A value the service set for `MONGODB_ATLAS_IDENTITY_TOKEN_FILE` gives way.
  - `  mongodb-atlas-prod  ` mounts a token for `mongodb-atlas-prod`.
  - A redeploy with another audience replaces the token at once, not after the 20-minute refresh.
  - A cancel that restores a served release's template keeps minting for that release's audience.
- **Refusals.** Each of these mounts nothing and sets no file variable, and the deploy log names `MONGODB_ATLAS_OIDC_AUDIENCE` and the reason: a value that is empty after trimming, one over 255 bytes, and a reserved one. Reserved means `sts.amazonaws.com`, `api.anthropic.com`, `api.openai.com`, or `iam.googleapis.com` and anything under `iam.googleapis.com/`, compared case-insensitively and ignoring an `http://` or `https://` scheme, a leading `//` and trailing slashes. So `HTTPS://API.OpenAI.com/` and `//iam.googleapis.com/projects/1` are refused, and `api.openai.com.example` is not.
  - Below Pro, the existing plan line names the variable.
- **Build time.** A Dockerfile build of a service with the variable can `RUN --mount=type=secret,id=mongodb-atlas.jwt` and read the token. A native build command sees `MONGODB_ATLAS_IDENTITY_TOKEN_FILE`. No token reaches the image or the build log.
- **Dashboard.** The Environment editor recommends Managed OIDC for a MongoDB credential exactly where Render's current bundle does, or the item records that Render's bundle has no such rule.
- **Docs.** ADR116 has a D13 and D3's `aud` row names the Atlas audience. The ADR018 § Identity, workspaces & account: Managed OIDC row and the `oidc`, `docker-secrets`, `platform-features-by-plan` and `connect-to-mongodb-atlas` rows of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) say what bex does. `scripts/oidc-audience-verify.sh` checks the fifth provider.
- **Live.** On production, in `bex-canary`, a service with the variable holds a token for its audience that a MinIO STS trusting the workspace's issuer for that audience exchanges (t011). A MongoDB Atlas cluster trusting `https://oidc.bex.co/<tea>` authenticates the service with `MONGODB-OIDC` (t012).
- **Suites.** These pass:
  - `go test ./...` in `lego/backend`;
  - `make test` and `make lint` (from `lego/operator/`);
  - `yarn lint && yarn test` in `dashboard/` when t006 changes it;
  - `bash scripts/oidc-audience-verify.test.sh`.

## Source + Goal linkage

- **Source:** [w41/008](../../done/008.md), filed by [w41/m4/t003](../../done/m4/done/t003.md) on 2026-12-21 and promoted by `/loopx w41` on 2026-12-22 at `origin/main` `a3560eeba6`.
  - **Render, render.com/docs/oidc** (hash `a7d968e5b817`, read 2026-12-21 and again 2026-12-22), § MongoDB Atlas:
    - Prerequisites: Organization Owner access in Atlas, a dedicated M10 or higher cluster on MongoDB 7.0.11 or later, and a driver with `MONGODB-OIDC` (Node.js driver 6.7+, PyMongo 4.7+).
    - Atlas side: a Workload Identity Provider with Issuer URI `https://oidc.render.com/{WORKSPACE_ID}`, an Audience "of up to 255 bytes, such as `mongodb-atlas-prod`", User Claim `sub`, and Authorization Type User ID (`USER`, one service's exact `sub`) or Group Membership (`GROUP`, Groups Claim `groups`).
    - Render side: set `MONGODB_ATLAS_OIDC_AUDIENCE` and redeploy. Render mounts "a rotating JWT at `/var/lib/render/oidc/mongodb-atlas.jwt`" and sets `MONGODB_ATLAS_IDENTITY_TOKEN_FILE` to it. "Do not manually set" that variable.
    - Troubleshooting ("MONGODB_ATLAS_IDENTITY_TOKEN_FILE is not set"): Pro or higher, the variable set, a redeploy since, a value that is non-empty and at most 255 bytes after trimming, and not reserved. The reserved list and its normalization are as in the definition of done. The page names no deploy-log line for a refused audience.
  - **Render, render.com/docs/docker-secrets** (hash `2ca24ec4ae2c`) adds the BuildKit secret ID `mongodb-atlas.jwt` (`MONGODB_ATLAS_IDENTITY_TOKEN_FILE`). render.com/docs/platform-features-by-plan (hash `cffb14b9099e`) lists MongoDB Atlas among the OIDC providers. render.com/docs/connect-to-mongodb-atlas (hash `68de6e40eee8`) offers "passwordless managed OIDC" on Pro with an M10 cluster.
  - **bex at `a3560eeba6`:**
    - `appv1alpha1.ManagedOIDCProviders` (`lego/types/v1alpha1/managed_oidc.go:141`) holds AWS, GCP, Anthropic and OpenAI. `git grep MONGODB_ATLAS` finds nothing outside the docs, so a service that sets `MONGODB_ATLAS_OIDC_AUDIENCE` gets no token and no file variable.
    - Every provider has a fixed audience except GCP, whose audience the operator reads from the release (`ManagedOIDCStatus.GCP`, `managed_oidc_gcp.go`) and bex-api mints for (`grantsOf`, `lego/backend/internal/managedoidc/minter.go:203`). Atlas is the second provider with a per-release audience, and the first whose audience is the variable itself.
    - The operator skips a blank trigger (`decideManagedOIDC`, `lego/operator/internal/controller/managed_oidc.go:137`). Render's troubleshooting treats an empty audience as a refusal, so t002 must record it.
    - The minter keeps a token while its keys and configurations are unchanged (`freshAt`, `minter.go:276`). A new Atlas audience changes neither, so without t003 the old audience's token would stay mounted for up to 20 minutes.
    - Build time needs no new transport: Dockerfile builds pass each provider's `File` as its BuildKit secret ID (`managedOIDCSecretArgs`, `lego/operator/internal/build/nativeoidc.go:118`).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Managed OIDC is customer-facing: a service written for Render's Atlas setup gets no token file on bex and fails to connect. The ADR018 row names [w41/008](../../done/008.md) as the gap.
- **Expected outcome:** the same `render.yaml` with `MONGODB_ATLAS_OIDC_AUDIENCE` reaches an Atlas cluster with no stored password on bex as on Render, once the cluster trusts bex's issuer.
- **Why now:** Render added the provider on 2026-12-21. The four existing providers' delivery is shipped and waits only on the user's cloud accounts (w2/m477–m479), so a fifth provider is mostly the same mechanism and is cheapest to add while the round-15 reads are fresh.
- **Design (the item's open choices, decided for parity):**
  - **The audience is the variable.** The token's `aud` is the trimmed value, byte for byte, with no prefix, as Render's Atlas side expects the same string in both places.
  - **A refused audience is logged.** Render documents only the missing variable as the symptom. bex adds a deploy-log line naming `MONGODB_ATLAS_OIDC_AUDIENCE` and the reason, as it does for a GCP project id since w2/m479. The w41/008 note asked for it. Record it in t007's D13 and in the result's `decisions:`.
  - **Group Membership needs w41/009.** Atlas's `GROUP` authorization reads a `groups` claim, which bex's tokens do not carry until [w41/009](../../done/009.md) ships. t012 walks the `USER` type, which reads `sub` alone, and ADR116 D13 says that `GROUP` waits for w41/009.
- **Render parity task included (t008):** the variable reaches the operator through every surface that writes env vars (REST, GraphQL, MCP, Blueprint, CLI, the dashboard, env groups), and the dashboard's recommendation is a UI surface.
- **Production walk (t011) and real Atlas walk (t012):** t011 needs only a production pin that carries the work, so the milestone parks on that pin once t001–t010 ship. t012 needs a MongoDB Atlas organization with an M10 cluster trusting bex's issuer, which only the user has: the milestone parks on it as [w2/m477](../../../w2/blocked/m477/README.md)–[w2/m479](../../../w2/blocked/m479/README.md) park on theirs.

## Unblock (2026-12-23): production carries `eede7d5e51`

- **Affected:** w41/m6/t011 (the production walk). w41/m6/t012 and w41/m6/t013 are unchanged.
- **Source:** verified evidence, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `593bfa5cea` (pin `93e023a28f2b`, 05:33Z), and `git merge-base --is-ancestor eede7d5e51 93e023a28f2b` holds. At 07:03Z `bex-api` and `bex-controller-manager` in `bex-system` ran that pin's `ghcr.io/bex-co/bex-operator@sha256:b59cd739cd4c…`, and `https://oidc.bex.co/tea-daif693dqjvc73e7as3g/.well-known/openid-configuration` answered 200.
- **Chosen behavior and scope:** none changes; t011's steps stand as written.
- **Remaining gate:** t012's, the user's MongoDB Atlas organization (`/unblock w41`). The milestone stays in `blocked/` on it alone once t011's walk is recorded.
- **Next:** walk t011 in `bex-canary` on pin `93e023a28f2b` and record it in t011.
- **Outcome (2026-12-23):** t011 passed on pin `93e023a28f2b` ([its record](done/t011.md)), with the fixture `examples/oidc-build-secrets` (`58f94a3f5c`) for its Dockerfile step. Every fixture is deleted. The milestone stays parked on t012's gate alone.
