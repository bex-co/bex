-- w22/105: the free instance-hours sweep sums every workspace's Free service
-- run time since the first of the month, every five minutes on every bex-api
-- replica (FreeInstanceSecondsByWorkspace). No index bounds that read by
-- window, so on bex-db it read the hot window's three months of hourly rows
-- instead: 83 ms a call. This one reads just the month's non-zero Free
-- run-time rows, as 0429 does for the build-minutes and bandwidth sweeps.
CREATE INDEX usage_hourly_free_instance_month_idx ON usage_hourly (window_start)
    INCLUDE (workspace_id, quantity)
    WHERE kind IN ('instance_seconds', 'cron_instance_seconds') AND tier = 'free'
      AND resource_kind = 'service' AND quantity > 0;
