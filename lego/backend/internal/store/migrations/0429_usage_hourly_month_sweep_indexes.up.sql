-- w22/104: the build-minutes and included-bandwidth sweeps sum one kind's
-- month-to-date usage across every workspace, every five minutes on every
-- bex-api replica (monthUsageByWorkspace). The kind's own indexes (0223, 0226)
-- lead with workspace_id, so on bex-db that sum read the hot window's three
-- months of hourly rows instead: 222 ms a call, the most expensive statement.
-- These read just the month, as 0275 does for object-storage egress; the
-- bandwidth sweep's attack-window test also reads service_id.
CREATE INDEX usage_hourly_build_seconds_month_idx ON usage_hourly (window_start)
    INCLUDE (workspace_id, quantity)
    WHERE kind = 'build_seconds' AND quantity > 0;

CREATE INDEX usage_hourly_egress_bytes_month_idx ON usage_hourly (window_start)
    INCLUDE (workspace_id, service_id, quantity)
    WHERE kind = 'egress_bytes' AND quantity > 0;
