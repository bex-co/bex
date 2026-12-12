-- w3-routine/250: the newest App status behind a service's event checkpoint.
--
-- Every bex-api replica runs reconcile passes, and a pass reads every App's
-- status before it records the first one, so it can record after another
-- replica's pass that read a newer status. A pass that saw a just-suspended
-- service still Running, recording after one that saw it stopped, reported a
-- service_resumed and then a second service_suspended for one Suspend.
--
-- status_read_at is when the newest status a pass recorded a change from was
-- read. RecordObservedServiceState records nothing for a pass that read the
-- status before it, or before updated_at. NULL is a checkpoint no such pass has
-- changed yet: updated_at alone orders it.
ALTER TABLE service_event_checkpoints
    ADD COLUMN status_read_at TIMESTAMPTZ;
