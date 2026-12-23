-- w27/m1136: a credential for Google Artifact Registry or AWS ECR may name its
-- registry and no host, as every one of Render's does, so the registry is
-- stored instead of derived from the host. host '' is a credential for every
-- host of its registry; it stays NOT NULL because replicas from before this
-- migration read it as text while they are being replaced.
--
-- Existing credentials keep their host, so no stored token starts serving more
-- hosts than it did. Their registry is what bex-api derived from the host
-- (registrycreds renderRegistry): the host without a scheme or trailing slash,
-- Docker Hub's aliases folded to docker.io, and '' for a self-hosted registry
-- Render has no value for. A row such a replica writes later has '' too, and
-- bex-api derives that one's registry as before.
ALTER TABLE registry_credentials ADD COLUMN registry text NOT NULL DEFAULT '';

WITH hosts AS (
    SELECT id, rtrim(regexp_replace(lower(trim(host)), '^https?://', ''), '/') AS host
    FROM registry_credentials
)
UPDATE registry_credentials c SET registry = CASE
    WHEN h.host IN ('docker.io', 'index.docker.io', 'registry-1.docker.io', 'registry.hub.docker.com') THEN 'DOCKER'
    WHEN h.host = 'ghcr.io' THEN 'GITHUB'
    WHEN h.host = 'registry.gitlab.com' THEN 'GITLAB'
    WHEN h.host ~ '^(([a-z0-9-]+\.)?gcr\.io|[a-z0-9-]+-docker\.pkg\.dev)$' THEN 'GOOGLE_ARTIFACT'
    WHEN h.host ~ '^[0-9]{12}\.(dkr\.ecr(-fips)?\.[a-z0-9-]+\.amazonaws\.(com|com\.cn|eu)|dkr-ecr(-fips)?\.[a-z0-9-]+\.on\.(aws|amazonwebservices\.(com\.cn|eu)))$' THEN 'AWS_ECR'
    ELSE ''
END
FROM hosts h
WHERE h.id = c.id;

ALTER TABLE registry_credentials ADD CONSTRAINT registry_credentials_scope_check CHECK (registry <> '' OR host <> '');
