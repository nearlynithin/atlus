-- Leaderboard top-10 queries sort whole tables on every poll; index the sort keys.
CREATE INDEX IF NOT EXISTS users_streak_idx ON users (streak DESC, username);
CREATE INDEX IF NOT EXISTS users_current_level_idx ON users (current_level DESC, username);
CREATE INDEX IF NOT EXISTS submissions_flash_idx ON submissions (level_id, time_taken) WHERE passed;
