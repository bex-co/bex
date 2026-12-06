ALTER TABLE audit_events
  DROP COLUMN IF EXISTS login_methods_to,
  DROP COLUMN IF EXISTS login_methods_from;

-- The flag comes back on for any set with Google in it: the older code knows
-- only Google, and never enforcing less than the set did is the safe side.
UPDATE organizations SET require_google_login = 'google' = ANY(allowed_login_methods);

ALTER TABLE organizations
  DROP CONSTRAINT IF EXISTS organizations_allowed_login_methods_check,
  DROP COLUMN IF EXISTS allowed_login_methods;
