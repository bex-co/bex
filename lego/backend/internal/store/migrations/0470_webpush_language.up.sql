-- The language a browser registered with (w42-routine/077). Empty: it named
-- none, as an older dashboard does, and gets English.
ALTER TABLE webpush_subscriptions ADD COLUMN language text NOT NULL DEFAULT '';
