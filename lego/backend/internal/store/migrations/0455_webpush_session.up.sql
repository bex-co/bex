-- The Kratos session a browser registered its push subscription under, so that
-- its alerts end when that session is revoked (PushWorker asks Kratos). Empty:
-- no session to ask about, which is every row from before this migration, one
-- an older bex-api writes beside this one, and one whose session has expired.
ALTER TABLE webpush_subscriptions
    ADD COLUMN session_id text NOT NULL DEFAULT '',
    -- The expiry Kratos last gave for the session, and when it was last asked.
    ADD COLUMN session_expires_at timestamptz,
    ADD COLUMN session_checked_at timestamptz NOT NULL DEFAULT '-infinity';
