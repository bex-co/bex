ALTER TABLE webpush_subscriptions
    DROP COLUMN session_id,
    DROP COLUMN session_expires_at,
    DROP COLUMN session_checked_at;
