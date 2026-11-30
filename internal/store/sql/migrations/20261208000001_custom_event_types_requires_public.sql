-- migrate:up

-- Every custom event type requires public: its events have no actor.
UPDATE orgs SET custom_event_types = (
    SELECT jsonb_agg(def || '{"requires_public": true}' ORDER BY n)
    FROM jsonb_array_elements(custom_event_types) WITH ORDINALITY AS t(def, n)
)
WHERE jsonb_array_length(custom_event_types) > 0;

-- migrate:down

UPDATE orgs SET custom_event_types = (
    SELECT jsonb_agg(def - 'requires_public' ORDER BY n)
    FROM jsonb_array_elements(custom_event_types) WITH ORDINALITY AS t(def, n)
)
WHERE jsonb_array_length(custom_event_types) > 0;
