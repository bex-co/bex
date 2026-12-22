-- w9/m1195. The 5xx and 429 statuses the model proxy saw the provider answer
-- during the turn, each once. The driver's status file, which the sandbox
-- writes, may name a model-provider failure; bex-api believes it only when the
-- status is recorded here. A constant default rewrites no row.
ALTER TABLE agent_session_turns
    ADD COLUMN model_failure_statuses integer[] NOT NULL DEFAULT '{}';
