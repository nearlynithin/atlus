package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/store"
	"github.com/sceptix-club/atlus/Backend/testutil"
	"github.com/sceptix-club/atlus/Backend/worker"
)

func seedAssignment(t *testing.T) (*store.WorkerStore, int64) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (41, 'worker');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Puzzle', 'python', 'print(1)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed, status)
		VALUES (41, 1, 123, 'pending');
	`); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM assignments WHERE github_id = 41`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return &store.WorkerStore{DB: pool}, id
}

func TestWorkerClaimAndComplete(t *testing.T) {
	s, id := seedAssignment(t)
	ctx := context.Background()

	job, err := s.Claim(ctx, id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if job.Language != "python" || job.SourceCode != "print(1)" || job.Attempts != 1 {
		t.Fatalf("job = %+v", job)
	}

	if _, err := s.Claim(ctx, id, time.Minute); !errors.Is(err, worker.ErrLeaseHeld) {
		t.Fatalf("second claim error = %v, want ErrLeaseHeld", err)
	}

	if err := s.Complete(ctx, id, 1, worker.Result{Input: "in", Output: "out"}); err != nil {
		t.Fatal(err)
	}

	if err := s.Complete(ctx, id, 1, worker.Result{Input: "in", Output: "out"}); !errors.Is(err, worker.ErrAlreadyReady) {
		t.Fatalf("duplicate complete error = %v, want ErrAlreadyReady", err)
	}

	if _, err := s.Claim(ctx, id, time.Minute); !errors.Is(err, worker.ErrAlreadyReady) {
		t.Fatalf("claim ready error = %v, want ErrAlreadyReady", err)
	}
}

func TestWorkerRetryCreatesPendingOutbox(t *testing.T) {
	s, id := seedAssignment(t)
	ctx := context.Background()

	if _, err := s.Claim(ctx, id, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.Retry(ctx, id, 1, errors.New("temporary"), time.Second); err != nil {
		t.Fatal(err)
	}

	var status, outboxStatus string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM assignments WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("assignment status = %q, want pending", status)
	}
	if err := s.DB.QueryRow(ctx, `SELECT status FROM outbox WHERE assignment_id = $1`, id).Scan(&outboxStatus); err != nil {
		t.Fatal(err)
	}
	if outboxStatus != "pending" {
		t.Fatalf("outbox status = %q, want pending", outboxStatus)
	}
}

func TestWorkerFail(t *testing.T) {
	s, id := seedAssignment(t)
	ctx := context.Background()

	if _, err := s.Claim(ctx, id, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.Fail(ctx, id, 1, errors.New("permanent")); err != nil {
		t.Fatal(err)
	}

	var status string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM assignments WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("status = %q, want failed", status)
	}
}

func TestWorkerStaleAttemptCannotMutate(t *testing.T) {
	s, id := seedAssignment(t)
	ctx := context.Background()

	if _, err := s.Claim(ctx, id, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE assignments SET lease_until = NOW() - INTERVAL '1 minute' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, id, time.Minute); err != nil {
		t.Fatal(err)
	}

	if err := s.Fail(ctx, id, 1, errors.New("stale")); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM assignments WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "processing" {
		t.Fatalf("stale fail changed status to %q", status)
	}

	if err := s.Complete(ctx, id, 1, worker.Result{Input: "in", Output: "out"}); !errors.Is(err, worker.ErrStaleAttempt) {
		t.Fatalf("stale complete error = %v, want ErrStaleAttempt", err)
	}
	if err := s.Complete(ctx, id, 2, worker.Result{Input: "in", Output: "out"}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerClaimMissing(t *testing.T) {
	s, _ := seedAssignment(t)
	if _, err := s.Claim(context.Background(), 999999, time.Minute); !errors.Is(err, worker.ErrAssignmentNotFound) {
		t.Fatalf("error = %v, want ErrAssignmentNotFound", err)
	}
}
