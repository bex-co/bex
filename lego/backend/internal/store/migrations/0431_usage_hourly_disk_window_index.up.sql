-- w22/109: the disk meter resumes after its newest row (LatestDiskUsageWindow),
-- on every replica's hourly rollup and every start's catch-up. No index leads
-- with kind outside agent sessions (0197), so on bex-db that MAX read all of
-- usage_hourly to keep one value: 52 ms a call. This one holds only the disk
-- rows, about one in 29, so MAX reads a single entry from its end, and no other
-- meter's write pays for it.
CREATE INDEX usage_hourly_disk_window_idx ON usage_hourly (window_start)
    WHERE kind = 'disk_gb_seconds';
