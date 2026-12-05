-- w10/m778 (docs/ADR003-control-plane.md § Deleting only what the database
-- deleted): bex-api's two cluster-wide prunes delete an App CR or a tenant
-- namespace only when its id has a row here. An absent apps or tenants row is
-- not evidence of a delete: an empty, re-created, restored or foreign database
-- has no row for this cluster's objects either, and it has no tombstone for
-- them. A row trigger sees every delete path, FK cascades included, so no Go
-- path can forget to leave one. Ids and a timestamp only: no personal data.
-- No foreign keys: a tombstone outlives its row by definition.
CREATE TABLE projection_tombstones (
    kind       text        NOT NULL CHECK (kind IN ('app', 'workspace')),
    id         text        NOT NULL,
    deleted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (kind, id)
);

-- The daily retention sweep drops tombstones by age.
CREATE INDEX projection_tombstones_deleted_at ON projection_tombstones (deleted_at);

CREATE FUNCTION bex_record_projection_tombstone()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO projection_tombstones (kind, id) VALUES (TG_ARGV[0], OLD.id)
    ON CONFLICT (kind, id) DO UPDATE SET deleted_at = EXCLUDED.deleted_at;
    RETURN NULL;
END;
$$;

CREATE TRIGGER apps_record_projection_tombstone
AFTER DELETE ON apps
FOR EACH ROW EXECUTE FUNCTION bex_record_projection_tombstone('app');

CREATE TRIGGER tenants_record_projection_tombstone
AFTER DELETE ON tenants
FOR EACH ROW EXECUTE FUNCTION bex_record_projection_tombstone('workspace');
