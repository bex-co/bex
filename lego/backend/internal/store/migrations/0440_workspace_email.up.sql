-- w39/m6: a workspace has an email of its own for its notices, as on Render.
-- '' until an Admin sets one, which stands for the owner's account email.
ALTER TABLE tenants ADD COLUMN email text NOT NULL DEFAULT '';

-- The workspace's email is a failure-alert recipient beside the members, as
-- the subject 'workspace-email', which is no member. member_subject keeps a
-- removed member's rows cascading away.
ALTER TABLE alert_email_events
    DROP CONSTRAINT alert_email_events_tenant_id_subject_fkey,
    ADD COLUMN member_subject text GENERATED ALWAYS AS (NULLIF(subject, 'workspace-email')) STORED,
    ADD FOREIGN KEY (tenant_id) REFERENCES tenants (id) ON DELETE CASCADE,
    ADD FOREIGN KEY (tenant_id, member_subject) REFERENCES tenant_members (tenant_id, subject) ON DELETE CASCADE;
ALTER TABLE alert_email_streams
    DROP CONSTRAINT alert_email_streams_tenant_id_subject_fkey,
    ADD COLUMN member_subject text GENERATED ALWAYS AS (NULLIF(subject, 'workspace-email')) STORED,
    ADD FOREIGN KEY (tenant_id) REFERENCES tenants (id) ON DELETE CASCADE,
    ADD FOREIGN KEY (tenant_id, member_subject) REFERENCES tenant_members (tenant_id, subject) ON DELETE CASCADE;
