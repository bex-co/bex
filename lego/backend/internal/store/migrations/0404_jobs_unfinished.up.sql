-- One-off jobs run again (w6/m998): bex-api's sync reads the jobs still
-- pending or running every 30 seconds (ListUnfinishedJobs), which without
-- this index scans every job a workspace ever ran.
CREATE INDEX jobs_unfinished_idx ON jobs (created_at) WHERE status IN ('pending', 'running');
