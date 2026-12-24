-- A delivered push row is closed: accepted_at is set too, because that is the
-- column ClaimDuePushDeliveries skips and push_deliveries_claimable_idx leaves
-- out. Web push has no receipt, so its completion set delivered_at alone and
-- the row was claimed and sent again after every lease.
--
-- The trigger closes the rows a bex-api from before this migration completes
-- while it still runs beside the new one (a rolling update, or a rollback):
-- its claim skips accepted rows as well. It comes before the UPDATE, and its
-- table lock holds writers off until this commits, so no row falls between.
CREATE FUNCTION bex_close_delivered_push() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    NEW.accepted_at := NEW.delivered_at;
    RETURN NEW;
END;
$$;

CREATE TRIGGER push_deliveries_close_delivered
    BEFORE UPDATE ON push_deliveries
    FOR EACH ROW WHEN (NEW.delivered_at IS NOT NULL AND NEW.accepted_at IS NULL)
    EXECUTE FUNCTION bex_close_delivered_push();

UPDATE push_deliveries SET accepted_at = delivered_at
WHERE delivered_at IS NOT NULL AND accepted_at IS NULL;
