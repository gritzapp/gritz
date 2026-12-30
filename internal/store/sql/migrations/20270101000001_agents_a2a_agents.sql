-- migrate:up

-- The agents an agent's tasks may call over A2A, by ID, in the order they
-- were added. Empty by default.
ALTER TABLE agents ADD COLUMN a2a_agents bigint[] NOT NULL DEFAULT '{}';

-- migrate:down

ALTER TABLE agents DROP COLUMN IF EXISTS a2a_agents;
