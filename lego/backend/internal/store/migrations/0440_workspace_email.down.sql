DELETE FROM alert_email_streams WHERE subject = 'workspace-email';
DELETE FROM alert_email_events WHERE subject = 'workspace-email';
ALTER TABLE alert_email_streams
    DROP COLUMN member_subject,
    DROP CONSTRAINT alert_email_streams_tenant_id_fkey,
    ADD FOREIGN KEY (tenant_id, subject) REFERENCES tenant_members (tenant_id, subject) ON DELETE CASCADE;
ALTER TABLE alert_email_events
    DROP COLUMN member_subject,
    DROP CONSTRAINT alert_email_events_tenant_id_fkey,
    ADD FOREIGN KEY (tenant_id, subject) REFERENCES tenant_members (tenant_id, subject) ON DELETE CASCADE;
ALTER TABLE tenants DROP COLUMN email;
