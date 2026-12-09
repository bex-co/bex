-- w1/258: deployed replicas use allowed_login_methods for reads and writes.
ALTER TABLE organizations DROP COLUMN IF EXISTS require_google_login;
