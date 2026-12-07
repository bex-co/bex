-- w1/232: a rollout a suspend ended reads Render's "Canceled when the service
-- was suspended" (its deploy page's CancelReasonText), so the rows stored
-- before with bex's "Canceled: the service was suspended" read it too, on
-- REST's and MCP's cancelReason, GraphQL and the events feed. bex-api still
-- reads the old sentence as the suspend's (v1alpha1.LegacyCanceledSuspendedReason)
-- for a row an older bex-api writes while a rollout overlaps this migration.
--
-- As 0142: the rewrite must not fire product_deploy_event (0114), which
-- re-inserts a deploy's analytics events on any UPDATE and would resurrect ones
-- retention already purged. The service-event index trigger (0083) watches
-- finished_at only.
ALTER TABLE deploys DISABLE TRIGGER product_deploy_event;
UPDATE deploys
SET cancel_reason = 'Canceled when the service was suspended'
WHERE cancel_reason = 'Canceled: the service was suspended';
ALTER TABLE deploys ENABLE TRIGGER product_deploy_event;
