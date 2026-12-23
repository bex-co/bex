-- w22/m1216, ADR111 D4 and D12: every repository a session or automation uses
-- gets a clone-only snapshot, and one outlives an agent image change.
--
-- first_use is the build a session's dispatch queues for a repository that
-- never built.
ALTER TABLE agent_repo_environment_builds DROP CONSTRAINT agent_repo_environment_builds_trigger_check;
ALTER TABLE agent_repo_environment_builds ADD CONSTRAINT agent_repo_environment_builds_trigger_check
    CHECK (trigger IN ('environment_saved', 'secret_changed', 'manual', 'refresh', 'first_use'));

-- A clone-only build's image re-based onto a newer agent image: the build's
-- own layer over that agent image's layers, in the build's repository under
-- a tag naming the agent image. A session whose template runs base_image
-- boots image_digest as the build (ADR111 D4). The rows go with their build;
-- the registry copies go with the build's image.
CREATE TABLE agent_repo_environment_build_rebases (
    build_id     text        NOT NULL REFERENCES agent_repo_environment_builds (id) ON DELETE CASCADE,
    base_image   text        NOT NULL,
    image_digest text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (build_id, base_image)
);

-- The repositories a workspace's sessions used lately, for the snapshot set
-- the environments list and the builder read (ADR111 D12).
CREATE INDEX agent_sessions_repo_updated_idx ON agent_sessions (workspace_id, updated_at) WHERE repo <> '';
