package store_test

import (
	"context"
	"testing"

	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/store"
	"github.com/sceptix-club/atlus/Backend/testutil"
)

func TestCreateAssignmentsForUser(t *testing.T) {
	pool := testutil.Pool(t)
	globals.DB = pool
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (21, 'player');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW()),
		       (2, 1, '# Two', 'python', 'print(2)', NOW()),
		       (3, 1, '# Three', 'python', 'print(3)', NOW()),
		       (4, 1, '# Draft', 'python', 'print(4)', NULL)
	`); err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := store.CreateAssignmentsForUser(ctx, tx, 21, 1)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if len(ids) != 3 {
		t.Fatalf("created %d assignments, want 3", len(ids))
	}

	var priority int
	if err := pool.QueryRow(ctx, `
		SELECT o.priority
		FROM outbox o
		JOIN assignments a ON a.id = o.assignment_id
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.github_id = 21 AND pv.level_id = 1
	`).Scan(&priority); err != nil {
		t.Fatal(err)
	}
	if priority != 9 {
		t.Fatalf("current-level priority = %d, want 9", priority)
	}

	if err := pool.QueryRow(ctx, `
		SELECT o.priority
		FROM outbox o
		JOIN assignments a ON a.id = o.assignment_id
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.github_id = 21 AND pv.level_id = 2
	`).Scan(&priority); err != nil {
		t.Fatal(err)
	}
	if priority != 1 {
		t.Fatalf("bulk priority = %d, want 1", priority)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.CreateAssignmentsForUser(ctx, tx, 21, 1)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("duplicate call created %d assignments", len(again))
	}
}

func TestCreateAssignmentsSeedsDifferByUser(t *testing.T) {
	pool := testutil.Pool(t)
	globals.DB = pool
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (31, 'one'), (32, 'two');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW())
	`); err != nil {
		t.Fatal(err)
	}

	for _, id := range []int64{31, 32} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreateAssignmentsForUser(ctx, tx, id, 1); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	var same bool
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT seed FROM assignments WHERE github_id = 31) =
		       (SELECT seed FROM assignments WHERE github_id = 32)
	`).Scan(&same); err != nil {
		t.Fatal(err)
	}
	if same {
		t.Fatal("seeds are the same for different users")
	}
}
