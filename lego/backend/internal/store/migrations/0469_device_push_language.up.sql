-- The language a phone registered with (w42-routine/077). Empty: it named none,
-- as an older app does, and gets English.
ALTER TABLE device_push_subscriptions ADD COLUMN language text NOT NULL DEFAULT '';
