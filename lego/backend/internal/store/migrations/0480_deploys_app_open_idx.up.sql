-- w3-routine/345: a log read writes the lines of the deploys open during its
-- window, the ones still under way among them. A service has one or two of
-- those, and deploys_app_finished_idx holds only the finished ones.
CREATE INDEX deploys_app_open_idx ON deploys (app_id)
    WHERE finished_at IS NULL;
