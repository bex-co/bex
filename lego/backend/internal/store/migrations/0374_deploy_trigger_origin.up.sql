-- w1/m805: whether a deploy was opened with an OAuth token (an API key or a
-- person's own token) and the User-Agent that request sent, as Render's
-- deploy triggerDetails.type api and userAgent say ("Deployed via <client>").
-- The store writes both when the row opens, from the request that opened it,
-- and only for an OAuth caller: a dashboard session, a deploy hook, a git push
-- and the platform's own deploys leave false and ''. The agent is bounded as
-- an audit row's is (core.AuditUserAgent). Rows opened before this read as a
-- dashboard deploy's.
ALTER TABLE deploys
    ADD COLUMN IF NOT EXISTS triggered_with_api_key boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS trigger_user_agent text NOT NULL DEFAULT '';
