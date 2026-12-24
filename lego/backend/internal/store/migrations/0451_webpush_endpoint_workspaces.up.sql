-- A browser has one push subscription, so one endpoint, and its member may
-- want alerts from several workspaces. The endpoint therefore repeats across
-- workspaces, once in each. That it serves one member and browser only is held
-- by UpsertWebPushSubscription, under a lock on the endpoint.
DROP INDEX webpush_subscriptions_active_endpoint_idx;
CREATE UNIQUE INDEX webpush_subscriptions_active_endpoint_idx
    ON webpush_subscriptions (endpoint_digest, tenant_id)
    WHERE revoked_at IS NULL;

-- A sign-out revokes the browser by (subject, browser_id) in every workspace;
-- the table's other keys lead with tenant_id.
CREATE INDEX webpush_subscriptions_subject_browser_idx
    ON webpush_subscriptions (subject, browser_id)
    WHERE revoked_at IS NULL;
