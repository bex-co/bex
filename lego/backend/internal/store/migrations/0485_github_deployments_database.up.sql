-- w8-routine/602: a database a Blueprint's sync creates is one GitHub
-- deployment too (ADR026 §9). It has no deploy, so its row is keyed by its own
-- id, in deploy_id and app_id both, and says so here: its state is read from
-- datastore_observed_checkpoints and usage_retired_resources instead.
ALTER TABLE github_deployments
ADD COLUMN for_database BOOLEAN NOT NULL DEFAULT FALSE;
