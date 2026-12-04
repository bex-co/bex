-- w1/m762: who asked for a deploy's cancel, as Render's deploy_ended reason
-- canceledBy and canceledWithApiKey name them. deploys.Cancel writes both in
-- the same statement that closes the row, from the caller's identity: the
-- subject in triggered_by's form (core.Identity.Subject) and whether that
-- caller was an API key. A cancel nobody asked for (a supersede, a suspend,
-- the platform's own) and every row closed before this leave '' and false.
-- Reads resolve the subject to the person, never serving a key's client.
ALTER TABLE deploys
    ADD COLUMN IF NOT EXISTS canceled_by text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS canceled_with_api_key boolean NOT NULL DEFAULT false;

-- Account offboarding anonymizes the subject without scanning every
-- workspace's deployment history (as deploys_triggered_by_idx does for the
-- trigger); most rows name no canceler, so only those that do are indexed.
CREATE INDEX IF NOT EXISTS deploys_canceled_by_idx ON deploys (canceled_by) WHERE canceled_by <> '';
