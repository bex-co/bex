-- How the person or key an avatar upload URL was made for was signed in, for
-- the audit row the upload leaves: the credential's method and, for a person's
-- OAuth token, its client, accepted audience and scopes (space-separated), as
-- audit_events keeps them. They decide nothing. Empty on a slot an older
-- replica makes. A constant default rewrites no row.
ALTER TABLE avatar_uploads
    ADD COLUMN method text NOT NULL DEFAULT '',
    ADD COLUMN oauth_client_id text NOT NULL DEFAULT '',
    ADD COLUMN oauth_audience text NOT NULL DEFAULT '',
    ADD COLUMN oauth_scopes text NOT NULL DEFAULT '';
