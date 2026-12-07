-- The sentence before w1/232, which a bex-api older than it matches in SQL.
ALTER TABLE deploys DISABLE TRIGGER product_deploy_event;
UPDATE deploys
SET cancel_reason = 'Canceled: the service was suspended'
WHERE cancel_reason = 'Canceled when the service was suspended';
ALTER TABLE deploys ENABLE TRIGGER product_deploy_event;
