ALTER TABLE registry_credentials DROP CONSTRAINT IF EXISTS registry_credentials_scope_check;
ALTER TABLE registry_credentials DROP COLUMN IF EXISTS registry;
