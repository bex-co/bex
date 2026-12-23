-- w22/107: the unmetered-hour gauge and the disk meter's catch-up read every
-- workspace's coverage evidence of the last 49 hours (UnmeteredUsageHoles).
-- No index led with window_start, so that range had no index of its own, and
-- the planner could not look up how far the windows run past its last
-- ANALYZE, which on bex-db lags the newest hours by days. It expected one row
-- there and took 670 ms a call. This index reads the range directly and gives
-- the planner the range's real end.
CREATE INDEX usage_source_health_window_idx ON usage_source_health (window_start);
