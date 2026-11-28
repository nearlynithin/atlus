package store

import (
	"context"

	"github.com/sceptix-club/atlus/Backend/globals"
)

func AssignmentForLevel(ctx context.Context, githubID int64, levelID int) (Assignment, error) {
	var assignment Assignment
	err := globals.DB.QueryRow(ctx, `
		SELECT a.id, a.github_id, a.puzzle_version_id, pv.level_id,
		       a.status, COALESCE(a.input, ''), COALESCE(a.expected_output, '')
		FROM assignments a
		JOIN puzzle_versions pv ON pv.id = a.puzzle_version_id
		WHERE a.github_id = $1
		  AND pv.level_id = $2
		  AND pv.published_at IS NOT NULL
	`, githubID, levelID).Scan(
		&assignment.ID,
		&assignment.GithubID,
		&assignment.PuzzleVersionID,
		&assignment.LevelID,
		&assignment.Status,
		&assignment.Input,
		&assignment.ExpectedOutput,
	)
	return assignment, err
}
