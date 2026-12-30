-- w6/529 (ADR129 D12): the requests a metrics stream has counted from the
-- request log, for the status codes the edge's counters name by class only.
-- A stream's sums are cumulative, so the exporter keeps them here to go on
-- from after a restart.
--
-- totals holds {host: {status_code: requests}} of every line stamped at or
-- before through; the exporter counts later lines again each time it sends.
-- codes are the unregistered codes sent as themselves, and closed says that no
-- other will be. rev is compared on write, so two exporters at once cannot
-- both add the same lines. A stream's rows go with it, a service's with its
-- row.
CREATE TABLE metrics_stream_code_totals (
    workspace_id text        NOT NULL REFERENCES metrics_stream_settings (workspace_id) ON DELETE CASCADE,
    service_id   text        NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    through      timestamptz NOT NULL,
    codes        text[]      NOT NULL DEFAULT '{}',
    closed       boolean     NOT NULL DEFAULT false,
    totals       jsonb       NOT NULL DEFAULT '{}',
    rev          bigint      NOT NULL DEFAULT 1,
    PRIMARY KEY (workspace_id, service_id)
);
