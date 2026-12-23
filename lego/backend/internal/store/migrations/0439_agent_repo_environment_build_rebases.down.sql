DROP INDEX IF EXISTS agent_sessions_repo_updated_idx;
DROP TABLE IF EXISTS agent_repo_environment_build_rebases;
DELETE FROM agent_repo_environment_builds WHERE trigger = 'first_use';
ALTER TABLE agent_repo_environment_builds DROP CONSTRAINT agent_repo_environment_builds_trigger_check;
ALTER TABLE agent_repo_environment_builds ADD CONSTRAINT agent_repo_environment_builds_trigger_check
    CHECK (trigger IN ('environment_saved', 'secret_changed', 'manual', 'refresh'));
