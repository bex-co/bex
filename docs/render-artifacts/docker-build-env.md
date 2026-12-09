# Render: what a Docker build receives (env vars and secret files)

Captured 2026-10-17 for `w1/m178` from Render's public documentation. No live Render build was run.

## Sources

| Source | Fetched | What it settles |
| --- | --- | --- |
| [render.com/docs/docker-secrets](https://render.com/docs/docker-secrets) | 2026-10-17 | Build args from env vars; secret files as BuildKit build secrets, their id rule and default path |
| [render.com/docs/configure-environment-variables](https://render.com/docs/configure-environment-variables) | 2026-10-17 | Service-vs-group precedence; the three save choices and which one rebuilds |

## Environment variables become build args

- "Render injects your service's environment variables as build args with the same keys and values." A Dockerfile reads one by declaring `ARG <NAME>`; Docker records an `ARG` the Dockerfile consumes in the image history, which is why Render adds "We recommend against using `ARG` instructions for secrets." Undeclared build args are not consumed and not recorded.
- **Where a consumed value shows up (bex observation, 2026-10-17):** running bex's generated BuildKit container (`moby/buildkit:v0.30.0`) on the `examples/docker-build-env` fixture recorded `ARG GREETING=<value>` and `RUN |1 GREETING=<value> …` in the image history, and BuildKit's progress log printed the RUN line with the value expanded. A file secret left no path in any layer. This is BuildKit's behavior, and therefore Render's too. It is why Render's warning applies, and nothing in bex adds a value the Dockerfile didn't consume.
- **Scope:** the service's effective environment, meaning its own variables plus those of its linked environment groups. The Docker page doesn't separately name groups. The env-vars page treats group variables as part of the service's environment, so bex includes them. _Inferred default._
- **Precedence:** "If a service defines an environment variable in its individual settings, that value always takes precedence over any linked environment groups that also define the variable." Between two groups Render "does not guarantee its precedence behavior". bex keeps the runtime `envFrom` order it already uses for native builds and the running pod, so build-time and runtime values never disagree.

## Secret files become build secrets

- Each secret file "is available to the build as a build secret" and is read through `RUN --mount=type=secret,id=<SECRET_ID>`. "Unlike build args, secret mounts aren't persisted in your built image."
- **Id rule:** the filename with every character that is not a letter, digit, `_` or `-` replaced by `_` (Render's examples: `.env` → `_env`, `credentials.json` → `credentials_json`).
- **Path:** "If you omit `dst`, the file is at `/run/secrets/SECRET_ID`"; `dst` may name any path. The file "is available only while its instruction runs", root-only unless the mount sets `uid=`. "With `required=true`, your build fails if no secret file has the ID."
- **Collisions:** two filenames that map to the same id (for example `a.b` and `a_b`) are not addressed by the docs. bex fails the build with a message that names both files, rather than silently dropping one. _bex decision._

## Managed OIDC in Docker builds

[Render’s Docker secrets docs](https://render.com/docs/docker-secrets#oidc-credentials-in-docker-builds), checked 2026-12-09, list `aws.jwt`, `anthropic.jwt`, `openai.jwt`, `gcp.jwt`, and `gcp-credentials.json` as the BuildKit IDs for an eligible service. The Dockerfile mounts a credential for the instruction that uses it and sets the SDK's file variable inside that instruction. `AWS_ROLE_ARN` is an ordinary build argument. Google Cloud needs both mounts in the same instruction because its configuration reads `/var/lib/render/oidc/gcp.jwt`.

bex passes those IDs in the Dockerfile build's BuildKit session. The platform holds the file snapshot outside the source checkout. The pinned BuildKit test checks all five mounts, and a Dockerfile exchanged a disposable AWS token with the existing MinIO STS fixture. The exchange left a marker in the image, and the build log and decompressed OCI blobs contained no fixture token. [ADR116 D12](../ADR116-managed-oidc.md#d12--build-time-w2m480)

## When new values reach the build

The env-vars page lists three save choices:

- **Save, rebuild, and deploy:** "Render triggers a new build for your service and deploys it with the new environment variables." The new values reach the build args.
- **Save and deploy:** "Render redeploys your service's existing build with the new environment variables." The image keeps the build args it was built with.
- **Save only:** no deploy until the next one.

bex's environment editor offers the same three choices (`dashboard/src/features/services/locales/en.ts`, `services.environmentSave*`). A rebuild is a fresh artifact: deploy verbs bump `spec.restartedAt`, which is part of every builder's artifact identity (`lego/operator/internal/controller/release_identity.go`). So a Dockerfile build sees the values saved when it was started, exactly as on Render. No new identity input is needed.

## Where secret files are, by kind of service (the Secret Files card)

Captured 2026-12-01 for `w4/m738` from Render's dashboard bundle. No live Render build was run.

| Source | Fetched | What it settles |
| --- | --- | --- |
| `https://dashboard.render.com/assets/index-cUtRrPdm.js` (the bundle `dashboard.render.com` loads) | 2026-12-01 | Which kind of card each service gets, on its Environment page and in the create form |
| `…/assets/evcommon-BwBiWP9Y.js` (imported by it) | 2026-12-01 | The card's text for each kind |
| `…/assets/envs-BxsWq9h_.js` (imported by it) | 2026-12-01 | The runtime ids the kind is chosen by (`image`, `static`) |
| [render.com/docs/configure-environment-variables](https://render.com/docs/configure-environment-variables) § Secret files | 2026-12-01 | What the docs say about the root directory |

The card has two lines. The first is the same for every kind: "Store plaintext files containing secret data (such as a `.env` file or a private key)." The second is "Access _when_ from your app’s root, or from `/etc/secrets/<filename>`.", where _when_ depends on the card's `kind`:

| `kind` | _when_ | Environment page | Create form (Advanced) |
| --- | --- | --- | --- |
| `default` | "during builds and at runtime" | every other service | every other service |
| `build-time-only` | "during builds" | a static site (`env.id === "static"`), and a build source (`__typename === "ArtifactSource"`) | a static site |
| `run-time-only` | "at runtime" | an image service (`env.id === "image"`) | an image service (`isExternalImage`), and a service a build source builds (`isBuildSourceBacked`) |

- **The docs say less than the card.** The docs page still says only "At runtime, the secret file is available at `/etc/secrets/<filename>`. For non-Docker services, the file is _also_ available in your service's root directory." The card is what a user reads while saving a file, and for a native service and a static site it also promises the files in the app's root during the build. bex follows the card.
- **"Your app's root" is the build's working directory.** The card does not say whether that is the repository root or the service's Root Directory. Render "runs commands and interacts with files relative to your service's root directory" ([monorepo-support](https://render.com/docs/monorepo-support)), and the runtime copy is "in your service's root directory". _Recommendation, not observed:_ the build-time copy is in the same directory, the Root Directory under `/opt/render/project/src` (or that directory itself when none is set), which is also where bex links the runtime copy (w8-routine/m154). The milestone implements that.
- **Docker and image services.** For a Docker service the card's `default` text holds for the build: the files are build secrets and are copied into the root of the build context (above). At runtime the docs give a Docker or image service `/etc/secrets` only, so the card's "from your app’s root" is looser than the docs there. The filing of w4/m738 also cites staff answers on community.render.com (`/t/898`, `/t/20531`); that forum's host did not resolve from this checkout on 2026-12-01, so they are not quoted here.
