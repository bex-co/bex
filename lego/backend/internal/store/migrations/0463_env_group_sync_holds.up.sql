-- w36/065: the protected environments that Blueprint syncs which have not
-- finished place an environment group in, or link it to services in, each with
-- the Blueprint whose sync it is ('' for a deploy of a file no Blueprint has):
-- [{"blueprintId": "blu-…", "environmentId": "env-…"}]. The group's contents
-- take their protection from the sync's first write on, as they take that of a
-- linked service afterwards, and the sync clears its own when everything it
-- writes has landed.
ALTER TABLE env_groups
    ADD COLUMN sync_holds jsonb NOT NULL DEFAULT '[]';
