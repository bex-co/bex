-- w6/m1097: a Postgres's Datadog monitoring is on the Database itself
-- (spec.datadog, the key in a Secret beside it) and a Datadog agent beside the
-- database reports its metrics, as Render's does. The exporter no longer
-- pushes a monitored database's series, so w2/130's table has no reader.
DROP TABLE IF EXISTS postgres_datadog;
