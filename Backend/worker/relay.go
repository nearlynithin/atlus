package worker

import (
	"context"
	"time"
)

const DefaultRelayBatch = 50

type OutboxItem struct {
	ID           int64
	AssignmentID int64
	Priority     uint8
	Attempts     int
}

type Publisher interface {
	Publish(ctx context.Context, assignmentID int64, priority uint8) error
}

type RelayStore interface {
	ClaimOutbox(ctx context.Context, limit int) ([]OutboxItem, error)
	MarkOutboxPublished(ctx context.Context, ids []int64) error
	RescheduleOutbox(ctx context.Context, id int64, cause error, delay time.Duration) error
}

type Relay struct {
	Store     RelayStore
	Publisher Publisher
	BatchSize int
}

func (r *Relay) Run(ctx context.Context, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if _, err := r.Once(ctx); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (r *Relay) Once(ctx context.Context) (int, error) {
	batch := r.BatchSize
	if batch <= 0 {
		batch = DefaultRelayBatch
	}

	items, err := r.Store.ClaimOutbox(ctx, batch)
	if err != nil {
		return 0, err
	}

	published := 0
	var firstErr error
	for _, item := range items {
		if err := r.Publisher.Publish(ctx, item.AssignmentID, item.Priority); err != nil {
			if reschedErr := r.Store.RescheduleOutbox(ctx, item.ID, err, retryDelay(item.Attempts+1)); reschedErr != nil {
				return published, reschedErr
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := r.Store.MarkOutboxPublished(ctx, []int64{item.ID}); err != nil {
			return published, err
		}
		published++
	}
	return published, firstErr
}
