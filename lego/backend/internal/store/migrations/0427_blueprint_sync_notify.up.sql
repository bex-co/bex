-- The notification is a wake-up for an authorized read. PostgreSQL sends it
-- only at commit, including approval's in-place update of a waiting plan.
CREATE FUNCTION notify_blueprint_sync() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('blueprint_sync', json_build_object(
        'blueprintId', COALESCE(NEW.blueprint_id, OLD.blueprint_id),
        'syncId', COALESCE(NEW.id, OLD.id),
        'newPlan', TG_OP = 'INSERT' AND NEW.plan_path IS NOT NULL,
        'detailOnly', TG_ARGV[0] = 'detail'
    )::text);
    RETURN NULL;
END;
$$;

CREATE TRIGGER blueprint_sync_history_change
    AFTER INSERT OR DELETE OR UPDATE OF state, started_at, completed_at, error_message, note, commit_message, failure_reason
    ON blueprint_syncs FOR EACH ROW EXECUTE FUNCTION notify_blueprint_sync('history');

-- Action progress changes the open review without changing a history card.
CREATE TRIGGER blueprint_sync_detail_change
    AFTER UPDATE OF plan_actions, action_states ON blueprint_syncs
    FOR EACH ROW EXECUTE FUNCTION notify_blueprint_sync('detail');
