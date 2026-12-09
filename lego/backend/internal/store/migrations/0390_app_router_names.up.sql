-- Every Traefik router name a service's Ingresses have carried (w6/m869).
-- A router name carries its host, so removing a custom domain or disabling
-- the onbex.co subdomain takes the name off the live Ingress while Prometheus
-- still holds the traffic it counted under it. Metrics reads take the union
-- of the names a service had during their window from here, so a removed
-- host's traffic stays in the service's charts and month-to-date bandwidth.
--
-- Written wherever the egress identity is (RecordAppEgressIdentity): the
-- hourly usage meter, and the API before it deletes a service or takes a
-- host off it. gone_at is null while the name is current, else when it was
-- first seen missing, which is never before it stopped serving. A service's
-- names go with its row.
CREATE TABLE app_router_names (
    service_id text        NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    router     text        NOT NULL,
    gone_at    timestamptz,
    PRIMARY KEY (service_id, router)
);
