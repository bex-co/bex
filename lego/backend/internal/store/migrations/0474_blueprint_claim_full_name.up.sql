-- A Postgres's or a Key Value's name has no length limit, and the claim's
-- primary key takes no name over about 2,700 bytes. A claim on a longer one is
-- keyed by the name's hash and keeps the name here; '' where name is the name.
ALTER TABLE blueprint_resource_claims
    ADD COLUMN full_name text NOT NULL DEFAULT '';
