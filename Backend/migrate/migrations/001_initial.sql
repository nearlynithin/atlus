SET timezone = 'UTC';

CREATE TABLE users (
    github_id INT PRIMARY KEY,
    input_id INT GENERATED ALWAYS AS IDENTITY UNIQUE,
    username TEXT NOT NULL,
    github_url TEXT,
    avatar TEXT,
    email TEXT,
    current_level INTEGER DEFAULT 1,
    streak INTEGER DEFAULT 0,
    created_at TIMESTAMP DEFAULT NOW()
);

CREATE TABLE sessions (
    session_id TEXT PRIMARY KEY,
    github_id INT UNIQUE REFERENCES users (github_id),
    input_id INT REFERENCES users (input_id),
    created_at TIMESTAMP DEFAULT NOW(),
    expires_at TIMESTAMP NOT NULL,
    last_activity TIMESTAMP DEFAULT NOW()
);

CREATE TABLE levels (
    level_id INT PRIMARY KEY,
    name TEXT NOT NULL,
    release_time TIMESTAMP NOT NULL
);

CREATE TABLE submissions (
    github_id INT REFERENCES users (github_id),
    username TEXT NOT NULL,
    level_id INT REFERENCES levels (level_id),
    last_submission TIMESTAMP NOT NULL,
    time_taken INTERVAL,
    cooldown TIMESTAMP DEFAULT NOW(),
    attempts INT DEFAULT 0,
    passed BOOLEAN DEFAULT FALSE,
    PRIMARY KEY (github_id, level_id)
);

CREATE TABLE puzzle_versions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    level_id INT NOT NULL REFERENCES levels (level_id),
    version INT NOT NULL,
    question_md TEXT NOT NULL,
    language TEXT NOT NULL CHECK (language IN ('python', 'cpp')),
    source_code TEXT NOT NULL,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (level_id, version)
);

CREATE UNIQUE INDEX one_published_version_per_level
ON puzzle_versions (level_id)
WHERE published_at IS NOT NULL;

CREATE TABLE assignments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    github_id BIGINT NOT NULL REFERENCES users (github_id),
    puzzle_version_id BIGINT NOT NULL REFERENCES puzzle_versions (id),
    seed BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'ready', 'failed')),
    input TEXT,
    expected_output TEXT,
    attempts INT NOT NULL DEFAULT 0,
    lease_until TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ready_at TIMESTAMPTZ,
    UNIQUE (github_id, puzzle_version_id)
);

CREATE INDEX assignments_status_lease_idx
ON assignments (status, lease_until);

CREATE TABLE outbox (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assignment_id BIGINT NOT NULL UNIQUE REFERENCES assignments (id) ON DELETE CASCADE,
    priority SMALLINT NOT NULL DEFAULT 1 CHECK (priority BETWEEN 0 AND 9),
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'publishing', 'published')),
    available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    claimed_at TIMESTAMPTZ,
    attempts INT NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ
);

CREATE INDEX outbox_ready_idx
ON outbox (status, available_at, priority DESC, id);

CREATE INDEX outbox_publishing_idx
ON outbox (status, claimed_at)
WHERE status = 'publishing';

CREATE FUNCTION reject_assigned_version_change() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM assignments WHERE puzzle_version_id = OLD.id)
       AND (NEW.level_id IS DISTINCT FROM OLD.level_id
            OR NEW.version IS DISTINCT FROM OLD.version
            OR NEW.question_md IS DISTINCT FROM OLD.question_md
            OR NEW.language IS DISTINCT FROM OLD.language
            OR NEW.source_code IS DISTINCT FROM OLD.source_code
            OR NEW.config IS DISTINCT FROM OLD.config) THEN
        RAISE EXCEPTION 'puzzle version % is immutable after assignment', OLD.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER puzzle_version_immutable
BEFORE UPDATE ON puzzle_versions
FOR EACH ROW EXECUTE FUNCTION reject_assigned_version_change();

INSERT INTO levels (level_id, name, release_time)
SELECT i, 'Level ' || i, NOW()
FROM generate_series(1, 30) AS i;
