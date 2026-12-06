ALTER TABLE deploys
    DROP COLUMN IF EXISTS trigger_user_agent,
    DROP COLUMN IF EXISTS triggered_with_api_key;
