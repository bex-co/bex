ALTER TABLE organizations
  ADD COLUMN IF NOT EXISTS require_google_login boolean NOT NULL DEFAULT false;

UPDATE organizations SET require_google_login = 'google' = ANY(allowed_login_methods);
