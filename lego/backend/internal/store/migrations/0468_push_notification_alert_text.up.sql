-- w42-routine/077: an alert is written in its reader's language.
--
-- alert_text names which text a row's English title and body are, with the
-- resource's name and the value in it (store.AlertText). A row from before, or
-- one an older bex-api writes beside this one, has none and keeps its words.
--
-- The languages are in 0469 and 0470, a table a file: SweepPushRetention takes
-- these three tables in another order, and one migration holding them all could
-- deadlock with an older bex-api's sweep.
ALTER TABLE push_notifications ADD COLUMN alert_text jsonb NOT NULL DEFAULT '{}';
