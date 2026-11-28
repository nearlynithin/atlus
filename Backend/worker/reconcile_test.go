package worker_test

import (
	"context"
	"testing"

	"github.com/sceptix-club/atlus/Backend/testutil"
	"github.com/sceptix-club/atlus/Backend/worker"
)

func TestReconcileAssignments(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (61, 'existing');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW()),
		       (2, 1, '# Draft', 'python', 'print(2)', NULL),
		       (3, 1, '# Later', 'python', 'print(3)', NOW());
	`); err != nil {
		t.Fatal(err)
	}

	n, err := worker.ReconcileAssignments(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("created %d, want 2", n)
	}

	again, err := worker.ReconcileAssignments(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if again != 0 {
		t.Fatalf("second reconcile created %d", again)
	}

	var priority int
	if err := pool.QueryRow(ctx, `
		SELECT o.priority
		FROM outbox o
		JOIN assignments a ON a.id = o.assignment_id
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.github_id = 61 AND pv.level_id = 1
	`).Scan(&priority); err != nil {
		t.Fatal(err)
	}
	if priority != 9 {
		t.Fatalf("current-level priority = %d, want 9", priority)
	}
}

func TestReconcileReenqueuesPendingAssignmentWithPublishedOutbox(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (62, 'existing');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW());
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.ReconcileAssignments(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE outbox SET status = 'published' WHERE assignment_id = (SELECT id FROM assignments WHERE github_id = 62)`); err != nil {
		t.Fatal(err)
	}

	if _, err := worker.ReconcileAssignments(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var status string
	if err := pool.QueryRow(ctx, `SELECT o.status FROM outbox o JOIN assignments a ON a.id = o.assignment_id WHERE a.github_id = 62`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("outbox status = %q, want pending", status)
	}
}

func TestReconcileSecondVersionPreservesExistingAssignment(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (63, 'existing');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# V1', 'python', 'print(1)', NOW());
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.ReconcileAssignments(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE assignments SET status = 'ready', input = 'v1-input', expected_output = 'v1-answer'
		WHERE github_id = 63;
		UPDATE puzzle_versions SET published_at = NULL WHERE level_id = 1 AND version = 1;
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 2, '# V2', 'python', 'print(2)', NOW());
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := worker.ReconcileAssignments(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var input, output, status string
	if err := pool.QueryRow(ctx, `
		SELECT a.input, a.expected_output, a.status
		FROM assignments a
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.github_id = 63 AND pv.version = 1
	`).Scan(&input, &output, &status); err != nil {
		t.Fatal(err)
	}
	if input != "v1-input" || output != "v1-answer" || status != "ready" {
		t.Fatalf("v1 assignment changed: input=%q output=%q status=%q", input, output, status)
	}

	var v2Status string
	if err := pool.QueryRow(ctx, `
		SELECT a.status
		FROM assignments a
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.github_id = 63 AND pv.version = 2
	`).Scan(&v2Status); err != nil {
		t.Fatal(err)
	}
	if v2Status != "pending" {
		t.Fatalf("v2 status = %q, want pending", v2Status)
	}
}

func TestRecoverExpiredLeases(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (71, 'existing');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed, status, lease_until)
		VALUES (71, 1, 1, 'processing', NOW() - INTERVAL '1 minute');
	`); err != nil {
		t.Fatal(err)
	}

	n, err := worker.RecoverExpiredLeases(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("recovered %d, want 1", n)
	}

	var status, outboxStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM assignments WHERE github_id = 71`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("assignment status = %q, want pending", status)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM outbox WHERE assignment_id = (SELECT id FROM assignments WHERE github_id = 71)`).Scan(&outboxStatus); err != nil {
		t.Fatal(err)
	}
	if outboxStatus != "pending" {
		t.Fatalf("outbox status = %q, want pending", outboxStatus)
	}
}

func TestRecoverExpiredLeavesActiveLease(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (72, 'existing');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed, status, lease_until)
		VALUES (72, 1, 1, 'processing', NOW() + INTERVAL '1 minute');
	`); err != nil {
		t.Fatal(err)
	}

	n, err := worker.RecoverExpiredLeases(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("recovered %d, want 0", n)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM assignments WHERE github_id = 72`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "processing" {
		t.Fatalf("status = %q, want processing", status)
	}
}
