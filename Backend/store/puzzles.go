package store

import (
	"context"

	"github.com/sceptix-club/atlus/Backend/globals"
)

func CurrentPuzzleVersion(ctx context.Context, levelID int) (PuzzleVersion, error) {
	var version PuzzleVersion
	err := globals.DB.QueryRow(ctx, `
		SELECT id, level_id, version, question_md
		FROM puzzle_versions
		WHERE level_id = $1 AND published_at IS NOT NULL
	`, levelID).Scan(&version.ID, &version.LevelID, &version.Version, &version.QuestionMD)
	return version, err
}
