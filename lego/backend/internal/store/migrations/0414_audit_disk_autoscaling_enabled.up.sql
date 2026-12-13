-- w37/m1014: record whether a Postgres disk autoscaling toggle enabled or
-- disabled autoscaling, so postgres_disk_autoscaling_enabled_changed carries
-- details.enabled (Render's DatabaseDiskAutoscalingEnabledChanged.enabled).
-- NULL for rows recorded before this migration and for every other verb.
ALTER TABLE audit_events ADD COLUMN disk_autoscaling_enabled boolean;
