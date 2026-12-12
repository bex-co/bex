-- Reverse 0406: drop the status-read latch of the service event checkpoints.
ALTER TABLE service_event_checkpoints
    DROP COLUMN IF EXISTS status_read_at;
