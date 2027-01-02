-- w8-routine/649: a start that follows a Suspend undone at once.
--
-- A Suspend and the Resume right after it can reach the event checkpoint before
-- any pass saw the service stopped, so it stays Running and healthy while the
-- operator starts a new instance. That instance, not ready yet and with no
-- deploy open to explain it, was recorded as server_failed and then
-- server_available.
--
-- starting_since is when such a Resume was accepted. Until a pass sees the new
-- instance ready, or five minutes have passed, RecordObservedServiceState reads
-- an unready instance as still starting. NULL is a service with no such start.
ALTER TABLE service_event_checkpoints
    ADD COLUMN starting_since TIMESTAMPTZ;
