-- A held stream of each kind (the log tail, the dashboard's Blueprint updates,
-- MCP's listening stream) takes a lease of its kind, and each kind's caps
-- count only its own rows (core.StreamLeases). The table keeps its name; a
-- row written without a kind, by a replica that predates kinds, is the log
-- tail's, as every row was before.
ALTER TABLE log_subscription_slots ADD COLUMN kind text NOT NULL DEFAULT 'logs';
