package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/worker"
)

type fakeOutboxStore struct {
	items       []worker.OutboxItem
	claimErr    error
	markErr     error
	reschedErr  error
	marked      []int64
	rescheduled []int64
}

func (f *fakeOutboxStore) ClaimOutbox(context.Context, int) ([]worker.OutboxItem, error) {
	return f.items, f.claimErr
}

func (f *fakeOutboxStore) MarkOutboxPublished(_ context.Context, ids []int64) error {
	f.marked = append(f.marked, ids...)
	return f.markErr
}

func (f *fakeOutboxStore) RescheduleOutbox(_ context.Context, id int64, _ error, _ time.Duration) error {
	f.rescheduled = append(f.rescheduled, id)
	return f.reschedErr
}

type fakePublisher struct {
	failID int64
	calls  []int64
}

func (f *fakePublisher) Publish(_ context.Context, assignmentID int64, _ uint8) error {
	f.calls = append(f.calls, assignmentID)
	if assignmentID == f.failID {
		return errors.New("publish failed")
	}
	return nil
}

func TestRelayMarksPublished(t *testing.T) {
	store := &fakeOutboxStore{items: []worker.OutboxItem{
		{ID: 1, AssignmentID: 11, Priority: 9},
		{ID: 2, AssignmentID: 12, Priority: 1},
	}}
	pub := &fakePublisher{}
	relay := &worker.Relay{Store: store, Publisher: pub, BatchSize: 10}

	n, err := relay.Once(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("published %d, want 2", n)
	}
	if len(store.marked) != 2 || len(store.rescheduled) != 0 {
		t.Fatalf("marked=%v rescheduled=%v", store.marked, store.rescheduled)
	}
}

func TestRelayReschedulesFailedPublish(t *testing.T) {
	store := &fakeOutboxStore{items: []worker.OutboxItem{
		{ID: 1, AssignmentID: 11, Priority: 9},
		{ID: 2, AssignmentID: 12, Priority: 1},
	}}
	pub := &fakePublisher{failID: 11}
	relay := &worker.Relay{Store: store, Publisher: pub, BatchSize: 10}

	n, err := relay.Once(context.Background())
	if err == nil {
		t.Fatal("expected publish error so the relay process exits and reconnects")
	}
	if n != 1 {
		t.Fatalf("published %d, want 1", n)
	}
	if len(store.marked) != 1 || store.marked[0] != 2 {
		t.Fatalf("marked = %v, want [2]", store.marked)
	}
	if len(store.rescheduled) != 1 || store.rescheduled[0] != 1 {
		t.Fatalf("rescheduled = %v, want [1]", store.rescheduled)
	}
}
