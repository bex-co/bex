-- w10/m780: a rollout that failed because the kubelet evicted its instance
-- records Render's evictionReason, worded from the operator's
-- status.rolloutFailure, so deploy_ended can carry reason.failure.evicted and
-- evictionReason. Empty is no eviction.
ALTER TABLE deploys
    ADD COLUMN end_eviction_reason TEXT NOT NULL DEFAULT '' CHECK (length(end_eviction_reason) <= 256);
