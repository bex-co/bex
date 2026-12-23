# Private registry setup for bex

bex pulls private images when you attach **Registry Credentials** from the Dashboard. In Blueprint YAML, prebuilt images use **`image.creds.fromRegistryCreds`**, while Dockerfile builds with private base images use **`registryCredential.fromRegistryCreds`**.

## Dashboard: Registry Credentials

1. Open the bex dashboard → **Registry Credentials** (or your team’s equivalent settings).
2. Create a credential with a **memorable name** (you will use this name in `render.yaml`).
3. Store **only** what the registry expects (username + token, or cloud keys as required).

Blueprint reference pattern:

```yaml
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/myorg/api:v1.2.3
      creds:
        fromRegistryCreds:
          name: my-dockerhub-cred
```

For **`runtime: docker`** with a private base image, put the credential at the service level instead:

```yaml
registryCredential:
  fromRegistryCreds:
    name: my-dockerhub-cred
```

---

## Docker Hub

- **Username:** Docker Hub user or org name.
- **Password / token:** a **personal access token** or account password (prefer tokens).
- **Image URL examples:** `docker.io/myuser/myrepo:1.0.0`, or `myuser/myrepo@sha256:...` for immutability.

---

## GitHub Container Registry (GHCR)

- **Username:** GitHub username (or `x-access-token` patterns if your registry documents them).
- **Password:** GitHub **personal access token** with at least **`read:packages`** (and repo access if the package is private to a repo).
- **Image URL:** `ghcr.io/OWNER/IMAGE:tag` or digest form.

---

## AWS Elastic Container Registry (ECR)

- **Registry URL is regional:** `ACCOUNT_ID.dkr.ecr.REGION.amazonaws.com/repository:tag`.
- **Username:** the AWS account ID that owns the repository.
- **Personal Access Token:** the output of `aws ecr get-login-password`, run as an IAM user or role with `ecr:GetAuthorizationToken` and pull permissions on the repository. ECR refuses an IAM access key ID and secret here.
- **Expiry:** ECR's tokens last 12 hours. Save a new one in the credential before a later deploy pulls the image.
- **Region:** the credential names no host, so one serves every account and region its token can read; the image URL must match the region where the image lives.

---

## Google Artifact Registry

- **Host:** `REGION-docker.pkg.dev/PROJECT/REPOSITORY/IMAGE:tag`.
- **Credential:** typically a **service account JSON key** with **Artifact Registry Reader** on the target repo (exact Dashboard fields follow bex’s registry UI).
- Prefer **service accounts** over user passwords for CI-style pulls.

---

## Blueprint: `runtime: image`

- Set **`runtime: image`** and **`image.url`** to the full reference (tag or digest).
- Add **`image.creds.fromRegistryCreds.name`** when the registry is private.

Immutable deploys:

```yaml
image:
  url: ghcr.io/myorg/api@sha256:abc123...
```

---

## Auto-deploy and prebuilt images

Follow [deployments.md](deployments.md) for current trigger and mutable-tag behavior. Combine **immutable tags or digests** with your release pipeline so each deploy points at an explicit artifact.
