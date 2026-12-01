-- Store level release times as instants so Directus can display them in the
-- project timezone instead of showing raw UTC values.
ALTER TABLE levels
ALTER COLUMN release_time TYPE TIMESTAMPTZ
USING release_time AT TIME ZONE 'UTC';
