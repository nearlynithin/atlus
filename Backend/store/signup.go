package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func CreateAssignmentsForUser(ctx context.Context, tx pgx.Tx, githubID int64, currentLevel int) ([]int64, error) {
	rows, err := tx.Query(ctx, `
		WITH created AS (
			INSERT INTO assignments (github_id, puzzle_version_id, seed)
			SELECT $1::bigint,
			       pv.id,
			       ABS(hashtext($1::bigint::text || ':' || pv.id::text)::bigint) + 1
			FROM puzzle_versions pv
			WHERE pv.published_at IS NOT NULL
			ON CONFLICT (github_id, puzzle_version_id) DO NOTHING
			RETURNING id, puzzle_version_id
		)
		INSERT INTO outbox (assignment_id, priority)
		SELECT c.id,
		       CASE WHEN pv.level_id = $2 THEN 9 ELSE 1 END
		FROM created c
		JOIN puzzle_versions pv ON pv.id = c.puzzle_version_id
		RETURNING assignment_id
	`, githubID, currentLevel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
