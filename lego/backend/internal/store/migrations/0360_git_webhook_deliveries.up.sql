-- w3/m248: the git webhook acknowledges a verified delivery once it is stored
-- here, and a worker processes it out of band, so a slow kube-apiserver or
-- GitHub read no longer holds the delivery past GitHub's 10 s budget.
--
-- A row lives while it waits or retries ('pending'; claimed_at set while a
-- worker holds its lease) and is deleted once processed. A delivery that kept
-- failing stays 'failed' with its reason for a week, then is pruned.
-- Replay protection stays in git_webhook_replays, claimed by the worker per
-- workspace exactly as the synchronous handler did.
CREATE TABLE git_webhook_deliveries (
    id TEXT PRIMARY KEY,
    key_class TEXT NOT NULL,
    event TEXT NOT NULL DEFAULT '',
    delivery_key TEXT NOT NULL DEFAULT '',
    -- The repository the delivery is about. Deliveries with the same key are
    -- processed one at a time, oldest first, so two pushes to one repository
    -- deploy in the order GitHub sent them, retries included.
    ordering_key TEXT NOT NULL DEFAULT '',
    -- sha256 over key class, event and the signed body: a redelivery of a
    -- delivery still waiting is one row.
    digest TEXT NOT NULL,
    body BYTEA NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    claim_generation BIGINT NOT NULL DEFAULT 0,
    claimed_at TIMESTAMPTZ NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    failed_at TIMESTAMPTZ NULL,
    CONSTRAINT git_webhook_deliveries_state_chk CHECK (state IN ('pending', 'failed')),
    CONSTRAINT git_webhook_deliveries_key_class_chk CHECK (key_class IN ('manual', 'github'))
);

CREATE UNIQUE INDEX git_webhook_deliveries_pending_digest_uq
ON git_webhook_deliveries (digest)
WHERE state = 'pending';

CREATE INDEX git_webhook_deliveries_pending_order_idx
ON git_webhook_deliveries (ordering_key, created_at, id)
WHERE state = 'pending';

CREATE INDEX git_webhook_deliveries_pending_due_idx
ON git_webhook_deliveries (created_at, id)
WHERE state = 'pending';

CREATE INDEX git_webhook_deliveries_failed_idx
ON git_webhook_deliveries (failed_at)
WHERE state = 'failed';
