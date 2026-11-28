ALTER TABLE sessions
    DROP CONSTRAINT sessions_github_id_fkey,
    ADD CONSTRAINT sessions_github_id_fkey
        FOREIGN KEY (github_id) REFERENCES users (github_id) ON DELETE CASCADE;

ALTER TABLE submissions
    DROP CONSTRAINT submissions_github_id_fkey,
    ADD CONSTRAINT submissions_github_id_fkey
        FOREIGN KEY (github_id) REFERENCES users (github_id) ON DELETE CASCADE;

ALTER TABLE assignments
    DROP CONSTRAINT assignments_github_id_fkey,
    ADD CONSTRAINT assignments_github_id_fkey
        FOREIGN KEY (github_id) REFERENCES users (github_id) ON DELETE CASCADE;
