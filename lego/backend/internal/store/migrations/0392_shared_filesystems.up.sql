-- w6/m888: Render's shared filesystems (`render shared-filesystems create|list`,
-- the SDK's sharedFilesystems.create()/list(); render.com/docs/shared-filesystems,
-- read 2026-12-09). A shared filesystem is a workspace's named directory that
-- its sandboxes mount by name. Render has no delete.
--
-- A name is unique in its workspace, as Render's schema says ("Name of the
-- filesystem, unique in the workspace"). A create of a name the workspace
-- already has returns that row and changes nothing (Render's 200; a 409 when
-- the row is in another region than the create's), so the unique key is what
-- makes two concurrent creates of one name return one id (INSERT ... ON
-- CONFLICT DO NOTHING, then read). The region is the one the workspace's
-- sandboxes ran in at create. The name rule is Render's: 1-63 lowercase
-- letters, digits or hyphens, starting and ending with a letter or digit. A
-- workspace's rows go with its tenant row.
CREATE TABLE shared_filesystems (
    id           text        PRIMARY KEY,
    workspace_id text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (name ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    region       text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT shared_filesystems_workspace_name_key UNIQUE (workspace_id, name)
);
