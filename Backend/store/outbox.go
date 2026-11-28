package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sceptix-club/atlus/Backend/worker"
)

type OutboxStore struct {
	DB *pgxpool.Pool
}

func (s *OutboxStore) ClaimOutbox(ctx context.Context, limit int) ([]worker.OutboxItem, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		WITH claimed AS (
			SELECT id
			FROM outbox
			WHERE status = 'pending' AND available_at <= NOW()
			ORDER BY priority DESC, available_at, id
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE outbox o
		SET status = 'publishing', claimed_at = NOW(), attempts = o.attempts + 1
		FROM claimed c
		WHERE o.id = c.id
		RETURNING o.id, o.assignment_id, o.priority, o.attempts
	`, limit)
	if err != nil {
		return nil, err
	}

	var items []worker.OutboxItem
	for rows.Next() {
		var item worker.OutboxItem
		if err := rows.Scan(&item.ID, &item.AssignmentID, &item.Priority, &item.Attempts); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *OutboxStore) MarkOutboxPublished(ctx context.Context, ids []int64) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE outbox
		SET status = 'published', published_at = NOW(), last_error = NULL
		WHERE id = ANY($1) AND status = 'publishing'
	`, ids)
	return err
}

func (s *OutboxStore) RescheduleOutbox(ctx context.Context, id int64, cause error, delay time.Duration) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE outbox
		SET status = 'pending',
		    available_at = NOW() + make_interval(secs => $2),
		    claimed_at = NULL,
		    last_error = $3
		WHERE id = $1
	`, id, delay.Seconds(), cause.Error())
	return err
}

func (s *OutboxStore) RecoverPublishingOutbox(ctx context.Context, olderThan time.Duration) (int64, error) {
	tag, err := s.DB.Exec(ctx, `
		UPDATE outbox
		SET status = 'pending', available_at = NOW(), claimed_at = NULL
		WHERE status = 'publishing'
		  AND claimed_at < NOW() - make_interval(secs => $1)
	`, olderThan.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
