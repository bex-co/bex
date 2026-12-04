DROP INDEX IF EXISTS deploys_canceled_by_idx;
ALTER TABLE deploys
    DROP COLUMN IF EXISTS canceled_with_api_key,
    DROP COLUMN IF EXISTS canceled_by;
