-- w3-routine/m828: persist an imported sandbox image's OCI Config.WorkingDir
-- so sandbox creation can distinguish WORKDIR / from an image with no WORKDIR
-- (both start the entrypoint in /) and prepare the build row for w3-routine/196.
-- Pre-migration builds and builds that failed before config parse stay NULL.
ALTER TABLE sandbox_builds
    ADD COLUMN IF NOT EXISTS working_dir text;
