-- w22/m938: an operator's hold on public sandbox URLs, for abuse
-- (docs/runbooks/sandbox-port-abuse.md, ADR104 D11). A row with a sandbox id
-- holds that sandbox's URLs; a row with sandbox_id '' holds every sandbox of
-- the workspace, those created later included. The sandbox-ports edge answers
-- a held URL 503 and ends its open requests; the sandbox itself keeps running.
-- Render has no such verb for a tenant: only bex's operators write this table,
-- through bex-api's control-plane listener, and each write is an audit row.
CREATE TABLE sandbox_port_holds (
    workspace_id text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    sandbox_id   text        NOT NULL DEFAULT '',
    reason       text        NOT NULL CHECK (reason <> ''),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, sandbox_id)
);
