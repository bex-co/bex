-- w33/m750: record Render's initial_deploy_hook_started and
-- initial_deploy_hook_ended service events whenever the control-plane
-- reconciler observes App.Status.InitialDeployHook running or completing.
--
-- The list only gains values, so NOT VALID avoids scanning this append-only
-- table under an access-exclusive lock.
ALTER TABLE service_event_facts DROP CONSTRAINT service_event_facts_fact_type_check,
    ADD CONSTRAINT service_event_facts_fact_type_check
    CHECK (fact_type IN (
        'image_pull_failed',
        'artifact_fetch_failed',
        'service_suspended',
        'service_resumed',
        'service_hibernated',
        'service_woken',
        'server_failed',
        'server_hardware_failure',
        'server_available',
        'branch_changed',
        'branch_deleted',
        'commit_ignored',
        'autoscaling_started',
        'autoscaling_ended',
        'build_started',
        'build_ended',
        'pre_deploy_started',
        'pre_deploy_ended',
        'initial_deploy_hook_started',
        'initial_deploy_hook_ended',
        'job_run_ended',
        'cron_job_run_started',
        'cron_job_run_ended',
        'service_disk_usage_high',
        'service_disk_usage_recovered',
        'pipeline_minutes_exhausted',
        'zero_downtime_redeploy_started',
        'zero_downtime_redeploy_ended',
        'suspender_added',
        'suspender_removed'
    )) NOT VALID;
