CREATE OR REPLACE FUNCTION unpublish_previous_version()
RETURNS trigger AS $$
BEGIN
    IF NEW.published_at IS NULL THEN
        RETURN NEW;
    END IF;

    IF NEW.published_at IS NOT DISTINCT FROM OLD.published_at THEN
        RETURN NEW;
    END IF;

    UPDATE puzzle_versions
    SET published_at = NULL
    WHERE level_id = NEW.level_id
      AND id <> NEW.id
      AND published_at IS NOT NULL;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS puzzle_version_publish ON puzzle_versions;

CREATE TRIGGER puzzle_version_publish
BEFORE UPDATE OF published_at ON puzzle_versions
FOR EACH ROW
EXECUTE FUNCTION unpublish_previous_version();
