-- w8-routine/492: a sandbox group uses brokered credentials from its first
-- credential's create on, whatever is deleted later. Render's FAQ asks only a
-- sandbox "running since before its group's very first brokered credential
-- was created" to suspend and resume (render.com/docs/sandboxes-brokered-
-- credentials, "Why isn't my credential being injected into my sandbox's
-- requests?"), so a group whose credentials were all deleted keeps its next
-- allow-all sandboxes on the credential broker (ADR122 D6 item 8, When a
-- credential reaches a sandbox). CreateSandboxGroupCredential sets
-- brokered_at, no delete clears it, and store.SandboxGroupBrokered reads it as
-- a sandbox's Pod starts.
--
-- A group that has a credential now is marked from its earliest one. A group
-- whose every credential was deleted before this left no row to read, and is
-- marked by its next credential.
ALTER TABLE sandbox_groups ADD COLUMN brokered_at timestamptz;

UPDATE sandbox_groups g SET brokered_at = c.first_created_at
FROM (
    SELECT workspace_id, sandbox_group_id, min(created_at) AS first_created_at
    FROM sandbox_group_credentials
    GROUP BY workspace_id, sandbox_group_id
) c
WHERE g.workspace_id = c.workspace_id AND g.id = c.sandbox_group_id;
