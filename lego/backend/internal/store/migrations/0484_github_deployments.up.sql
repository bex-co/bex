-- w8-routine/m999: the GitHub deployment bex writes for each deploy of a
-- Blueprint's service (ADR026 §9). A row is opened when the deploy starts and
-- closed once GitHub has its end. It names the deploy and the app without a
-- foreign key: a deleted service's last record still has to be told, after the
-- deploy's own row is gone.
CREATE TABLE github_deployments (
    deploy_id TEXT PRIMARY KEY,
    app_id TEXT NOT NULL,
    tenant_id TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    -- What is written, settled before the first write: the repository
    -- (owner/name), the environment, the branch or commit, and the two links.
    repo TEXT NOT NULL DEFAULT '',
    environment TEXT NOT NULL DEFAULT '',
    ref TEXT NOT NULL DEFAULT '',
    environment_url TEXT NOT NULL DEFAULT '',
    log_url TEXT NOT NULL DEFAULT '',
    -- When GitHub was first asked to create the deployment. With no github_id
    -- the answer was lost, and the next attempt looks for it before it asks
    -- again.
    sent_at TIMESTAMPTZ NULL,
    github_id BIGINT NULL UNIQUE,
    -- The last state GitHub took.
    state TEXT NOT NULL DEFAULT '',
    -- The app's newest successful one, which its deletion makes inactive.
    live BOOLEAN NOT NULL DEFAULT FALSE,
    failures INTEGER NOT NULL DEFAULT 0,
    -- When the row is due, and while a replica works on it, when its lease ends.
    next_attempt_at TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ NULL,
    -- Why a row closed before its end was written.
    gave_up TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT github_deployments_state_chk
        CHECK (state IN ('', 'in_progress', 'success', 'failure', 'inactive'))
);

CREATE INDEX github_deployments_due_idx ON github_deployments (next_attempt_at)
    WHERE closed_at IS NULL;
CREATE INDEX github_deployments_live_idx ON github_deployments (app_id)
    WHERE live;
CREATE INDEX github_deployments_tenant_idx ON github_deployments (tenant_id);
