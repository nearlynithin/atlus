package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/store"
	"github.com/sceptix-club/atlus/Backend/testutil"
)

func seedOutbox(t *testing.T) (*store.OutboxStore, int64, int64) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (github_id, username) VALUES (51, 'relay');
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW()),
		       (2, 1, '# Two', 'python', 'print(2)', NOW());
		INSERT INTO assignments (github_id, puzzle_version_id, seed)
		VALUES (51, 1, 1), (51, 2, 2);
		INSERT INTO outbox (assignment_id, priority, available_at)
		SELECT id, CASE WHEN puzzle_version_id = 1 THEN 9 ELSE 1 END, NOW()
		FROM assignments WHERE github_id = 51;
	`); err != nil {
		t.Fatal(err)
	}
	var high, low int64
	if err := pool.QueryRow(ctx, `
		SELECT o.id FROM outbox o JOIN assignments a ON a.id = o.assignment_id
		WHERE a.puzzle_version_id = 1
	`).Scan(&high); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT o.id FROM outbox o JOIN assignments a ON a.id = o.assignment_id
		WHERE a.puzzle_version_id = 2
	`).Scan(&low); err != nil {
		t.Fatal(err)
	}
	return &store.OutboxStore{DB: pool}, high, low
}

func TestOutboxClaimOrderAndMark(t *testing.T) {
	s, high, low := seedOutbox(t)
	ctx := context.Background()

	items, err := s.ClaimOutbox(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != high || items[1].ID != low {
		t.Fatalf("items = %+v, want high then low", items)
	}
	if items[0].Priority != 9 {
		t.Fatalf("high priority = %d, want 9", items[0].Priority)
	}

	again, err := s.ClaimOutbox(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("second claim returned %d items", len(again))
	}

	if err := s.MarkOutboxPublished(ctx, []int64{high}); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM outbox WHERE id = $1`, high).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "published" {
		t.Fatalf("status = %q, want published", status)
	}
}

func TestMarkOutboxPublishedDoesNotOverwritePendingRetry(t *testing.T) {
	s, high, _ := seedOutbox(t)
	ctx := context.Background()

	if _, err := s.ClaimOutbox(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.RescheduleOutbox(ctx, high, context.DeadlineExceeded, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkOutboxPublished(ctx, []int64{high}); err != nil {
		t.Fatal(err)
	}

	var status string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM outbox WHERE id = $1`, high).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("status = %q, want pending", status)
	}
}

func TestOutboxRescheduleAndRecover(t *testing.T) {
	s, high, _ := seedOutbox(t)
	ctx := context.Background()

	items, err := s.ClaimOutbox(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != high {
		t.Fatal("did not claim high priority row")
	}

	if err := s.RescheduleOutbox(ctx, high, context.DeadlineExceeded, time.Second); err != nil {
		t.Fatal(err)
	}
	var status string
	var available bool
	if err := s.DB.QueryRow(ctx, `
		SELECT status, available_at > NOW() FROM outbox WHERE id = $1
	`, high).Scan(&status, &available); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || !available {
		t.Fatalf("status=%q available_future=%v", status, available)
	}

	if _, err := s.DB.Exec(ctx, `UPDATE outbox SET status = 'publishing', claimed_at = NOW() - INTERVAL '10 minutes' WHERE id = $1`, high); err != nil {
		t.Fatal(err)
	}
	n, err := s.RecoverPublishingOutbox(ctx, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("recovered %d, want 1", n)
	}
	if err := s.DB.QueryRow(ctx, `SELECT status FROM outbox WHERE id = $1`, high).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("status = %q, want pending", status)
	}
}
