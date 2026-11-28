package migrate_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sceptix-club/atlus/Backend/migrate"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	schema := fmt.Sprintf("migrate_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestMigrationsAreIdempotent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	if err := migrate.Run(ctx, pool); err != nil {
		t.Fatalf("first migration: %v", err)
	}
	if err := migrate.Run(ctx, pool); err != nil {
		t.Fatalf("second migration: %v", err)
	}

	var applied int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations WHERE filename = '001_initial.sql'`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Fatalf("applied migration count = %d, want 1", applied)
	}
}

func TestUserDeleteCascadesRelatedRows(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	if err := migrate.Run(ctx, pool); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (91, 'delete-me');
		INSERT INTO sessions (session_id, github_id, expires_at)
		VALUES ('session-91', 91, NOW() + INTERVAL '1 day');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Puzzle', 'python', 'print(1)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed)
		VALUES (91, 1, 42);
		INSERT INTO outbox (assignment_id)
		SELECT id FROM assignments WHERE github_id = 91;
		INSERT INTO submissions (github_id, username, level_id, last_submission)
		VALUES (91, 'delete-me', 1, NOW());
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE github_id = 91`); err != nil {
		t.Fatal(err)
	}

	var users, sessions, assignments, outbox, submissions int
	if err := pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM users WHERE github_id = 91),
			(SELECT count(*) FROM sessions WHERE github_id = 91),
			(SELECT count(*) FROM assignments WHERE github_id = 91),
			(SELECT count(*) FROM outbox o LEFT JOIN assignments a ON a.id = o.assignment_id WHERE a.github_id = 91),
			(SELECT count(*) FROM submissions WHERE github_id = 91)
	`).Scan(&users, &sessions, &assignments, &outbox, &submissions); err != nil {
		t.Fatal(err)
	}
	if users+sessions+assignments+outbox+submissions != 0 {
		t.Fatalf("users=%d sessions=%d assignments=%d outbox=%d submissions=%d", users, sessions, assignments, outbox, submissions)
	}
}

func TestAssignedPuzzleVersionIsImmutable(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	if err := migrate.Run(ctx, pool); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (1, 'tester');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Puzzle', 'python', 'print(1)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed)
		VALUES (1, 1, 42);
	`); err != nil {
		t.Fatal(err)
	}

	updates := []string{
		`UPDATE puzzle_versions SET level_id = 2 WHERE id = 1`,
		`UPDATE puzzle_versions SET version = 2 WHERE id = 1`,
		`UPDATE puzzle_versions SET source_code = 'print(2)' WHERE id = 1`,
		`UPDATE puzzle_versions SET question_md = '# Changed' WHERE id = 1`,
		`UPDATE puzzle_versions SET language = 'cpp' WHERE id = 1`,
		`UPDATE puzzle_versions SET config = '{"changed":true}' WHERE id = 1`,
	}
	for _, statement := range updates {
		if _, err := pool.Exec(ctx, statement); err == nil {
			t.Fatalf("expected assigned puzzle version update to fail: %s", statement)
		}
	}
}
