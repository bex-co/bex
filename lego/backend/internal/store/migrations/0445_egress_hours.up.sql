-- w27/008: what Prometheus answered about a resource's egress in a whole UTC
-- hour that has ended (egressquery.Reader). Such an hour no longer changes, so
-- bex-api asks for it once and every later process and replica reads it here,
-- where a rollout used to make them all ask for the whole month again. It is a
-- cache and never a billing record: usage_hourly leaves out the hours whose
-- meters were unhealthy, which these reads show and mark. Emptying it costs
-- one slow read of each service.
CREATE TABLE egress_hours (
    -- SHA-256 of the PromQL, which names the source, its series and the step.
    query BYTEA NOT NULL,
    hour_end TIMESTAMPTZ NOT NULL,
    -- egressquery.encodeHour's JSON.
    answer TEXT NOT NULL,
    PRIMARY KEY (query, hour_end)
);

-- For PruneEgressHours.
CREATE INDEX egress_hours_hour_end_idx ON egress_hours (hour_end);
