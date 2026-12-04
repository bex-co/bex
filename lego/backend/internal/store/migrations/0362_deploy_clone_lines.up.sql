-- w6/m771: how the operator cloned a deploy's release. 'build' is a build Job
-- whose clone step writes Render's "==> Cloning from <url>" and "==> Checking
-- out commit <sha> in branch <branch>" itself; 'narration' is a static site's
-- direct publish, whose output reaches no build log, so the deploy log writes
-- them. Either way the log writes no "==> Building from" of its own. The
-- control plane copies the operator's record (status.cloneLines) onto the
-- release's open row once. NULL, a row an older operator built or one that
-- ran no clone, keeps the line it always had.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS clone_lines text;
