package worker

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func ReconcileAssignments(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	rows, err := pool.Query(ctx, `
		WITH created AS (
			INSERT INTO assignments (github_id, puzzle_version_id, seed)
			SELECT u.github_id,
			       pv.id,
			       ABS(hashtext(u.github_id::text || ':' || pv.id::text)::bigint) + 1
			FROM users u
			JOIN puzzle_versions pv ON pv.published_at IS NOT NULL
			ON CONFLICT (github_id, puzzle_version_id) DO NOTHING
			RETURNING id, github_id, puzzle_version_id
		)
		INSERT INTO outbox (assignment_id, priority)
		SELECT c.id,
		       CASE WHEN pv.level_id = u.current_level THEN 9 ELSE 1 END
		FROM created c
		JOIN users u ON u.github_id = c.github_id
		JOIN puzzle_versions pv ON pv.id = c.puzzle_version_id
		RETURNING assignment_id
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var created int64
	for rows.Next() {
		created++
	}
	if err := rows.Err(); err != nil {
		return created, err
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO outbox (assignment_id, priority, status, available_at)
		SELECT a.id,
		       CASE WHEN pv.level_id = u.current_level THEN 9 ELSE 1 END,
		       'pending',
		       NOW()
		FROM assignments a
		JOIN users u ON u.github_id = a.github_id
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.status = 'pending'
		  AND NOT EXISTS (
			SELECT 1 FROM outbox o
			WHERE o.assignment_id = a.id AND o.status IN ('pending', 'publishing')
		  )
		ON CONFLICT (assignment_id) DO UPDATE SET
			status = 'pending',
			available_at = NOW(),
			claimed_at = NULL,
			published_at = NULL
	`); err != nil {
		return created, err
	}
	return created, nil
}

func RecoverExpiredLeases(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	rows, err := pool.Query(ctx, `
		WITH expired AS (
			UPDATE assignments
			SET status = 'pending', lease_until = NULL, last_error = 'lease expired'
			WHERE status = 'processing' AND lease_until < NOW()
			RETURNING id
		)
		INSERT INTO outbox (assignment_id, status, available_at, last_error)
		SELECT id, 'pending', NOW(), 'lease expired' FROM expired
		ON CONFLICT (assignment_id) DO UPDATE SET
			status = 'pending',
			available_at = NOW(),
			last_error = 'lease expired',
			claimed_at = NULL,
			published_at = NULL
		RETURNING assignment_id
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var recovered int64
	for rows.Next() {
		recovered++
	}
	return recovered, rows.Err()
}
