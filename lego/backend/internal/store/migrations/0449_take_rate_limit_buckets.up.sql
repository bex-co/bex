-- w22/129: PGStore.TakeRateLimitBuckets in one statement. The Go transaction it
-- replaces locked a request's first bucket row and held it through five more
-- round trips and a flushed commit, so a page's burst of requests from one
-- user queued on that user's and that workspace's rows, up to 162 ms a
-- request on production. Here every row is locked, charged and released
-- inside one call, so a row is held only while Postgres runs it.
--
-- The walk is the Go one it replaces, step for step: buckets in byte order of
-- their keys (COLLATE "C", Go's string order, so it and the old transaction
-- lock the same rows in the same order), a missing row created full, each
-- bucket refilled to its burst and charged its need, a key that appears twice
-- charged twice, and nothing written, a created row included, unless every
-- bucket can pay.
--
-- The call's transaction commits without waiting for its WAL flush (1.4 to
-- 2.2 ms on bex-db's volume, during which the rows would stay locked). A
-- charge is visible to every replica the moment it commits; only a Postgres
-- crash in the next 0.6 s (three wal_writer_delays) can forget it, as a
-- failover to the asynchronous standby already can. set_config's is_local
-- reaches to the end of the caller's transaction, so call it on its own.
CREATE FUNCTION bex_take_rate_limit_buckets(
    keys text[],
    rates double precision[],
    bursts integer[],
    needs integer[],
    idle_micros bigint[],
    charged_at timestamptz,
    OUT tokens_before double precision[],
    OUT tokens_after double precision[],
    OUT admitted boolean)
LANGUAGE plpgsql AS $$
DECLARE
    i integer;
    walked text;
    v_tokens double precision;
    v_stored double precision;
    v_stored_at timestamptz;
    v_locked boolean;
    inserted_keys text[] := '{}';
BEGIN
    PERFORM set_config('synchronous_commit', 'off', true);
    tokens_before := array_fill(0::double precision, ARRAY[cardinality(keys)]);
    tokens_after := tokens_before;
    admitted := true;

    FOR i IN SELECT o FROM generate_subscripts(keys, 1) AS o ORDER BY keys[o] COLLATE "C", o LOOP
        IF walked IS DISTINCT FROM keys[i] THEN
            walked := keys[i];
            -- A prune may delete an idle row between the insert and the lock:
            -- try once more, as the Go transaction did.
            v_locked := false;
            FOR attempt IN 1..2 LOOP
                INSERT INTO rate_limit_buckets (bucket_key, tokens, updated_at, expires_at)
                VALUES (keys[i], bursts[i], charged_at, charged_at + idle_micros[i] * interval '1 microsecond')
                ON CONFLICT (bucket_key) DO NOTHING;
                IF FOUND THEN
                    inserted_keys := inserted_keys || keys[i];
                END IF;
                SELECT b.tokens, b.updated_at INTO v_stored, v_stored_at
                FROM rate_limit_buckets b
                WHERE b.bucket_key = keys[i]
                FOR UPDATE;
                v_locked := FOUND;
                EXIT WHEN v_locked;
            END LOOP;
            IF NOT v_locked THEN
                RAISE EXCEPTION 'rate limit bucket % vanished twice', keys[i] USING ERRCODE = 'no_data_found';
            END IF;
            v_tokens := least(
                bursts[i]::double precision,
                v_stored + greatest(0::double precision, extract(epoch FROM charged_at - v_stored_at)::double precision) * rates[i]);
        ELSE
            v_tokens := least(v_tokens, bursts[i]::double precision);
        END IF;

        tokens_before[i] := v_tokens;
        IF v_tokens + 1e-9::double precision < needs[i]::double precision THEN
            admitted := false;
            tokens_after[i] := v_tokens;
            CONTINUE;
        END IF;
        v_tokens := greatest(0::double precision, v_tokens - needs[i]::double precision);
        tokens_after[i] := v_tokens;
    END LOOP;

    IF NOT admitted THEN
        -- A refusal writes nothing, as the rolled-back transaction did.
        IF cardinality(inserted_keys) > 0 THEN
            DELETE FROM rate_limit_buckets b WHERE b.bucket_key = ANY(inserted_keys);
        END IF;
        RETURN;
    END IF;

    -- A key's last charge in the walk holds its tokens, and it stays as long
    -- as the longest idle any of its specs names.
    UPDATE rate_limit_buckets b
    SET tokens = u.tokens,
        updated_at = greatest(charged_at, b.updated_at),
        expires_at = greatest(charged_at, b.updated_at) + u.idle * interval '1 microsecond'
    FROM (
        SELECT DISTINCT ON (keys[o]) keys[o] AS bucket_key,
            tokens_after[o] AS tokens,
            max(idle_micros[o]) OVER (PARTITION BY keys[o]) AS idle
        FROM generate_subscripts(keys, 1) AS o
        ORDER BY keys[o], o DESC
    ) u
    WHERE b.bucket_key = u.bucket_key;
END;
$$;
