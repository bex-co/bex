-- The AppJob finalizer can finish before the API saves the outcome. Keep
-- the cancel cutoff independently of the status until deletion succeeds.
ALTER TABLE jobs ADD COLUMN cancel_requested_at timestamptz;
