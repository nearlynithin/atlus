package store_test

import (
	"context"
	"errors"
	"testing"

	pgx "github.com/jackc/pgx/v5"
	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/store"
	"github.com/sceptix-club/atlus/Backend/testutil"
)

func TestCurrentPuzzleVersionReturnsPublishedVersion(t *testing.T) {
	pool := testutil.Pool(t)
	globals.DB = pool
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Published', 'python', 'print(1)', NOW()),
		       (1, 2, '# Draft', 'python', 'print(2)', NULL)
	`); err != nil {
		t.Fatal(err)
	}

	version, err := store.CurrentPuzzleVersion(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if version.QuestionMD != "# Published" {
		t.Fatalf("question = %q, want published version", version.QuestionMD)
	}
}

func TestAssignmentForLevelUsesPublishedVersion(t *testing.T) {
	pool := testutil.Pool(t)
	globals.DB = pool
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (10, 'player');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Puzzle', 'python', 'print(1)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed, status, input, expected_output)
		VALUES (10, 1, 99, 'ready', 'input-data', 'answer-data');
	`); err != nil {
		t.Fatal(err)
	}

	assignment, err := store.AssignmentForLevel(ctx, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	if assignment.Input != "input-data" || assignment.ExpectedOutput != "answer-data" {
		t.Fatalf("assignment = %+v", assignment)
	}
}

func TestAssignmentForLevelNotFound(t *testing.T) {
	pool := testutil.Pool(t)
	globals.DB = pool
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (10, 'player');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Puzzle', 'python', 'print(1)', NOW());
	`); err != nil {
		t.Fatal(err)
	}

	_, err := store.AssignmentForLevel(ctx, 10, 1)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("error = %v, want pgx.ErrNoRows", err)
	}
}

func TestCurrentPuzzleVersionNotFound(t *testing.T) {
	pool := testutil.Pool(t)
	globals.DB = pool
	ctx := context.Background()

	_, err := store.CurrentPuzzleVersion(ctx, 1)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("error = %v, want pgx.ErrNoRows", err)
	}
}
