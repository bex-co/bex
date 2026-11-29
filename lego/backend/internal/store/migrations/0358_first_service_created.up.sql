-- w1/m686 (docs/ADR018/deployment-sources-iac.md, Projects & environments):
-- whether the workspace has ever created a service, a Postgres or a Key Value,
-- Render's firstServiceCreationCompleted. Set once, by the first create that
-- succeeds, and never cleared: deleting the resource does not make the next
-- one the workspace's first. While it is false and the workspace has no
-- project, the dashboard puts what it creates in "My project" / "Production".
--
-- Every workspace that exists now gets true, with no look at what it holds:
-- nothing durable lists what a workspace once created and deleted, and a wrong
-- false would put an existing customer's next resource in a project nobody
-- made. The added column takes true for the rows already here; the default
-- then becomes false, for workspaces created from now on, by a bex-api replica
-- still on the previous release too.
ALTER TABLE tenants
  ADD COLUMN first_service_created boolean NOT NULL DEFAULT true;
ALTER TABLE tenants
  ALTER COLUMN first_service_created SET DEFAULT false;
