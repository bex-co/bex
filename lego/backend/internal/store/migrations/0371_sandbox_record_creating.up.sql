-- w22/m791: a sandbox create answers 201 `creating` at once, as on Render,
-- and OpenSandbox's synchronous create goes on after the answer. creating_until
-- marks a record whose create is still in flight: reads answer it `creating`
-- until OpenSandbox lists the sandbox, the replica that started it (or, after
-- a restart, any replica's sweep) settles it once, and past creating_until a
-- create nothing settled is failed. A record a terminate ended during its
-- create keeps creating_until until the object the create may still make is
-- gone. errored marks a record whose create failed after its answer: it reads
-- `errored` instead of `terminated`.
ALTER TABLE sandbox_records
  ADD COLUMN IF NOT EXISTS creating_until timestamptz,
  ADD COLUMN IF NOT EXISTS errored boolean NOT NULL DEFAULT false;

-- Small partial indexes: every list reads its workspace's creates in flight
-- and errored records, every sweep the creates in flight, and a by-id verb
-- routes on a create in flight by sandbox id.
CREATE INDEX IF NOT EXISTS sandbox_records_creating ON sandbox_records (workspace_id) WHERE creating_until IS NOT NULL;
CREATE INDEX IF NOT EXISTS sandbox_records_creating_by_sandbox ON sandbox_records (sandbox_id) WHERE creating_until IS NOT NULL;
CREATE INDEX IF NOT EXISTS sandbox_records_errored ON sandbox_records (workspace_id) WHERE errored;
