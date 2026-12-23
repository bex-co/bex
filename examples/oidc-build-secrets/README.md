# oidc-build-secrets

A Docker web service whose build reads each Managed OIDC token bex passes it as a BuildKit secret, under Render's secret ids `aws.jwt`, `gcp.jwt`, `anthropic.jwt`, `openai.jwt` and `mongodb-atlas.jwt` ([render.com/docs/docker-secrets](https://render.com/docs/docker-secrets), [ADR116](../../docs/ADR116-managed-oidc.md) D12 and D13). w41/m6's production walk uses it.

Deploy it as a Docker service with root directory `examples/oidc-build-secrets` in a Pro-or-higher workspace, and set a provider's variable, such as `MONGODB_ATLAS_OIDC_AUDIENCE=mongodb-atlas-prod`. The build log then has one line per id:

- `OIDC_BUILD mongodb-atlas.jwt aud=mongodb-atlas-prod sig16=…` for a token the build got: its audience and the first 16 characters of its signature, never the token;
- `OIDC_BUILD aws.jwt absent` for one it did not.

Nothing of a token reaches the image: a search of the running instance's filesystem for the `sig16` value finds nothing. The service answers `ok` at `/`.
