-- migrate:up

-- schedule.fired carries the schedule's name in attr name, not schedule:
-- rewrite the conditions of triggers and link kind event entries on it.
UPDATE agents a SET triggers = (
    SELECT jsonb_agg(
        CASE
            WHEN t.t->>'source' = 'gritz' AND t.t->>'type' = 'schedule.fired'
                AND jsonb_array_length(COALESCE(t.t->'conditions', '[]')) > 0 THEN
                jsonb_set(t.t, '{conditions}', (
                SELECT jsonb_agg(
                    CASE WHEN c.c->>'attr' = 'schedule' THEN jsonb_set(c.c, '{attr}', '"name"') ELSE c.c END
                    ORDER BY c.i
                )
                FROM jsonb_array_elements(t.t->'conditions') WITH ORDINALITY AS c(c, i)
            ))
            ELSE t.t
        END
        ORDER BY t.n
    )
    FROM jsonb_array_elements(a.triggers) WITH ORDINALITY AS t(t, n)
)
WHERE jsonb_array_length(a.triggers) > 0;

UPDATE agents a SET links = (
    SELECT jsonb_agg(
        CASE
            WHEN link.l->>'type' = 'gritz.schedule'
                AND jsonb_array_length(COALESCE(link.l->'events', '[]')) > 0 THEN
                jsonb_set(link.l, '{events}', (
                    SELECT jsonb_agg(
                        CASE
                            WHEN ev.e->>'type' = 'schedule.fired'
                                AND jsonb_array_length(COALESCE(ev.e->'conditions', '[]')) > 0 THEN
                                jsonb_set(ev.e, '{conditions}', (
                SELECT jsonb_agg(
                    CASE WHEN c.c->>'attr' = 'schedule' THEN jsonb_set(c.c, '{attr}', '"name"') ELSE c.c END
                    ORDER BY c.i
                )
                FROM jsonb_array_elements(ev.e->'conditions') WITH ORDINALITY AS c(c, i)
            ))
                            ELSE ev.e
                        END
                        ORDER BY ev.i
                    )
                    FROM jsonb_array_elements(link.l->'events') WITH ORDINALITY AS ev(e, i)
                ))
            ELSE link.l
        END
        ORDER BY link.n
    )
    FROM jsonb_array_elements(a.links) WITH ORDINALITY AS link(l, n)
)
WHERE jsonb_array_length(a.links) > 0;

-- migrate:down

UPDATE agents a SET triggers = (
    SELECT jsonb_agg(
        CASE
            WHEN t.t->>'source' = 'gritz' AND t.t->>'type' = 'schedule.fired'
                AND jsonb_array_length(COALESCE(t.t->'conditions', '[]')) > 0 THEN
                jsonb_set(t.t, '{conditions}', (
                SELECT jsonb_agg(
                    CASE WHEN c.c->>'attr' = 'name' THEN jsonb_set(c.c, '{attr}', '"schedule"') ELSE c.c END
                    ORDER BY c.i
                )
                FROM jsonb_array_elements(t.t->'conditions') WITH ORDINALITY AS c(c, i)
            ))
            ELSE t.t
        END
        ORDER BY t.n
    )
    FROM jsonb_array_elements(a.triggers) WITH ORDINALITY AS t(t, n)
)
WHERE jsonb_array_length(a.triggers) > 0;

UPDATE agents a SET links = (
    SELECT jsonb_agg(
        CASE
            WHEN link.l->>'type' = 'gritz.schedule'
                AND jsonb_array_length(COALESCE(link.l->'events', '[]')) > 0 THEN
                jsonb_set(link.l, '{events}', (
                    SELECT jsonb_agg(
                        CASE
                            WHEN ev.e->>'type' = 'schedule.fired'
                                AND jsonb_array_length(COALESCE(ev.e->'conditions', '[]')) > 0 THEN
                                jsonb_set(ev.e, '{conditions}', (
                SELECT jsonb_agg(
                    CASE WHEN c.c->>'attr' = 'name' THEN jsonb_set(c.c, '{attr}', '"schedule"') ELSE c.c END
                    ORDER BY c.i
                )
                FROM jsonb_array_elements(ev.e->'conditions') WITH ORDINALITY AS c(c, i)
            ))
                            ELSE ev.e
                        END
                        ORDER BY ev.i
                    )
                    FROM jsonb_array_elements(link.l->'events') WITH ORDINALITY AS ev(e, i)
                ))
            ELSE link.l
        END
        ORDER BY link.n
    )
    FROM jsonb_array_elements(a.links) WITH ORDINALITY AS link(l, n)
)
WHERE jsonb_array_length(a.links) > 0;
