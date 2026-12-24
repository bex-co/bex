DROP INDEX webpush_subscriptions_subject_browser_idx;

-- One workspace per endpoint again: the latest registration keeps it.
UPDATE webpush_subscriptions w
SET revoked_at = now(), updated_at = now()
WHERE w.revoked_at IS NULL AND EXISTS (
    SELECT 1 FROM webpush_subscriptions later
    WHERE later.endpoint_digest = w.endpoint_digest AND later.revoked_at IS NULL
      AND (later.last_registered_at, later.tenant_id) > (w.last_registered_at, w.tenant_id)
);
DROP INDEX webpush_subscriptions_active_endpoint_idx;
CREATE UNIQUE INDEX webpush_subscriptions_active_endpoint_idx
    ON webpush_subscriptions (endpoint_digest)
    WHERE revoked_at IS NULL;
