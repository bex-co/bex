-- w8-routine/m988: what a static deploy's publish left out because the
-- static-site store cannot name it (a name that is not UTF-8 or holds a line
-- feed, or an object key past 1,024 bytes), copied from the App's
-- status.unpublishedFiles while the row is open:
-- {"files": [{"path": …, "reason": …}, …], "more": N}, each path as the
-- deploy log names it. The log writes one `==> Skipping …` line per file
-- before `==> Your site is live 🎉`. NULL is none.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS unpublished_files jsonb;
