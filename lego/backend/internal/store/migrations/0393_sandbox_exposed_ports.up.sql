-- w22/m937: Render's sandbox ports (render.com/docs/sandboxes-creating § Ports
-- and public URLs, read 2026-12-10). Each row is one exposed port of one
-- sandbox, served at https://<sandbox_id>--<port>.<sandbox ports domain> by the
-- sandbox-ports edge (docs/ADR104-sandbox-render-parity.md § Ports and public
-- URLs). The edge resolves a host by (sandbox_id, port), so that is the key;
-- sandbox ids are globally unique. The workspace names the sandbox's
-- namespace, and its rows go with its tenant row. Render's verbs that write
-- the set (expose on create, ports.expose, ports.hide, the limit of 10, a
-- restore that starts with none, terminate) are w22/m939's.
CREATE TABLE sandbox_exposed_ports (
    workspace_id text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    sandbox_id   text        NOT NULL,
    port         integer     NOT NULL CHECK (port BETWEEN 1 AND 65535),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (sandbox_id, port)
);

CREATE INDEX sandbox_exposed_ports_workspace ON sandbox_exposed_ports (workspace_id);
