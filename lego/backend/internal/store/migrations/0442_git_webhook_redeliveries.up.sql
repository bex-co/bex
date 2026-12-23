-- w37/m1141: GitHub never redelivers a delivery bex answered with a server
-- error or not within its 10 s, so bex-api's redelivery pass asks it to. A row
-- is one failed GitHub App delivery (an X-GitHub-Delivery guid) the pass has
-- seen: the attempt a redelivery names, how many it asked for, and how it
-- ended. Rows outlive GitHub's three-day redelivery window by a day, then the
-- pass prunes them.
CREATE TABLE git_webhook_redeliveries (
    guid TEXT PRIMARY KEY,
    event TEXT NOT NULL DEFAULT '',
    -- The newest failed attempt GitHub lists for the guid, when GitHub made
    -- it, and its answer's code (0: none came).
    attempt_id BIGINT NOT NULL,
    attempt_at TIMESTAMPTZ NOT NULL,
    status_code INTEGER NOT NULL,
    -- When the first failed attempt was made.
    failed_at TIMESTAMPTZ NOT NULL,
    requests INTEGER NOT NULL DEFAULT 0,
    -- attempt_at of the attempt the last request named: a failed attempt newer
    -- than it is that request's outcome. NULL before the first request.
    requested_attempt_at TIMESTAMPTZ NULL,
    -- A push's ref, after and repository, read from the delivery's payload
    -- before a redelivery: a push its branch has moved past is superseded.
    ref TEXT NOT NULL DEFAULT '',
    after_sha TEXT NOT NULL DEFAULT '',
    owner TEXT NOT NULL DEFAULT '',
    repo TEXT NOT NULL DEFAULT '',
    installation_id BIGINT NOT NULL DEFAULT 0,
    state TEXT NOT NULL DEFAULT 'failed',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT git_webhook_redeliveries_state_chk
        CHECK (state IN ('failed', 'answered', 'exhausted', 'refused', 'superseded'))
);

CREATE INDEX git_webhook_redeliveries_failed_at_idx ON git_webhook_redeliveries (failed_at);

-- The newest delivered_at the pass has listed; the next pass lists back to it.
CREATE TABLE git_webhook_redelivery_cursor (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    listed_to TIMESTAMPTZ NOT NULL
);
