-- 0385: a view's Resource Types in Render's spellings (w2/088, ADR010 §
-- Project views). Render's dashboard writes server, cron_job, postgres and
-- redis into a view's RESOURCE_TYPE row; bex's Edit view wrote SERVICE,
-- CRON_JOB, POSTGRES and KEY_VALUE. Every stored view moves to Render's, the
-- values' order kept. bex-api still reads bex's spellings
-- (internal/savedsearch), so a document an older replica writes while this
-- rolls out still reads, and is served in Render's.
UPDATE saved_searches s
SET filters = jsonb_set(s.filters, '{filters}', (
    SELECT jsonb_agg(
        CASE WHEN f ->> 'field' = 'RESOURCE_TYPE' AND jsonb_typeof(f -> 'values') = 'array'
            THEN jsonb_set(f, '{values}', (
                SELECT jsonb_agg(
                    CASE v #>> '{}'
                        WHEN 'SERVICE' THEN to_jsonb('server'::text)
                        WHEN 'CRON_JOB' THEN to_jsonb('cron_job'::text)
                        WHEN 'POSTGRES' THEN to_jsonb('postgres'::text)
                        WHEN 'KEY_VALUE' THEN to_jsonb('redis'::text)
                        ELSE v
                    END ORDER BY ev.ord)
                FROM jsonb_array_elements(f -> 'values') WITH ORDINALITY AS ev (v, ord)))
            ELSE f
        END ORDER BY e.ord)
    FROM jsonb_array_elements(s.filters -> 'filters') WITH ORDINALITY AS e (f, ord)))
-- Neither test can raise, so their order does not matter: only a row whose
-- filters are an array with a RESOURCE_TYPE row naming one of bex's spellings
-- reaches the SET, so neither aggregate is over an empty array.
WHERE jsonb_typeof(s.filters -> 'filters') = 'array'
  AND jsonb_path_exists(s.filters,
    '$.filters[*] ? (@.field == "RESOURCE_TYPE").values[*] ? (@ == "SERVICE" || @ == "CRON_JOB" || @ == "POSTGRES" || @ == "KEY_VALUE")');
