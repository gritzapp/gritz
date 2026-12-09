-- migrate:up

-- Instructions become messages with an unspecified actor; their URL is
-- dropped. Nothing tries to recover who wrote them.
UPDATE events
SET type = 'message',
    payload = jsonb_build_object('text', payload->>'text', 'actor', '{"kind": ""}'::jsonb)
WHERE type = 'instruction';

-- Reports become messages from the task.
UPDATE events
SET type = 'message',
    payload = jsonb_build_object('text', payload->>'content', 'actor', '{"kind": "task"}'::jsonb)
WHERE type = 'report';

-- UPDATED lifecycle events list the changed fields; "instructions" is now
-- "messages".
UPDATE events
SET payload = jsonb_set(payload, '{fields}', (
    SELECT jsonb_agg(CASE WHEN f = 'instructions' THEN 'messages' ELSE f END)
    FROM jsonb_array_elements_text(payload->'fields') AS f
))
WHERE type = 'lifecycle' AND payload->'fields' ? 'instructions';

-- migrate:down

UPDATE events
SET payload = jsonb_set(payload, '{fields}', (
    SELECT jsonb_agg(CASE WHEN f = 'messages' THEN 'instructions' ELSE f END)
    FROM jsonb_array_elements_text(payload->'fields') AS f
))
WHERE type = 'lifecycle' AND payload->'fields' ? 'messages';

UPDATE events
SET type = 'report', payload = jsonb_build_object('content', payload->>'text')
WHERE type = 'message' AND payload->'actor'->>'kind' = 'task';

UPDATE events
SET type = 'instruction', payload = jsonb_build_object('text', payload->>'text')
WHERE type = 'message';
