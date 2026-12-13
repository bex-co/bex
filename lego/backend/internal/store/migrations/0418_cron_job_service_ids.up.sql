-- w35/m936: new cron jobs mint Render's crn- prefix while existing cron jobs
-- keep their srv- ids. Widen the service resource-id check on
-- push_notifications and the immutable-id filter in bex_index_audit_service_event
-- to treat crn- alongside srv-.
--
-- The check only widens, so NOT VALID avoids scanning push_notifications under
-- an access-exclusive lock.
ALTER TABLE push_notifications
    DROP CONSTRAINT push_notifications_resource_check,
    ADD CONSTRAINT push_notifications_resource_check
    CHECK (
        (resource_kind = 'service' AND resource_id ~ '^(srv|crn)-[0-9a-v]{20}$')
        OR (resource_kind = 'agentSession' AND resource_id ~ '^ags-[0-9a-v]{20}$')
        OR (resource_kind = 'agentAutomation' AND resource_id ~ '^aut-[0-9a-v]{20}$')
        OR (resource_kind = 'database' AND resource_id ~ '^dpg-[0-9a-v]{20}$')
        OR (resource_kind = 'keyValue' AND resource_id ~ '^red-[0-9a-v]{20}$')
    ) NOT VALID;

CREATE OR REPLACE FUNCTION bex_index_audit_service_event()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.outcome <> 'allowed' THEN
        RETURN NEW;
    END IF;

    IF NEW.target LIKE 'service:%' THEN
        -- Managed writers carry the immutable srv- or crn- id. Old replicas and
        -- bare CRs still use one of three names; never attach an older
        -- generation's row to an app that did not exist when the operation was
        -- recorded.
        INSERT INTO service_event_index (
            workspace_id, event_key, source, source_row_id, phase,
            service_id, service_name, app_id
        )
        SELECT a.tenant_id, NEW.id || ':', 'audit', NEW.id, '',
               a.tenant_id || '-' || a.name, a.name, a.id
        FROM (
            -- Keep immutable-id lookups indexable independently of legacy names.
            -- Lock in subqueries: PostgreSQL cannot row-lock a UNION result.
            SELECT * FROM (
                SELECT a.id, a.tenant_id, a.name, t.name AS tenant_name
                FROM apps a
                JOIN tenants t ON t.id = a.tenant_id
                WHERE a.id = split_part(NEW.target, ':', 2)
                  AND (NEW.workspace_id = a.tenant_id OR NEW.workspace_id = 'default')
                FOR KEY SHARE OF t, a
            ) immutable_match
          UNION ALL
            SELECT * FROM (
                SELECT a.id, a.tenant_id, a.name, t.name AS tenant_name
                FROM apps a
                JOIN tenants t ON t.id = a.tenant_id
                WHERE NEW.target !~ '^service:(srv|crn)-[0-9a-v]{20}$'
                  AND (NEW.workspace_id = a.tenant_id OR NEW.workspace_id = 'default')
                  AND NEW.at >= a.created_at
                  AND NEW.target IN (
                      'service:' || a.tenant_id || '-' || a.name,
                      'service:' || t.name || '-' || a.name,
                      'service:' || a.name
                  )
                FOR KEY SHARE OF t, a
            ) legacy_match
        ) a
        ON CONFLICT ON CONSTRAINT service_event_index_source_key DO NOTHING;
    ELSIF NEW.target LIKE 'database:%' OR NEW.target LIKE 'keyvalue:%' THEN
        -- Audit evidence survives workspace deletion; its workspace projection
        -- does not. Lock a live tenant through insertion so concurrent teardown
        -- cannot make this derived index reject the retained audit source.
        INSERT INTO service_event_index (
            workspace_id, event_key, source, source_row_id, phase,
            service_id, service_name, app_id
        )
        SELECT NEW.workspace_id, NEW.id || ':', 'audit', NEW.id, '',
               split_part(NEW.target, ':', 2),
               COALESCE(NULLIF(NEW.target_name, ''), split_part(NEW.target, ':', 2)),
               NULL
        FROM tenants
        WHERE tenants.id = NEW.workspace_id
        FOR KEY SHARE OF tenants
        ON CONFLICT ON CONSTRAINT service_event_index_source_key DO NOTHING;
    END IF;
    RETURN NEW;
END;
$$;
