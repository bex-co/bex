-- w27/007: the name of the registry credential a deploy's release pulls its
-- image with, Render's deploy.image.registryCredential, recorded when the
-- release opens and kept as it was through a later rename or delete. Rows
-- written before it, anonymous pulls, and deploys that never opened a release
-- keep ''.
ALTER TABLE deploys
    ADD COLUMN IF NOT EXISTS registry_credential_name TEXT NOT NULL DEFAULT '';
