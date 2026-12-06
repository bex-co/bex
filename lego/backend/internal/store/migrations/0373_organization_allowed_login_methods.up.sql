-- w1/m792 (docs/ADR012-auth.md §9c): an org's login requirement is Render's
-- set of allowed login methods, Organization.allowedLoginMethods, over 'pwd'
-- (email and password) and 'google' (SAML SSO is a non-goal). While the set is
-- not empty, every org workspace and the org's own objects admit a person
-- only through a sign-in in it. The column holds one of the four sorted,
-- duplicate-free subsets, so the gate and the setter can compare sets as
-- stored.
ALTER TABLE organizations
  ADD COLUMN IF NOT EXISTS allowed_login_methods text[] NOT NULL DEFAULT '{}';

-- Every org keeps exactly what it enforced: one that required Google login
-- (w7/m466) allows Google alone, and every other org allows any method.
UPDATE organizations SET allowed_login_methods = '{google}'
 WHERE require_google_login AND allowed_login_methods = '{}';

ALTER TABLE organizations
  DROP CONSTRAINT IF EXISTS organizations_allowed_login_methods_check;
ALTER TABLE organizations
  ADD CONSTRAINT organizations_allowed_login_methods_check CHECK (
    allowed_login_methods IN ('{}'::text[], '{google}'::text[], '{pwd}'::text[], '{google,pwd}'::text[]));

-- require_google_login stays for one rolling deploy: replicas that predate
-- the set still read it while this one starts. bex-api keeps it equal to
-- "the set is exactly {google}", so such a replica enforces the one set it
-- understands and nothing stricter. A later migration drops it.

-- A ChangeOrgAllowedLoginMethodsEvent row records the sets the Owner changed
-- the org's from and to (metadata.from, metadata.to): Render's names joined
-- by commas, '' for any method. NULL on every other verb.
ALTER TABLE audit_events
  ADD COLUMN IF NOT EXISTS login_methods_from text,
  ADD COLUMN IF NOT EXISTS login_methods_to text;
