-- migrate:up

-- The agent's monogram: a hue in degrees replacing the one derived from its
-- name (NULL keeps it), and text replacing its initials ('' keeps them).
ALTER TABLE agents ADD COLUMN monogram_hue integer;
ALTER TABLE agents ADD COLUMN monogram_text text NOT NULL DEFAULT '';

-- migrate:down

ALTER TABLE agents DROP COLUMN IF EXISTS monogram_text;
ALTER TABLE agents DROP COLUMN IF EXISTS monogram_hue;
