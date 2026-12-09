# w7 · m881 — Deliver Managed OIDC credentials to Docker builds

**Worker:** worker7 **Goal:** A service Dockerfile can consume the same BuildKit OIDC secret IDs as on Render, and existing deployed releases keep refreshing their credentials. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Adopt Render credential filenames with release compatibility — **DONE** | 90m | — |
| [t002](done/t002.md) | Deliver build-scoped OIDC as Dockerfile secret mounts — **DONE** | 100m | t001 |
| [t003](done/t003.md) | Exercise the documented Dockerfile against the test issuer — **DONE** | 80m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

## Definition of done

- An eligible Dockerfile build makes the documented provider secret IDs available inside the requested BuildKit mounts. SDK file variables are configured by the build instruction, and the GCP configuration points to the documented token path.
- A build using the documented AWS mount authenticates against the existing test issuer and STS fixture. Integration checks cover all supported IDs, the absence of credentials in image layers and build logs, and plan and source eligibility.
- An existing deployed release continues to refresh and restart with the old credential paths. A new release and native build use Render’s documented names.

## Source + Goal linkage

- **Source:** Promoted [w6/244](../../../w6/done/244.md). [Render’s current Docker secrets documentation](https://render.com/docs/docker-secrets#oidc-credentials-in-docker-builds) specifies the BuildKit secrets and the GCP token path. At `origin/main` `125203db93`, bex’s build handoff is native-only and the provider file definitions still use `*-token`. The completed [native build milestone](../../../w2/done/m480/README.md) is the baseline for build-scoped minting.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR116 D12](../../../../docs/ADR116-managed-oidc.md#d12--build-time-w2m480) and [ADR018 Managed OIDC](../../../../docs/ADR018/identity-workspaces-account.md).
- **Expected outcome:** A Dockerfile can authenticate during a build with the documented mounts. Existing releases can still refresh and restart using their persisted file paths.
- **Why now:** Render changed the Dockerfile build contract after bex implemented the native-only behavior. Migrated Dockerfiles can fail immediately at a required secret mount.
- **Render parity:** Included for the customer-facing behavior and its supported surfaces.


## Verification (2026-12-09)

- The pinned BuildKit tests mounted all five documented IDs in a Dockerfile and checked the native build path. They checked the SDK file environment outside mounts, the Docker context, the build logs and the decompressed OCI export.
- A Dockerfile with the documented AWS mount exchanged an actual build token minted by the disposable test issuer for credentials from the pinned MinIO STS fixture. Its GCP configuration selected `/var/lib/render/oidc/gcp.jwt`. The local test archive and build log contained no fixture token.
- Controller tests covered Dockerfile builds, Hobby eligibility, Build Source exclusion, generation-scoped projection and refresh, and Restart and rollback selecting legacy paths in new generations. Backend tests verified token aliases refresh together and the two GCP projections point at their recorded paths.
- The successful-build write stores the artifact and clears the token decision in one operation. The stale-pass regression passed after the change, so a retry cannot meter a build again by updating credential state first.
