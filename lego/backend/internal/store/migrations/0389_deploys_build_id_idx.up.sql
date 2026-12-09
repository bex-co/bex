-- w2/091: a build's page reads the deploys that ship it (Render's
-- artifact(id).deploys) by build_id. deploys_awaiting_build_idx covers only
-- the rows still waiting on their build.
CREATE INDEX deploys_build_id_idx ON deploys (build_id)
  WHERE build_id IS NOT NULL;
