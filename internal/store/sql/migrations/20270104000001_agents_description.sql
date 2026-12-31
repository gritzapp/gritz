-- migrate:up

-- What the agent does, in free text, shown to whoever is offered it over A2A.
-- Empty by default.
ALTER TABLE agents ADD COLUMN description text NOT NULL DEFAULT '';

-- migrate:down

ALTER TABLE agents DROP COLUMN IF EXISTS description;
